package system

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kilnix/kilnix/internal/llm"
)

// SelfDevStatus 对话改源码任务状态。
type SelfDevStatus struct {
	State      string   `json:"state"` // idle | running | success | failed
	Logs       []string `json:"logs"`
	Summary    string   `json:"summary"`
	Restarting bool     `json:"restarting"`
}

type selfDevJob struct {
	state      string
	logs       []string
	summary    string
	restarting bool
}

// SelfDevStatus 返回当前任务状态。
func (s *Service) SelfDevStatus() SelfDevStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selfdev == nil {
		return SelfDevStatus{State: "idle", Logs: []string{}}
	}
	return SelfDevStatus{
		State:      s.selfdev.state,
		Logs:       append([]string{}, s.selfdev.logs...),
		Summary:    s.selfdev.summary,
		Restarting: s.selfdev.restarting,
	}
}

// StartSelfDev 启动一次对话改源码任务。
func (s *Service) StartSelfDev(instruction string, history []string) (SelfDevStatus, error) {
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		return SelfDevStatus{}, fmt.Errorf("请输入需求描述")
	}
	s.mu.Lock()
	if s.selfdev != nil && s.selfdev.state == "running" {
		st := SelfDevStatus{State: s.selfdev.state, Logs: append([]string{}, s.selfdev.logs...)}
		s.mu.Unlock()
		return st, nil
	}
	j := &selfDevJob{state: "running"}
	s.selfdev = j
	s.mu.Unlock()

	go s.runSelfDev(j, instruction, history)
	return s.SelfDevStatus(), nil
}

