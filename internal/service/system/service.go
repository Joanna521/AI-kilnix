// Package system 提供超管配置、对话式源码修改与平滑重启升级。
package system

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	appconfig "github.com/kilnix/kilnix/internal/config"
	"github.com/kilnix/kilnix/internal/llm"
)

// Options 服务运行参数。
type Options struct {
	RepoRoot   string // Kilnix 源码根目录
	DataDir    string // 数据目录
	DBPath     string // SQLite 路径
	Workspace  string // 项目工作区
	WebDir     string // 前端构建产物目录
	Addr       string // HTTP 监听地址
	ConfigPath string // 配置文件路径
	Version    string // 版本号（为空时使用默认值）
	LLM        appconfig.LLM
}

// Config 系统配置（目前包含 LLM 设置）。
type Config struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
	APIKey   string `json:"api_key"`
}

// PublicConfig 返回给前端的配置（密钥脱敏）。
type PublicConfig struct {
	Provider  string `json:"provider"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasKey    bool   `json:"has_key"`
	KeyHint   string `json:"key_hint"`
	KeySource string `json:"key_source"` // config | env:DASHSCOPE_API_KEY | none
}

// Service 超管系统服务。
type Service struct {
	opts Options

	startedAt time.Time
	mu        sync.Mutex
	selfdev   *selfDevJob
}

// New 构造系统服务。
func New(opts Options) *Service {
	opts.RepoRoot = abs(opts.RepoRoot)
	opts.DataDir = abs(opts.DataDir)
	opts.WebDir = abs(opts.WebDir)
	return &Service{opts: opts, startedAt: time.Now()}
}

func abs(p string) string {
	if p == "" {
		return p
	}
	if out, err := filepath.Abs(p); err == nil {
		return out
	}
	return p
}

func (s *Service) configPath() string {
	return filepath.Join(s.opts.DataDir, "system_config.json")
}

// LoadConfig 合并 config.yaml 与系统配置覆盖文件。
func (s *Service) LoadConfig() Config {
	def := llm.DefaultConfig()
	base := s.opts.LLM
	if base.Provider != "" {
		def.Provider = base.Provider
	}
	if base.BaseURL != "" {
		def.BaseURL = base.BaseURL
	}
	if base.Model != "" {
		def.Model = base.Model
	}
	cfg := Config{Provider: def.Provider, BaseURL: def.BaseURL, Model: def.Model, APIKey: def.APIKey}
	data, err := os.ReadFile(s.configPath())
	if err != nil {
		return cfg
	}
	var saved Config
	if json.Unmarshal(data, &saved) != nil {
		return cfg
	}
	if saved.Provider != "" {
		cfg.Provider = saved.Provider
	}
	if saved.BaseURL != "" {
		cfg.BaseURL = saved.BaseURL
	}
	if saved.Model != "" {
		cfg.Model = saved.Model
	}
	if saved.APIKey != "" {
		cfg.APIKey = saved.APIKey
	}
	return cfg
}

// SaveConfig 持久化超管在界面上修改的配置。
func (s *Service) SaveConfig(cfg Config) error {
	if err := os.MkdirAll(s.opts.DataDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.configPath(), data, 0o600)
}

// PublicConfig 返回脱敏配置。
func (s *Service) PublicConfig() PublicConfig {
	cfg := s.LoadConfig()
	return PublicConfig{
		Provider:  cfg.Provider,
		BaseURL:   cfg.BaseURL,
		Model:     cfg.Model,
		HasKey:    cfg.APIKey != "",
		KeyHint:   maskKey(cfg.APIKey),
		KeySource: s.keySource(),
	}
}

// keySource 返回当前 API Key 的来源，便于前端展示。
func (s *Service) keySource() string {
	if data, err := os.ReadFile(s.configPath()); err == nil {
		var saved Config
		if json.Unmarshal(data, &saved) == nil && saved.APIKey != "" {
			return "config"
		}
	}
	if os.Getenv("DASHSCOPE_API_KEY") != "" {
		return "env:DASHSCOPE_API_KEY"
	}
	return "none"
}

// LLMConfig 生成当前生效的 LLM 配置。
// 合并顺序：llm.DefaultConfig() 作为基础 → config.yaml 的 opts.LLM 覆盖非零字段
func (s *Service) LLMConfig() llm.Config {
	// 以 DefaultConfig 为基础（模型默认上下文窗口、默认 max_tokens）
	out := llm.DefaultConfig()

	// config.yaml 显式写了的字段才覆盖（0 表示"用默认"）
	if s.opts.LLM.Provider != "" && s.opts.LLM.Provider != "auto" {
		out.Provider = s.opts.LLM.Provider
	}
	if s.opts.LLM.BaseURL != "" {
		out.BaseURL = s.opts.LLM.BaseURL
	}
	if s.opts.LLM.Model != "" {
		out.Model = s.opts.LLM.Model
	}
	if s.opts.LLM.MaxTokens > 0 {
		out.MaxTokens = s.opts.LLM.MaxTokens
	}
	if s.opts.LLM.Timeout > 0 {
		out.TimeoutSec = s.opts.LLM.Timeout
	}

	// 再用系统配置覆盖（如果有用户在前端改过 LLM 设置）
	cfg := s.LoadConfig()
	if cfg.APIKey != "" {
		out.APIKey = cfg.APIKey
	}
	if out.APIKey != "" || out.BaseURL != "" {
		out.Enabled = true
	}
	return out
}

// SystemStatus 返回运行时状态快照，供前端展示。
// 字段命名与前端首页应用卡片状态徽标（GET /api/system/status、GET /api/system/app-status）
// 以及 web/src/api/index.ts 中的 AppStatus 类型保持一致，
// 同时保留 uptime_sec / memory_kb / llm_ready / git_ready 等历史字段以兼容旧调用方。
type SystemStatus struct {
	Status         string          `json:"status"`         // running | degraded | stopped
	State          string          `json:"state"`          // status 的别名，兼容前端 state 字段
	Uptime         string          `json:"uptime"`         // 人类可读运行时长，如 "1d 02h 03m 04s"
	UptimeSec      int64           `json:"uptime_sec"`     // 运行秒数（兼容旧字段）
	UptimeSeconds  int64           `json:"uptime_seconds"` // 运行秒数
	PID            int             `json:"pid"`            // 进程 PID
	Port           int             `json:"port"`           // HTTP 监听端口
	PortListening  bool            `json:"port_listening"` // 监听端口是否可连通
	ListenAddr     string          `json:"listen_addr"`    // 配置的监听地址
	Goroutines     int             `json:"goroutines"`     // goroutine 数
	MemoryKB       uint64          `json:"memory_kb"`      // 当前进程 heap+stack KB（兼容旧字段）
	Memory         string          `json:"memory"`         // 人类可读内存占用
	MemoryMB       float64         `json:"memory_mb"`      // 内存占用（MB）
	Version        string          `json:"version"`        // 版本号
	GoVersion      string          `json:"go_version"`     // Go 运行时版本
	Projects       int             `json:"projects"`       // 已加载项目数
	ProjectCount   int             `json:"project_count"`  // 已加载项目数
	Services       map[string]bool `json:"services"`       // 内置服务可用性：runner/debugger/generator/listener
	StartedAt      string          `json:"started_at"`     // 启动时间（RFC3339）
	CheckedAt      string          `json:"checkedAt"`      // 本次检测时间（RFC3339）
	CheckedAtSnake string          `json:"checked_at"`     // 本次检测时间（下划线别名）
	Message        string          `json:"message"`        // 状态说明，便于前端悬浮提示
	LLMReady       bool            `json:"llm_ready"`      // LLM 是否已配置（兼容旧字段）
	GitReady       bool            `json:"git_ready"`      // git 命令是否可用（兼容旧字段）
}

// AppStatus 应用运行状态，与 SystemStatus 同构的类型别名，
// 便于 API 层（internal/api/handlers/system.go）与首页卡片状态标识按 AppStatus 命名引用。
type AppStatus = SystemStatus

// Status 返回当前系统状态快照。
// 聚合进程 PID、启动时间/运行时长、监听端口、版本、Go 版本、内存占用、
// 已加载项目数以及内置服务（runner/debugger/generator/listener）可用性。
func (s *Service) Status() SystemStatus {
	now := time.Now()
	checked := now.Format(time.RFC3339)

	if s == nil {
		return SystemStatus{
			Status:         "stopped",
			State:          "stopped",
			Uptime:         "0s",
			UptimeSec:      0,
			UptimeSeconds:  0,
			PID:            os.Getpid(),
			Port:           0,
			PortListening:  false,
			ListenAddr:     "",
			Goroutines:     runtime.NumGoroutine(),
			MemoryKB:       0,
			Memory:         "0 KB",
			MemoryMB:       0,
			Version:        defaultVersion,
			GoVersion:      runtime.Version(),
			Projects:       0,
			ProjectCount:   0,
			Services:       map[string]bool{},
			StartedAt:      "",
			CheckedAt:      checked,
			CheckedAtSnake: checked,
			Message:        "系统服务未初始化",
			LLMReady:       false,
			GitReady:       commandExists("git"),
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	pub := s.PublicConfig()

	memoryKB := (mem.HeapAlloc + mem.StackInuse) / 1024
	memoryMB := float64(memoryKB) / 1024

	uptimeSec := int64(now.Sub(s.startedAt).Seconds())
	if uptimeSec < 0 {
		uptimeSec = 0
	}

	services := s.builtinServices()
	projects := s.projectCount()

	port := portFromAddr(s.opts.Addr)
	listening := false
	if port > 0 {
		listening = portListening(hostFromAddr(s.opts.Addr), port)
	}
	services["listener"] = listening

	status := "running"
	message := "系统运行正常"
	switch {
	case !pub.HasKey:
		status = "degraded"
		message = "未配置模型 API Key，AI 源码生成能力不可用"
	case !services["runner"]:
		status = "degraded"
		message = "项目工作区不可写，应用运行能力受限"
	case !services["generator"]:
		status = "degraded"
		message = "源码生成服务未就绪"
	case port > 0 && !listening:
		status = "degraded"
		message = fmt.Sprintf("HTTP 端口 %d 未处于监听状态", port)
	}

	return SystemStatus{
		Status:         status,
		State:          status,
		Uptime:         formatUptimeText(uptimeSec),
		UptimeSec:      uptimeSec,
		UptimeSeconds:  uptimeSec,
		PID:            os.Getpid(),
		Port:           port,
		PortListening:  listening,
		ListenAddr:     strings.TrimSpace(s.opts.Addr),
		Goroutines:     runtime.NumGoroutine(),
		MemoryKB:       memoryKB,
		Memory:         formatMemoryText(memoryKB),
		MemoryMB:       memoryMB,
		Version:        s.version(),
		GoVersion:      runtime.Version(),
		Projects:       projects,
		ProjectCount:   projects,
		Services:       services,
		StartedAt:      s.startedAt.Format(time.RFC3339),
		CheckedAt:      checked,
		CheckedAtSnake: checked,
		Message:        message,
		LLMReady:       pub.HasKey,
		GitReady:       commandExists("git"),
	}
}

// GetSystemStatus 返回系统运行状态快照，是 Status 的语义化别名，
// 供 API 层（GET /api/system/status）与首页应用卡片状态徽标使用。
func (s *Service) GetSystemStatus() SystemStatus {
	return s.Status()
}

// GetAppStatus 返回应用运行状态快照，是 Status 的语义化别名，
// 供 API 层（GET /api/system/app-status）与首页应用卡片状态标识使用。
func (s *Service) GetAppStatus() SystemStatus {
	return s.Status()
}

// AppStatusOf 返回指定实例的运行状态快照。
// 当前进程内仅存在单实例，参数仅用于日志/扩展占位，行为与 Status 一致。
func (s *Service) AppStatusOf(instance string) SystemStatus {
	st := s.Status()
	if strings.TrimSpace(instance) != "" {
		if st.Message != "" {
			st.Message = fmt.Sprintf("[%s] %s", strings.TrimSpace(instance), st.Message)
		}
	}
	return st
}

// version 返回当前版本号，未显式配置时使用默认值。
func (s *Service) version() string {
	if s == nil {
		return defaultVersion
	}
	if v := strings.TrimSpace(s.opts.Version); v != "" {
		return v
	}
	return defaultVersion
}

// builtinServices 返回内置服务的可用性：
//   - runner：项目工作区存在且可写（可落地并运行生成的应用）
//   - debugger：存在可用的调试器命令（dlv / gdb / lldb）
//   - generator：LLM 已配置，可执行对话式源码生成
//
// listener 由 Status 在探测端口后写入，用于前端展示端口监听状态。
func (s *Service) builtinServices() map[string]bool {
	out := map[string]bool{
		"runner":    false,
		"debugger":  false,
		"generator": false,
		"listener":  false,
	}
	if s == nil {
		return out
	}
	out["runner"] = s.runnerReady()
	out["debugger"] = s.debuggerReady()
	out["generator"] = s.PublicConfig().HasKey
	return out
}

// runnerReady 判断项目工作区是否可写。
func (s *Service) runnerReady() bool {
	dir := s.opts.Workspace
	if dir == "" {
		dir = s.opts.DataDir
	}
	if dir == "" {
		return false
	}
	return dirWritable(dir)
}

// debuggerReady 判断是否存在可用的调试器。
func (s *Service) debuggerReady() bool {
	return commandExists("dlv") || commandExists("gdb") || commandExists("lldb")
}

// projectCount 统计已加载的项目数量（工作区下的项目目录数）。
func (s *Service) projectCount() int {
	if s == nil {
		return 0
	}
	if n := countProjectDirs(s.opts.Workspace); n > 0 {
		return n
	}
	if s.opts.DataDir != "" {
		if n := countProjectDirs(filepath.Join(s.opts.DataDir, "projects")); n > 0 {
			return n
		}
	}
	return 0
}

// projectDirSkip 统计项目目录时需要忽略的非项目目录。
var projectDirSkip = map[string]bool{
	"node_modules": true,
	"dist":         true,
	"build":        true,
	"out":          true,
	"vendor":       true,
	"tmp":          true,
	"cache":        true,
	"logs":         true,
}

// countProjectDirs 统计目录下的项目子目录数量。
func countProjectDirs(root string) int {
	if root == "" {
		return 0
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || projectDirSkip[name] {
			continue
		}
		n++
	}
	return n
}

// dirWritable 通过写入探测文件判断目录是否可写。
func dirWritable(dir string) bool {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return false
	}
	probe := filepath.Join(dir, fmt.Sprintf(".kilnix_probe_%d", time.Now().UnixNano()))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

// portFromAddr 从监听地址（":8080" / "127.0.0.1:8080" / "8080"）中解析端口号。
func portFromAddr(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	if _, port, err := net.SplitHostPort(addr); err == nil {
		addr = port
	}
	addr = strings.TrimPrefix(addr, ":")
	n, err := strconv.Atoi(addr)
	if err != nil || n <= 0 || n > 65535 {
		return 0
	}
	return n
}

// hostFromAddr 从监听地址中解析主机部分，通配地址统一回落到 127.0.0.1。
func hostFromAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "127.0.0.1"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	switch host {
	case "", "0.0.0.0", "*", "[::]", "::":
		return "127.0.0.1"
	}
	return host
}

// portListening 通过 TCP 拨号探测端口是否处于监听状态（300ms 超时，避免阻塞轮询）。
func portListening(host string, port int) bool {
	if port <= 0 {
		return false
	}
	if strings.TrimSpace(host) == "" {
		host = "127.0.0.1"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// formatUptimeText 将秒数格式化为 "1d 02h 03m 04s" 形式。
func formatUptimeText(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %02dh %02dm %02ds", d, h, m, s)
	case h > 0:
		return fmt.Sprintf("%dh %02dm %02ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm %02ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

// formatMemoryText 将 KB 格式化为人类可读的内存占用文本。
func formatMemoryText(kb uint64) string {
	switch {
	case kb >= 1024*1024:
		return fmt.Sprintf("%.2f GB", float64(kb)/1024/1024)
	case kb >= 1024:
		return fmt.Sprintf("%.2f MB", float64(kb)/1024)
	default:
		return fmt.Sprintf("%d KB", kb)
	}
}

// defaultVersion 未配置版本号时使用的默认值。
const defaultVersion = "0.0.1"

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func maskKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "****" + key[len(key)-4:]
}
