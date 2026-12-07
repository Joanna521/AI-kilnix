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

// chatMessage 是 API 返回的 message 结构。
type chatMessage struct {
	Content string `json:"content"`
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
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

// chatContent 是 parseChatContent 的结果：不仅有文本，还有 finish_reason，
// 方便调用方识别 length（token 溢出）、content_filter（被安全拦截）等场景。
type chatContent struct {
	Content      string
	FinishReason string
	PromptTokens int
	AnswerTokens int
}

func (c *openAIClient) Chat(ctx context.Context, messages []ChatMessage) (string, error) {
	res, err := c.chatOnce(ctx, messages, false)
	if err != nil {
		return "", err
	}
	if res.Content == "" {
		return "", emptyContentError(res)
	}
	return res.Content, nil
}

func (c *openAIClient) ChatJSON(ctx context.Context, messages []ChatMessage, out interface{}) error {
	// 先尝试带 response_format=json_object（OpenAI / Ollama / DeepSeek 支持较好）
	// DashScope / Anthropic 等模型对 JSON 强制输出支持不稳定，直接走兜底
	useFmt := supportsResponseFormat(c.cfg.Provider)
	var resFmt chatContent
	var errFmt error
	if useFmt {
		resFmt, errFmt = c.chatOnce(ctx, messages, true)
		if errFmt == nil && resFmt.Content != "" {
			if parseJSON(resFmt.Content, out) == nil {
				return nil
			}
		}
	}

	// 兜底：普通对话 + 清洗 JSON
	resPlain, errPlain := c.chatOnce(ctx, messages, false)
	if errPlain != nil {
		if errFmt != nil {
			return fmt.Errorf("JSON 格式模式失败: %w；普通对话模式也失败: %v", errFmt, errPlain)
		}
		return errPlain
	}
	if resPlain.Content == "" {
		if errFmt != nil {
			return fmt.Errorf("JSON 格式模式失败: %w；普通对话返回空内容: %s", errFmt, emptyContentError(resPlain))
		}
		return emptyContentError(resPlain)
	}
	if err := parseJSON(resPlain.Content, out); err == nil {
		return nil
	}

	// 仍然解析失败——把两次调用的诊断信息拼给用户
	var diag string
	if useFmt {
		diag = fmt.Sprintf("JSON 格式模式(FinishReason=%s, Tokens=%d/%d), 普通对话(FinishReason=%s, Tokens=%d/%d)",
			resFmt.FinishReason, resFmt.PromptTokens, resFmt.AnswerTokens,
			resPlain.FinishReason, resPlain.PromptTokens, resPlain.AnswerTokens)
	} else {
		diag = fmt.Sprintf("普通对话(FinishReason=%s, Tokens=%d/%d)",
			resPlain.FinishReason, resPlain.PromptTokens, resPlain.AnswerTokens)
	}
	return fmt.Errorf("解析模型返回失败 (%s): %w", diag, errWrapFmt(resPlain.Content))
}

// supportsResponseFormat 判断该提供商是否可靠支持 response_format=json_object。
// DashScope / Anthropic 等模型有自己的 JSON 模式或行为不稳定，默认关闭强制输出。
func supportsResponseFormat(provider string) bool {
	switch provider {
	case "openai", "ollama", "deepseek":
		return true
	default: // dashscope, anthropic, zhipu, custom...
		return false
	}
}

func (c *openAIClient) chatOnce(ctx context.Context, messages []ChatMessage, wantJSON bool) (chatContent, error) {
	body := chatRequest{
		Model:       c.cfg.Model,
		Messages:    messages,
		Temperature: c.cfg.Temperature,
		MaxTokens:   c.cfg.MaxTokens,
	}
	if wantJSON {
		body.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	rawBytes, err := json.Marshal(body)
	if err != nil {
		return chatContent{}, fmt.Errorf("序列化请求失败: %w", err)
	}
	raw, err := c.post(ctx, rawBytes)
	if err != nil {
		return chatContent{}, err
	}
	return parseChatContent(raw)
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

func parseChatContent(raw []byte) (chatContent, error) {
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return chatContent{}, fmt.Errorf("解析响应失败: %w (raw=%s)", err, truncate(string(raw), 500))
	}
	if cr.Error != nil {
		return chatContent{}, fmt.Errorf("LLM 错误 [%s]: %s", cr.Error.Type, cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return chatContent{}, fmt.Errorf("LLM 无 choices 返回: %s", truncate(string(raw), 500))
	}
	usagePrompt, usageAnswer := 0, 0
	if cr.Usage != nil {
		usagePrompt = cr.Usage.PromptTokens
		usageAnswer = cr.Usage.CompletionTokens
	}
	return chatContent{
		Content:      cr.Choices[0].Message.Content,
		FinishReason: cr.Choices[0].FinishReason,
		PromptTokens: usagePrompt,
		AnswerTokens: usageAnswer,
	}, nil
}

// emptyContentError 根据 finish_reason 生成可读的诊断信息。
func emptyContentError(res chatContent) error {
	switch res.FinishReason {
	case "length":
		return fmt.Errorf("模型被截断（finish_reason=length），提示词+输出总共 %d tokens 超出最大 %d 的限制，尝试减少上下文或增大 max_tokens", res.PromptTokens+res.AnswerTokens, res.AnswerTokens)
	case "content_filter":
		return fmt.Errorf("模型因内容安全策略被拦截（finish_reason=content_filter），请检查提示词是否包含敏感内容")
	case "stop":
		return fmt.Errorf("模型正常结束（finish_reason=stop）但 content 为空，可能是 `response_format=json_object` 对本模型无效（DashScope qwen-turbo 暂不支持强制 JSON 输出）")
	case "tool_calls":
		return fmt.Errorf("模型返回了 tool_calls 而非文本内容（finish_reason=tool_calls）")
	default:
		return fmt.Errorf("模型返回空 content（finish_reason=%q, prompt_tokens=%d, completion_tokens=%d）", res.FinishReason, res.PromptTokens, res.AnswerTokens)
	}
}

// errWrapFmt 把一段 JSON 片段包装成带行号的错误信息，方便定位。
func errWrapFmt(raw string) error {
	if raw == "" {
		return fmt.Errorf("模型返回为空")
	}
	snippet := truncate(raw, 800)
	return fmt.Errorf("模型原始返回（前 800 字符）: %s", snippet)
}

// parseJSON 从可能带 ```json ... ``` 包裹或包含自然语言的文本中提取 JSON。
//
// 依次尝试：
//  1. 去掉 fence 直接 Unmarshal
//  2. 去尾逗号后 Unmarshal（LLM 高频问题）
//  3. 从文本里找第一个平衡的 {…} 或 […] 子串
//  4. 以上都失败则返回带原始片段的错误，便于排查模型到底回了什么
func parseJSON(text string, out interface{}) error {
	raw := strings.TrimSpace(text)
	cleaned := stripFence(raw)

	if err := tryUnmarshal(cleaned, out); err == nil {
		return nil
	}
	if sub, ok := extractFirstJSONObject(cleaned); ok {
		if err := tryUnmarshal(sub, out); err == nil {
			return nil
		}
	}
	// 回退：去尾逗号后再抓一次对象
	if sub, ok := extractFirstJSONObject(removeTrailingCommas(cleaned)); ok {
		if err := tryUnmarshal(sub, out); err == nil {
			return nil
		}
	}

	// 把最后一次尝试的子串和原文都带出去，方便 selfdev 日志排查
	snippet := cleaned
	if len(snippet) > 500 {
		snippet = snippet[:500] + "…"
	}
	return fmt.Errorf("无法从 LLM 响应中提取有效 JSON (片段=%s)", snippet)
}

func stripFence(s string) string {
	s = strings.TrimSpace(s)
	// 最外层可能是 ```json\n ... \n```，也可能是 ```JSON ... ``` 或 ```
	for _, prefix := range []string{"```json", "```JSON", "```Json", "```"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimPrefix(s, prefix)
			s = strings.TrimSuffix(s, "```")
			break
		}
	}
	return strings.TrimSpace(s)
}

// tryUnmarshal 先原样尝试，再去掉尾逗号再尝试。
func tryUnmarshal(s string, out interface{}) error {
	if err := json.Unmarshal([]byte(s), out); err == nil {
		return nil
	}
	fixed := removeTrailingCommas(s)
	if fixed != s {
		return json.Unmarshal([]byte(fixed), out)
	}
	return fmt.Errorf("json 解析失败")
}

// removeTrailingCommas 去掉 JSON 里对象属性和数组元素后的多余尾逗号。
// 能处理 "{\"a\":1,}"、"[1,2,]"、"[{\"x\":1,},]" 这些嵌套情况。
// 只会在逗号后面是 ] 或 } 的时候删，不会误删字符串里的逗号。
func removeTrailingCommas(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inStr := false
	escape := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			b.WriteByte(ch)
			if escape {
				escape = false
			} else if ch == '\\' {
				escape = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			b.WriteByte(ch)
			continue
		}
		if ch == ',' {
			// 看后面是不是 ] 或 }
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
				j++
			}
			if j < len(s) && (s[j] == ']' || s[j] == '}') {
				continue // 跳过这个尾逗号
			}
			b.WriteByte(ch)
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

// extractFirstJSONObject 扫描文本返回第一个括号平衡的 JSON 对象或数组。
func extractFirstJSONObject(s string) (string, bool) {
	// 先找 { 或 [
	start := strings.IndexAny(s, "{[")
	if start < 0 {
		return "", false
	}
	open := s[start]
	close := byte('}')
	if open == '[' {
		close = ']'
	}

	depth := 0
	inStr := false
	escape := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if escape {
				escape = false
				continue
			}
			if ch == '\\' {
				escape = true
				continue
			}
			if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			continue
		}
		if ch == open {
			depth++
			continue
		}
		if ch == close {
			depth--
			if depth == 0 {
				return s[start : i+1], true
			}
		}
	}
	return "", false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
