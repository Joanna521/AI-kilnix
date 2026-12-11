// Package generator 服务层：从需求生成 PRD 和初始代码。
// 演进引擎支持三种策略：
//  1. LLM Plan 轮 → LLM 逐文件轮（推荐，有 LLM 时自动走）
//  2. LLM 单轮直接生成（Plan 失败时的降级）
//  3. 模板 scaffold（LLM 未配置 / 失败时的最终兜底）
package generator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kilnix/kilnix/internal/gitops"
	"github.com/kilnix/kilnix/internal/harness"
	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/safepath"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// Service 生成器服务。
type Service struct {
	ProjectService *projectsvc.Service
	LLM            llm.Client // 可以为 nil（未配置时自动走模板）
	LLMModel       string     // 记录模型名，写入 Evolution

	// 同一项目的演进串行执行，避免并发写同一 Git 工作区导致仓库损坏。
	lockMu sync.Mutex
	locks  map[uint]*sync.Mutex
}

// New 创建生成器服务。llmCli 可以传 nil 表示不用 LLM。
func New(ps *projectsvc.Service, llmCli llm.Client, llmModel string) *Service {
	return &Service{ProjectService: ps, LLM: llmCli, LLMModel: llmModel, locks: make(map[uint]*sync.Mutex)}
}

// lockProject 获取项目级互斥锁，返回解锁函数。
func (s *Service) lockProject(projectID uint) func() {
	s.lockMu.Lock()
	if s.locks == nil {
		s.locks = make(map[uint]*sync.Mutex)
	}
	mu := s.locks[projectID]
	if mu == nil {
		mu = &sync.Mutex{}
		s.locks[projectID] = mu
	}
	s.lockMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// EvolveRequest 演进请求。
type EvolveRequest struct {
	ProjectID   uint
	Instruction string
	TriggerType string
}

// Evolve 核心演进入口。自动选择策略并 commit。
func (s *Service) Evolve(req EvolveRequest) (*model.Evolution, error) {
	req.Instruction = strings.TrimSpace(req.Instruction)
	if req.Instruction == "" {
		return nil, fmt.Errorf("指令不能为空")
	}
	if n := len([]rune(req.Instruction)); n > 8000 {
		return nil, fmt.Errorf("指令过长（%d 字符，最多 8000 字符）", n)
	}
	switch req.TriggerType {
	case "":
		req.TriggerType = "maintain"
	case "create", "maintain", "fix", "refactor":
		// 合法类型
	default:
		return nil, fmt.Errorf("未知的演进类型: %s", req.TriggerType)
	}

	// 同一项目的演进串行执行，避免并发写坏 Git 工作区。
	unlock := s.lockProject(req.ProjectID)
	defer unlock()

	p, err := s.ProjectService.Get(req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("项目不存在: %w", err)
	}
	parentHash, _ := gitops.HeadCommitHash(p.GitPath)

	// 标记为生成中，前端可以展示状态。
	p.Status = "generating"
	_ = repo.UpdateProject(p)

	// 1. 尝试 LLM（Plan → 逐文件）
	var changedStr string
	var llmUsed bool
	if s.LLM != nil {
		changedStr, llmUsed, err = s.evolveWithLLM(p, req)
		if err != nil {
			// LLM 失败 → 自动 fallback 模板
			fmt.Printf("⚠️  LLM 演进失败，fallback 模板: %v\n", err)
			llmUsed = false
			changedStr, err = s.generateScaffold(p)
			if err != nil {
				s.markBroken(p)
				return nil, fmt.Errorf("生成失败: %w", err)
			}
		}
	} else {
		// 2. 模板兜底
		changedStr, err = s.generateScaffold(p)
		if err != nil {
			s.markBroken(p)
			return nil, fmt.Errorf("模板生成失败: %w", err)
		}
	}

	// 3. commit
	commitHash, err := gitops.Commit(p.GitPath, gitops.CommitOptions{
		Message: fmt.Sprintf("[%s] %s", req.TriggerType, truncate(req.Instruction, 80)),
		All:     true,
	})
	if err != nil {
		s.markBroken(p)
		return nil, fmt.Errorf("commit 失败: %w", err)
	}

	// 4. 更新项目
	p.LastCommitHash = commitHash
	p.Status = "ready"
	p.UpdatedAt = time.Now()
	_ = repo.UpdateProject(p)

	// 5. 写 Evolution
	evo := &model.Evolution{
		ProjectID:        p.ID,
		TriggerType:      req.TriggerType,
		TriggerText:      req.Instruction,
		PRDVersion:       p.CurrentPRDVer,
		CommitHash:       commitHash,
		ParentCommitHash: parentHash,
		ChangedFiles:     changedStr,
		BuildStatus:      "unknown",
		TestResult:       "unknown",
		AIModel:          "",
	}
	if llmUsed {
		evo.AIModel = s.LLMModel
	}
	if err := repo.CreateEvolution(evo); err != nil {
		return nil, err
	}
	return evo, nil
}

// ---------- LLM 演进：Plan → 逐文件 ----------

// checkpoint 持久化结构（sub-agent 模式 + 断点续跑基础设施）。
type planCheckpoint struct {
	ProjectID  uint              `json:"project_id"`
	Instruction string            `json:"instruction"`
	Plan       []planItem        `json:"plan"`
	Done       int               `json:"done"`        // 已完成的 Plan 条目数
	DonePaths  []string          `json:"done_paths"`  // 已完成的文件路径
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type planItem struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func evolveCheckpointPath(p *model.Project) string {
	return filepath.Join(p.GitPath, ".kilnix", "checkpoint.json")
}

func writeCheckpoint(p *model.Project, cp *planCheckpoint) {
	cp.UpdatedAt = time.Now()
	dir := filepath.Dir(evolveCheckpointPath(p))
	_ = os.MkdirAll(dir, 0o755)
	b, _ := json.MarshalIndent(cp, "", "  ")
	_ = os.WriteFile(evolveCheckpointPath(p), b, 0o644)
}

func clearCheckpoint(p *model.Project) { _ = os.Remove(evolveCheckpointPath(p)) }

func (s *Service) evolveWithLLM(p *model.Project, req EvolveRequest) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Second) // 10 分钟，大模型可能很慢
	defer cancel()

	// 判断模式：项目是否已有代码
	hasCode := s.projectHasCode(p)

	// 构建 Plan 上下文
	fileList, recentCommits, prdContent := s.buildContext(p, hasCode)

	// Round 1: 让模型规划文件改动清单
	planMsgs := []llm.ChatMessage{
		{Role: "system", Content: llm.SystemPromptForProjectWithCustom(p.AppType, p.TechStack, p.Frontend, p.UI, customTechText(p))},
		{Role: "user", Content: renderPlanPrompt(p, req, hasCode, fileList, recentCommits, prdContent)},
	}

	harness.Write(harness.TraceEntry{
		Agent: "generator", Action: "plan_call", Target: fmt.Sprintf("project_%d", p.ID),
		Status: "ok", Detail: map[string]any{"instruction_len": len(req.Instruction)},
	})

	var planResp struct {
		Plan []struct {
			Path   string `json:"path"`
			Action string `json:"action"`
			Reason string `json:"reason"`
		} `json:"plan"`
	}

	if err := s.LLM.ChatJSON(ctx, planMsgs, &planResp); err != nil || len(planResp.Plan) == 0 {
		// Plan 失败 → 降级：让 LLM 一次输出所有文件
		fmt.Printf("   📋 Plan 轮失败，降级单轮生成\n")
		harness.Write(harness.TraceEntry{
			Agent: "generator", Action: "plan_fail", Target: fmt.Sprintf("project_%d", p.ID),
			Status: "warn", Detail: map[string]any{"error": fmt.Sprintf("%v", err)},
		})
		return s.llmSingleShot(ctx, p, req, hasCode, fileList, prdContent)
	}

	fmt.Printf("   📋 Plan 完成: %d 个文件改动\n", len(planResp.Plan))

	// --- sub-agent: Plan checkpoint 持久化 ---
	cp := &planCheckpoint{
		ProjectID:   p.ID,
		Instruction: req.Instruction,
		Plan:        make([]planItem, len(planResp.Plan)),
		DonePaths:   []string{},
		CreatedAt:   time.Now(),
	}
	for i, pi := range planResp.Plan {
		cp.Plan[i] = planItem{Path: pi.Path, Action: pi.Action, Reason: pi.Reason}
	}
	writeCheckpoint(p, cp)
	harness.Write(harness.TraceEntry{
		Agent: "generator", Action: "plan_checkpoint", Target: fmt.Sprintf("project_%d", p.ID),
		Status: "ok", Detail: map[string]any{"plan_count": len(cp.Plan)},
	})

	// Round 2: 逐文件生成（sub-agent 粒度 — 每个文件一次独立 LLM 调用）
	var allFiles []string
	var failCount int
	for idx, item := range planResp.Plan {
		fmt.Printf("   📝 [%d/%d] %s %s\n", idx+1, len(planResp.Plan), item.Action, item.Path)
		if err := s.generateOneFile(ctx, p, req, item.Path, item.Action); err != nil {
			fmt.Printf("     ❌ 失败: %v\n", err)
			failCount++
			harness.Write(harness.TraceEntry{
				Agent: "generator", Action: "file_fail", Target: fmt.Sprintf("project_%d", p.ID),
				Status: "fail", Detail: map[string]any{"path": item.Path, "error": err.Error()},
			})
			continue
		}
		allFiles = append(allFiles, item.Path)

		// 更新 checkpoint
		cp.Done = idx + 1
		cp.DonePaths = append(cp.DonePaths, item.Path)
		writeCheckpoint(p, cp)
		harness.Write(harness.TraceEntry{
			Agent: "generator", Action: "file_ok", Target: fmt.Sprintf("project_%d", p.ID),
			Status: "ok", Detail: map[string]any{"path": item.Path, "idx": idx + 1, "total": len(planResp.Plan)},
		})
	}

	// --- checkpoint 清理 ---
	if failCount == 0 {
		clearCheckpoint(p)
	}

	// 如果大部分文件都失败了（>50%），降级回单轮生成
	if len(planResp.Plan) > 0 && failCount > len(planResp.Plan)/2 {
		fmt.Printf("   ⚠️  %d/%d 文件失败，降级单轮 LLM\n", failCount, len(planResp.Plan))
		return s.llmSingleShot(ctx, p, req, hasCode, fileList, prdContent)
	}

	return marshalFiles(allFiles), true, nil
}

