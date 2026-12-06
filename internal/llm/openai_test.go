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
	}
	for _, input := range cases {
		out.Name = ""
		if err := parseJSON(input, &out); err != nil {
			t.Fatalf("parseJSON(%q) 报错: %v", input, err)
		}
		if out.Name != "kilnix" {
			t.Fatalf("parseJSON(%q) = %q, want kilnix", input, out.Name)
		}
	}
}

func TestParseJSONRejectsGarbage(t *testing.T) {
	var out map[string]any
	if err := parseJSON("没有 JSON", &out); err == nil {
		t.Fatal("期望解析失败")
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

	client, _ := NewOpenAIClient(Config{Enabled: true, BaseURL: srv.URL, Model: "m", TimeoutSec: 10})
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

	client, _ := NewOpenAIClient(Config{Enabled: true, BaseURL: srv.URL, Model: "m", TimeoutSec: 10})
	var out PatchResponse
	if err := client.ChatJSON(context.Background(), []ChatMessage{{Role: "user", Content: "go"}}, &out); err != nil {
		t.Fatalf("ChatJSON 兜底失败: %v", err)
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Fatalf("calls = %d, 期望至少 2 次（json 模式 + 兜底）", calls)
	}
}
