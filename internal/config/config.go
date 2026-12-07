// Package config 读取项目配置文件 config.yaml（非密钥配置）。
package config

import (
	"os"

	"github.com/goccy/go-yaml"
)

// LLM 大模型非密钥配置。
type LLM struct {
	Provider  string `yaml:"provider"`
	BaseURL   string `yaml:"base_url"`
	Model     string `yaml:"model"`
	MaxTokens int    `yaml:"max_tokens"`
	Timeout   int    `yaml:"timeout"`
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
func Default() Config {
	return Config{
		Addr:       ":9000",
		DB:         "./data/kilnix.db",
		Workspace:  "./workspace",
		Web:        "./web/dist",
		CORSOrigin: "*",
		LLM: LLM{
			Provider:  "dashscope",
			BaseURL:   "https://dashscope.aliyuncs.com/compatible-mode/v1",
			Model:     "qwen4-35b-a3b",
			MaxTokens: 8192,
			Timeout:   300,
		},
	}
}

// Load 读取配置文件；文件不存在时返回默认配置。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}