// llmSingleShot Plan 失败时的降级：一次让 LLM 输出所有文件。
func (s *Service) llmSingleShot(ctx context.Context, p *model.Project, req EvolveRequest, hasCode bool, fileList, prdContent string) (string, bool, error) {
	var instruction string
	if hasCode {
		instruction = fmt.Sprintf(
			"应用类型: %s\n项目名: %s\n技术栈: %s\n需求(%s): %s\n\n现有文件:\n%s\n\nPRD:\n%s\n\n请输出完整的 JSON files 列表。",
			p.AppType, p.Name, p.TechStack, req.TriggerType, req.Instruction, fileList, prdContent,
		)
	} else {
		instruction = fmt.Sprintf(
			"应用类型: %s\n项目名: %s\n技术栈: %s\n需求(%s): %s\n\n请从零创建项目骨架，输出完整 JSON files 列表。",
			p.AppType, p.Name, p.TechStack, req.TriggerType, req.Instruction,
		)
	}

	msgs := []llm.ChatMessage{
		{Role: "system", Content: llm.SystemPromptForProjectWithCustom(p.AppType, p.TechStack, p.Frontend, p.UI, customTechText(p))},
		{Role: "user", Content: instruction},
	}
	var patch llm.PatchResponse
	if err := s.LLM.ChatJSON(ctx, msgs, &patch); err != nil {
		return "", false, fmt.Errorf("LLM 单轮生成失败: %w", err)
	}
	return s.applyPatches(p, patch)
}

// markBroken 记录项目状态，便于前端提示。
func (s *Service) markBroken(p *model.Project) {
	p.Status = "broken"
	_ = repo.UpdateProject(p)
}

// generateOneFile 生成单个文件的完整内容并落盘。
func (s *Service) generateOneFile(ctx context.Context, p *model.Project, req EvolveRequest, path, action string) error {
	full, err := safepath.ResolveWithin(p.GitPath, path)
	if err != nil {
		return fmt.Errorf("非法文件路径 %q: %w", path, err)
	}
	if action == "delete" {
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	// 相关文件片段（维护模式下）
	related := s.readRelated(p, path)

	// 同一 Plan 里要改的其它文件（告诉模型避免重复/冲突）
	otherFiles := fmt.Sprintf("(当前只生成 %s，其它文件稍后单独生成)", path)

	instruction := fmt.Sprintf(
		"请输出文件 %s 的完整内容。\n\n应用类型: %s\n项目: %s (%s)\n需求(%s): %s\n\n%s\n\n相关代码:\n%s",
		path, p.AppType, p.Name, p.TechStack, req.TriggerType, req.Instruction, otherFiles, related,
	)

	msgs := []llm.ChatMessage{
		{Role: "system", Content: llm.SystemPromptForProjectWithCustom(p.AppType, p.TechStack, p.Frontend, p.UI, customTechText(p))},
		{Role: "user", Content: instruction},
	}
	var patch llm.PatchResponse
	if err := s.LLM.ChatJSON(ctx, msgs, &patch); err != nil {
		return err
	}
	if len(patch.Files) == 0 {
		return fmt.Errorf("LLM 返回空 files")
	}
	if strings.TrimSpace(patch.Files[0].Content) == "" {
		return fmt.Errorf("LLM 返回的文件内容为空")
	}

	// 把返回的内容写入计划中的安全路径；AI 返回的 path 仅用于校验，不直接采信。
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(patch.Files[0].Content), 0o644)
}

