// Package config 读取项目配置文件 config.yaml（非密钥配置）。
package config

import (
	"os"

	"github.com/goccy/go-yaml"
)

// Provider 单个 LLM 供应商 + 模型配置。
// Priority 越小优先级越高；Priority 相同按数组顺序。
// Main 标记当前主用的那一个（前端 UI 用）。
type Provider struct {
	Name     string `yaml:"name" json:"name"`         // 显示名：阿里/DashScope/本地 Ollama/自定义…
	Provider string `yaml:"provider" json:"provider"` // auto|openai|ollama|anthropic|dashscope|deepseek|zhipu|custom
	BaseURL  string `yaml:"base_url" json:"base_url"`
	Model    string `yaml:"model" json:"model"`
	APIKey   string `yaml:"api_key,omitempty" json:"api_key,omitempty"` // 写入 config.yaml 时可选（Ollama 本地模型不需要）
	Priority int    `yaml:"priority" json:"priority"`                    // 越小越优先
	Main     bool   `yaml:"main" json:"main"`                            // 主用（失败时回退到后续）
	Enabled  *bool  `yaml:"enabled,omitempty" json:"enabled,omitempty"`   // 默认 true；可临时禁用
}

// LLM 大模型非密钥配置（config.yaml）。
type LLM struct {
	// Providers 多供应商列表。主调 Main=true 的那项，失败后按 Priority 顺序回退。
	// 注：如果 Providers 为空，则用下面三字段构造一个默认项（向后兼容老 config.yaml）。
	Providers []Provider `yaml:"providers" json:"providers"`

	// === 向后兼容老单供应商字段（Providers 为空时作为默认） ===
	Provider  string `yaml:"provider" json:"-"`
	BaseURL   string `yaml:"base_url" json:"-"`
	Model     string `yaml:"model" json:"-"`
	MaxTokens int    `yaml:"max_tokens" json:"-"`
	Timeout   int    `yaml:"timeout" json:"-"`
}

// Normalize 把老字段迁移到 Providers（如果 Providers 为空）。
func (l *LLM) Normalize() {
	if len(l.Providers) == 0 && l.Provider != "" {
		l.Providers = []Provider{{
			Name:     FirstNonEmpty(l.Provider, "default"),
			Provider: l.Provider,
			BaseURL:  l.BaseURL,
			Model:    l.Model,
			Priority: 1,
			Main:     true,
		}}
	}
	// 没标 main 的，Priority 最小的那个标 main
	if len(l.Providers) > 0 {
		hasMain := false
		for i := range l.Providers {
			if l.Providers[i].Main {
				hasMain = true
				break
			}
		}
		if !hasMain {
			best, bestP := 0, l.Providers[0].Priority
			for i := 1; i < len(l.Providers); i++ {
				if l.Providers[i].Priority < bestP {
					best, bestP = i, l.Providers[i].Priority
				}
			}
			l.Providers[best].Main = true
		}
	}
}

// FirstNonEmpty 返回第一个非空字符串。
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// Config 服务配置。
type Config struct {
	Addr       string `yaml:"addr"`
	DB         string `yaml:"db"`
	Workspace  string `yaml:"workspace"`
	Web        string `yaml:"web"`
	CORSOrigin string `yaml:"cors_origin"`
	LLM        LLM    `yaml:"llm"`
}

// Default 默认配置。
// 注意：LLM 里只保留 Provider/BaseURL/Model 这种项目级默认值；
// MaxTokens / Timeout 由 llm.DefaultConfig() 按模型能力自动决定，用户如需覆盖请在 config.yaml 显式写。
func Default() Config {
	return Config{
		Addr:       ":9000",
		DB:         "./data/kilnix.db",
		Workspace:  "./workspace",
		Web:        "./web/dist",
		CORSOrigin: "*",
		LLM: LLM{
			Providers: []Provider{{
				Name:     "阿里 DashScope",
				Provider: "dashscope",
				BaseURL:  "https://dashscope.aliyuncs.com/compatible-mode/v1",
				Model:    "qwen4-35b-a3b",
				Priority: 1,
				Main:     true,
			}},
		},
	}
}

// Load 读取配置文件；文件不存在时返回默认配置。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg.LLM.Normalize()
			return cfg, nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	cfg.LLM.Normalize()
	return cfg, nil
}
