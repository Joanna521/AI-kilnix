package llm

import (
	"os"
	"strconv"
)

// Config LLM 配置。服务启动时从环境变量读取，也可通过 -llm-api-key 等 flag 覆盖。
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

// DefaultConfig 从环境变量读取默认配置。
// 支持的环境变量（KILNIX_ 前缀优先级最高，其次厂商标准变量）：
//
//	KILNIX_LLM_PROVIDER    - 提供商 (dashscope | deepseek | ollama | zhipu | openai)
//	KILNIX_LLM_API_KEY     - API Key（兜底读厂商变量，如 DASHSCOPE_API_KEY / DEEPSEEK_API_KEY）
//	KILNIX_LLM_BASE_URL    - 端点
//	KILNIX_LLM_MODEL       - 模型名
//	KILNIX_LLM_MAX_TOKENS  - 单次响应最大 token 数（默认 8192）
//	KILNIX_LLM_TIMEOUT     - 单次请求超时秒（默认 300）
func DefaultConfig() Config {
	provider := env("KILNIX_LLM_PROVIDER", "auto")
	model := env("KILNIX_LLM_MODEL", "")
	baseURL := os.Getenv("KILNIX_LLM_BASE_URL")

	// API Key：先读 KILNIX_LLM_API_KEY，没有就兜底读各厂商标准环境变量
	apiKey := os.Getenv("KILNIX_LLM_API_KEY")
	if apiKey == "" {
		apiKey = vendorAPIKey(provider)
	}

	c := Config{
		Provider:    provider,
		APIKey:      apiKey,
		BaseURL:     baseURL,
		Model:       model,
		Temperature: 0.2,
		MaxTokens:   envInt("KILNIX_LLM_MAX_TOKENS", 8192),
		TimeoutSec:  envInt("KILNIX_LLM_TIMEOUT", 300), // 大模型单文件生成可能需要 2-5 分钟
	}

	// 自动识别 provider：如果用户填了厂商 Key 但没显式设 KILNIX_LLM_PROVIDER
	if c.Provider == "auto" && apiKey != "" {
		c.Provider = detectProvider(apiKey)
	}

	if c.APIKey != "" || c.BaseURL != "" {
		c.Enabled = true
	}
	if c.Model == "" {
		c.Model = defaultModel(c.Provider)
	}
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL(c.Provider)
	}
	return c
}

// vendorAPIKey 兜底读取厂商标准环境变量。
func vendorAPIKey(provider string) string {
	switch provider {
	case "dashscope":
		return os.Getenv("DASHSCOPE_API_KEY")
	case "deepseek":
		return os.Getenv("DEEPSEEK_API_KEY")
	case "zhipu":
		return os.Getenv("ZHIPU_API_KEY")
	case "openai":
		return os.Getenv("OPENAI_API_KEY")
	case "ollama":
		return "" // Ollama 本地不需要 Key
	}
	// provider 还没确定（auto），依次尝试
	for _, k := range []string{"DASHSCOPE_API_KEY", "DEEPSEEK_API_KEY", "ZHIPU_API_KEY", "OPENAI_API_KEY"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// detectProvider 根据 API Key 前缀猜是哪家。
func detectProvider(key string) string {
	switch {
	case len(key) >= 8 && key[:8] == "sk-ant-":
		return "anthropic"
	case len(key) >= 3 && key[:3] == "sk-":
		// 阿里云 DashScope / OpenAI / DeepSeek / 智谱 都是 sk- 开头，默认 DashScope（最通用）
		return "dashscope"
	}
	return "dashscope"
}

// defaultModel 根据 provider 返回默认模型。
func defaultModel(provider string) string {
	switch provider {
	case "ollama":
		return "qwen2.5-coder"
	case "deepseek":
		return "deepseek-coder"
	case "dashscope":
		return "qwen-coder-plus"
	case "zhipu":
		return "glm-4"
	case "anthropic":
		return "claude-3-5-sonnet-20241022"
	default:
		return "gpt-4o-mini"
	}
}

// defaultBaseURL 根据 provider 返回默认端点。
func defaultBaseURL(provider string) string {
	switch provider {
	case "ollama":
		return "http://localhost:11434/v1"
	case "deepseek":
		return "https://api.deepseek.com/v1"
	case "dashscope":
		return "https://dashscope.aliyuncs.com/compatible-mode/v1"
	case "zhipu":
		return "https://open.bigmodel.cn/api/paas/v4"
	case "anthropic":
		return "https://api.anthropic.com/v1"
	default:
		return "https://api.openai.com/v1"
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return def
	}
	return value
}