// applyPatches 把 LLM 返回的 PatchResponse 批量落盘。
func (s *Service) applyPatches(p *model.Project, patch llm.PatchResponse) (string, bool, error) {
	var files []string
	var errs []error
	for _, f := range patch.Files {
		full, err := safepath.ResolveWithin(p.GitPath, f.Path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.Path, err))
			continue
		}
		switch f.Action {
		case "delete":
			if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("%s: %w", f.Path, err))
			}
		default:
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", f.Path, err))
				continue
			}
			if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", f.Path, err))
				continue
			}
			files = append(files, f.Path)
		}
	}
	if len(files) == 0 && len(patch.Files) > 0 {
		return "", false, fmt.Errorf("所有文件写入失败: %w", errors.Join(errs...))
	}
	return marshalFiles(files), true, nil
}

// ---------- 上下文构建 ----------

func (s *Service) projectHasCode(p *model.Project) bool {
	entries, _ := os.ReadDir(p.GitPath)
	for _, e := range entries {
		name := e.Name()
		if name == ".git" || name == "kilnix.yaml" {
			continue
		}
		return true
	}
	return false
}

func (s *Service) buildContext(p *model.Project, hasCode bool) (fileList, recentCommits, prdContent string) {
	if !hasCode {
		return "", "", s.readKilnixYAML(p)
	}

	// 文件列表（排除 .git）
	var all []string
	_ = filepath.Walk(p.GitPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(p.GitPath, path)
		if strings.HasPrefix(rel, ".git"+string(filepath.Separator)) || rel == ".git" {
			return nil
		}
		if !info.IsDir() {
			all = append(all, rel)
		}
		return nil
	})
	fileList = strings.Join(all, "\n")

	// 最近 5 次 commit
	commits, _ := gitops.Log(p.GitPath, 5)
	for _, c := range commits {
		recentCommits += fmt.Sprintf("  - %s %s: %s\n", c.Hash.String()[:8], c.Author.When.Format("2006-01-02"), c.Message)
	}

	prdContent = s.readKilnixYAML(p)
	return
}

func (s *Service) readRelated(p *model.Project, targetPath string) string {
	// 按应用类型读取各自的关键文件片段，帮助模型理解现有结构
	var related []string
	candidates := []string{"kilnix.yaml"}
	switch p.AppType {
	case model.AppTypeWechat:
		candidates = append(candidates, "app.json", "app.js", "app.wxss", "utils/request.js", "utils/config.js")
	case model.AppTypeAndroid:
		candidates = append(candidates, "app/build.gradle.kts", "app/src/main/AndroidManifest.xml", "settings.gradle.kts")
	case model.AppTypeWindows:
		candidates = append(candidates, "wails.json", "main.go", "app.go", "frontend/src/App.vue")
	default:
		if strings.HasPrefix(p.TechStack, "java-") {
			base := javaBasePath(p.Name)
			candidates = append(candidates,
				"backend/pom.xml",
				"backend/src/main/resources/application.yml",
				base+"/Application.java",
			)
		} else {
			candidates = append(candidates,
				"backend/cmd/main.go",
				"backend/internal/handler/hello.go",
				"backend/internal/service/hello.go",
				"backend/internal/dao/hello.go",
			)
		}
		if p.Frontend == "react" {
			candidates = append(candidates,
				"frontend/package.json",
				"frontend/src/App.tsx",
				"frontend/src/router.tsx",
				"frontend/src/pages/Home.tsx",
			)
		} else {
			candidates = append(candidates,
				"frontend/package.json",
				"frontend/src/App.vue",
				"frontend/src/router/index.ts",
				"frontend/src/views/Home.vue",
			)
		}
	}
	for _, rel := range candidates {
		if rel == targetPath {
			continue
		}
		full, err := safepath.ResolveWithin(p.GitPath, rel)
		if err != nil {
			continue
		}
		data, err := os.ReadFile(full)
		if err == nil {
			related = append(related, fmt.Sprintf("## %s\n```\n%s\n```\n", rel, truncate(string(data), 1500)))
		}
	}
	return strings.Join(related, "\n")
}

func (s *Service) readKilnixYAML(p *model.Project) string {
	data, err := os.ReadFile(filepath.Join(p.GitPath, "kilnix.yaml"))
	if err != nil {
		return ""
	}
	return string(data)
}

// customTechText 把项目自定义技术选型格式化为提示词片段。
func customTechText(p *model.Project) string {
	if strings.TrimSpace(p.CustomTech) == "" {
		return ""
	}
	var items []model.TechItem
	if err := json.Unmarshal([]byte(p.CustomTech), &items); err != nil {
		return ""
	}
	var b strings.Builder
	for _, it := range items {
		note := ""
		if it.Note != "" {
			note = "（" + it.Note + "）"
		}
		fmt.Fprintf(&b, "- [%s] %s %s%s\n", it.Category, it.Name, it.Version, note)
	}
	return b.String()
}

// ---------- 模板兜底 ----------

func (s *Service) generateScaffold(p *model.Project) (string, error) {
	var files map[string]string
	switch p.AppType {
	case model.AppTypeWechat:
		files = scaffoldWechat(p.Name)
	case model.AppTypeAndroid:
		files = scaffoldAndroid(p.Name)
	case model.AppTypeWindows:
		files = scaffoldWindows(p.Name)
	default:
		files = scaffoldWeb(p)
	}

	var changed []string
	for rel, content := range files {
		full := filepath.Join(p.GitPath, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return "", err
		}
		changed = append(changed, rel)
	}
	return marshalFiles(changed), nil
}

// ---------- Web scaffold（按后端技术栈分流）----------

func scaffoldWeb(p *model.Project) map[string]string {
	var files map[string]string
	switch p.TechStack {
	case "java-springboot-mp":
		files = scaffoldJavaSpringBoot(p.Name)
	case "java-springcloud-alibaba":
		files = scaffoldJavaCloud(p.Name)
	case "java-spring-ai":
		files = scaffoldJavaSpringAI(p.Name)
	default:
		files = map[string]string{
			"backend/go.mod":                    "module backend\n\ngo 1.22\n",
			"backend/cmd/main.go":               scaffoldMainGo(p.Name),
			"backend/internal/handler/hello.go": scaffoldHandlerHello(),
			"backend/internal/service/hello.go": scaffoldServiceHello(),
			"backend/internal/dao/hello.go":     scaffoldDAOHello(),
		}
	}
	if p.Frontend == "react" {
		for rel, content := range scaffoldFrontendReact(p.Name) {
			files[rel] = content
		}
	} else {
		for rel, content := range scaffoldFrontendVue(p.Name, p.UI) {
			files[rel] = content
		}
	}
	return files
}

// javaPackage 生成 Java 包名：com.kilnix.<名称>
func javaPackage(name string) string { return androidPackage(name) }

func javaBasePath(name string) string {
	return "backend/src/main/java/" + strings.ReplaceAll(javaPackage(name), ".", "/")
}

func javaArtifact(name string) string {
	return strings.TrimPrefix(javaPackage(name), "com.kilnix.")
}

// ---------- Java：Spring Boot 3 + MyBatis-Plus scaffold ----------

