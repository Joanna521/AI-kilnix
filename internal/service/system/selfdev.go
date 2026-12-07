package system

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

// completedFile 逐文件生成时已完成的条目，供后续轮次和修复轮次做跨文件对齐。
type completedFile struct {
	rel     string
	summary string
	snippet string // 前 600 字符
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

	var contextBuf strings.Builder // 保留占位，暂未使用（逐文件模式不需要全局 context）
	_ = contextBuf

	// 单文件 prompt 预算 = ContextWindow - MaxTokens - 固定开销。
	// 因为改成逐文件生成，这里不是"所有文件总和"，而是"当前这一个文件"的上限。
	maxFileTokens := cfg.ContextWindow - cfg.MaxTokens - estimateTokens([]byte(instruction)) - estimateTokens([]byte(plan.Plan)) - 2048
	if maxFileTokens <= 0 {
		maxFileTokens = cfg.MaxTokens * 2
	}

	// 第二步：逐文件生成
	type backup struct {
		path    string
		existed bool
		data    []byte
	}
	var backups []backup
	var webChanged bool

	// 跨轮次共享：已完成文件的摘要，供后续轮参考（防止跨文件依赖断裂）
	var completed []completedFile

	const maxFiles = 12
	if len(selected) > maxFiles {
		s.logSelfDev(j, fmt.Sprintf("⚠️ 模型选择了 %d 个文件，将只处理前 %d 个", len(selected), maxFiles))
		selected = selected[:maxFiles]
	}

	// 跨文件依赖：先看 plan.Plan 里提到了哪些关键函数/接口，预先提取出来
	// 如果有 "Status()" 这类调用，确保 handler 写的调用在 service 里有对应实现
	for i, rel := range selected {
		data, err := os.ReadFile(filepath.Join(s.opts.RepoRoot, filepath.FromSlash(rel)))
		if err != nil {
			s.failSelfDev(j, "读取文件 "+rel+" 失败: "+err.Error())
			return
		}
		fileEst := estimateTokens(data)
		s.logSelfDev(j, fmt.Sprintf("📄 [%d/%d] %s（约 %d tokens）", i+1, len(selected), rel, fileEst))

		if fileEst > maxFileTokens {
			keepChars := int(float64(maxFileTokens) / 0.7)
			if keepChars < 120 {
				s.failSelfDev(j, fmt.Sprintf("文件 %s 过大（估算 %d tokens），无法纳入单次修改", rel, fileEst))
				return
			}
			if len(data) > keepChars {
				data = append(data[:keepChars], []byte("\n\n...(文件已截断以适配上下文窗口)...\n")...)
				s.logSelfDev(j, fmt.Sprintf("  ⚠️ %s 已截断", rel))
			}
		}

		// 跨轮上下文：把已完成文件的摘要塞给当前轮，让模型知道别的文件改了什么
		var crossFileContext string
		if len(completed) > 0 {
			var b strings.Builder
			b.WriteString("项目中本次修改已完成的其它文件（你需要确保当前文件与它们保持一致）：\n")
			for _, cf := range completed {
				b.WriteString(fmt.Sprintf("- %s: %s\n", cf.rel, cf.summary))
				b.WriteString(fmt.Sprintf("  关键片段（前 600 字符）：\n```\n%s\n```\n\n", cf.snippet))
			}
			crossFileContext = b.String()
		}

		filePrompt := fmt.Sprintf(
			"你是资深全栈工程师。请根据需求修改下面这一个 Kilnix 源文件。\n\n"+
				"用户需求：%s\n\n"+
				"全局修改计划：%s\n\n"+
				"%s"+ // crossFileContext，可能为空
				"请修改的目标文件：%s\n\n"+
				"文件当前内容：\n```\n%s\n```\n\n"+
				"要求：\n"+
				"1. 只处理当前这一个文件，返回完整修改后内容（不是 diff）\n"+
				"2. 如果上面「已完成文件」里新增了方法/函数，请确保当前文件里的调用/引用也对应更新\n"+
				"3. 必须保持项目可编译、功能自洽\n"+
				"4. 保持原有代码风格、import 顺序\n"+
				"5. 只输出 JSON：\n"+
				`{"path":"%s","content":"完整文件内容","action":"update","summary":"本文件改动说明"}`,
			instruction, plan.Plan, crossFileContext, rel, string(data), rel)

		var patch struct {
			Path    string `json:"path"`
			Content string `json:"content"`
			Action  string `json:"action"`
			Summary string `json:"summary,omitempty"`
		}
		if err := client.ChatJSON(context.Background(), []llm.ChatMessage{
			{Role: "system", Content: "你是严谨的全栈工程师，只输出合法 JSON。content 必须是完整文件内容。"},
			{Role: "user", Content: filePrompt},
		}, &patch); err != nil {
			if strings.Contains(err.Error(), "finish_reason=length") || strings.Contains(err.Error(), "finish_reason=content_filter") {
				s.failSelfDev(j, "模型调用失败: "+err.Error())
				return
			}
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ %s 生成失败: %v（跳过）", rel, err))
			continue
		}
		if strings.TrimSpace(patch.Content) == "" {
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ %s 模型返回空内容（跳过）", rel))
			continue
		}

		// 落盘 + 备份
		full := filepath.Join(s.opts.RepoRoot, filepath.FromSlash(rel))
		old, readErr := os.ReadFile(full)
		backups = append(backups, backup{path: full, existed: readErr == nil, data: old})
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			s.failSelfDev(j, "创建目录失败: "+err.Error())
			return
		}
		if err := os.WriteFile(full, []byte(patch.Content), 0o644); err != nil {
			s.failSelfDev(j, "写入文件失败: "+err.Error())
			return
		}
		if strings.HasSuffix(rel, ".go") {
			_ = exec.Command("gofmt", "-w", full).Run()
		}
		s.logSelfDev(j, "  ✏️ 已更新 "+rel)
		if patch.Summary != "" {
			s.logSelfDev(j, "    💬 "+patch.Summary)
		}
		if strings.HasPrefix(rel, "web/") {
			webChanged = true
		}

		// 记录到已完成列表，供后续轮参考
		completed = append(completed, completedFile{
			rel:     rel,
			summary: patch.Summary,
			snippet: truncateFirstN(patch.Content, 600),
		})
	}

	if len(backups) == 0 {
		s.failSelfDev(j, "所有文件生成都失败了，没有任何改动落地")
		return
	}
	s.logSelfDev(j, fmt.Sprintf("✅ 共更新 %d 个文件，开始构建校验...", len(backups)))

	// build + 定向修复闭环
	restore := func() {
		for _, b := range backups {
			if b.existed {
				_ = os.WriteFile(b.path, b.data, 0o644)
			} else {
				_ = os.Remove(b.path)
			}
		}
	}

	const maxFixRounds = 2
	var buildErrOut string
	buildRound := 0
	for buildRound = 0; buildRound <= maxFixRounds; buildRound++ {
		if buildRound > 0 {
			s.logSelfDev(j, fmt.Sprintf("🔧 第 %d 轮定向修复（根据编译错误修正）...", buildRound))
			// 把 stderr 喂回模型，只针对报错文件做定向修复
			fixed, err := s.fixBuildErrors(j, client, instruction, plan.Plan, completed, buildErrOut, maxFileTokens)
			if err != nil {
				s.logSelfDev(j, "  ⚠️ 定向修复失败: "+err.Error())
				break // 修复失败，跳出循环回滚
			}
			if fixed {
				s.logSelfDev(j, "  ✅ 定向修复已落盘")
			} else {
				s.logSelfDev(j, "  ⚠️ 定向修复未改动任何文件，继续下一轮 build")
			}
		}

		// 后端构建
		s.logSelfDev(j, "🔨 编译后端校验...")
		outGo, errGo := s.buildGo()
		if errGo != nil {
			buildErrOut = truncate(outGo, 4000)
			s.logSelfDev(j, "  ❌ 后端编译失败（第 "+fmt.Sprint(buildRound+1)+" 轮）")
			if buildRound < maxFixRounds {
				continue // 喂回去修
			}
			// 用尽修复机会
			restore()
			s.failSelfDev(j, "后端编译失败（尝试 "+fmt.Sprint(maxFixRounds+1)+" 轮），已回滚。\n"+buildErrOut)
			return
		}

		// 前端构建（和后端走同一个修复循环，失败也喂回去修）
		if webChanged {
			s.logSelfDev(j, "🔨 构建前端校验...")
			outWeb, errWeb := s.buildWeb()
			if errWeb != nil {
				buildErrOut = truncate(outWeb, 4000)
				s.logSelfDev(j, "  ❌ 前端构建失败（第 "+fmt.Sprint(buildRound+1)+" 轮）")
				if buildRound < maxFixRounds {
					continue // 喂回去修
				}
				restore()
				s.failSelfDev(j, "前端构建失败（尝试 "+fmt.Sprint(maxFixRounds+1)+" 轮），已回滚。\n"+buildErrOut)
				return
			}
		}

		break // 后端 + 前端都通过
	}

	summary := plan.Plan
	if summary == "" {
		summary = fmt.Sprintf("源码已更新 %d 个文件并通过构建校验", len(backups))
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

// fileErrLine 匹配 Go / npm 构建错误里的文件路径行：
//
//	internal/api/handlers/system.go:45:14: h.Svc.Status undefined
//	src/views/Project.vue:123:5: error TSxxxx: ...
var fileErrLine = regexp.MustCompile(
	`(?m)^(\.?[A-Za-z0-9_./-]+\.(?:go|ts|tsx|vue|js|css|jsx|scss))(?:[:(]\d+[:,]\d+[):])`,
)
// 覆盖三种常见格式：
//   Go:     internal/foo.go:45:14:
//   tsc:    src/stores/app.ts(114,12):
//   vite:   src/views/Project.vue:123:5:

var sourceExts = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".vue": true, ".js": true,
	".css": true, ".json": true, ".html": true, ".md": true,
}