func (s *Service) logSelfDev(j *selfDevJob, line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selfdev != j {
		return
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	j.logs = append(j.logs, line)
	if len(j.logs) > 800 {
		j.logs = j.logs[len(j.logs)-800:]
	}
}

func (s *Service) failSelfDev(j *selfDevJob, msg string) {
	s.logSelfDev(j, "❌ "+msg)
	s.mu.Lock()
	if s.selfdev == j {
		j.state = "failed"
	}
	s.mu.Unlock()
}

func (s *Service) finishSelfDev(j *selfDevJob, summary string, restarting bool) {
	s.mu.Lock()
	if s.selfdev == j {
		j.state = "success"
		j.summary = summary
		j.restarting = restarting
	}
	s.mu.Unlock()
}

func (s *Service) runSelfDev(j *selfDevJob, instruction string, history []string) {
	cfg := s.LLMConfig()
	if !cfg.Enabled {
		s.failSelfDev(j, "未配置大模型，请先在「系统配置」中填写 LLM")
		return
	}
	client, err := llm.NewOpenAIClient(cfg)
	if err != nil {
		s.failSelfDev(j, "初始化大模型失败: "+err.Error())
		return
	}
	defer client.Close()

	files := s.sourceFiles()
	if len(files) == 0 {
		s.failSelfDev(j, "未找到可修改的源码文件")
		return
	}
	s.logSelfDev(j, fmt.Sprintf("📂 已扫描 %d 个源码文件，开始规划修改...", len(files)))

	historyText := ""
	if len(history) > 0 {
		historyText = "最近对话：\n" + strings.Join(history, "\n") + "\n"
	}

	// 第一步：选择要修改的文件
	planPrompt := fmt.Sprintf(`你是 Kilnix 项目的源码维护助手。Kilnix 使用 Go + Gin 后端（internal/、cmd/）和 Vue3 + TypeScript 前端（web/src/）。

%s用户需求：%s

可选源码文件：
%s

请选择需要读取和修改的文件（最多 6 个，必须严格来自上面的列表），并给出修改计划。
只输出 JSON，不要 markdown：
{"files":["相对路径"],"plan":"简要修改计划"}`, historyText, instruction, strings.Join(files, "\n"))

	var plan struct {
		Files []string `json:"files"`
		Plan  string   `json:"plan"`
	}
	if err := client.ChatJSON(context.Background(), []llm.ChatMessage{
		{Role: "system", Content: "你是严谨的源码维护助手，只输出合法 JSON。"},
		{Role: "user", Content: planPrompt},
	}, &plan); err != nil {
		s.failSelfDev(j, "规划失败: "+err.Error())
		return
	}
	if plan.Plan != "" {
		s.logSelfDev(j, "🧭 修改计划："+plan.Plan)
	}

	// 读取目标文件
	selected := make([]string, 0, len(plan.Files))
	for _, rel := range plan.Files {
		clean, err := s.validateRel(rel)
		if err != nil {
			s.failSelfDev(j, fmt.Sprintf("模型选择了不可修改的文件 %s: %v", rel, err))
			return
		}
		selected = append(selected, clean)
	}
	if len(selected) == 0 {
		s.failSelfDev(j, "模型没有选择任何文件，请把需求描述得更具体")
		return
	}

	var contextBuf strings.Builder
	total := 0
	for _, rel := range selected {
		data, err := os.ReadFile(filepath.Join(s.opts.RepoRoot, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		if len(data) > 160*1024 {
			data = data[:160*1024]
		}
		total += len(data)
		if total > 420*1024 {
			s.failSelfDev(j, "涉及文件过大，请缩小修改范围")
			return
		}
		contextBuf.WriteString("\n### " + rel + "\n```\n" + string(data) + "\n```\n")
		s.logSelfDev(j, "📄 读取 "+rel)
	}

	// 第二步：生成完整文件内容
	codePrompt := fmt.Sprintf(`你是资深全栈工程师。请根据需求修改 Kilnix 源码。

用户需求：%s

修改计划：%s

现有文件内容：%s

要求：
1. 返回需要新增或修改的完整文件内容
2. 必须保持项目可编译、功能自洽
3. 不要修改 data/、workspace/、web/dist/、node_modules
4. 只输出 JSON，不要 markdown：
{"summary":"修改说明","files":[{"path":"相对路径","content":"完整文件内容","action":"update"}]}`, instruction, plan.Plan, contextBuf.String())

	var patch llm.PatchResponse
	if err := client.ChatJSON(context.Background(), []llm.ChatMessage{
		{Role: "system", Content: "你是严谨的全栈工程师，只输出合法 JSON，content 必须是完整文件内容。"},
		{Role: "user", Content: codePrompt},
	}, &patch); err != nil {
		s.failSelfDev(j, "生成代码失败: "+err.Error())
		return
	}
	if len(patch.Files) == 0 {
		s.failSelfDev(j, "模型没有返回任何文件修改")
		return
	}

	// 应用修改（记录备份以便失败回滚）
	type backup struct {
		path    string
		existed bool
		data    []byte
	}
	var backups []backup
	restore := func() {
		for _, b := range backups {
			if b.existed {
				_ = os.WriteFile(b.path, b.data, 0o644)
			} else {
				_ = os.Remove(b.path)
			}
		}
	}

	webChanged := false
	for _, f := range patch.Files {
		rel, err := s.validateRel(f.Path)
		if err != nil {
			restore()
			s.failSelfDev(j, fmt.Sprintf("模型返回了非法路径 %s: %v", f.Path, err))
			return
		}
		if strings.TrimSpace(f.Content) == "" {
			continue
		}
		full := filepath.Join(s.opts.RepoRoot, filepath.FromSlash(rel))
		old, readErr := os.ReadFile(full)
		backups = append(backups, backup{path: full, existed: readErr == nil, data: old})
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			restore()
			s.failSelfDev(j, "创建目录失败: "+err.Error())
			return
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			restore()
			s.failSelfDev(j, "写入文件失败: "+err.Error())
			return
		}
		s.logSelfDev(j, "✏️ 已更新 "+rel)
		if strings.HasPrefix(rel, "web/") {
			webChanged = true
		}
		if strings.HasSuffix(rel, ".go") {
			_ = exec.Command("gofmt", "-w", full).Run()
		}
	}

	// 构建校验
	s.logSelfDev(j, "🔨 编译后端校验...")
	if out, err := s.buildGo(); err != nil {
		restore()
		s.failSelfDev(j, "后端编译失败，已回滚。\n"+truncate(out, 4000))
		return
	}
	if webChanged {
		s.logSelfDev(j, "🔨 构建前端校验...")
		if out, err := s.buildWeb(); err != nil {
			restore()
			s.failSelfDev(j, "前端构建失败，已回滚。\n"+truncate(out, 4000))
			return
		}
	}

	summary := patch.Summary
	if summary == "" {
		summary = "源码已更新并通过构建校验"
	}
	s.logSelfDev(j, "✅ "+summary)
	s.logSelfDev(j, "🚀 正在构建新版本并重启系统...")
	s.finishSelfDev(j, summary, true)

	if err := s.Restart(); err != nil {
		s.logSelfDev(j, "⚠️ 自动重启失败，请手动重启服务: "+err.Error())
		s.mu.Lock()
		if s.selfdev == j {
			j.restarting = false
		}
		s.mu.Unlock()
	}
}

// ---------- 源码扫描与校验 ----------

var skipSourceDirs = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true,
	"target": true, ".idea": true, ".vscode": true, "__pycache__": true,
	"data": true, "workspace": true, ".trae": true,
}

var sourceExts = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".vue": true, ".js": true,
	".css": true, ".json": true, ".html": true, ".md": true,
}

func (s *Service) sourceFiles() []string {
	var files []string
	_ = filepath.WalkDir(s.opts.RepoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(s.opts.RepoRoot, path)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && skipSourceDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if allowedSource(rel) {
			files = append(files, rel)
		}
		return nil
	})
	sort.Strings(files)
	if len(files) > 400 {
		files = files[:400]
	}
	return files
}

func allowedSource(rel string) bool {
	ext := strings.ToLower(filepath.Ext(rel))
	if !sourceExts[ext] {
		return false
	}
	if strings.HasPrefix(rel, "internal/") || strings.HasPrefix(rel, "cmd/") || strings.HasPrefix(rel, "web/") {
		return true
	}
	return rel == "go.mod" || rel == "go.sum"
}

func (s *Service) validateRel(rel string) (string, error) {
	clean := strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	clean = strings.TrimPrefix(clean, "./")
	clean = strings.TrimPrefix(clean, "/")
	clean = filepath.ToSlash(filepath.Clean(clean))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("非法路径")
	}
	if !allowedSource(clean) {
		return "", fmt.Errorf("不允许修改该文件")
	}
	return clean, nil
}

func (s *Service) buildGo() (string, error) {
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = s.opts.RepoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (s *Service) buildWeb() (string, error) {
	cmd := exec.Command("npm", "run", "build")
	cmd.Dir = filepath.Join(s.opts.RepoRoot, "web")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n...(输出已截断)"
}
