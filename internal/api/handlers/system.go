package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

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

// Status 返回系统运行状态快照（供首页应用卡片右上角的状态徽标轮询）
// GET /api/system/status（兼容旧路径 GET /api/v1/system/status）
// 鉴权由所在路由分组的中间件统一处理，此处不重复校验，保持与其它受保护接口一致。
func (h *SystemHandler) Status(c *gin.Context) {
	h.renderAppStatus(c)
}

// SystemStatus 与 Status 等价，供路由以语义化名称注册。
// GET /api/system/status
func (h *SystemHandler) SystemStatus(c *gin.Context) {
	h.renderAppStatus(c)
}

// GetAppStatus 返回首页应用卡片所需的单实例运行状态。
// GET /api/system/app-status
// 前端 api.getAppStatus() 优先调用该路径，路由未注册时会自动回退 /api/system/status，
// 因此这里与 Status 共用同一套归一化与降级逻辑，保证两者返回结构完全一致。
func (h *SystemHandler) GetAppStatus(c *gin.Context) {
	h.renderAppStatus(c)
}

// renderAppStatus 统一渲染应用运行状态：
// 正常时返回归一化后的 SystemStatus，异常时降级为可用信息，避免前端轮询中断。
func (h *SystemHandler) renderAppStatus(c *gin.Context) {
	checkedAt := time.Now().Format(time.RFC3339)

	defer func() {
		if r := recover(); r != nil {
			c.JSON(http.StatusInternalServerError, fallbackStatus("stopped", checkedAt, "系统状态获取失败"))
		}
	}()

	if h.Svc == nil {
		c.JSON(http.StatusOK, fallbackStatus("stopped", checkedAt, "系统服务未初始化"))
		return
	}

	payload, err := normalizeSystemStatus(h.Svc.Status())
	if err != nil {
		// 状态接口尽量返回可用信息：异常时降级为 degraded，避免前端轮询中断
		c.JSON(http.StatusOK, fallbackStatus("degraded", checkedAt, err.Error()))
		return
	}
	c.JSON(http.StatusOK, payload)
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

// ---------------------------------------------------------------------------
// 系统状态归一化辅助函数
// ---------------------------------------------------------------------------

// fallbackStatus 构造降级状态响应，保证前端状态徽标始终能拿到完整字段。
func fallbackStatus(status, checkedAt, message string) gin.H {
	if status == "" {
		status = "degraded"
	}
	return gin.H{
		"status":         status,
		"state":          status,
		"uptime":         "0s",
		"uptime_seconds": 0,
		"pid":            0,
		"port":           0,
		"version":        "",
		"go_version":     runtime.Version(),
		"memory":         "0 MB",
		"memory_mb":      0,
		"goroutines":     runtime.NumGoroutine(),
		"projects":       0,
		"project_count":  0,
		"services":       defaultServices(false),
		"message":        message,
		"checkedAt":      checkedAt,
		"checked_at":     checkedAt,
	}
}

// normalizeSystemStatus 将 service 层的状态快照统一转换为前端约定的结构：
// {"status","state","uptime","uptime_seconds","pid","port","version","go_version",
//
//	"memory","memory_mb","goroutines","projects","project_count","services","started_at","checkedAt"}
//
// 通过 JSON 中转，兼容 service 层返回 map 或结构体两种形态。
func normalizeSystemStatus(src any) (gin.H, error) {
	if src == nil {
		return nil, errors.New("系统状态为空")
	}
	buf, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(buf, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}

	checkedAt := time.Now().Format(time.RFC3339)

	pid := pickInt(m, "pid", "PID", "process_id")
	port := pickInt(m, "port", "listen_port", "http_port")
	version := pickString(m, "version", "app_version")
	goVersion := pickString(m, "go_version", "goVersion", "goversion")
	uptimeSeconds := pickFloat(m, "uptime_seconds", "uptimeSeconds", "uptime_sec")
	startedAt := pickString(m, "started_at", "startedAt", "start_time", "startTime")
	uptime := pickString(m, "uptime", "uptime_text", "uptimeText")
	memory := pickString(m, "memory", "memory_text", "memoryText")
	memoryMB := pickFloat(m, "memory_mb", "memoryMB", "mem_mb")
	projects := pickInt(m, "projects", "project_count", "projectCount", "loaded_projects")
	goroutines := pickInt(m, "goroutines", "goroutine_count", "num_goroutine")
	message := pickString(m, "message", "error", "msg")

	if uptimeSeconds <= 0 && startedAt != "" {
		if text, sec := uptimeFromStartedAt(startedAt); sec > 0 {
			uptimeSeconds = sec
			if uptime == "" {
				uptime = text
			}
		}
	}
	if uptime == "" && uptimeSeconds > 0 {
		uptime = formatUptime(uptimeSeconds)
	}
	if uptime == "" {
		uptime = "0s"
	}
	// service 层未提供内存指标时，退化为当前进程的运行时占用，保证前端有值可展示
	if memoryMB <= 0 {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		memoryMB = float64(ms.Alloc) / 1024 / 1024
	}
	if memory == "" && memoryMB > 0 {
		memory = formatMemoryMB(memoryMB)
	}
	if memory == "" {
		memory = "0 MB"
	}
	if goroutines <= 0 {
		goroutines = runtime.NumGoroutine()
	}
	if goVersion == "" {
		goVersion = runtime.Version()
	}

	status := normalizeStatusText(pickString(m, "status", "state", "runtime_status"))
	if status == "" {
		if pid > 0 || port > 0 {
			status = "running"
		} else {
			status = "stopped"
		}
	}

	out := gin.H{
		"status":         status,
		"state":          status,
		"uptime":         uptime,
		"uptime_seconds": uptimeSeconds,
		"pid":            pid,
		"port":           port,
		"version":        version,
		"go_version":     goVersion,
		"memory":         memory,
		"memory_mb":      memoryMB,
		"goroutines":     goroutines,
		"projects":       projects,
		"project_count":  projects,
		"services":       normalizeServices(m["services"], status),
		"started_at":     startedAt,
		"checkedAt":      checkedAt,
		"checked_at":     checkedAt,
	}
	if message != "" {
		out["message"] = message
	}
	// 透传 service 层的扩展字段，避免前端拿不到新增指标
	for k, v := range m {
		if _, ok := out[k]; !ok {
			out[k] = v
		}
	}
	return out, nil
}

// defaultServices 内置服务可用性兜底值。
func defaultServices(available bool) gin.H {
	return gin.H{"runner": available, "debugger": available, "generator": available}
}

// normalizeServices 归一化 runner/debugger/generator 三个内置服务的可用性。
func normalizeServices(raw any, status string) gin.H {
	available := status == "running"
	names := []string{"runner", "debugger", "generator"}
	svc := gin.H{}

	switch t := raw.(type) {
	case map[string]any:
		for _, name := range names {
			if v, ok := t[name]; ok {
				svc[name] = toBool(v, available)
			} else {
				svc[name] = available
			}
		}
		for k, v := range t {
			if _, ok := svc[k]; !ok {
				svc[k] = toBool(v, available)
			}
		}
	case []any:
		// 兼容 services 为「已启用服务名列表」的形态
		enabled := map[string]bool{}
		for _, item := range t {
			if s, ok := item.(string); ok {
				enabled[strings.ToLower(strings.TrimSpace(s))] = true
			}
		}
		for _, name := range names {
			svc[name] = enabled[name]
		}
	default:
		for _, name := range names {
			svc[name] = available
		}
	}
	return svc
}

// normalizeStatusText 将各种状态写法统一为 running/degraded/stopped。
func normalizeStatusText(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "running", "run", "up", "ok", "healthy", "online", "active", "started":
		return "running"
	case "degraded", "warning", "warn", "partial", "unhealthy":
		return "degraded"
	case "stopped", "down", "offline", "error", "failed", "exit", "exited", "inactive":
		return "stopped"
	default:
		return strings.ToLower(strings.TrimSpace(s))
	}
}

