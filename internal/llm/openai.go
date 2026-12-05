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
		cfg: cfg,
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
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	url := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP 请求失败: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("LLM 返回 %d: %s", resp.StatusCode, string(raw))
	}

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

func (c *openAIClient) ChatJSON(ctx context.Context, messages []ChatMessage, out interface{}) error {
	// 先尝试带 response_format=json_object 一次
	bodyWithFormat := chatRequest{
		Model:       c.cfg.Model,
		Messages:    messages,
		Temperature: c.cfg.Temperature,
		ResponseFormat: &responseFormat{Type: "json_object"},
	}
	rawBytes, _ := json.Marshal(bodyWithFormat)
	url := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(rawBytes))
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.http.Do(req)
	if err == nil {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusOK {
			var cr chatResponse
			if json.Unmarshal(raw, &cr) == nil && len(cr.Choices) > 0 {
				content := cr.Choices[0].Message.Content
				if err := parseJSON(content, out); err == nil {
					return nil
				}
				// 失败：进入下面的兜底
			}
		}
	}

	// 兜底：普通对话 + 清洗 JSON
	text, err := c.Chat(ctx, messages)
	if err != nil {
		return err
	}
	return parseJSON(text, out)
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
