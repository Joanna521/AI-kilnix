// Package project 服务层：项目的创建、查询、删除等业务逻辑。
// 所有逻辑都通过 repo 和 gitops 与数据层交互，CLI 和 API 共享此服务。
package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kilnix/kilnix/internal/gitops"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/safepath"
)

// Service 项目服务。
type Service struct {
	// WorkspaceRoot 所有项目的 git 仓库根目录
	WorkspaceRoot string
}

// New 创建项目服务。workspaceRoot 默认 ./workspace
func New(workspaceRoot string) *Service {
	if workspaceRoot == "" {
		workspaceRoot = "./workspace"
	}
	return &Service{WorkspaceRoot: workspaceRoot}
}

// CreateRequest 创建项目的参数。
type CreateRequest struct {
	UserID      uint
	Name        string
	Description string
	AppType     string // web | wechat | android | windows
	TechStack   string
	Frontend    string           // vue | react（仅 web）
	UI          string           // element-plus | ant-design-vue | ant-design
	CustomTech  []model.TechItem // 用户自定义的技术选型（覆盖预设技术栈中的项）

	// 可选：同步创建远端 Git 仓库
	CreateRemote   bool   // 是否调 Web API 创建远端仓库
	RemotePlatform string // gitee | github | gitlab | gitcode
	RemoteOwner    string // 组织名（空 = 当前用户名下）
	RemotePrivate  bool
	RemoteToken    string
	RemoteUsername string // HTTP Basic 用户名（某些平台需要）
}

// NormalizeAppType 校验并规范化应用类型，未知值回落到 web。
func NormalizeAppType(t string) string {
	switch t {
	case model.AppTypeWechat, model.AppTypeAndroid, model.AppTypeWindows:
		return t
	default:
		return model.AppTypeWeb
	}
}

// DefaultTechStack 返回各应用类型的默认技术栈。
func DefaultTechStack(appType string) string {
	switch appType {
	case model.AppTypeWechat:
		return "wechat-native"
	case model.AppTypeAndroid:
		return "android-kotlin-compose"
	case model.AppTypeWindows:
		return "wails-vue3"
	default:
		return "go-vue3"
	}
}

// NormalizeFrontend 校验并规范化前端主框架。
func NormalizeFrontend(f string) string {
	if strings.EqualFold(strings.TrimSpace(f), "react") {
		return "react"
	}
	return "vue"
}

// NormalizeUI 保证 UI 组件库与前端主框架匹配。
func NormalizeUI(frontend, ui string) string {
	ui = strings.ToLower(strings.TrimSpace(ui))
	if frontend == "react" {
		return "ant-design"
	}
	if ui == "ant-design-vue" {
		return "ant-design-vue"
	}
	return "element-plus"
}

// normalizeCustomTech 清洗用户自定义技术选型，限制数量与字段长度。
func normalizeCustomTech(items []model.TechItem) []model.TechItem {
	var out []model.TechItem
	for _, it := range items {
		it.Category = strings.TrimSpace(it.Category)
		it.Name = strings.TrimSpace(it.Name)
		it.Version = strings.TrimSpace(it.Version)
		it.Note = strings.TrimSpace(it.Note)
		if it.Category == "" || it.Name == "" {
			continue
		}
		if len(it.Name) > 64 {
			it.Name = it.Name[:64]
		}
		if len(it.Version) > 64 {
			it.Version = it.Version[:64]
		}
		out = append(out, it)
		if len(out) == 40 {
			break
		}
	}
	return out
}

// customTechYAML 把自定义技术选型渲染成 kilnix.yaml 片段。
func customTechYAML(items []model.TechItem) string {
	if len(items) == 0 {
		return "custom_tech: []\n"
	}
	var b strings.Builder
	b.WriteString("custom_tech:\n")
	for _, it := range items {
		fmt.Fprintf(&b, "  - category: %s\n    name: %s\n    version: %s\n", it.Category, it.Name, it.Version)
		if it.Note != "" {
			fmt.Fprintf(&b, "    note: %s\n", it.Note)
		}
	}
	return b.String()
}

