package handlers

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/service/debugger"
	"github.com/kilnix/kilnix/internal/service/runner"
)

// DebugHandler 处理项目调试（dlv 启动 + WebSocket 桥接）。
type DebugHandler struct {
	Manager *debugger.Manager
	Runner  *runner.Service
}

// NewDebugHandler 构造。
func NewDebugHandler(manager *debugger.Manager, r *runner.Service) *DebugHandler {
	return &DebugHandler{Manager: manager, Runner: r}
}

// Start 启动调试进程（dlv debug）并返回会话状态。
// POST /api/v1/projects/:id/debug/start
// body: { "entry": "cmd/server" }
func (h *DebugHandler) Start(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "非法项目 ID"})
		return
	}
	var body struct {
		Entry string `json:"entry"`
	}
	_ = c.ShouldBindJSON(&body)

	p, err := repo.GetProject(uint(id))
	if err != nil || p == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "项目不存在"})
		return
	}

	goDir, _, _ := detectGoDirs(p)
	if goDir == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "调试器当前仅支持 Go 项目（根目录或子目录需要 go.mod）"})
		return
	}

	// 先清掉可能残留的旧会话
	_ = h.Manager.Stop(uint(id))

	// 复用 runner 的端口检测逻辑（该项目的 HTTP 监听端口）
	appPort := 8080
	if entries := h.Runner.Entries(p); len(entries) > 0 {
		appPort = entries[0].Port
	}

	if _, err := h.Manager.Start(p, goDir, appPort); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, h.Manager.StatusOf(uint(id)))
}

// Stop 停止调试会话。
// POST /api/v1/projects/:id/debug/stop
func (h *DebugHandler) Stop(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	if err := h.Manager.Stop(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Status 返回当前调试会话状态（dlv 端口、运行状态、WS URL 等）。
// GET /api/v1/projects/:id/debug/status
func (h *DebugHandler) Status(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	c.JSON(http.StatusOK, h.Manager.StatusOf(uint(id)))
}

// WS 把前端 WebSocket 接到 dlv 的 TCP 端口（JSON-RPC 直接透传）。
// GET /api/v1/projects/:id/debug/ws
func (h *DebugHandler) WS(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	sess := h.Manager.Get(uint(id))
	if sess == nil {
		http.Error(c.Writer, "调试会话未启动", http.StatusNotFound)
		return
	}
	if err := debugger.Bridge(c.Writer, c.Request, sess); err != nil {
		http.Error(c.Writer, err.Error(), http.StatusInternalServerError)
	}
}

// detectGoDirs 按常见目录名快速定位项目里的 Go 根目录（含 go.mod）。
func detectGoDirs(p *model.Project) (goDir, javaDir, feDir string) {
	if p == nil || p.GitPath == "" {
		return "", "", ""
	}
	root := p.GitPath
	candidates := []string{
		root,
		filepath.Join(root, "backend"),
		filepath.Join(root, "server"),
		filepath.Join(root, "api"),
	}
	for _, d := range candidates {
		if goModExists(d) {
			goDir = d
			break
		}
	}
	if goDir == "" {
		return "", "", ""
	}
	// 顺便扫一下有没有前端目录
	for _, name := range []string{"frontend", "web", "client", "ui"} {
		d := filepath.Join(root, name)
		if packageJSONExists(d) {
			feDir = d
			break
		}
	}
	_ = javaDir
	return
}

func goModExists(p string) bool {
	_, err := os.Stat(filepath.Join(p, "go.mod"))
	return err == nil
}
func packageJSONExists(p string) bool {
	_, err := os.Stat(filepath.Join(p, "package.json"))
	return err == nil
}

// 未使用：保留以避免 "declared and not used" 编译错误
var _ = strings.TrimSpace
