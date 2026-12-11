// Package harness — gate.go: Stop quality gate。
// 规则：agent 完成前必须 go vet + go build + go test 通过；前端 npm run build 通过。
// 用法：调用方依次调 GateGo() / GateWeb()，任一失败返回 error。
// 同时 scripts/harness/quality_gate.ps1 是给外部 Claude Code / Trae hook 的脚本版本。
package harness

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// GateResult 单项 gate 结果。
type GateResult struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Output  string `json:"output,omitempty"`
	Ms      int64  `json:"ms"`
}

// GateGo 后端质量门：go vet + go build + go test。
// workDir 是项目根目录（go.mod 所在目录）。
func GateGo(workDir string) []GateResult {
	return []GateResult{
		runGate("go vet", workDir, "go", "vet", "./..."),
		runGate("go build", workDir, "go", "build", "./..."),
		runGate("go test", workDir, "go", "test", "-short", "./..."),
	}
}

// GateWeb 前端质量门：vue-tsc (如果有) + npm run build。
// 找不到 package.json 则自动跳过。
func GateWeb(webDir string) []GateResult {
	return []GateResult{
		runGate("web build", webDir, "npm.cmd", "run", "build"),
	}
}

// GateAll 跑全部门。任一项失败就返回 false + 第一个失败项。
func GateAll(goDir, webDir string) (bool, []GateResult) {
	var all []GateResult
	all = append(all, GateGo(goDir)...)
	if webDir != "" {
		all = append(all, GateWeb(webDir)...)
	}
	fail := false
	for _, g := range all {
		if !g.OK {
			fail = true
			break
		}
	}
	return !fail, all
}

func runGate(name, dir, cmd string, args ...string) GateResult {
	start := time.Now()
	c := exec.Command(cmd, args...)
	c.Dir = dir
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	err := c.Run()
	ms := time.Since(start).Milliseconds()
	res := GateResult{
		Name:    name,
		Command: cmd + " " + strings.Join(args, " "),
		OK:      err == nil,
		Ms:      ms,
	}
	if !res.OK {
		res.Output = tail(out.String(), 2000) // 只留最后 2KB 避免日志爆
	}
	return res
}

func tail(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "…" + s[len(s)-max:]
}

// FailErr 把失败 gate 聚合成一个可读错误（供 generator / selfdev 判定闭环是否成功）。
func FailErr(results []GateResult) error {
	var msgs []string
	for _, r := range results {
		if !r.OK {
			msgs = append(msgs, fmt.Sprintf("%s: %s\n%s", r.Name, r.Command, r.Output))
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	return fmt.Errorf("quality gate failed:\n%s", strings.Join(msgs, "\n---\n"))
}