// Create 新建项目：写数据库记录 + 初始化空 Git 仓库 + 写初始 kilnix.yaml + commit。
func (s *Service) Create(req CreateRequest) (*model.Project, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("项目名不能为空")
	}
	cleanName, err := safepath.CleanProjectName(req.Name)
	if err != nil {
		return nil, err
	}
	req.Name = cleanName
	req.AppType = NormalizeAppType(req.AppType)
	if req.TechStack == "" {
		req.TechStack = DefaultTechStack(req.AppType)
	}
	req.Frontend = NormalizeFrontend(req.Frontend)
	req.UI = NormalizeUI(req.Frontend, req.UI)
	req.CustomTech = normalizeCustomTech(req.CustomTech)
	customTechJSON := ""
	if len(req.CustomTech) > 0 {
		if data, err := json.Marshal(req.CustomTech); err == nil {
			customTechJSON = string(data)
		}
	}
	if err := os.MkdirAll(s.WorkspaceRoot, 0o755); err != nil {
		return nil, fmt.Errorf("创建 workspace 失败: %w", err)
	}

	gitPath, err := safepath.ProjectDir(s.WorkspaceRoot, req.UserID, req.Name)
	if err != nil {
		return nil, err
	}
	// 避免重复创建
	if _, err := os.Stat(gitPath); err == nil {
		return nil, fmt.Errorf("项目目录已存在: %s", gitPath)
	}

	// 1. 初始化 Git 仓库
	if _, err := gitops.Open(gitPath); err != nil {
		return nil, fmt.Errorf("初始化 git 仓库失败: %w", err)
	}

	// 2. 写初始 kilnix.yaml（占位 PRD）
	prdContent := fmt.Sprintf(`# Kilnix PRD
name: %s
app_type: %s
tech_stack: %s
frontend: %s
ui: %s
description: %s
%screated_at: %s

# 待补充的 PRD 内容将在 AI 对话中填充
entities: []
apis: []
`, req.Name, req.AppType, req.TechStack, req.Frontend, req.UI, req.Description, customTechYAML(req.CustomTech), time.Now().Format(time.RFC3339))

	if err := os.WriteFile(filepath.Join(gitPath, "kilnix.yaml"), []byte(prdContent), 0o644); err != nil {
		return nil, fmt.Errorf("写 kilnix.yaml 失败: %w", err)
	}

	// 3. 初始 commit
	commitHash, err := gitops.Commit(gitPath, gitops.CommitOptions{
		Message: "init: kilnix scaffold",
		All:     true,
	})
	if err != nil {
		return nil, fmt.Errorf("初始 commit 失败: %w", err)
	}

	// 4. 写数据库
	p := &model.Project{
		UserID:         req.UserID,
		Name:           req.Name,
		Description:    req.Description,
		AppType:        req.AppType,
		TechStack:      req.TechStack,
		Frontend:       req.Frontend,
		UI:             req.UI,
		CustomTech:     customTechJSON,
		GitPath:        gitPath,
		CurrentPRDVer:  "v0.1",
		Status:         "init",
		LastCommitHash: commitHash,
	}
	if err := repo.CreateProject(p); err != nil {
		// DB 写入失败时清理刚创建的 Git 目录，避免留下孤儿项目。
		_ = os.RemoveAll(gitPath)
		return nil, fmt.Errorf("写 DB 失败: %w", err)
	}

	// 5. 保存 PRD 快照
	if err := repo.CreatePRDVersion(&model.PRDVersion{
		ProjectID: p.ID,
		Version:   "v0.1",
		Content:   prdContent,
	}); err != nil {
		return nil, err
	}

	// 6. 保存 Evolution 记录
	if err := repo.CreateEvolution(&model.Evolution{
		ProjectID:   p.ID,
		TriggerType: "create",
		TriggerText: fmt.Sprintf("新建项目 %s", req.Name),
		PRDVersion:  "v0.1",
		CommitHash:  commitHash,
		BuildStatus: "unknown",
		TestResult:  "unknown",
	}); err != nil {
		return nil, err
	}

	// 7. 可选：同步创建远端 Git 仓库 + push
	// token 可以来自请求体，也可以来自用户环境变量（见 gitops.ResolveCredential）
	if req.CreateRemote && req.RemotePlatform != "" {
		remoteURL, err := s.createRemoteAndPush(gitPath, req)
		if err != nil {
			// 不阻塞项目创建，只打 warning
			fmt.Printf("⚠️  远端仓库创建失败（不影响本地项目）: %v\n", err)
		} else {
			fmt.Printf("✅ 远端仓库已创建并推送: %s\n", remoteURL)
		}
	}

	return p, nil
}