func scaffoldJavaSpringBoot(name string) map[string]string {
	pkg := javaPackage(name)
	base := javaBasePath(name)
	artifact := javaArtifact(name)

	pom := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
    <modelVersion>4.0.0</modelVersion>

    <parent>
        <groupId>org.springframework.boot</groupId>
        <artifactId>spring-boot-starter-parent</artifactId>
        <version>3.3.5</version>
        <relativePath/>
    </parent>

    <groupId>com.kilnix</groupId>
    <artifactId>%s</artifactId>
    <version>0.0.1-SNAPSHOT</version>
    <name>%s</name>
    <description>Generated by Kilnix</description>

    <properties>
        <java.version>17</java.version>
    </properties>

    <dependencies>
        <dependency>
            <groupId>org.springframework.boot</groupId>
            <artifactId>spring-boot-starter-web</artifactId>
        </dependency>
        <dependency>
            <groupId>com.baomidou</groupId>
            <artifactId>mybatis-plus-spring-boot3-starter</artifactId>
            <version>3.5.7</version>
        </dependency>
        <dependency>
            <groupId>com.mysql</groupId>
            <artifactId>mysql-connector-j</artifactId>
            <scope>runtime</scope>
        </dependency>
    </dependencies>

    <build>
        <plugins>
            <plugin>
                <groupId>org.springframework.boot</groupId>
                <artifactId>spring-boot-maven-plugin</artifactId>
            </plugin>
        </plugins>
    </build>
</project>
`, artifact, name)

	files := map[string]string{
		"backend/pom.xml": pom,
		"backend/src/main/resources/application.yml": `server:
  port: 8080

spring:
  datasource:
    url: jdbc:mysql://localhost:3306/kilnix?useUnicode=true&characterEncoding=utf8&serverTimezone=Asia/Shanghai
    username: root
    password: root
    driver-class-name: com.mysql.cj.jdbc.Driver

mybatis-plus:
  configuration:
    map-underscore-to-camel-case: true
  global-config:
    db-config:
      id-type: auto
`,
		base + "/Application.java": fmt.Sprintf(`package %s;

import org.mybatis.spring.annotation.MapperScan;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication
@MapperScan("%s.mapper")
public class Application {
    public static void main(String[] args) {
        SpringApplication.run(Application.class, args);
    }
}
`, pkg, pkg),
		base + "/common/Result.java": fmt.Sprintf(`package %s.common;

public class Result<T> {
    private int code;
    private String message;
    private T data;

    public Result() {
    }

    public Result(int code, String message, T data) {
        this.code = code;
        this.message = message;
        this.data = data;
    }

    public static <T> Result<T> ok(T data) {
        return new Result<>(0, "ok", data);
    }

    public static <T> Result<T> fail(String message) {
        return new Result<>(-1, message, null);
    }

    public int getCode() {
        return code;
    }

    public void setCode(int code) {
        this.code = code;
    }

    public String getMessage() {
        return message;
    }

    public void setMessage(String message) {
        this.message = message;
    }

    public T getData() {
        return data;
    }

    public void setData(T data) {
        this.data = data;
    }
}
`, pkg),
		base + "/controller/HelloController.java": fmt.Sprintf(`package %s.controller;

import %s.common.Result;
import %s.service.HelloService;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api")
public class HelloController {

    private final HelloService helloService;

    public HelloController(HelloService helloService) {
        this.helloService = helloService;
    }

    @GetMapping("/hello")
    public Result<String> hello() {
        return Result.ok(helloService.hello());
    }
}
`, pkg, pkg, pkg),
		base + "/service/HelloService.java": fmt.Sprintf(`package %s.service;

public interface HelloService {
    String hello();
}
`, pkg),
		base + "/service/impl/HelloServiceImpl.java": fmt.Sprintf(`package %s.service.impl;

import %s.service.HelloService;
import org.springframework.stereotype.Service;

@Service
public class HelloServiceImpl implements HelloService {

    @Override
    public String hello() {
        return "Hello from Kilnix (Spring Boot + MyBatis-Plus)!";
    }
}
`, pkg, pkg),
		base + "/entity/Hello.java": fmt.Sprintf(`package %s.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;

@TableName("hello")
public class Hello {

    @TableId(type = IdType.AUTO)
    private Long id;

    private String message;

    public Long getId() {
        return id;
    }

    public void setId(Long id) {
        this.id = id;
    }

    public String getMessage() {
        return message;
    }

    public void setMessage(String message) {
        this.message = message;
    }
}
`, pkg),
		base + "/mapper/HelloMapper.java": fmt.Sprintf(`package %s.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import %s.entity.Hello;

public interface HelloMapper extends BaseMapper<Hello> {
}
`, pkg, pkg),
	}
	return files
}

// ---------- Java：Spring Cloud Alibaba scaffold ----------

func scaffoldJavaCloud(name string) map[string]string {
	basePkg := javaPackage(name)
	artifact := javaArtifact(name)
	commonPkg := basePkg + ".common"
	gatewayPkg := basePkg + ".gateway"
	userPkg := basePkg + ".user"

	parentPom := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
    <modelVersion>4.0.0</modelVersion>

    <parent>
        <groupId>org.springframework.boot</groupId>
        <artifactId>spring-boot-starter-parent</artifactId>
        <version>3.2.9</version>
        <relativePath/>
    </parent>

    <groupId>com.kilnix</groupId>
    <artifactId>%s</artifactId>
    <version>0.0.1-SNAPSHOT</version>
    <packaging>pom</packaging>
    <name>%s</name>

    <modules>
        <module>common</module>
        <module>gateway</module>
        <module>user-service</module>
    </modules>

    <properties>
        <java.version>17</java.version>
        <spring-cloud.version>2023.0.3</spring-cloud.version>
        <spring-cloud-alibaba.version>2023.0.3.2</spring-cloud-alibaba.version>
    </properties>

    <dependencyManagement>
        <dependencies>
            <dependency>
                <groupId>org.springframework.cloud</groupId>
                <artifactId>spring-cloud-dependencies</artifactId>
                <version>${spring-cloud.version}</version>
                <type>pom</type>
                <scope>import</scope>
            </dependency>
            <dependency>
                <groupId>com.alibaba.cloud</groupId>
                <artifactId>spring-cloud-alibaba-dependencies</artifactId>
                <version>${spring-cloud-alibaba.version}</version>
                <type>pom</type>
                <scope>import</scope>
            </dependency>
        </dependencies>
    </dependencyManagement>
</project>
`, artifact, name)

	commonPom := `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
    <modelVersion>4.0.0</modelVersion>
    <parent>
        <groupId>com.kilnix</groupId>
        <artifactId>PLACEHOLDER</artifactId>
        <version>0.0.1-SNAPSHOT</version>
    </parent>
    <artifactId>common</artifactId>
</project>
`
	commonPom = strings.ReplaceAll(commonPom, "PLACEHOLDER", artifact)

	gatewayPom := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
    <modelVersion>4.0.0</modelVersion>
    <parent>
        <groupId>com.kilnix</groupId>
        <artifactId>%s</artifactId>
        <version>0.0.1-SNAPSHOT</version>
    </parent>
    <artifactId>gateway</artifactId>

    <dependencies>
        <dependency>
            <groupId>org.springframework.cloud</groupId>
            <artifactId>spring-cloud-starter-gateway</artifactId>
        </dependency>
        <dependency>
            <groupId>com.alibaba.cloud</groupId>
            <artifactId>spring-cloud-starter-alibaba-nacos-discovery</artifactId>
        </dependency>
    </dependencies>
