package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// TestConnection 用一条最小的 /v1/chat/completions 请求测试供应商连通性。
// 返回 (ok, latency_ms, errMsg)
func TestConnection(provider, baseURL, model, apiKey string) (bool, int64, string) {
	client := &http.Client{Timeout: 15 * time.Second}
	url := baseURL
	// 规范化：base_url 可能已经带 /v1，也可能不带
	if bytes.HasSuffix([]byte(url), []byte("/v1")) {
		url += "/chat/completions"
	} else {
		url += "/v1/chat/completions"
	}

	payload, _ := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "user", "content": "hi"},
		},
		"max_tokens": 1,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	start := time.Now()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return false, latency, err.Error()
	}
	defer resp.Body.Close()

	// 任何 2xx 都算 OK（哪怕 content 被截断）
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, latency, ""
	}
	return false, latency, "HTTP " + resp.Status
}
