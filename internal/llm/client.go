// Package llm 提供 LLM 调用抽象层。
// 设计原则：
//   - Client 接口统一，OpenAI / Anthropic / Ollama / DashScope 等通过 "OpenAI 兼容端点" 接入
//   - 所有调用超时 + 错误兜底，保证上层 generator 不会因 LLM 挂掉
//   - 环境变量配置，服务启动时读取
package llm

import (
	"context"
)

// FilePatch 一个 AI 要求写/改的文件。
type FilePatch struct {
	Path    string `json:"path"`    // 相对路径，例如 backend/internal/handler/auth.go
	Content string `json:"content"` // 完整文件内容
	Action  string `json:"action"`  // create | patch | delete
}

// PatchResponse AI 返回的完整响应（结构化 JSON）。
type PatchResponse struct {
	Files   []FilePatch `json:"files"`
	Summary string      `json:"summary,omitempty"`
}

// ChatMessage 多轮对话消息。
type ChatMessage struct {
	Role    string `json:"role"` // system | user | assistant
	Content string `json:"content"`
}

// Client LLM 客户端接口。
type Client interface {
	// Chat 多轮对话（返回原始文本）。
	Chat(ctx context.Context, messages []ChatMessage) (string, error)
	// ChatJSON 要求模型返回 JSON，自动解析为 T。
	ChatJSON(ctx context.Context, messages []ChatMessage, out interface{}) error
	// Close 释放底层连接。
	Close() error
}
