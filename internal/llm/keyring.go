// Package llm 密钥从多处回退读取。
// 优先级：Providers[i].APIKey 显式值 > Windows Credential Manager > 环境变量 > 空字符串
//
// Windows Credential Manager 规则（用户需求）：
//   - TargetName（凭据名） = 供应商编码大写 + "_API_KEY"
//   - 例：dashscope → DASHSCOPE_API_KEY
//         deepseek → DEEPSEEK_API_KEY
//         openai   → OPENAI_API_KEY
//         ollama   → OLLAMA_API_KEY（本地模型通常不需要）
//   - 凭据类型：Generic Credential（普通凭据）
//
// 环境变量兜底：
//   - dashscope → DASHSCOPE_API_KEY
//   - deepseek → DEEPSEEK_API_KEY
//   - openai / custom → OPENAI_API_KEY
//   - zhipu → ZHIPU_API_KEY / ZHIPUAI_API_KEY
package llm

import (
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/vitali-s/go-keyring"
)

// providerEnvMap 供应商 → 候选环境变量名列表（按优先级）。
var providerEnvMap = map[string][]string{
	"dashscope": {"DASHSCOPE_API_KEY", "DASHSCOPE_APIKEY", "DASHSCOPE_KEY"},
	"deepseek":  {"DEEPSEEK_API_KEY", "DEEPSEEK_KEY"},
	"openai":    {"OPENAI_API_KEY", "OPENAI_APIKEY"},
	"zhipu":     {"ZHIPU_API_KEY", "ZHIPUAI_API_KEY", "ZHIPU_KEY"},
	"anthropic": {"ANTHROPIC_API_KEY", "ANTHROPIC_KEY"},
	"ollama":    {}, // 本地模型，通常不需要
	"custom":    {"OPENAI_API_KEY"},
}

// keyring 只读一次 Windows 凭据，缓存在 mem；服务期间基本不会变。
var (
	cacheOnce sync.Once
	cacheMap  = map[string]string{}
	cacheErr  error
)

// normalizeProvider 把供应商名规范化为凭据前缀。
// "DashScope" / "dashscope" / "DASHSCOPE" → "dashscope"
func normalizeProvider(p string) string {
	p = strings.TrimSpace(strings.ToLower(p))
	// 兼容别名
	switch p {
	case "qwen", "aliyun", "aliyun-dashscope":
		return "dashscope"
	case "zhipuai", "glm":
		return "zhipu"
	case "gpt", "oai":
		return "openai"
	case "llama", "local", "native":
		return "ollama"
	}
	return p
}

// credentialTarget 返回该供应商在 Windows Credential Manager 里的凭据名。
// 规则：供应商编码大写 + "_API_KEY"
//   dashscope → DASHSCOPE_API_KEY
//   deepseek → DEEPSEEK_API_KEY
func credentialTarget(provider string) string {
	return strings.ToUpper(normalizeProvider(provider)) + "_API_KEY"
}

// envCandidates 返回该供应商对应的环境变量名列表。
func envCandidates(provider string) []string {
	if cs, ok := providerEnvMap[normalizeProvider(provider)]; ok {
		return cs
	}
	return []string{strings.ToUpper(normalizeProvider(provider)) + "_API_KEY"}
}

// loadFromKeyring 从 Windows Credential Manager 读取一条通用凭据。
// 非 Windows 平台自动返回空 + nil。
func loadFromKeyring(provider string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", nil
	}
	target := credentialTarget(provider)
	// vitali-s/go-keyring 的 keyring.Get(service, username)
	// Windows 上 service = TargetName, username 是凭据里保存的用户名（我们不关心）
	secret, err := keyring.Get(target, "")
	if err != nil {
		// keyring 找不到时会返回特定错误；调用方可以当作没配 key
		return "", err
	}
	return secret, nil
}

// LookupAPIKey 统一入口：按优先级查找 API Key（导出供其他包调用）。
// 优先级：
//   1) override（调用方显式传入，例如 system_config.json 里 ProviderConfig.APIKey）
//   2) Windows Credential Manager（凭据名 = PROVIDER_API_KEY）
//   3) 环境变量
//   4) 返回空
func LookupAPIKey(provider string, override string) string {
	// 1) 显式传入
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	// 2) Windows Credential Manager
	if key, err := loadFromKeyring(provider); err == nil && strings.TrimSpace(key) != "" {
		return strings.TrimSpace(key)
	}
	// 3) 环境变量
	for _, env := range envCandidates(provider) {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	return ""
}