// languageRepairRules 根据文件扩展名返回适合的专家角色和该语言的特定修复禁令。
func languageRepairRules(rel string) (role, extraRules string) {
	ext := strings.ToLower(filepath.Ext(rel))
	switch ext {
	case ".go":
		return "你是资深 Go 工程师",
			"- 禁止修改 time.Duration / time.Time 的运算（不可互换、不可当 bool）\n" +
				"- 注意：Go 原始字符串（反引号 ``）里不能再出现反引号本身"
	case ".ts", ".tsx", ".js", ".jsx":
		return "你是资深 TypeScript/JavaScript 工程师",
			"- 注意 TypeScript 严格类型：null/undefined 必须在使用前做非空检查\n" +
				"- 修复拼写错误（如 evololutions→evolutions）时要全局扫一遍文件内所有出现"
	case ".vue":
		return "你是资深 Vue 3 工程师",
			"- 保持 <template>/<script setup>/<style> 三个块的结构不变，不要混写\n" +
				"- TS 类型声明在 <script setup lang=ts> 里要正确导入和使用"
	case ".css", ".scss", ".html":
		return "你是资深前端工程师",
			""
	default:
		return "你是资深全栈工程师", ""
	}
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

// truncateFirstN 取字符串前 n 字符，用于给后续轮次提供文件关键签名片段。
func truncateFirstN(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// fixBuildErrors 把编译错误喂回模型，让它只修出错的文件。
// 返回是否真的改动了任何文件。
func (s *Service) fixBuildErrors(
	j *selfDevJob,
	client llm.Client,
	instruction, plan string,
	completed []completedFile,
	buildErrOut string,
	maxFileTokens int,
) (bool, error) {
	// 从编译错误里提取涉及的文件路径（Go 编译错误格式：file:line:col: ...）
	affected := extractAffectedFiles(buildErrOut)
	if len(affected) == 0 {
		s.logSelfDev(j, "  🤔 未能从编译错误中提取到文件路径")
		return false, nil
	}
	s.logSelfDev(j, fmt.Sprintf("  📌 定位到 %d 个需修复文件: %s", len(affected), strings.Join(affected, ", ")))

	// 逐个文件生成修复
	changed := false
	for _, rel := range affected {
		// 安全检查：路径必须来自上次规划的文件或合法源码目录
		clean, err := s.validateRel(rel)
		if err != nil {
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ 跳过非法路径 %s: %v", rel, err))
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.opts.RepoRoot, filepath.FromSlash(clean)))
		if err != nil {
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ 读取 %s 失败: %v（文件可能不存在）", clean, err))
			continue
		}

		// 如果文件过大，尾部截断（修复上下文只要头部即可）
		if estimateTokens(data) > maxFileTokens {
			keepChars := int(float64(maxFileTokens) / 0.7)
			if keepChars > 120 && len(data) > keepChars {
				data = data[:keepChars]
			}
		}

		// 构建已完成文件上下文
		var crossCtx strings.Builder
		for _, cf := range completed {
			if cf.rel == clean {
				continue
			}
			crossCtx.WriteString(fmt.Sprintf("- %s: %s\n  片段：\n```\n%s\n```\n", cf.rel, cf.summary, cf.snippet))
		}

		// 根据文件扩展名决定语言角色和适用禁令
		langRole, langRules := languageRepairRules(clean)

		fixPrompt := fmt.Sprintf(
			"%s。以下是 Kilnix 项目中一次修改后的构建错误，你需要做最小化修复。\n\n"+
				"⚠️ 铁律：\n"+
				"- 原始文件内容 99%% 必须保持原样，只在构建错误指向的行附近做最小化改动\n"+
				"- 禁止重写 import/imports/script 块、禁止重命名已有变量/函数、禁止删除已有代码\n"+
				"- 修复的意思是：在缺失处补上定义 / 替换错误的调用签名 / 修正类型/语法错误，而不是重写整个文件\n"+
				"%s\n\n"+
				"上一轮构建错误：\n%s\n\n"+
				"用户原始需求（仅供参考，不要跑题）：%s\n\n"+
				"全局修改计划（仅供参考）：%s\n\n"+
				"本次修改涉及的其它文件：\n%s\n"+
				"请修复的目标文件：%s\n\n"+
				"文件当前内容：\n```\n%s\n```\n\n"+
				"只输出 JSON：\n"+
				`{"path":"%s","content":"完整修复后文件内容","action":"update","summary":"修复点"}`,
			langRole, langRules,
			truncate(buildErrOut, 2000), instruction, plan,
			crossCtx.String(), clean, string(data), clean)

		var patch struct {
			Path    string `json:"path"`
			Content string `json:"content"`
			Summary string `json:"summary,omitempty"`
		}
		if err := client.ChatJSON(context.Background(), []llm.ChatMessage{
			{Role: "system", Content: "你是资深 Go 工程师，只输出合法 JSON，content 必须是完整文件内容。"},
			{Role: "user", Content: fixPrompt},
		}, &patch); err != nil {
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ %s 修复生成失败: %v", clean, err))
			continue
		}
		if strings.TrimSpace(patch.Content) == "" {
			continue
		}

		// diff sanity check：修复后的内容和原文件差异超过 30% → 拒绝应用
		// 防止模型大面积重写文件（我们要的是最小化修复）
		if diffRatio := stringDiffRatio(string(data), patch.Content); diffRatio > 0.30 {
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ %s 修复后差异 %.0f%% 超过 30%%，拒写回（模型大面积重写了文件）", clean, diffRatio*100))
			continue
		}

		full := filepath.Join(s.opts.RepoRoot, filepath.FromSlash(clean))
		if err := os.WriteFile(full, []byte(patch.Content), 0o644); err != nil {
			s.logSelfDev(j, fmt.Sprintf("  ⚠️ 写入 %s 失败: %v", clean, err))
			continue
		}
		if strings.HasSuffix(clean, ".go") {
			_ = exec.Command("gofmt", "-w", full).Run()
		}
		if patch.Summary != "" {
			s.logSelfDev(j, fmt.Sprintf("  ✏️ %s: %s", clean, patch.Summary))
		} else {
			s.logSelfDev(j, "  ✏️ 已修复 "+clean)
		}
		changed = true
	}
	return changed, nil
}

// extractAffectedFiles 从 Go / npm 构建错误中提取文件相对路径。
// Go 典型格式：internal/api/handlers/system.go:45:14: h.Svc.Status undefined
// npm 典型格式：src/views/Project.vue:123:5: error TSxxxx: ...
func extractAffectedFiles(out string) []string {
	seen := map[string]bool{}
	var result []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// 匹配 path/to/file.ext:line:col:  格式
		// 路径里不能有空格，扩展名限定 .go/.ts/.tsx/.vue/.js/.css
		m := fileErrLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		rel := filepath.ToSlash(strings.TrimPrefix(m[1], "./"))
		if !seen[rel] {
			seen[rel] = true
			result = append(result, rel)
		}
	}
	return result
}