// createRemoteAndPush 调 Web API 创建远端仓库 → 设为 origin → 推送初始 commit。
func (s *Service) createRemoteAndPush(gitPath string, req CreateRequest) (string, error) {
	cred := gitops.ResolveCredential(req.RemotePlatform, req.RemoteUsername, req.RemoteToken)
	if cred.Token == "" {
		return "", fmt.Errorf("未找到 %s 凭据：请填写 Token 或设置 %s_TOKEN 环境变量",
			req.RemotePlatform, strings.ToUpper(req.RemotePlatform))
	}
	if cred.Username == "" && strings.EqualFold(req.RemotePlatform, "gitee") {
		return "", fmt.Errorf("Gitee 需要用户名：请填写用户名或设置环境变量 GITEE_USERNAME")
	}

	result, err := gitops.CreateRemoteRepo(gitops.CreateRemoteRepoRequest{
		Platform:    req.RemotePlatform,
		Owner:       req.RemoteOwner,
		Name:        req.Name,
		Description: req.Description,
		Private:     req.RemotePrivate,
		InitReadme:  false,
		Username:    cred.Username,
		Token:       cred.Token,
	})
	if err != nil {
		return "", fmt.Errorf("创建远端仓库失败: %w", err)
	}
	if result.CloneURL == "" {
		return "", fmt.Errorf("远端仓库返回但没有 clone_url")
	}
	if err := gitops.AddRemote(gitPath, "origin", result.CloneURL); err != nil {
		return "", fmt.Errorf("添加 origin 失败: %w", err)
	}
	if err := gitops.Push(gitPath, gitops.PushOptions{
		Remote:   "origin",
		Username: cred.Username,
		Token:    cred.Token,
	}); err != nil {
		return "", fmt.Errorf("Push 失败: %w", err)
	}
	return result.HTMLURL, nil
}

// Get 按 ID 查项目。
func (s *Service) Get(id uint) (*model.Project, error) {
	return repo.GetProject(id)
}

// SyncGitRequest 把已有项目同步到远端 Git 仓库的参数。
type SyncGitRequest struct {
	Platform  string // 新建远端仓库时使用：gitee | github | gitlab | gitcode
	Owner     string // 组织名（空 = 当前账号名下）
	Private   bool   // 新建仓库是否私有
	RemoteURL string // 已存在的远端仓库地址（填写后直接绑定并推送）
	Username  string // 可选：覆盖环境变量中的用户名
	Token     string // 可选：覆盖环境变量中的 token
}

// SyncGitResult 同步结果。
type SyncGitResult struct {
	OK               bool   `json:"ok"`
	RemoteURL        string `json:"remote_url"`
	HTMLURL          string `json:"html_url,omitempty"`
	Commit           string `json:"commit"`
	CredentialSource string `json:"credential_source"`
	Created          bool   `json:"created"`
}