</project>
`, artifact)

	userPom := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
    <modelVersion>4.0.0</modelVersion>
    <parent>
        <groupId>com.kilnix</groupId>
        <artifactId>%s</artifactId>
        <version>0.0.1-SNAPSHOT</version>
    </parent>
    <artifactId>user-service</artifactId>

    <dependencies>
        <dependency>
            <groupId>com.kilnix</groupId>
            <artifactId>common</artifactId>
            <version>0.0.1-SNAPSHOT</version>
        </dependency>
        <dependency>
            <groupId>org.springframework.boot</groupId>
            <artifactId>spring-boot-starter-web</artifactId>
        </dependency>
        <dependency>
            <groupId>com.alibaba.cloud</groupId>
            <artifactId>spring-cloud-starter-alibaba-nacos-discovery</artifactId>
        </dependency>
        <dependency>
            <groupId>com.baomidou</groupId>
            <artifactId>mybatis-plus-boot-starter</artifactId>
            <version>3.5.7</version>
        </dependency>
        <dependency>
            <groupId>com.mysql</groupId>
            <artifactId>mysql-connector-j</artifactId>
            <scope>runtime</scope>
        </dependency>
    </dependencies>
</project>
`, artifact)

	gatewayYml := fmt.Sprintf(`server:
  port: 8080

spring:
  application:
    name: %s-gateway
  cloud:
    nacos:
      discovery:
        server-addr: 127.0.0.1:8848
    gateway:
      routes:
        - id: user-service
          uri: lb://user-service
          predicates:
            - Path=/api/user/**
`, artifact)

	userYml := `server:
  port: 8081

spring:
  application:
    name: user-service
  cloud:
    nacos:
      discovery:
        server-addr: 127.0.0.1:8848
  datasource:
    url: jdbc:mysql://localhost:3306/kilnix?useUnicode=true&characterEncoding=utf8&serverTimezone=Asia/Shanghai
    username: root
    password: root
    driver-class-name: com.mysql.cj.jdbc.Driver
`

	return map[string]string{
		"backend/pom.xml":        parentPom,
		"backend/common/pom.xml": commonPom,
		"backend/common/src/main/java/" + strings.ReplaceAll(commonPkg, ".", "/") + "/Result.java": javaResultJava(commonPkg),
		"backend/gateway/pom.xml": gatewayPom,
		"backend/gateway/src/main/java/" + strings.ReplaceAll(gatewayPkg, ".", "/") + "/GatewayApplication.java": fmt.Sprintf(`package %s;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.cloud.client.discovery.EnableDiscoveryClient;

@SpringBootApplication
@EnableDiscoveryClient
public class GatewayApplication {
    public static void main(String[] args) {
        SpringApplication.run(GatewayApplication.class, args);
    }
}
`, gatewayPkg),
		"backend/gateway/src/main/resources/application.yml": gatewayYml,
		"backend/user-service/pom.xml":                       userPom,
		"backend/user-service/src/main/java/" + strings.ReplaceAll(userPkg, ".", "/") + "/UserServiceApplication.java": fmt.Sprintf(`package %s;

import org.mybatis.spring.annotation.MapperScan;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.cloud.client.discovery.EnableDiscoveryClient;

@SpringBootApplication
@EnableDiscoveryClient
@MapperScan("%s.mapper")
public class UserServiceApplication {
    public static void main(String[] args) {
        SpringApplication.run(UserServiceApplication.class, args);
    }
}
`, userPkg, userPkg),
		"backend/user-service/src/main/resources/application.yml": userYml,
		"backend/user-service/src/main/java/" + strings.ReplaceAll(userPkg, ".", "/") + "/controller/UserController.java": fmt.Sprintf(`package %s.controller;

import %s.common.Result;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/user")
public class UserController {

    @GetMapping("/hello")
    public Result<String> hello() {
        return Result.ok("Hello from user-service");
    }
}
`, userPkg, commonPkg),
	}
}

// javaResultJava 生成统一的 Result<T> 类。
func javaResultJava(pkg string) string {
	return fmt.Sprintf(`package %s;

public class Result<T> {
    private int code;
    private String message;
    private T data;

    public Result() {
    }

    public Result(int code, String message, T data) {
        this.code = code;
        this.message = message;
        this.data = data;
    }

    public static <T> Result<T> ok(T data) {
        return new Result<>(0, "ok", data);
    }

    public static <T> Result<T> fail(String message) {
        return new Result<>(-1, message, null);
    }

    public int getCode() {
        return code;
    }

    public void setCode(int code) {
        this.code = code;
    }

    public String getMessage() {
        return message;
    }

    public void setMessage(String message) {
        this.message = message;
    }

    public T getData() {
        return data;
    }

    public void setData(T data) {
        this.data = data;
    }
}
`, pkg)
}

// ---------- Java：Spring AI scaffold ----------

