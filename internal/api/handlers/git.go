package handlers

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/auth"
	"github.com/kilnix/kilnix/internal/gitops"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/service/project"
)

// GitHandler Git 导入 / 推送 / remote 管理。
type GitHandler struct {
	ProjectSvc *project.Service
}

// NewGitHandler 构造。
func NewGitHandler(ps *project.Service) *GitHandler {
	return &GitHandler{ProjectSvc: ps}
}

// Import 从远端 Git 仓库导入为 Project
// POST /api/v1/projects/import
// body: { "url": "...", "name": "...", "username": "...", "token": "...", "branch": "...", "user_id": 1 }
func (h *GitHandler) Import(c *gin.Context) {
	var body struct {
		URL      string `json:"url" binding:"required"`
		Name     string `json:"name"`
		Username string `json:"username"`
		Token    string `json:"token"`
		Branch   string `json:"branch"`
		UserID   uint   `json:"user_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.UserID == 0 {
		body.UserID = 1
	}
	p, err := h.ProjectSvc.ImportFromGit(project.ImportFromGitRequest{
		UserID:   body.UserID,
		Name:     body.Name,
		URL:      body.URL,
		Username: body.Username,
		Token:    body.Token,
		Branch:   body.Branch,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, p)
}

// ImportAll 按平台批量导入当前账号下的全部仓库，同名仓库自动略过。
// POST /api/v1/projects/import-all
// body: { "platform": "gitee", "user_id": 1 }
func (h *GitHandler) ImportAll(c *gin.Context) {
	var body struct {
		Platform string `json:"platform" binding:"required"`
		UserID   uint   `json:"user_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	userID := body.UserID
	if v, ok := c.Get("claims"); ok {
		if claims, ok := v.(*auth.Claims); ok && claims.UserID != 0 {
			userID = claims.UserID
		}
	}
	if userID == 0 {
		userID = 1
	}
	res, err := h.ProjectSvc.ImportAllFromGit(userID, body.Platform)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// parseID 解析路径中的项目 ID。
func parseID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, false
	}
	return uint(id), true
}

// AddRemote 给项目加 remote（或覆盖）
// POST /api/v1/projects/:id/remotes
func (h *GitHandler) AddRemote(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name" binding:"required"`
		URL  string `json:"url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p, err := h.ProjectSvc.Get(id)
	if err != nil {
		respondError(c, err)
		return
	}
	if err := gitops.AddRemote(p.GitPath, body.Name, body.URL); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ListRemotes 列出项目所有 remote
// GET /api/v1/projects/:id/remotes
func (h *GitHandler) ListRemotes(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	p, err := h.ProjectSvc.Get(id)
	if err != nil {
		respondError(c, err)
		return
	}
	remotes, err := gitops.ListRemotes(p.GitPath)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, remotes)
}

// Push 推送到远端
// POST /api/v1/projects/:id/push
// body: { "remote": "origin", "username": "...", "token": "..." }
// username / token 留空时自动回退到用户环境变量。
func (h *GitHandler) Push(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Remote   string `json:"remote"`
		Username string `json:"username"`
		Token    string `json:"token"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p, err := h.ProjectSvc.Get(id)
	if err != nil {
		respondError(c, err)
		return
	}
	if body.Remote == "" {
		body.Remote = "origin"
	}

	// 根据 remote URL 推断平台，再解析凭据
	platform := ""
	if remotes, err := gitops.ListRemotes(p.GitPath); err == nil {
		for _, r := range remotes {
			if r.Name == body.Remote && len(r.URLs) > 0 {
				platform = gitops.ProviderFromURL(r.URLs[0])
				break
			}
		}
	}
	cred := gitops.ResolveCredential(platform, body.Username, body.Token)
	if cred.Token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未找到凭据：请填写 Token 或配置 GITHUB_TOKEN 等环境变量"})
		return
	}
	if cred.Username == "" && platform == "gitee" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Gitee 需要用户名：请填写用户名或设置环境变量 GITEE_USERNAME"})
		return
	}

	if err := gitops.Push(p.GitPath, gitops.PushOptions{
		Remote:   body.Remote,
		Username: cred.Username,
		Token:    cred.Token,
	}); err != nil {
		respondError(c, err)
		return
	}
	// 刷新 LastCommitHash
	if newHash, _ := gitops.HeadCommitHash(p.GitPath); newHash != "" {
		p.LastCommitHash = newHash
		_ = repo.UpdateProject(p)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "commit": p.LastCommitHash, "credential_source": cred.Source})
}