// SyncToGit 为项目创建或绑定远端仓库，并推送当前分支。
func (s *Service) SyncToGit(id uint, req SyncGitRequest) (*SyncGitResult, error) {
	p, err := repo.GetProject(id)
	if err != nil {
		return nil, fmt.Errorf("项目不存在: %w", err)
	}

	remoteURL := strings.TrimSpace(req.RemoteURL)
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	created := false
	htmlURL := ""

	// 1. 未提供已有仓库地址时，调平台 API 新建一个仓库
	if remoteURL == "" {
		if platform == "" {
			return nil, fmt.Errorf("请选择 Git 平台或填写已有仓库地址")
		}
		cred := gitops.ResolveCredential(platform, req.Username, req.Token)
		if cred.Token == "" {
			return nil, fmt.Errorf("未找到 %s 凭据：请配置 %s_TOKEN 环境变量", platform, strings.ToUpper(platform))
		}
		if cred.Username == "" && platform == "gitee" {
			return nil, fmt.Errorf("Gitee 需要用户名：请配置 GITEE_USERNAME 环境变量")
		}
		result, err := gitops.CreateRemoteRepo(gitops.CreateRemoteRepoRequest{
			Platform:    platform,
			Owner:       req.Owner,
			Name:        p.Name,
			Description: p.Description,
			Private:     req.Private,
			InitReadme:  false,
			Username:    cred.Username,
			Token:       cred.Token,
		})
		if err != nil {
			return nil, fmt.Errorf("创建远端仓库失败: %w", err)
		}
		if result.CloneURL == "" {
			return nil, fmt.Errorf("远端仓库未返回 clone_url")
		}
		remoteURL = result.CloneURL
		htmlURL = result.HTMLURL
		created = true
	} else if platform == "" {
		platform = gitops.ProviderFromURL(remoteURL)
	}

	// 2. 已存在的仓库同样优先使用环境变量凭据
	cred := gitops.ResolveCredential(platform, req.Username, req.Token)
	if cred.Token == "" {
		return nil, fmt.Errorf("未找到凭据：请配置 GITHUB_TOKEN / GITEE_TOKEN / GITLAB_TOKEN 或 GIT_TOKEN 环境变量")
	}
	if cred.Username == "" && platform == "gitee" {
		return nil, fmt.Errorf("Gitee 需要用户名：请配置 GITEE_USERNAME 环境变量")
	}

	// 3. 绑定 origin 并推送
	if err := gitops.AddRemote(p.GitPath, "origin", remoteURL); err != nil {
		return nil, fmt.Errorf("绑定 origin 失败: %w", err)
	}
	if err := gitops.Push(p.GitPath, gitops.PushOptions{
		Remote:   "origin",
		Username: cred.Username,
		Token:    cred.Token,
	}); err != nil {
		return nil, fmt.Errorf("推送到远端失败: %w", err)
	}

	// 4. 刷新最新 commit
	if hash, _ := gitops.HeadCommitHash(p.GitPath); hash != "" {
		p.LastCommitHash = hash
		_ = repo.UpdateProject(p)
	}

	return &SyncGitResult{
		OK:               true,
		RemoteURL:        remoteURL,
		HTMLURL:          htmlURL,
		Commit:           p.LastCommitHash,
		CredentialSource: cred.Source,
		Created:          created,
	}, nil
}

// List 列出用户所有项目。
func (s *Service) List(userID uint) ([]model.Project, error) {
	return repo.ListProjects(userID)
}

// Delete 删除项目（软删 DB + 删 git 目录）。
func (s *Service) Delete(id uint) error {
	p, err := repo.GetProject(id)
	if err != nil {
		return err
	}
	// 防御：即使 DB 中的路径被篡改，也只允许删除 workspace 内的目录。
	if err := safepath.EnsureWithin(s.WorkspaceRoot, p.GitPath); err != nil {
		return fmt.Errorf("拒绝删除工作区外的目录: %w", err)
	}
	if err := repo.DeleteProject(id); err != nil {
		return err
	}
	if err := os.RemoveAll(p.GitPath); err != nil {
		return fmt.Errorf("删除 git 目录 %s 失败: %w", p.GitPath, err)
	}
	return nil
}
