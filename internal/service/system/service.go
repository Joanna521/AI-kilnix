// Package system 提供超管配置、对话式源码修改与平滑重启升级。
package system

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	appconfig "github.com/kilnix/kilnix/internal/config"
	"github.com/kilnix/kilnix/internal/llm"
)

// Options 服务运行参数。
type Options struct {
	RepoRoot   string // Kilnix 源码根目录
	DataDir    string // 数据目录
	DBPath     string // SQLite 路径
	Workspace  string // 项目工作区
	WebDir     string // 前端构建产物目录
	Addr       string // HTTP 监听地址
	ConfigPath string // 配置文件路径
	LLM        appconfig.LLM
}

// Config 系统配置（目前包含 LLM 设置）。
type Config struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
	APIKey   string `json:"api_key"`
}

// PublicConfig 返回给前端的配置（密钥脱敏）。
type PublicConfig struct {
	Provider  string `json:"provider"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasKey    bool   `json:"has_key"`
	KeyHint   string `json:"key_hint"`
	KeySource string `json:"key_source"` // config | env:DASHSCOPE_API_KEY | none
}

// Service 超管系统服务。
type Service struct {
	opts Options

	mu      sync.Mutex
	selfdev *selfDevJob
}

// New 构造系统服务。
func New(opts Options) *Service {
	opts.RepoRoot = abs(opts.RepoRoot)
	opts.DataDir = abs(opts.DataDir)
	opts.WebDir = abs(opts.WebDir)
	return &Service{opts: opts}
}

func abs(p string) string {
	if p == "" {
		return p
	}
	if out, err := filepath.Abs(p); err == nil {
		return out
	}
	return p
}

func (s *Service) configPath() string {
	return filepath.Join(s.opts.DataDir, "system_config.json")
}

// LoadConfig 合并 config.yaml 与系统配置覆盖文件。
func (s *Service) LoadConfig() Config {
	def := llm.DefaultConfig()
	base := s.opts.LLM
	if base.Provider != "" {
		def.Provider = base.Provider
	}
	if base.BaseURL != "" {
		def.BaseURL = base.BaseURL
	}
	if base.Model != "" {
		def.Model = base.Model
	}
	cfg := Config{Provider: def.Provider, BaseURL: def.BaseURL, Model: def.Model, APIKey: def.APIKey}
	data, err := os.ReadFile(s.configPath())
	if err != nil {
		return cfg
	}
	var saved Config
	if json.Unmarshal(data, &saved) != nil {
		return cfg
	}
	if saved.Provider != "" {
		cfg.Provider = saved.Provider
	}
	if saved.BaseURL != "" {
		cfg.BaseURL = saved.BaseURL
	}
	if saved.Model != "" {
		cfg.Model = saved.Model
	}
	if saved.APIKey != "" {
		cfg.APIKey = saved.APIKey
	}
	return cfg
}

// SaveConfig 持久化超管在界面上修改的配置。
func (s *Service) SaveConfig(cfg Config) error {
	if err := os.MkdirAll(s.opts.DataDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.configPath(), data, 0o600)
}

// PublicConfig 返回脱敏配置。
func (s *Service) PublicConfig() PublicConfig {
	cfg := s.LoadConfig()
	return PublicConfig{
		Provider:  cfg.Provider,
		BaseURL:   cfg.BaseURL,
		Model:     cfg.Model,
		HasKey:    cfg.APIKey != "",
		KeyHint:   maskKey(cfg.APIKey),
		KeySource: s.keySource(),
	}
}

// keySource 返回当前 API Key 的来源，便于前端展示。
func (s *Service) keySource() string {
	if data, err := os.ReadFile(s.configPath()); err == nil {
		var saved Config
		if json.Unmarshal(data, &saved) == nil && saved.APIKey != "" {
			return "config"
		}
	}
	if os.Getenv("DASHSCOPE_API_KEY") != "" {
		return "env:DASHSCOPE_API_KEY"
	}
	return "none"
}

// LLMConfig 生成当前生效的 LLM 配置。
func (s *Service) LLMConfig() llm.Config {
	cfg := s.LoadConfig()
	timeout := s.opts.LLM.Timeout
	if timeout <= 0 {
		timeout = 300
	}
	maxTokens := s.opts.LLM.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	out := llm.Config{
		Provider:    cfg.Provider,
		APIKey:      cfg.APIKey,
		BaseURL:     cfg.BaseURL,
		Model:       cfg.Model,
		Temperature: 0.2,
		MaxTokens:   maxTokens,
		TimeoutSec:  timeout,
	}
	if out.APIKey != "" || out.BaseURL != "" {
		out.Enabled = true
	}
	return out
}

func maskKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "****" + key[len(key)-4:]
}