// Credentials 返回各平台凭据是否已从环境变量读到（只返回布尔值）。
// GET /api/v1/git/credentials
func (h *GitHandler) Credentials(c *gin.Context) {
	c.JSON(http.StatusOK, gitops.CredentialStatus())
}

// Accounts 返回环境变量中的 Git 账号信息（账号名 + 是否配置凭据，不含 token）。
// GET /api/v1/git/accounts
func (h *GitHandler) Accounts(c *gin.Context) {
	c.JSON(http.StatusOK, gitops.AccountInfos())
}

// ListRepos 列出已配置凭据的平台下当前账号的仓库，供导入时选择。
// GET /api/v1/git/repos?platform=github&page=1&per_page=50
func (h *GitHandler) ListRepos(c *gin.Context) {
	platform := strings.ToLower(strings.TrimSpace(c.Query("platform")))
	if platform == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定平台（gitee / github / gitlab / gitcode）"})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "50"))
	res, err := gitops.ListRemoteRepos(platform, "", "", page, perPage)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// TestToken 检测 Git Token 是否有效。
// POST /api/v1/git/token/test
// body: { platform, username, token }，username/token 留空时使用环境变量。
func (h *GitHandler) TestToken(c *gin.Context) {
	var body struct {
		Platform string `json:"platform"`
		Username string `json:"username"`
		Token    string `json:"token"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(body.Platform) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定要检测的平台"})
		return
	}
	c.JSON(http.StatusOK, gitops.TestToken(body.Platform, body.Username, body.Token))
}

// ProjectGitInfo 应用与其 Git 仓库的绑定情况。
type ProjectGitInfo struct {
	ID             uint      `json:"id"`
	Name           string    `json:"name"`
	AppType        string    `json:"app_type"`
	GitPath        string    `json:"git_path"`
	Branch         string    `json:"branch"`
	Remote         string    `json:"remote"`
	RemoteURL      string    `json:"remote_url"`
	Bound          bool      `json:"bound"`
	LastCommitHash string    `json:"last_commit_hash"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Overview 汇总所有应用的仓库目录与远端绑定状态。
// GET /api/v1/git/overview
func (h *GitHandler) Overview(c *gin.Context) {
	userID := uint(1)
	if v, ok := c.Get("claims"); ok {
		if claims, ok := v.(*auth.Claims); ok && claims.UserID != 0 {
			userID = claims.UserID
		}
	}
	list, err := h.ProjectSvc.List(userID)
	if err != nil {
		respondError(c, err)
		return
	}

	items := make([]ProjectGitInfo, 0, len(list))
	for _, p := range list {
		gitPath := p.GitPath
		if abs, err := filepath.Abs(p.GitPath); err == nil {
			gitPath = abs
		}
		info := ProjectGitInfo{
			ID:             p.ID,
			Name:           p.Name,
			AppType:        p.AppType,
			GitPath:        gitPath,
			LastCommitHash: p.LastCommitHash,
			UpdatedAt:      p.UpdatedAt,
		}
		if branch, err := gitops.CurrentBranch(p.GitPath); err == nil {
			info.Branch = branch
		}
		if remotes, err := gitops.ListRemotes(p.GitPath); err == nil {
			for _, r := range remotes {
				if len(r.URLs) == 0 {
					continue
				}
				if r.Name == "origin" {
					info.Remote = r.Name
					info.RemoteURL = r.URLs[0]
					break
				}
				if info.Remote == "" {
					info.Remote = r.Name
					info.RemoteURL = r.URLs[0]
				}
			}
		}
		info.Bound = info.RemoteURL != ""
		items = append(items, info)
	}

	c.JSON(http.StatusOK, gin.H{"projects": items})
}

// SyncToGit 为项目创建或绑定远端仓库并推送。
// POST /api/v1/projects/:id/sync-git
// body: { platform, owner, private, remote_url, username, token }
func (h *GitHandler) SyncToGit(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Platform  string `json:"platform"`
		Owner     string `json:"owner"`
		Private   bool   `json:"private"`
		RemoteURL string `json:"remote_url"`
		Username  string `json:"username"`
		Token     string `json:"token"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := h.ProjectSvc.SyncToGit(id, project.SyncGitRequest{
		Platform:  body.Platform,
		Owner:     body.Owner,
		Private:   body.Private,
		RemoteURL: body.RemoteURL,
		Username:  body.Username,
		Token:     body.Token,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// CurrentBranch 返回当前分支
// GET /api/v1/projects/:id/branch
func (h *GitHandler) CurrentBranch(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	p, err := h.ProjectSvc.Get(id)
	if err != nil {
		respondError(c, err)
		return
	}
	branch, err := gitops.CurrentBranch(p.GitPath)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"branch": branch})
}
