package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/service/system"
)

// selfIgnoredDirs 系统源码文件树额外忽略的目录（在 ignoredDirs 基础上）。
var selfIgnoredDirs = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true,
	"target": true, ".idea": true, ".vscode": true, "__pycache__": true,
	".next": true, ".cache": true, "vendor": true,
	// kilnix 运行时产物
	"workspace": true, "data": true, "logs": true, "tmp": true,
}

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

// SaveConfig 保存系统配置（支持多供应商）。
// PUT /api/v1/system/config
//
// 请求体：
//   新格式: { providers: [{ name, provider, base_url, model, api_key?, priority, main, enabled }] }
//   老格式: { provider, base_url, model, api_key } （自动迁移为单个 provider）
func (h *SystemHandler) SaveConfig(c *gin.Context) {
	var body struct {
		Providers []system.ProviderConfig `json:"providers"`
		// 老字段兼容
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		Model    string `json:"model"`
		APIKey   string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cfg := system.Config{}
	if len(body.Providers) > 0 {
		// 新格式
		cfg.Providers = body.Providers
	} else {
		// 老格式 → 迁移为单个 Provider
		if body.Provider == "" && body.BaseURL == "" && body.Model == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请至少配置一个供应商"})
			return
		}
		cfg.Providers = []system.ProviderConfig{{
			Name:     firstNonEmpty(body.Provider, "default"),
			Provider: body.Provider,
			BaseURL:  body.BaseURL,
			Model:    body.Model,
			APIKey:   body.APIKey,
			Priority: 1,
			Main:     true,
			Enabled:  true,
		}}
	}

	if err := h.Svc.SaveConfig(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"config": h.Svc.PublicConfig()})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ListModels 用供应商给的 base_url + api_key 调 /v1/models，返回可用模型列表。
// GET /api/v1/system/models?base_url=xxx&api_key=yyy&provider=dashscope
// 只在用户需要"刷新模型列表"按钮时调用，不写盘。
func (h *SystemHandler) ListModels(c *gin.Context) {
	baseURL := strings.TrimRight(strings.TrimSpace(c.Query("base_url")), "/")
	apiKey := strings.TrimSpace(c.Query("api_key"))
	provider := strings.TrimSpace(c.Query("provider"))
	if baseURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 base_url"})
		return
	}

	// Ollama 本地免 key
	if apiKey == "" && provider != "ollama" && provider != "llama" && provider != "local" {
		// keyring fallback
		apiKey = llm.LookupAPIKey(provider, "")
	}

	// 组装完整 URL
	url := baseURL
	if strings.HasSuffix(url, "/v1") {
		url = url + "/models"
	} else if !strings.Contains(url, "/models") {
		url = url + "/v1/models"
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "请求模型列表失败: " + err.Error()})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("供应商返回 %d: %s", resp.StatusCode, string(body[:min(200, len(body))]))})
		return
	}

	// 解析 OpenAI 风格 { "data": [ {"id": "gpt-4o", ...} ] }
	var parsed struct {
		Object string `json:"object"`
		Data   []struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "供应商返回格式异常"})
		return
	}

	models := make([]string, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		if m.Object == "model" && m.ID != "" {
			models = append(models, m.ID)
		}
	}
	c.JSON(http.StatusOK, gin.H{"models": models})
}

// TestProvider 测试供应商连通性（打一条 /v1/chat/completions 空对话）。
// POST /api/v1/system/test-provider
func (h *SystemHandler) TestProvider(c *gin.Context) {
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
	if body.BaseURL == "" || body.Model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "base_url 和 model 必填"})
		return
	}
	if body.APIKey == "" {
		body.APIKey = llm.LookupAPIKey(body.Provider, "")
	}

	ok, latency, errMsg := llm.TestConnection(body.Provider, body.BaseURL, body.Model, body.APIKey)
	if ok {
		c.JSON(http.StatusOK, gin.H{"ok": true, "latency_ms": latency})
	} else {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": errMsg})
	}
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

// SelfFiles 返回 kilnix 自身源码的文件树（供系统升级页面左侧展示）。
// GET /api/v1/system/self-files
func (h *SystemHandler) SelfFiles(c *gin.Context) {
	root := h.Svc.RepoRoot()
	if root == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "源码根目录不可用"})
		return
	}
	files := make([]string, 0, 128)
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != root && selfIgnoredDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		// 只暴露源码 / 配置 / 前端资产（二进制 / 产物 / lock 文件跳过）
		name := info.Name()
		if skipSelfFile(name) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(files)
	c.JSON(http.StatusOK, gin.H{"files": files, "root": filepath.ToSlash(root)})
}

// SelfRead 读取 kilnix 自身源码的单个文件。
// GET /api/v1/system/self-file?path=xxx
func (h *SystemHandler) SelfRead(c *gin.Context) {
	root := h.Svc.RepoRoot()
	if root == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "源码根目录不可用"})
		return
	}
	rel := strings.TrimSpace(strings.ReplaceAll(c.Query("path"), "\\", "/"))
	if rel == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 path"})
		return
	}
	full, err := safePath(root, rel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	if info.Size() > 1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件超过 1MB"})
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !utf8.Valid(data) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "二进制文件不可查看"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"path":    filepath.ToSlash(filepath.Clean(rel)),
		"content": string(data),
		"size":    info.Size(),
	})
}

// skipSelfFile 过滤不该在文件树中出现的产物文件。
func skipSelfFile(name string) bool {
	switch {
	case strings.HasSuffix(name, ".exe"), strings.HasSuffix(name, ".dll"), strings.HasSuffix(name, ".so"), strings.HasSuffix(name, ".dylib"):
		return true
	case strings.HasSuffix(name, ".test"), strings.HasSuffix(name, "_test.go"):
		return false // 测试文件保留
	case strings.HasSuffix(name, ".sum"):
		return true // go.sum / package-lock / yarn.lock 等
	case name == "go.sum", name == "package-lock.json", name == "yarn.lock", name == "pnpm-lock.yaml":
		return true
	case strings.HasPrefix(name, ".DS_Store"), strings.HasPrefix(name, "Thumbs.db"):
		return true
	}
	return false
}
