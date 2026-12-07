package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/service/packager"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// PackageHandler 项目打包与下载。
type PackageHandler struct {
	ProjectSvc *projectsvc.Service
	Packager   *packager.Service
}

// NewPackageHandler 构造。
func NewPackageHandler(ps *projectsvc.Service, pk *packager.Service) *PackageHandler {
	return &PackageHandler{ProjectSvc: ps, Packager: pk}
}

// Start 开始打包
// POST /api/v1/projects/:id/package
func (h *PackageHandler) Start(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, h.Packager.Start(p))
}

// Status 查询打包状态
// GET /api/v1/projects/:id/package
func (h *PackageHandler) Status(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, h.Packager.Status(p.ID))
}

// Download 下载最新打包产物
// GET /api/v1/projects/:id/package/download
func (h *PackageHandler) Download(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	path, name, ok := h.Packager.Artifact(uint(id))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "暂无打包产物，请先打包"})
		return
	}
	c.FileAttachment(path, name)
}

func (h *PackageHandler) project(c *gin.Context) (*model.Project, bool) {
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
