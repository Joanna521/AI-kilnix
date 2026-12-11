package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/auth"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/safepath"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// ProjectHandler 项目相关 HTTP handler。
type ProjectHandler struct {
	Svc *projectsvc.Service
}

// NewProjectHandler 构造。
func NewProjectHandler(svc *projectsvc.Service) *ProjectHandler {
	return &ProjectHandler{Svc: svc}
}

// Create 创建项目
// POST /api/v1/projects
func (h *ProjectHandler) Create(c *gin.Context) {
	var body struct {
		Name        string           `json:"name" binding:"required,max=128"`
		Description string           `json:"description" binding:"max=512"`
		AppType     string           `json:"app_type"`
		TechStack   string           `json:"tech_stack"`
		Frontend    string           `json:"frontend"`
		UI          string           `json:"ui"`
		CustomTech  []model.TechItem `json:"custom_tech"`
		UserID      uint             `json:"user_id"`

		CreateRemote   bool   `json:"create_remote"`
		RemotePlatform string `json:"remote_platform"`
		RemoteOwner    string `json:"remote_owner"`
		RemotePrivate  bool   `json:"remote_private"`
		RemoteUsername string `json:"remote_username"`
		RemoteToken    string `json:"remote_token"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.UserID == 0 {
		body.UserID = 1
	}
	// 提前校验项目名，避免把非法路径当成服务器错误。
	if _, err := safepath.CleanProjectName(body.Name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	p, err := h.Svc.Create(projectsvc.CreateRequest{
		UserID:         body.UserID,
		Name:           body.Name,
		Description:    body.Description,
		AppType:        body.AppType,
		TechStack:      body.TechStack,
		Frontend:       body.Frontend,
		UI:             body.UI,
		CustomTech:     body.CustomTech,
		CreateRemote:   body.CreateRemote,
		RemotePlatform: body.RemotePlatform,
		RemoteOwner:    body.RemoteOwner,
		RemotePrivate:  body.RemotePrivate,
		RemoteUsername: body.RemoteUsername,
		RemoteToken:    body.RemoteToken,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, p)
}

// List 项目列表
// GET /api/v1/projects
// 超管返回全部；普通用户只返回自己的（不再依赖 query user_id，统一从 JWT 取）
func (h *ProjectHandler) List(c *gin.Context) {
	// 从 JWT 取当前用户（AuthRequired 中间件已注入）
	var userID uint
	var isAdmin bool
	if v, ok := c.Get("claims"); ok {
		if claims, ok := v.(*auth.Claims); ok {
			userID = claims.UserID
		isAdmin = claims.Role == model.RoleSuperAdmin
		}
	}
	// 超管绕过 user_id 过滤（返回全部）
	if isAdmin {
		userID = 0
	}
	list, err := h.Svc.List(userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// Get 项目详情
// GET /api/v1/projects/:id
func (h *ProjectHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	p, err := h.Svc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, p)
}

// Delete 删除项目
// DELETE /api/v1/projects/:id
func (h *ProjectHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	if err := h.Svc.Delete(uint(id)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}
