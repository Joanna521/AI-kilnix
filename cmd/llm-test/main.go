package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	key := os.Getenv("DASHSCOPE_API_KEY")
	if key == "" {
		fmt.Println("❌ DASHSCOPE_API_KEY 未设置")
		return
	}
	fmt.Printf("✅ Key 已就绪 (len=%d)\n", len(key))

	url := "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions"
	model := "qwen4-35b-a3b"

	body := map[string]interface{}{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": "你是一个专业的 Go 后端工程师。"},
			{"role": "user", "content": "用一句话写一个 HTTP server 例子"},
		},
		"temperature": 0.2,
	}
	b, _ := json.Marshal(body)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)

	fmt.Printf("🚀 POST %s (model=%s)\n", url, model)
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Printf("❌ HTTP 错误: %v\n", err)
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	fmt.Printf("📡 响应: %d (%s)\n", resp.StatusCode, time.Since(start).Round(time.Millisecond))
	if resp.StatusCode != 200 {
		fmt.Printf("❌ 非 200 响应: %s\n", string(raw))
		return
	}
	fmt.Printf("✅ 响应体: %s\n", string(raw[:min(len(raw), 500)]))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
