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
	"sort"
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

// ProviderConfig 系统配置里单个供应商项。
type ProviderConfig struct {
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	BaseURL  string   `json:"base_url"`
	Model    string   `json:"model"`
	Models   []string `json:"models"` // 手动维护的可用模型列表（管理员增删）
	APIKey   string   `json:"api_key,omitempty"` // 前端传入，加密存 DB
	Priority int      `json:"priority"`
	Main     bool     `json:"main"`
	Enabled  bool     `json:"enabled"`
}

// Config 系统配置（目前包含 LLM 设置）。
// Providers 是多供应商列表。老单字段保留用于输入兼容（后端自动迁移到 Providers）。
type Config struct {
	Providers []ProviderConfig `json:"providers"`
	// 老字段兼容（输入用，不持久化）
	Provider string `json:"provider,omitempty"`
	BaseURL  string `json:"base_url,omitempty"`
	Model    string `json:"model,omitempty"`
	APIKey   string `json:"api_key,omitempty"`
}

// PublicProvider 返回脱敏的单个供应商。
type PublicProvider struct {
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	BaseURL  string   `json:"base_url"`
	Model    string   `json:"model"`
	Models   []string `json:"models"`
	HasKey   bool     `json:"has_key"`
	KeyHint  string   `json:"key_hint"`
	Priority int      `json:"priority"`
	Main     bool     `json:"main"`
	Enabled  bool     `json:"enabled"`
}

