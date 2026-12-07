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
	// MaxTokens 单次响应的最大 token 数。0 表示由服务端默认。
	// 注：这是"输出"上限，总 token = 输入 + 输出，不能超过 ContextWindow。
	MaxTokens int
	// ContextWindow 模型支持的上下文窗口（输入 + 输出），用于在 selfdev 等场景估算截断点。
	// 0 表示未知（此时调用方应保守处理）。
	ContextWindow int
	// TimeoutSec HTTP 超时秒数
	TimeoutSec int
}

// DefaultConfig 默认 LLM 配置；非密钥项由 config.yaml 覆盖，密钥读取 DASHSCOPE_API_KEY。
// 模型能力参考 DashScope/百炼平台文档：
//   qwen4-35b-a3b: context 1M, max input 991K, max output 131K (non-thinking)
//                  https://help.aliyun.com/zh/model-studio/qwen4-35b-a3b
func DefaultConfig() Config {
	apiKey := os.Getenv("DASHSCOPE_API_KEY")
	c := Config{
		Provider:      "dashscope",
		APIKey:        apiKey,
		BaseURL:       "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Model:         "qwen4-35b-a3b",
		Temperature:   0.2,
		ContextWindow: 1_000_000, // qwen4-35b-a3b 支持 1M tokens 上下文
		MaxTokens:     131_072,   // DashScope 非思考模式最大输出 131072 tokens
		TimeoutSec:    300,
	}
	if apiKey != "" {
		c.Enabled = true
	}
	return c
}

// defaultMaxTokens 根据上下文窗口给一个合理的默认输出上限（兜底用）。
// 大模型允许更大输出（selfdev patch 生成需要输出较多文件内容）。
func defaultMaxTokens(contextWindow int) int {
	switch {
	case contextWindow >= 500_000:
		return 131_072 // qwen4 级别
	case contextWindow >= 128_000:
		return 32_768
	case contextWindow >= 32_000:
		return 8_192
	case contextWindow >= 16_000:
		return 4_096
	case contextWindow >= 8_000:
		return 2_048
	default:
		return 2_048
	}
}