// estimateTokens 粗略估算字节序列的 token 数。
// 代码/英文 ~0.5 token/char，中文注释 ~1.5 token/char，
// 这里按「ASCII vs 非 ASCII」加权：ASCII 每 4 字符 3 token，非 ASCII 每 字符 1 token。
func estimateTokens(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	var asciiChars, nonASCIIChars int
	for i := 0; i < len(data); i++ {
		if data[i] < 0x80 {
			asciiChars++
		} else {
			nonASCIIChars++
		}
	}
	// ASCII 平均 ~0.75 token/char（代码实际比英文英文更省）
	return int(float64(asciiChars)*0.45 + float64(nonASCIIChars)*1.1)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// stringDiffRatio 粗略估算两段文本的差异比例（0 = 完全相同，1 = 完全不同）。
// 做法：按行切分后做一个简化版 edit-distance——只计算行数变化和修改行的字符级差异。
// 足够用来判断模型是不是在"大面积重写"，不需要精确。
func stringDiffRatio(a, b string) float64 {
	aLines := strings.Split(strings.TrimSpace(a), "\n")
	bLines := strings.Split(strings.TrimSpace(b), "\n")
	maxLines := len(aLines)
	if len(bLines) > maxLines {
		maxLines = len(bLines)
	}
	if maxLines == 0 {
		return 0
	}
	// 每行级别的差异计数
	diffLines := 0
	ai, bi := 0, 0
	for ai < len(aLines) && bi < len(bLines) {
		if aLines[ai] == bLines[bi] {
			ai++
			bi++
			continue
		}
		// 不等：看 a 里往前/往后一行能不能对齐（插入/删除）
		matched := false
		if ai+1 < len(aLines) && aLines[ai+1] == bLines[bi] {
			// a 多了一行（删除）
			ai++
			diffLines++
			matched = true
		} else if bi+1 < len(bLines) && bLines[bi+1] == aLines[ai] {
			// b 多了一行（插入）
			bi++
			diffLines++
			matched = true
		}
		if !matched {
			// 修改：跳过这一对
			ai++
			bi++
			diffLines++
		}
	}
	diffLines += len(aLines) - ai
	diffLines += len(bLines) - bi
	return float64(diffLines) / float64(maxLines)
}