// PublicConfig 返回给前端的配置（密钥脱敏）。
type PublicConfig struct {
	Providers []PublicProvider `json:"providers"`
	// === 旧字段兼容 ===
	Provider  string `json:"provider"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasKey    bool   `json:"has_key"`
	KeyHint   string `json:"key_hint"`
	KeySource string `json:"key_source"`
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

// RepoRoot 返回 kilnix 源码根目录。
func (s *Service) RepoRoot() string { return s.opts.RepoRoot }

func (s *Service) configPath() string {
	return filepath.Join(s.opts.DataDir, "system_config.json")
}

// LoadConfig 合并 config.yaml 与系统配置覆盖文件。
func (s *Service) LoadConfig() Config {
	cfg := Config{}

	// 1) 以 config.yaml 的 LLM.Providers 为基底
	base := s.opts.LLM
	if len(base.Providers) > 0 {
		for _, p := range base.Providers {
			enabled := true
			if p.Enabled != nil {
				enabled = *p.Enabled
			}
			cfg.Providers = append(cfg.Providers, ProviderConfig{
				Name:     p.Name,
				Provider: p.Provider,
				BaseURL:  p.BaseURL,
				Model:    p.Model,
				APIKey:   p.APIKey,
				Priority: p.Priority,
				Main:     p.Main,
				Enabled:  enabled,
			})
		}
	} else if base.Provider != "" {
		// 老 config.yaml 单字段兼容
		cfg.Providers = []ProviderConfig{{
			Name:     base.Provider,
			Provider: base.Provider,
			BaseURL:  base.BaseURL,
			Model:    base.Model,
			Priority: 1,
			Main:     true,
			Enabled:  true,
		}}
	}

	// 2) 系统覆盖文件（data/config.json）优先级更高
	data, err := os.ReadFile(s.configPath())
	if err == nil {
		var saved Config
		if json.Unmarshal(data, &saved) == nil {
			// 新格式（providers）→ 直接用
			if len(saved.Providers) > 0 {
				cfg.Providers = saved.Providers
			} else {
				// 老格式（单字段）→ 迁移
				migrated := fromSingle(saved)
				if migrated != nil {
					cfg.Providers = migrated
				}
			}
		}
	}

	// 3) 兜底：Providers 还是空，用环境变量 DASHSCOPE_API_KEY + DefaultConfig
	if len(cfg.Providers) == 0 {
		if key := os.Getenv("DASHSCOPE_API_KEY"); key != "" {
			cfg.Providers = []ProviderConfig{{
				Name:     "阿里 DashScope",
				Provider: "dashscope",
				BaseURL:  "https://dashscope.aliyuncs.com/compatible-mode/v1",
				Model:    "qwen4-35b-a3b",
				APIKey:   key,
				Priority: 1,
				Main:     true,
				Enabled:  true,
			}}
		}
	}

	// 4) 归一化：按 Priority 排序 + 补 Main
	sortProviders(cfg.Providers)
	ensureMain(cfg.Providers)

	// 4.5) 从 SQLite DB 解密 APIKey 回填（唯一可信源）
	// DB 里没存 → 留空（has_key=false），前端管理员需重新录入
	for i := range cfg.Providers {
		if ptxt, err := LoadProviderKey(cfg.Providers[i].Provider, s.opts.DataDir); err == nil && ptxt != "" {
			cfg.Providers[i].APIKey = ptxt
		}
	}

	// 5) 确保 Models 至少有默认值（兼容老数据无 models 字段）
	for i := range cfg.Providers {
		if len(cfg.Providers[i].Models) == 0 && cfg.Providers[i].Model != "" {
			cfg.Providers[i].Models = []string{cfg.Providers[i].Model}
		}
	}
	return cfg
}

// sortProviders 按 Priority 升序排列；相同 Priority 保持原顺序。
func sortProviders(ps []ProviderConfig) {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Priority < ps[j].Priority })
}

// ensureMain 保证至少有一个 Main。如果都没设，Priority 最小的变成 Main。
func ensureMain(ps []ProviderConfig) {
	if len(ps) == 0 {
		return
	}
	for _, p := range ps {
		if p.Main && p.Enabled {
			return
		}
	}
	// 找第一个 enabled 的，设 Main
	for i := range ps {
		if ps[i].Enabled {
			ps[i].Main = true
			return
		}
	}
	// 全禁用了 → 第一个强制 Main
	ps[0].Main = true
	ps[0].Enabled = true
}

func mainProvider(ps []ProviderConfig) *ProviderConfig {
	for i := range ps {
		if ps[i].Main && ps[i].Enabled {
			return &ps[i]
		}
	}
	for i := range ps {
		if ps[i].Enabled {
			return &ps[i]
		}
	}
	if len(ps) > 0 {
		return &ps[0]
	}
	return nil
}

// fromSingle 把老单字段迁移为 Providers。
func fromSingle(old Config) []ProviderConfig {
	if old.Provider == "" && old.BaseURL == "" && old.Model == "" {
		return nil
	}
	return []ProviderConfig{{
		Name:     appconfig.FirstNonEmpty(old.Provider, "default"),
		Provider: old.Provider,
		BaseURL:  old.BaseURL,
		Model:    old.Model,
		APIKey:   old.APIKey,
		Priority: 1,
		Main:     true,
		Enabled:  true,
	}}
}

// SaveConfig 持久化超管在界面上修改的配置。
func (s *Service) SaveConfig(cfg Config) error {
	// 只保存 Providers（老字段丢弃）
	if len(cfg.Providers) == 0 {
		if migrated := fromSingle(cfg); migrated != nil {
			cfg.Providers = migrated
		}
	}
	sortProviders(cfg.Providers)
	ensureMain(cfg.Providers)

	// 把 api_key 加密写进 SQLite DB；清空后再存 config.json（永不存明文）
	// 约定：空字符串 = 跳过（保留 DB 原有 key）；"__DELETE__" 开头 = 删除
	for i := range cfg.Providers {
		raw := strings.TrimSpace(cfg.Providers[i].APIKey)
		switch {
		case raw == "":
			// 用户没改 → 跳过，保留 DB 里原 key
		case strings.HasPrefix(raw, "__DELETE__"):
			// 显式删除
			_ = SaveProviderKey(cfg.Providers[i].Provider, "", s.opts.DataDir)
		default:
			if err := SaveProviderKey(cfg.Providers[i].Provider, raw, s.opts.DataDir); err != nil {
				return fmt.Errorf("保存 %s 的密钥失败: %w", cfg.Providers[i].Provider, err)
			}
		}
		cfg.Providers[i].APIKey = "" // 清空，永不进 config.json
	}

	cfg.Provider = ""
	cfg.BaseURL = ""
	cfg.Model = ""
	cfg.APIKey = ""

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
	out := PublicConfig{}
	for _, p := range cfg.Providers {
		models := append([]string(nil), p.Models...) // 拷贝
		if p.Model != "" && len(models) == 0 {
			models = []string{p.Model}
		}
		out.Providers = append(out.Providers, PublicProvider{
			Name:     p.Name,
			Provider: p.Provider,
			BaseURL:  p.BaseURL,
			Model:    p.Model,
			Models:   models,
			HasKey:   p.APIKey != "",
			KeyHint:  maskKey(p.APIKey),
			Priority: p.Priority,
			Main:     p.Main,
			Enabled:  p.Enabled,
		})
	}
	// 兼容老字段（给还没升级的前端用）
	if main := mainProvider(cfg.Providers); main != nil {
		out.Provider = main.Provider
		out.BaseURL = main.BaseURL
		out.Model = main.Model
		out.HasKey = main.APIKey != ""
		out.KeyHint = maskKey(main.APIKey)
		if main.APIKey != "" {
			out.KeySource = "sqlite"
		} else {
			out.KeySource = "none"
		}
	} else {
		out.KeySource = "none"
	}
	return out
}

// keySource 返回 "sqlite" 或 "none"（唯一可信源：SQLite 密文）。
// 保留函数签名避免 call 点编译失败。
func (s *Service) keySource() string {
	cfg := s.LoadConfig()
	for _, p := range cfg.Providers {
		if p.APIKey != "" {
			return "sqlite"
		}
	}
	return "none"
}

// LLMConfigs 返回按优先级排好序的候选配置列表。
// API Key 唯一从 SQLite DB 解密获取；不再回退 keyring/env。
func (s *Service) LLMConfigs() []llm.Config {
	cfg := s.LoadConfig()
	def := llm.DefaultConfig()
	var out []llm.Config
	for _, p := range cfg.Providers {
		if !p.Enabled {
			continue
		}
		c := def
		c.Provider = p.Provider
		c.BaseURL = p.BaseURL
		c.Model = p.Model
		// 唯一可信源：LoadConfig 已经从 DB 解密回填
		c.APIKey = p.APIKey
		if c.APIKey != "" {
			c.Enabled = true
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		out = append(out, def)
	}
	return out
}

// LLMConfig 返回当前主用的 LLM 配置（向后兼容老代码）。
func (s *Service) LLMConfig() llm.Config {
	if cs := s.LLMConfigs(); len(cs) > 0 {
		return cs[0]
	}
	return llm.DefaultConfig()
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
