package llm

import (
	"os"
)

// Config LLM 配置。非密钥项来自 config.yaml，密钥读取 DASHSCOPE_API_KEY。
type Config struct {
	// Enabled 是否启用 LLM。未配置 API Key 时自动禁用并 fallback 到模板。
	Enabled bool
	// Provider 提供商：auto(默认自动识别) | openai | ollama | anthropic | dashscope | deepseek | zhipu | custom
	Provider string
	// APIKey API Key（Ollama 等本地模型不需要）
	APIKey string
	// BaseURL OpenAI 兼容端点地址
	//   OpenAI:   https://api.openai.com/v1
	//   DeepSeek: https://api.deepseek.com/v1
	//   DashScope: https://dashscope.aliyuncs.com/compatible-mode/v1
	//   Ollama:   http://localhost:11434/v1
	BaseURL string
	// Model 模型名
	Model string
	// Temperature 0~1，代码生成建议 0.2
	Temperature float32
	// MaxTokens 单次响应的最大 token 数，0 表示由服务端默认
	MaxTokens int
	// TimeoutSec HTTP 超时秒数
	TimeoutSec int
}

// DefaultConfig 默认 LLM 配置；非密钥项由 config.yaml 覆盖，密钥读取 DASHSCOPE_API_KEY。
func DefaultConfig() Config {
	apiKey := os.Getenv("DASHSCOPE_API_KEY")
	c := Config{
		Provider:    "dashscope",
		APIKey:      apiKey,
		BaseURL:     "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Model:       "qwen4-35b-a3b",
		Temperature: 0.2,
		MaxTokens:   8192,
		TimeoutSec:  300,
	}
	if apiKey != "" {
		c.Enabled = true
	}
	return c
}
