package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestParseJSONHandlesFencesAndProse(t *testing.T) {
	var out struct {
		Name string `json:"name"`
	}
	cases := []string{
		"```json\n{\"name\":\"kilnix\"}\n```",
		"```\n{\"name\":\"kilnix\"}\n```",
		"好的，结果如下：\n{\"name\":\"kilnix\"}\n希望有帮助。",
		// 尾逗号（LLM 高频）
		"{\"name\":\"kilnix\",}",
		// 字符串里包含逗号（不能误删）
		"{\"name\":\"a\",\"desc\":\"hello, world\"}",
	}
	for _, input := range cases {
		out.Name = ""
		if err := parseJSON(input, &out); err != nil {
			t.Fatalf("parseJSON(%q) 报错: %v", input, err)
		}
		if out.Name != "kilnix" && out.Name != "a" {
			t.Fatalf("parseJSON(%q) name=%q, want kilnix/a", input, out.Name)
		}
	}

	// 数组单独测
	var arr []struct {
		Name string `json:"name"`
	}
	if err := parseJSON(`[{"name":"a",},{"name":"b",}]`, &arr); err != nil {
		t.Fatalf("parseJSON 数组 case 报错: %v", err)
	}
	if len(arr) != 2 || arr[0].Name != "a" || arr[1].Name != "b" {
		t.Fatalf("parseJSON 数组 case = %v", arr)
	}
}

func TestParseJSONRejectsGarbage(t *testing.T) {
	var out map[string]any
	if err := parseJSON("没有 JSON", &out); err == nil {
		t.Fatal("期望解析失败")
	}
}

func TestRemoveTrailingCommas(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`{"a":1,}`, `{"a":1}`},
		{`[1,2,]`, `[1,2]`},
		{`[{"x":1,},]`, `[{"x":1}]`},
		{`{"a":"有逗号,在这里","b":2,}`, `{"a":"有逗号,在这里","b":2}`}, // 字符串里的逗号不能删
	}
	for _, c := range cases {
		got := removeTrailingCommas(c.in)
		if got != c.want {
			t.Errorf("removeTrailingCommas(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestChatRetriesOnServerError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := atomic.AddInt32(&calls, 1)
		if attempt == 1 {
			http.Error(w, `{"error":{"message":"temporary"}}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	client, err := NewOpenAIClient(Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "test", Model: "test-model",
		TimeoutSec: 10, MaxTokens: 128,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatalf("重试后应成功: %v", err)
	}
	if got != "ok" {
		t.Fatalf("content = %q, want ok", got)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestChatDoesNotRetryClientError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer srv.Close()

	client, _ := NewOpenAIClient(Config{Provider: "openai", Enabled: true, BaseURL: srv.URL, Model: "m", TimeoutSec: 10})
	if _, err := client.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}); err == nil {
		t.Fatal("期望返回错误")
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestChatJSONFallsBackToPlainChat(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		// 第一次带 response_format 时返回非 JSON 内容，触发兜底。
		w.Header().Set("Content-Type", "application/json")
		if body["response_format"] != nil {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"not json"}}]}`))
			return
		}
		payload, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{
				"message": map[string]any{"content": "```json\n{\"files\":[]}\n```"},
			}},
		})
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	client, _ := NewOpenAIClient(Config{Provider: "openai", Enabled: true, BaseURL: srv.URL, Model: "m", TimeoutSec: 10})
	var out PatchResponse
	if err := client.ChatJSON(context.Background(), []ChatMessage{{Role: "user", Content: "go"}}, &out); err != nil {
		t.Fatalf("ChatJSON 兜底失败: %v", err)
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Fatalf("calls = %d, 期望至少 2 次（json 模式 + 兜底）", calls)
	}
}