func scaffoldJavaSpringAI(name string) map[string]string {
	pkg := javaPackage(name)
	base := javaBasePath(name)
	artifact := javaArtifact(name)

	pom := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0"
         xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
    <modelVersion>4.0.0</modelVersion>

    <parent>
        <groupId>org.springframework.boot</groupId>
        <artifactId>spring-boot-starter-parent</artifactId>
        <version>3.4.5</version>
        <relativePath/>
    </parent>

    <groupId>com.kilnix</groupId>
    <artifactId>%s</artifactId>
    <version>0.0.1-SNAPSHOT</version>
    <name>%s</name>

    <properties>
        <java.version>17</java.version>
        <spring-ai.version>1.0.0</spring-ai.version>
    </properties>

    <dependencyManagement>
        <dependencies>
            <dependency>
                <groupId>org.springframework.ai</groupId>
                <artifactId>spring-ai-bom</artifactId>
                <version>${spring-ai.version}</version>
                <type>pom</type>
                <scope>import</scope>
            </dependency>
        </dependencies>
    </dependencyManagement>

    <dependencies>
        <dependency>
            <groupId>org.springframework.boot</groupId>
            <artifactId>spring-boot-starter-web</artifactId>
        </dependency>
        <dependency>
            <groupId>org.springframework.ai</groupId>
            <artifactId>spring-ai-starter-model-openai</artifactId>
        </dependency>
    </dependencies>

    <build>
        <plugins>
            <plugin>
                <groupId>org.springframework.boot</groupId>
                <artifactId>spring-boot-maven-plugin</artifactId>
            </plugin>
        </plugins>
    </build>
</project>
`, artifact, name)

	return map[string]string{
		"backend/pom.xml": pom,
		"backend/src/main/resources/application.yml": `server:
  port: 8080

spring:
  ai:
    openai:
      api-key: ${OPENAI_API_KEY:}
      base-url: ${OPENAI_BASE_URL:https://api.openai.com}
      chat:
        options:
          model: ${OPENAI_MODEL:gpt-4o-mini}
`,
		base + "/Application.java": fmt.Sprintf(`package %s;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

@SpringBootApplication
public class Application {
    public static void main(String[] args) {
        SpringApplication.run(Application.class, args);
    }
}
`, pkg),
		base + "/service/ChatService.java": fmt.Sprintf(`package %s.service;

import org.springframework.ai.chat.client.ChatClient;
import org.springframework.stereotype.Service;

@Service
public class ChatService {

    private final ChatClient chatClient;

    public ChatService(ChatClient.Builder builder) {
        this.chatClient = builder.build();
    }

    public String chat(String message) {
        return chatClient.prompt().user(message).call().content();
    }
}
`, pkg),
		base + "/controller/ChatController.java": fmt.Sprintf(`package %s.controller;

import %s.service.ChatService;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.Map;

@RestController
@RequestMapping("/api")
public class ChatController {

    private final ChatService chatService;

    public ChatController(ChatService chatService) {
        this.chatService = chatService;
    }

    @PostMapping("/chat")
    public Map<String, String> chat(@RequestBody Map<String, String> body) {
        String message = body.getOrDefault("message", "");
        return Map.of("reply", chatService.chat(message));
    }
}
`, pkg, pkg),
	}
}

// ---------- 微信小程序 scaffold ----------

func scaffoldWechat(name string) map[string]string {
	appJSON := fmt.Sprintf(`{
  "pages": [
    "pages/index/index"
  ],
  "window": {
    "navigationBarTitleText": "%s",
    "navigationBarBackgroundColor": "#1e293b",
    "navigationBarTextStyle": "white"
  },
  "style": "v2",
  "sitemapLocation": "sitemap.json"
}
`, name)

	return map[string]string{
		"app.json": appJSON,
		"app.js": `App({
  onLaunch() {
    console.log('App launched')
  }
})
`,
		"app.wxss": `page {
  background: #f8fafc;
  color: #0f172a;
  font-family: -apple-system, BlinkMacSystemFont, 'Helvetica Neue', sans-serif;
}
`,
		"sitemap.json": `{
  "rules": [{ "action": "allow", "page": "*" }]
}
`,
		"project.config.json": fmt.Sprintf(`{
  "description": "%s",
  "appid": "touristappid",
  "projectname": "%s",
  "compileType": "miniprogram",
  "miniprogramRoot": "./",
  "setting": {
    "es6": true,
    "postcss": true,
    "minified": true
  }
}
`, name, name),
		"pages/index/index.wxml": `<view class="page">
  <view class="title">Hello from Kilnix!</view>
  <view class="subtitle">微信小程序骨架已就绪</view>
  <button class="btn" bindtap="onTap">点我 +1</button>
  <view class="count">点击次数：{{count}}</view>
</view>
`,
		"pages/index/index.wxss": `.page {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 48rpx;
}
.title {
  font-size: 44rpx;
  font-weight: 600;
  margin-bottom: 16rpx;
}
.subtitle {
  font-size: 28rpx;
  color: #64748b;
  margin-bottom: 48rpx;
}
.btn {
  background: #4f46e5;
  color: #fff;
  border-radius: 12rpx;
}
.count {
  margin-top: 32rpx;
  font-size: 30rpx;
  color: #334155;
}
`,
		"pages/index/index.js": `Page({
  data: {
    count: 0
  },
  onTap() {
    this.setData({ count: this.data.count + 1 })
  }
})
`,
		"pages/index/index.json": `{
  "usingComponents": {}
}
`,
		"utils/config.js": `// 后端 API 地址，部署后替换为真实域名
module.exports = {
  baseURL: 'https://example.com/api'
}
`,
		"utils/request.js": `const { baseURL } = require('./config')

function request({ url, method = 'GET', data = {}, header = {} }) {
  return new Promise((resolve, reject) => {
    wx.request({
      url: baseURL + url,
      method,
      data,
      header,
      success: (res) => {
        if (res.statusCode >= 200 && res.statusCode < 300) {
          resolve(res.data)
        } else {
          reject(new Error('HTTP ' + res.statusCode))
        }
      },
      fail: (err) => reject(err)
    })
  })
}

module.exports = { request }
`,
	}
}

// ---------- Android scaffold ----------

func scaffoldAndroid(name string) map[string]string {
	pkg := androidPackage(name)
	pkgPath := strings.ReplaceAll(pkg, ".", "/")
	base := "app/src/main/java/" + pkgPath + "/"

	settings := fmt.Sprintf(`pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}
dependencyResolutionManagement {
    repositories {
        google()
        mavenCentral()
    }
}
rootProject.name = "%s"
include(":app")
`, name)

	rootBuild := `plugins {
    id("com.android.application") version "8.5.2" apply false
    id("org.jetbrains.kotlin.android") version "2.0.20" apply false
    id("org.jetbrains.kotlin.plugin.compose") version "2.0.20" apply false
}
`

	appBuild := fmt.Sprintf(`plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "%s"
    compileSdk = 34

    defaultConfig {
        applicationId = "%s"
        minSdk = 24
        targetSdk = 34
        versionCode = 1
        versionName = "1.0"
    }

    buildFeatures {
        compose = true
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}

dependencies {
    implementation(platform("androidx.compose:compose-bom:2024.09.00"))
    implementation("androidx.activity:activity-compose:1.9.2")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    debugImplementation("androidx.compose.ui:ui-tooling")
}
`, pkg, pkg)

	manifest := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android">

    <application
        android:label="%s"
        android:theme="@style/Theme.Kilnix">
        <activity
            android:name=".MainActivity"
            android:exported="true">
            <intent-filter>
                <action android:name="android.intent.action.MAIN" />
                <category android:name="android.intent.category.LAUNCHER" />
            </intent-filter>
        </activity>
    </application>

</manifest>
`, name)

	mainActivity := fmt.Sprintf(`package %s

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MaterialTheme {
                Surface(modifier = Modifier.fillMaxSize()) {
                    AppScreen()
                }
            }
        }
    }
}

@Composable
fun AppScreen() {
    var count by remember { mutableIntStateOf(0) }
    Column(
        modifier = Modifier.fillMaxSize().padding(24.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Text(text = "Hello from Kilnix!", style = MaterialTheme.typography.headlineSmall)
        Spacer(modifier = Modifier.height(16.dp))
        Button(onClick = { count++ }) {
            Text("点击 $count 次")
        }
    }
}
`, pkg)

	return map[string]string{
		"settings.gradle.kts":              settings,
		"build.gradle.kts":                 rootBuild,
		"gradle.properties":                "org.gradle.jvmargs=-Xmx2048m -Dfile.encoding=UTF-8\nandroid.useAndroidX=true\nkotlin.code.style=official\n",
		"app/build.gradle.kts":             appBuild,
		"app/src/main/AndroidManifest.xml": manifest,
		"app/src/main/res/values/themes.xml": `<resources>
    <style name="Theme.Kilnix" parent="android:Theme.Material.Light.NoActionBar" />
</resources>
`,
		base + "MainActivity.kt": mainActivity,
	}
}

