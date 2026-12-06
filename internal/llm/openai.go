package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	maxResponseBytes = 8 << 20 // 8MB，防止异常端点返回超大响应
	maxAttempts      = 3
	userAgent        = "Kilnix/1.0"
)

// NewOpenAIClient 创建一个 OpenAI 兼容客户端（覆盖 90% 的主流端点）。
func NewOpenAIClient(cfg Config) (Client, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("LLM 未启用")
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("LLM BaseURL 未配置")
	}
	if cfg.TimeoutSec <= 0 {
		cfg.TimeoutSec = 120
	}
	return &openAIClient{
		cfg:  cfg,
		http: &http.Client{Timeout: time.Duration(cfg.TimeoutSec) * time.Second},
	}, nil
}

type openAIClient struct {
	cfg  Config
	http *http.Client
}

func (c *openAIClient) Close() error { return nil }

// responseFormat 让模型输出合法 JSON。
type responseFormat struct {
	Type string `json:"type"`
}

// chatRequest Chat Completions 请求体。
type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []ChatMessage   `json:"messages"`
	Temperature    float32         `json:"temperature,omitempty"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	Stream         bool            `json:"stream,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

// chatResponse Chat Completions 响应体。
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func (c *openAIClient) Chat(ctx context.Context, messages []ChatMessage) (string, error) {
	reqBody := chatRequest{
		Model:       c.cfg.Model,
		Messages:    messages,
		Temperature: c.cfg.Temperature,
		MaxTokens:   c.cfg.MaxTokens,
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	raw, err := c.post(ctx, bodyBytes)
	if err != nil {
		return "", err
	}
	return parseChatContent(raw)
}

func (c *openAIClient) ChatJSON(ctx context.Context, messages []ChatMessage, out interface{}) error {
	// 先尝试带 response_format=json_object 一次
	bodyWithFormat := chatRequest{
		Model:          c.cfg.Model,
		Messages:       messages,
		Temperature:    c.cfg.Temperature,
		MaxTokens:      c.cfg.MaxTokens,
		ResponseFormat: &responseFormat{Type: "json_object"},
	}
	rawBytes, err := json.Marshal(bodyWithFormat)
	if err != nil {
		return fmt.Errorf("序列化请求失败: %w", err)
	}
	if raw, err := c.post(ctx, rawBytes); err == nil {
		if content, err := parseChatContent(raw); err == nil && parseJSON(content, out) == nil {
			return nil
		}
	}

	// 兜底：普通对话 + 清洗 JSON
	text, err := c.Chat(ctx, messages)
	if err != nil {
		return err
	}
	return parseJSON(text, out)
}

// post 发送请求，对网络错误和 429/5xx 做指数退避重试。
func (c *openAIClient) post(ctx context.Context, payload []byte) ([]byte, error) {
	url := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 {
			backoff := time.Duration(attempt-1) * 700 * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		if c.cfg.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("HTTP 请求失败: %w", err)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("读取响应失败: %w", readErr)
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return raw, nil
		}

		lastErr = fmt.Errorf("LLM 返回 %d: %s", resp.StatusCode, truncate(string(raw), 400))
		if !retryableStatus(resp.StatusCode) {
			return nil, lastErr
		}
	}
	return nil, fmt.Errorf("LLM 请求失败（已尝试 %d 次）: %w", maxAttempts, lastErr)
}

func retryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func parseChatContent(raw []byte) (string, error) {
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("解析响应失败: %w (raw=%s)", err, truncate(string(raw), 500))
	}
	if cr.Error != nil {
		return "", fmt.Errorf("LLM 错误 [%s]: %s", cr.Error.Type, cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("LLM 无 choices 返回: %s", truncate(string(raw), 500))
	}
	return cr.Choices[0].Message.Content, nil
}

// parseJSON 从可能带 ```json ... ``` 包裹或包含自然语言的文本中提取 JSON。
func parseJSON(text string, out interface{}) error {
	// 去掉 ```json 和 ``` 包裹
	s := strings.TrimSpace(text)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)

	// 直接解析
	if err := json.Unmarshal([]byte(s), out); err == nil {
		return nil
	}

	// 尝试找到第一个 { 或 [ 开始的 JSON 子串
	start := strings.IndexAny(s, "{[")
	end := strings.LastIndexAny(s, "}]")
	if start >= 0 && end > start {
		sub := s[start : end+1]
		return json.Unmarshal([]byte(sub), out)
	}
	return fmt.Errorf("无法从 LLM 响应中提取有效 JSON")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