func pickString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			if s := strings.TrimSpace(t); s != "" {
				return s
			}
		case float64:
			if t != 0 {
				return strconv.FormatFloat(t, 'f', -1, 64)
			}
		case bool:
			return strconv.FormatBool(t)
		}
	}
	return ""
}

func pickInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case float64:
			return int(t)
		case int:
			return t
		case int64:
			return int(t)
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
				return n
			}
		}
	}
	return 0
}

func pickFloat(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case float64:
			return t
		case int:
			return float64(t)
		case int64:
			return float64(t)
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(t), 64); err == nil {
				return f
			}
		}
	}
	return 0
}

func toBool(v any, def bool) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "true", "ok", "on", "enabled", "up", "running", "yes", "1":
			return true
		case "false", "off", "disabled", "down", "stopped", "no", "0":
			return false
		default:
			return def
		}
	case nil:
		return def
	default:
		return def
	}
}

// formatUptime 将秒数格式化为人类可读时长，如 3h12m5s。
func formatUptime(seconds float64) string {
	if seconds <= 0 {
		return "0s"
	}
	total := int64(seconds)
	d := total / 86400
	h := (total % 86400) / 3600
	mi := (total % 3600) / 60
	s := total % 60
	parts := make([]string, 0, 4)
	if d > 0 {
		parts = append(parts, strconv.FormatInt(d, 10)+"d")
	}
	if h > 0 {
		parts = append(parts, strconv.FormatInt(h, 10)+"h")
	}
	if mi > 0 {
		parts = append(parts, strconv.FormatInt(mi, 10)+"m")
	}
	parts = append(parts, strconv.FormatInt(s, 10)+"s")
	return strings.Join(parts, "")
}

// formatMemoryMB 将内存占用格式化为可读文本。
func formatMemoryMB(mb float64) string {
	if mb >= 1024 {
		return strconv.FormatFloat(mb/1024, 'f', 1, 64) + " GB"
	}
	return strconv.FormatFloat(mb, 'f', 1, 64) + " MB"
}

// uptimeFromStartedAt 依据启动时间推算运行时长。
func uptimeFromStartedAt(startedAt string) (string, float64) {
	if startedAt == "" {
		return "", 0
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, startedAt); err == nil {
			sec := time.Since(t).Seconds()
			if sec < 0 {
				sec = 0
			}
			return formatUptime(sec), sec
		}
	}
	return "", 0
}