// androidPackage 生成合法的 Android 包名。
func androidPackage(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	seg := b.String()
	if seg == "" {
		seg = "app"
	}
	if seg[0] >= '0' && seg[0] <= '9' {
		seg = "app" + seg
	}
	return "com.kilnix." + seg
}

// ---------- Windows 桌面（Wails v2）scaffold ----------

func scaffoldWindows(name string) map[string]string {
	wailsJSON := fmt.Sprintf(`{
  "$schema": "https://wails.io/schemas/config.v2.json",
  "name": "%s",
  "outputfilename": "%s",
  "frontend:install": "npm install",
  "frontend:build": "npm run build",
  "frontend:dev:watcher": "npm run dev",
  "frontend:dev:serverUrl": "auto",
  "author": {
    "name": "Kilnix"
  }
}
`, name, name)

	mainGo := fmt.Sprintf(`package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:  %q,
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		Bind:      []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
`, name)

	return map[string]string{
		"wails.json": wailsJSON,
		"go.mod":     "module kilnixapp\n\ngo 1.22\n\nrequire github.com/wailsapp/wails/v2 v2.9.1\n",
		"main.go":    mainGo,
		"app.go": `package main

import "context"

// App 暴露给前端调用的后端对象
type App struct {
	ctx context.Context
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// Greet 前端可通过 window.go.main.App.Greet(name) 调用
func (a *App) Greet(name string) string {
	return "Hello " + name + " from Kilnix!"
}
`,
		"frontend/package.json": fmt.Sprintf(`{
  "name": "%s-frontend",
  "private": true,
  "version": "0.1.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build"
  },
  "dependencies": {
    "vue": "^3.5.13"
  },
  "devDependencies": {
    "@vitejs/plugin-vue": "^5.2.1",
    "vite": "^6.0.5"
  }
}
`, name),
		"frontend/vite.config.ts": `import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()]
})
`,
		"frontend/index.html": `<!DOCTYPE html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>Kilnix Desktop</title>
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.ts"></script>
  </body>
</html>
`,
		"frontend/src/main.ts": `import { createApp } from 'vue'
import App from './App.vue'

createApp(App).mount('#app')
`,
		"frontend/src/App.vue": `<script setup lang="ts">
import { ref } from 'vue'

const name = ref('Kilnix')
const greeting = ref('')

async function greet() {
  // @ts-ignore Wails 注入的全局对象
  if (window.go?.main?.App?.Greet) {
    // @ts-ignore
    greeting.value = await window.go.main.App.Greet(name.value)
  } else {
    greeting.value = '请在 Wails 运行时中运行'
  }
}
</script>

<template>
  <main class="page">
    <h1>Windows 桌面应用</h1>
    <p class="sub">Wails v2 + Go + Vue3 骨架已就绪</p>
    <input v-model="name" />
    <button @click="greet">调用 Go 后端</button>
    <p v-if="greeting" class="result">{{ greeting }}</p>
  </main>
</template>

<style>
body { margin: 0; font-family: system-ui, sans-serif; background: #0f172a; color: #e2e8f0; }
.page { min-height: 100vh; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; }
.sub { color: #94a3b8; margin-top: -8px; }
input { padding: 8px 12px; border-radius: 8px; border: 1px solid #334155; background: #1e293b; color: #e2e8f0; }
button { padding: 8px 16px; border-radius: 8px; border: none; background: #4f46e5; color: white; cursor: pointer; }
.result { color: #34d399; }
</style>
`,
	}
}

// ---------- helpers ----------

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func marshalFiles(files []string) string {
	b, _ := json.Marshal(files)
	return string(b)
}

// renderPlanPrompt 渲染 Plan prompt（简单变量替换，避免引入 template 依赖）。
func renderPlanPrompt(p *model.Project, req EvolveRequest, hasCode bool, fileList, recentCommits, prdContent string) string {
	tmpl := llm.PlanUserPrompt()
	tmpl = strings.ReplaceAll(tmpl, "{{.ProjectName}}", p.Name)
	tmpl = strings.ReplaceAll(tmpl, "{{.AppType}}", p.AppType)
	tmpl = strings.ReplaceAll(tmpl, "{{.TechStack}}", p.TechStack)
	tmpl = strings.ReplaceAll(tmpl, "{{.Status}}", p.Status)
	tmpl = strings.ReplaceAll(tmpl, "{{.PRDVersion}}", p.CurrentPRDVer)
	tmpl = strings.ReplaceAll(tmpl, "{{.TriggerType}}", req.TriggerType)
	tmpl = strings.ReplaceAll(tmpl, "{{.Instruction}}", req.Instruction)
	tmpl = strings.ReplaceAll(tmpl, "{{.PRDContent}}", prdContent)
	if hasCode {
		tmpl = strings.ReplaceAll(tmpl, "{{ if .HasCode }}", "")
		tmpl = strings.ReplaceAll(tmpl, "{{ end }}", "")
		tmpl = strings.ReplaceAll(tmpl, "{{.FileList}}", fileList)
		tmpl = strings.ReplaceAll(tmpl, "{{.RecentCommits}}", recentCommits)
	} else {
		// 去掉维护相关段
		tmpl = strings.ReplaceAll(tmpl, "{{ if .HasCode }}", "")
		tmpl = strings.ReplaceAll(tmpl, "{{.FileList}}", "")
		tmpl = strings.ReplaceAll(tmpl, "{{.RecentCommits}}", "")
		tmpl = strings.ReplaceAll(tmpl, "{{ end }}", "")
	}
	return tmpl
}

// ---------- scaffold 模板 ----------

func scaffoldMainGo(name string) string {
	return fmt.Sprintf(`package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Hello from %%s!", %q)
	})
	fmt.Printf("%%s listening on :8080\n", %q)
	http.ListenAndServe(":8080", nil)
}
`, name, name)
}

func scaffoldHandlerHello() string {
	return `package handler

import (
	"net/http"
	"backend/internal/service"
)

func HelloHandler(w http.ResponseWriter, r *http.Request) {
	msg := service.SayHello()
	w.Write([]byte(msg))
}
`
}

func scaffoldServiceHello() string {
	return `package service

func SayHello() string {
	return "Hello from Kilnix scaffold!"
}
`
}

func scaffoldDAOHello() string {
	return `package dao

// DAO layer placeholder.
`
}

// ---------- Web 前端 scaffold（Vue / React）----------

const vueFrontendPackageJSON = `{
  "name": "{{NAME}}",
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vue-tsc --noEmit && vite build",
    "preview": "vite preview"
  },
  "dependencies": {
    "axios": "^1.7.9",
    "pinia": "^2.2.6",
    "vue": "^3.5.13",
    "vue-router": "^4.4.5",
    {{UI_PKG}}
  },
  "devDependencies": {
    "@vitejs/plugin-vue": "^5.2.1",
    "typescript": "^5.6.3",
    "vite": "^6.0.3",
    "vue-tsc": "^2.1.10"
  }
}
`

