package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, p)
}

// AddRemote 给项目加 remote（或覆盖）
// POST /api/v1/projects/:id/remotes
func (h *GitHandler) AddRemote(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var body struct {
		Name string `json:"name" binding:"required"`
		URL  string `json:"url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err := gitops.AddRemote(p.GitPath, body.Name, body.URL); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ListRemotes 列出项目所有 remote
// GET /api/v1/projects/:id/remotes
func (h *GitHandler) ListRemotes(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	remotes, err := gitops.ListRemotes(p.GitPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, remotes)
}

// Push 推送到远端
// POST /api/v1/projects/:id/push
// body: { "remote": "origin", "username": "...", "token": "..." }
// username / token 留空时自动回退到用户环境变量。
func (h *GitHandler) Push(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var body struct {
		Remote   string `json:"remote"`
		Username string `json:"username"`
		Token    string `json:"token"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "未找到凭据：请填写 Token 或配置 KILNIX_GIT_TOKEN 等环境变量"})
		return
	}
	if cred.Username == "" && platform == "gitee" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Gitee 需要用户名：请填写用户名或设置环境变量 KILNIX_GITEE_USERNAME"})
		return
	}

	if err := gitops.Push(p.GitPath, gitops.PushOptions{
		Remote:   body.Remote,
		Username: cred.Username,
		Token:    cred.Token,
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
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

// CurrentBranch 返回当前分支
// GET /api/v1/projects/:id/branch
func (h *GitHandler) CurrentBranch(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	branch, err := gitops.CurrentBranch(p.GitPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"branch": branch})
}
