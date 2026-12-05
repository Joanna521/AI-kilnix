package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/gitops"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/service/generator"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// GeneratorHandler 演进相关 HTTP handler。
type GeneratorHandler struct {
	ProjectSvc   *projectsvc.Service
	GeneratorSvc *generator.Service
}

// NewGeneratorHandler 构造。
func NewGeneratorHandler(ps *projectsvc.Service, gs *generator.Service) *GeneratorHandler {
	return &GeneratorHandler{ProjectSvc: ps, GeneratorSvc: gs}
}

// Evolve 触发一次演进（新增或维护）
// POST /api/v1/projects/:id/evolve
// body: { "instruction": "...", "trigger_type": "maintain" }
func (h *GeneratorHandler) Evolve(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var body struct {
		Instruction string `json:"instruction" binding:"required"`
		TriggerType string `json:"trigger_type"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	evo, err := h.GeneratorSvc.Evolve(generator.EvolveRequest{
		ProjectID:   uint(id),
		Instruction: body.Instruction,
		TriggerType: body.TriggerType,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, evo)
}

// Stacks 返回所有可选技术栈的详细选型（含版本）
// GET /api/v1/stacks
func (h *GeneratorHandler) Stacks(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"stacks":    generator.AllStackDetails(),
		"frontends": generator.AllFrontendDetails(),
	})
}

// Suggest 根据用户想法和应用类型推荐项目名称与技术栈
// POST /api/v1/projects/suggest
// body: { "idea": "...", "app_type": "web|wechat|android|windows" }
func (h *GeneratorHandler) Suggest(c *gin.Context) {
	var body struct {
		Idea    string `json:"idea" binding:"required"`
		AppType string `json:"app_type"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	list, err := h.GeneratorSvc.Suggest(body.Idea, body.AppType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"suggestions": list})
}

// GenerateDesign 生成系统详细设计图（架构 / 模块 / 数据模型 / 时序）
// POST /api/v1/projects/:id/design
func (h *GeneratorHandler) GenerateDesign(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	design, err := h.GeneratorSvc.GenerateDesign(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, design)
}

// GetDesign 返回已生成的设计图缓存
// GET /api/v1/projects/:id/design
func (h *GeneratorHandler) GetDesign(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	design, err := h.GeneratorSvc.GetDesign(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"design": design})
}

// ListEvolutions 列出项目演进历史
// GET /api/v1/projects/:id/evolutions
func (h *GeneratorHandler) ListEvolutions(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	evos, err := repo.ListEvolutions(uint(id), 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, evos)
}

// GitLog 返回项目 Git log
// GET /api/v1/projects/:id/git/log
func (h *GeneratorHandler) GitLog(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	commits, err := gitops.Log(p.GitPath, 30)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, commits)
}

// GitDiff 返回两个 commit 之间的 diff
// GET /api/v1/projects/:id/git/diff?from=xxx&to=xxx
func (h *GeneratorHandler) GitDiff(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	diff, err := gitops.ShowDiff(p.GitPath, c.Query("from"), c.Query("to"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"diff": diff})
}
