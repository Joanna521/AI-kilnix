// Package harness 提供 AI agent 运行时的护栏（guard）、追踪（trace）、质量门（gate）三件套。
// 对应 harn.app CAR 框架的 Control + Agency + Runtime 三层。
package harness

import (
	"fmt"
	"regexp"
	"strings"
)

// blockedPatterns 危险命令模式。命中任一即拒绝执行。
// 设计原则：字符串匹配（不是 shell 解析器），能挡住最常见的无意识破坏；
// 复杂 wrapper / $VAR 展开 / 子命令替换可能绕过 — 这是"最后一道门"不是 sandbox。
var blockedPatterns = []struct {
	re       *regexp.Regexp
	reason   string
	severity string // block | warn
}{
	// 目录递归强制删除
	{regexp.MustCompile(`(?i)\brm\s+-r[fF]?\b`), "递归强制删除目录", "block"},
	{regexp.MustCompile(`(?i)\brm\s+--recursive\b`), "递归删除目录", "block"},

	// 管道到 shell（命令注入载体）
	{regexp.MustCompile(`\|\s*(?:sudo\s+)?(?:bash|sh|zsh|cmd\.exe|powershell|pwsh|fish)\b`), "管道到 shell（命令注入载体）", "block"},

	//  reckless 权限
	{regexp.MustCompile(`(?i)\bchmod\s+777\b`), "危险权限 chmod 777", "block"},
	{regexp.MustCompile(`(?i)\bchmod\s+.*\s+o\+w\b`), "全局可写", "warn"},

	// 强制推送 + 保护分支
	{regexp.MustCompile(`(?i)\bgit\s+push\s+.*--force\b`), "git push --force", "block"},
	{regexp.MustCompile(`(?i)\bgit\s+push\s+.*\bmaster\b`), "直接推送到 master", "block"},
	{regexp.MustCompile(`(?i)\bgit\s+push\s+.*\bmain\b`), "直接推送到 main", "block"},

	// curl / wget 管道执行（下载即执行）
	{regexp.MustCompile(`(?i)\bcurl\b.*\|\s*(?:sudo\s+)?(?:bash|sh|zsh)\b`), "curl 下载即执行", "block"},
	{regexp.MustCompile(`(?i)\bwget\b.*\|\s*(?:sudo\s+)?(?:bash|sh|zsh)\b`), "wget 下载即执行", "block"},

	// 磁盘毁灭
	{regexp.MustCompile(`\s[/-]dev[/-]null\s`), "从 /dev/null 覆盖", "warn"},
	{regexp.MustCompile(`(?i)\bmkfs\b`), "格式化文件系统", "block"},

	// shutdown/reboot（在 runner 容器里不该出现）
	{regexp.MustCompile(`(?i)\b(shutdown|reboot|halt)\b`), "关机/重启", "block"},
}

// CheckCommand 检查一条 shell 命令是否违反护栏。返回 nil 表示放行。
// runner 执行任何外部命令前都必须调用此函数。
func CheckCommand(cmd string) error {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return nil
	}
	for _, p := range blockedPatterns {
		if p.re.MatchString(trimmed) {
			return fmt.Errorf("harness guard 拦截 [%s]: %s (pattern %q)", p.severity, p.reason, p.re.String())
		}
	}
	return nil
}

// DescribeGuard 返回护栏清单（给前端 /api/v1/system/harness 接口用）。
func DescribeGuard() []map[string]string {
	out := make([]map[string]string, 0, len(blockedPatterns))
	for _, p := range blockedPatterns {
		out = append(out, map[string]string{
			"pattern":  p.re.String(),
			"reason":   p.reason,
			"severity": p.severity,
		})
	}
	return out
}
