// Package harness — trace.go: 每次 runner/generator/LLM 调用写一行 data/trace.jsonl。
// 目的：agent 行为可审计、问题可回放。
package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// TraceEntry 一条追踪记录（jsonl）。
type TraceEntry struct {
	Time    string         `json:"time"`     // RFC3339
	Agent   string         `json:"agent"`    // runner | generator | llm | selfdev | system
	Action  string         `json:"action"`   // start | stop | call | verify | gate | rollback
	Target  string         `json:"target"`   // project_id | model_name | 文件路径...
	Status  string         `json:"status"`   // ok | fail | skip | warn
	Latency int64          `json:"latency_ms,omitempty"`
	Detail  map[string]any `json:"detail,omitempty"`
}

var (
	traceMu   sync.Mutex
	traceFile *os.File
	tracePath string
)

// InitTrace 设置 trace 输出文件路径（在 server 启动时调一次）。
// dataDir 是 kilnix data 目录（含 system_config.json / kilnix.db / .secret）。
func InitTrace(dataDir string) error {
	traceMu.Lock()
	defer traceMu.Unlock()
	if dataDir == "" {
		dataDir = "data"
	}
	p := filepath.Join(dataDir, "trace.jsonl")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("harness trace init: %w", err)
	}
	traceFile = f
	tracePath = p
	return nil
}

// CloseTrace 关闭追踪文件（server shutdown 时调）。
func CloseTrace() {
	traceMu.Lock()
	defer traceMu.Unlock()
	if traceFile != nil {
		_ = traceFile.Close()
		traceFile = nil
	}
}

// Write 追加一条 trace。永远不阻塞、永远不 panic — 写失败时静默降级到 stderr。
func Write(e TraceEntry) {
	traceMu.Lock()
	defer traceMu.Unlock()
	if traceFile == nil {
		// 未 InitTrace — 写到 stderr 降级
		_ = json.NewEncoder(os.Stderr).Encode(e)
		return
	}
	if e.Time == "" {
		e.Time = time.Now().Format(time.RFC3339Nano)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	line = append(line, '\n')
	_, _ = traceFile.Write(line)
}

// TracePath 返回当前 trace 文件路径（给前端 harness 查看接口）。
func TracePath() string { return tracePath }
