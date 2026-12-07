package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kilnix/kilnix/internal/service/system"
)

// SystemHandler 超管系统配置与系统升级。
type SystemHandler struct {
	Svc *system.Service
}

// NewSystemHandler 构造。
func NewSystemHandler(svc *system.Service) *SystemHandler {
	return &SystemHandler{Svc: svc}
}

// ModelInfo 当前使用的模型（登录用户可见）
// GET /api/v1/system/model
func (h *SystemHandler) ModelInfo(c *gin.Context) {
	cfg := h.Svc.LLMConfig()
	c.JSON(http.StatusOK, gin.H{
		"model":    cfg.Model,
		"provider": cfg.Provider,
		"enabled":  cfg.Enabled,
	})
}

// GetConfig 读取系统配置
// GET /api/v1/system/config
func (h *SystemHandler) GetConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"config": h.Svc.PublicConfig()})
}

// SaveConfig 保存系统配置
// PUT /api/v1/system/config
func (h *SystemHandler) SaveConfig(c *gin.Context) {
	var body struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		Model    string `json:"model"`
		APIKey   string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	cfg := h.Svc.LoadConfig()
	if body.Provider != "" {
		cfg.Provider = body.Provider
	}
	if body.BaseURL != "" {
		cfg.BaseURL = body.BaseURL
	}
	if body.Model != "" {
		cfg.Model = body.Model
	}
	if body.APIKey != "" {
		cfg.APIKey = body.APIKey
	}
	if err := h.Svc.SaveConfig(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"config": h.Svc.PublicConfig()})
}

// Restart 编译并平滑重启系统
// POST /api/v1/system/restart
func (h *SystemHandler) Restart(c *gin.Context) {
	if err := h.Svc.Restart(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"restarting": true})
}

// SelfDevStart 对话式修改源码
// POST /api/v1/system/selfdev
func (h *SystemHandler) SelfDevStart(c *gin.Context) {
	var body struct {
		Instruction string   `json:"instruction" binding:"required"`
		History     []string `json:"history"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入修改需求"})
		return
	}
	st, err := h.Svc.StartSelfDev(body.Instruction, body.History)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, st)
}

// SelfDevStatus 查询源码修改任务状态
// GET /api/v1/system/selfdev
func (h *SystemHandler) SelfDevStatus(c *gin.Context) {
	c.JSON(http.StatusOK, h.Svc.SelfDevStatus())
}
