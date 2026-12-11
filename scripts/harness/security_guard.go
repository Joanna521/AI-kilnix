//go:build ignore
// +build ignore

// security_guard.go — PreToolUse hook 脚本（给外部 AI coding agent 如 Trae / Claude Code 用）。
// 用法：在 agent 的 PreToolUse hook 配置里指向 `go run scripts/harness/security_guard.go`。
// 从 stdin 读取 json payload（含 tool_name / tool_input.command），命中危险模式时
// 退出码 2 阻止执行，否则 0 放行。内部实现直接复用 internal/harness/guard.go 的规则。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	// 直接引 harness 包的守卫逻辑（编译脚本时需要 module path 可解析）
	"github.com/kilnix/kilnix/internal/harness"
)

func main() {
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(0) // 读不到 payload 就放行（agent 自己也可能会这样）
	}
	var payload struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		os.Exit(0) // 不是合法 json — 不拦截
	}
	if payload.ToolName != "" &&
		!strings.EqualFold(payload.ToolName, "Bash") &&
		!strings.EqualFold(payload.ToolName, "Shell") &&
		!strings.EqualFold(payload.ToolName, "Command") {
		os.Exit(0) // 非 shell 工具，不挡
	}
	cmd := payload.ToolInput.Command
	if cmd == "" {
		os.Exit(0)
	}
	if err := harness.CheckCommand(cmd); err != nil {
		fmt.Fprintf(os.Stderr, "SECURITY GUARD BLOCKED: %v\n", err)
		os.Exit(2)
	}
}
