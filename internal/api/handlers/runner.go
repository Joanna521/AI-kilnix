package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/model"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
	"github.com/kilnix/kilnix/internal/service/runner"
)

// RunnerHandler 项目启动 / 停止 / 测试。
type RunnerHandler struct {
	ProjectSvc *projectsvc.Service
	Runner     *runner.Service
}

// NewRunnerHandler 构造。
func NewRunnerHandler(ps *projectsvc.Service, rs *runner.Service) *RunnerHandler {
	return &RunnerHandler{ProjectSvc: ps, Runner: rs}
}

// Start 启动项目
// POST /api/v1/projects/:id/run
// body: { "entry": "outyet" } 可选，指定 Go 启动目标
func (h *RunnerHandler) Start(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	var body struct {
		Entry string `json:"entry"`
	}
	_ = c.ShouldBindJSON(&body)
	c.JSON(http.StatusOK, h.Runner.Start(p, body.Entry))
}

// Entries 列出可选的 Go 启动目标
// GET /api/v1/projects/:id/entries
func (h *RunnerHandler) Entries(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"entries": h.Runner.Entries(p)})
}

// Stop 停止项目
// POST /api/v1/projects/:id/stop
func (h *RunnerHandler) Stop(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, h.Runner.Stop(p.ID))
}

// Status 查询运行状态与日志
// GET /api/v1/projects/:id/run
func (h *RunnerHandler) Status(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, h.Runner.Status(p.ID))
}

// Test 运行测试 / 构建
// POST /api/v1/projects/:id/test
func (h *RunnerHandler) Test(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, h.Runner.Test(p))
}

func (h *RunnerHandler) project(c *gin.Context) (*model.Project, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return nil, false
	}
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return nil, false
	}
	return p, true
}