const vueFrontendIndexHTML = `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>{{NAME}}</title>
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.ts"></script>
  </body>
</html>
`

const vueFrontendViteConfig = `import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true
      }
    }
  }
})
`

const vueFrontendTSConfig = `{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "module": "ESNext",
    "lib": ["ES2020", "DOM", "DOM.Iterable"],
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "strict": true
  },
  "include": ["src/**/*.ts", "src/**/*.d.ts", "src/**/*.vue"]
}
`

const vueFrontendEnvDTS = `/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<{}, {}, any>
  export default component
}
`

const vueFrontendMainTS = `import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
{{UI_IMPORT}}

const app = createApp(App)
app.use(createPinia())
app.use(router)
{{UI_USE}}
app.mount('#app')
`

const vueFrontendAppVue = `<template>
  <router-view />
</template>
`

const vueFrontendRouter = `import { createRouter, createWebHistory } from 'vue-router'
import Home from '../views/Home.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: Home }
  ]
})

export default router
`

const vueFrontendHomeVue = `<script setup lang="ts">
function onClick() {
  fetch('/api/hello')
    .then(r => r.text())
    .then(t => alert(t))
    .catch(() => alert('接口暂不可用'))
}
</script>

<template>
  <main class="page">
    <h1>{{NAME}}</h1>
    <p>Kilnix 已生成前端骨架，开始构建你的页面吧。</p>
    {{HOME_BUTTON}}
  </main>
</template>

<style scoped>
.page {
  max-width: 720px;
  margin: 80px auto;
  text-align: center;
  font-family: system-ui, sans-serif;
}
</style>
`

func scaffoldFrontendVue(name, ui string) map[string]string {
	uiPkg := `"element-plus": "^2.9.0"`
	uiImport := "import ElementPlus from 'element-plus'\nimport 'element-plus/dist/index.css'"
	uiUse := "app.use(ElementPlus)"
	button := `<el-button type="primary" @click="onClick">开始使用</el-button>`
	if ui == "ant-design-vue" {
		uiPkg = `"ant-design-vue": "^4.2.0"`
		uiImport = "import Antd from 'ant-design-vue'\nimport 'ant-design-vue/dist/reset.css'"
		uiUse = "app.use(Antd)"
		button = `<a-button type="primary" @click="onClick">开始使用</a-button>`
	}
	render := func(tmpl string) string {
		return replaceAllVars(tmpl, map[string]string{
			"{{NAME}}":        name,
			"{{UI_PKG}}":      uiPkg,
			"{{UI_IMPORT}}":   uiImport,
			"{{UI_USE}}":      uiUse,
			"{{HOME_BUTTON}}": button,
		})
	}
	return map[string]string{
		"frontend/package.json":        render(vueFrontendPackageJSON),
		"frontend/index.html":          render(vueFrontendIndexHTML),
		"frontend/vite.config.ts":      render(vueFrontendViteConfig),
		"frontend/tsconfig.json":       render(vueFrontendTSConfig),
		"frontend/src/env.d.ts":        render(vueFrontendEnvDTS),
		"frontend/src/main.ts":         render(vueFrontendMainTS),
		"frontend/src/App.vue":         render(vueFrontendAppVue),
		"frontend/src/router/index.ts": render(vueFrontendRouter),
		"frontend/src/views/Home.vue":  render(vueFrontendHomeVue),
	}
}

const reactFrontendPackageJSON = `{
  "name": "{{NAME}}",
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc && vite build",
    "preview": "vite preview"
  },
  "dependencies": {
    "antd": "^5.21.6",
    "axios": "^1.7.9",
    "react": "^18.3.1",
    "react-dom": "^18.3.1",
    "react-router-dom": "^6.28.0",
    "zustand": "^5.0.2"
  },
  "devDependencies": {
    "@types/react": "^18.3.12",
    "@types/react-dom": "^18.3.1",
    "@vitejs/plugin-react": "^4.3.4",
    "typescript": "^5.6.3",
    "vite": "^6.0.3"
  }
}
`

const reactFrontendIndexHTML = `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>{{NAME}}</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
`

const reactFrontendViteConfig = `import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true
      }
    }
  }
})
`

const reactFrontendTSConfig = `{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "lib": ["ES2020", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx",
    "strict": true
  },
  "include": ["src"]
}
`

const reactFrontendViteEnv = `/// <reference types="vite/client" />
`

const reactFrontendMainTSX = `import React from 'react'
import ReactDOM from 'react-dom/client'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import App from './App'
import './index.css'

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ConfigProvider locale={zhCN}>
      <App />
    </ConfigProvider>
  </React.StrictMode>
)
`

const reactFrontendAppTSX = `import { RouterProvider } from 'react-router-dom'
import router from './router'

export default function App() {
  return <RouterProvider router={router} />
}
`

const reactFrontendRouterTSX = `import { createBrowserRouter } from 'react-router-dom'
import Home from './pages/Home'

const router = createBrowserRouter([
  { path: '/', element: <Home /> }
])

export default router
`

const reactFrontendIndexCSS = `body {
  margin: 0;
  font-family: system-ui, -apple-system, 'Segoe UI', sans-serif;
}
`

const reactFrontendHomeTSX = `import { Button } from 'antd'

export default function Home() {
  const onClick = () => {
    fetch('/api/hello')
      .then(r => r.text())
      .then(t => alert(t))
      .catch(() => alert('接口暂不可用'))
  }

  return (
    <main style={{ maxWidth: 720, margin: '80px auto', textAlign: 'center' }}>
      <h1>{{NAME}}</h1>
      <p>Kilnix 已生成前端骨架，开始构建你的页面吧。</p>
      <Button type="primary" onClick={onClick}>开始使用</Button>
    </main>
  )
}
`

func scaffoldFrontendReact(name string) map[string]string {
	render := func(tmpl string) string {
		return replaceAllVars(tmpl, map[string]string{"{{NAME}}": name})
	}
	return map[string]string{
		"frontend/package.json":       render(reactFrontendPackageJSON),
		"frontend/index.html":         render(reactFrontendIndexHTML),
		"frontend/vite.config.ts":     render(reactFrontendViteConfig),
		"frontend/tsconfig.json":      render(reactFrontendTSConfig),
		"frontend/src/vite-env.d.ts":  render(reactFrontendViteEnv),
		"frontend/src/main.tsx":       render(reactFrontendMainTSX),
		"frontend/src/App.tsx":        render(reactFrontendAppTSX),
		"frontend/src/router.tsx":     render(reactFrontendRouterTSX),
		"frontend/src/index.css":      render(reactFrontendIndexCSS),
		"frontend/src/pages/Home.tsx": render(reactFrontendHomeTSX),
	}
}

func replaceAllVars(tmpl string, vars map[string]string) string {
	for k, v := range vars {
		tmpl = strings.ReplaceAll(tmpl, k, v)
	}
	return tmpl
}
