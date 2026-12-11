// Package runner 负责启动、停止、测试生成的项目。
package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kilnix/kilnix/internal/harness"
	"github.com/kilnix/kilnix/internal/model"
)

const (
	maxLogLines = 1000
	testTimeout = 180 * time.Second
)

// Status 项目运行状态。
type Status struct {
	ProjectID uint      `json:"project_id"`
	State     string    `json:"state"` // stopped | starting | running | failed
	URLs      []string  `json:"urls"`
	Logs      []string  `json:"logs"`
	Entry     string    `json:"entry"` // 当前启动的入口（Go 项目相对目录）
	StartedAt time.Time `json:"started_at"`
}

// TestResult 测试/构建结果。
type TestResult struct {
	OK     bool   `json:"ok"`
	Output string `json:"output"`
}

type run struct {
	state     string
	urls      []string
	logs      []string
	ports     []int
	entry     string
	startedAt time.Time
	cmds      []*exec.Cmd
}

// Service 管理每个项目的运行进程。
type Service struct {
	mu           sync.Mutex
	runs         map[uint]*run
	excludePorts map[int]bool // 这些端口已被 kilnix 本身占用，分配时自动跳过
}

// New 构造运行管理器。excludePorts 是需要排除的端口集合（通常是 kilnix 自身监听的端口）。
func New(excludePorts ...int) *Service {
	m := make(map[int]bool, len(excludePorts))
	for _, p := range excludePorts {
		m[p] = true
	}
	return &Service{runs: make(map[uint]*run), excludePorts: m}
}

// Start 启动项目（异步，返回当前状态）。entry 为可选的 Go 启动目标目录。
func (s *Service) Start(p *model.Project, entry string) Status {
	s.mu.Lock()
	if old := s.runs[p.ID]; old != nil && (old.state == "starting" || old.state == "running") {
		s.mu.Unlock()
		return s.Status(p.ID)
	}
	// 清理上一次失败/停止后可能残留的进程
	var oldCmds []*exec.Cmd
	var oldPorts []int
	if old := s.runs[p.ID]; old != nil {
		oldCmds = append([]*exec.Cmd(nil), old.cmds...)
		oldPorts = append([]int(nil), old.ports...)
		old.cmds = nil
		old.state = "stopped"
	}
	r := &run{state: "starting", entry: entry, startedAt: time.Now()}
	s.runs[p.ID] = r
	s.mu.Unlock()

	for _, c := range oldCmds {
		killTree(c)
	}
	for _, port := range oldPorts {
		killPortListeners(port)
	}

	go s.launch(p, r, entry)
	return s.Status(p.ID)
}

// Stop 停止项目及其子进程。
func (s *Service) Stop(id uint) Status {
	s.mu.Lock()
	r := s.runs[id]
	if r == nil {
		s.mu.Unlock()
		return s.Status(id)
	}
	cmds := append([]*exec.Cmd(nil), r.cmds...)
	ports := append([]int(nil), r.ports...)
	r.state = "stopped"
	r.cmds = nil
	s.appendLogLocked(id, r, "⏹ 已停止")
	s.mu.Unlock()

	for _, c := range cmds {
		killTree(c)
	}
	// 兜底：清理仍占用运行端口的子进程（npm/vite 可能脱离父进程）
	for _, port := range ports {
		killPortListeners(port)
	}
	return s.Status(id)
}

// Status 返回当前运行状态（含最近日志）。
func (s *Service) Status(id uint) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[id]
	if r == nil {
		return Status{ProjectID: id, State: "stopped", URLs: []string{}, Logs: []string{}}
	}
	return Status{
		ProjectID: id,
		State:     r.state,
		URLs:      append([]string{}, r.urls...),
		Logs:      append([]string{}, r.logs...),
		Entry:     r.entry,
		StartedAt: r.startedAt,
	}
}

// GoEntry 可启动的 Go main 包。
type GoEntry struct {
	Dir     string `json:"dir"`
	Port    int    `json:"port"`
	HasHTTP bool   `json:"has_http"`
}

// Entries 返回项目可选的 Go 启动目标（仅适用于无独立前后端目录的 Go 项目）。
func (s *Service) Entries(p *model.Project) []GoEntry {
	root := p.GitPath
	if !fileExists(filepath.Join(root, "go.mod")) {
		return []GoEntry{}
	}
	goDir, javaDir, feDir := detectWebDirs(root)
	if goDir != "" || javaDir != "" || feDir != "" {
		return []GoEntry{}
	}
	return findGoEntries(root)
}

// 待执行的测试/构建命令。
type cmdJob struct {
	dir  string
	name string
	args []string
}

// Test 运行项目的测试或构建命令。
func (s *Service) Test(p *model.Project) TestResult {
	var jobs []cmdJob
	add := func(dir, name string, args ...string) {
		jobs = append(jobs, cmdJob{dir: dir, name: name, args: args})
	}

	root := p.GitPath
	backendDir := filepath.Join(root, "backend")
	frontendDir := filepath.Join(root, "frontend")

	if fileExists(filepath.Join(backendDir, "go.mod")) {
		add(backendDir, "go", "test", "./...")
	} else if fileExists(filepath.Join(backendDir, "pom.xml")) {
		add(backendDir, "mvn", "-q", "test")
	}
	if fileExists(filepath.Join(frontendDir, "package.json")) {
		addNodeScript(frontendDir, &jobs)
	}

	if len(jobs) == 0 {
		switch {
		case fileExists(filepath.Join(root, "go.mod")):
			add(root, "go", "test", "./...")
		case fileExists(filepath.Join(root, "package.json")):
			addNodeScript(root, &jobs)
		case fileExists(filepath.Join(root, "gradlew.bat")) || fileExists(filepath.Join(root, "gradlew")):
			script := "gradlew"
			if runtime.GOOS == "windows" {
				add(root, "cmd", "/c", "gradlew.bat", "test")
			} else {
				add(root, "sh", script, "test")
			}
		}
	}

	if len(jobs) == 0 {
		return TestResult{OK: false, Output: "未找到可执行的测试或构建命令（支持 Go / Maven / Node / Gradle 项目）"}
	}

	var sb strings.Builder
	ok := true
	for _, j := range jobs {
		sb.WriteString(fmt.Sprintf("$ %s %s  (%s)\n", j.name, strings.Join(j.args, " "), j.dir))
		ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
		cmd := exec.CommandContext(ctx, j.name, j.args...)
		cmd.Dir = j.dir
		out, err := cmd.CombinedOutput()
		sb.Write(out)
		if ctx.Err() == context.DeadlineExceeded {
			sb.WriteString("\n[超时] 命令执行超过 180s\n")
			ok = false
		} else if err != nil {
			sb.WriteString("\n" + err.Error() + "\n")
			ok = false
		}
		cancel()
		sb.WriteString("\n")
	}
	return TestResult{OK: ok, Output: sb.String()}
}

// ---------- 启动实现 ----------

func (s *Service) launch(p *model.Project, r *run, entry string) {
	switch p.AppType {
	case model.AppTypeWeb:
		s.launchWeb(p, r, entry)
	case model.AppTypeWindows:
		s.launchWindows(p, r)
	case model.AppTypeWechat:
		s.fail(p.ID, r, "微信小程序需要在微信开发者工具中打开项目目录运行："+p.GitPath)
	case model.AppTypeAndroid:
		s.fail(p.ID, r, "安卓项目需要 Android Studio 打开并运行（当前骨架未包含 gradlew）。")
	default:
		s.fail(p.ID, r, "暂不支持自动启动该应用类型")
	}
}

func (s *Service) launchWeb(p *model.Project, r *run, entry string) {
	root := p.GitPath
	backendGoDir, backendJavaDir, frontendDir := detectWebDirs(root)
	hasBackendGo := backendGoDir != ""
	hasBackendJava := backendJavaDir != ""
	hasFrontend := frontendDir != ""

	if !hasBackendGo && !hasBackendJava && !hasFrontend {
		// 兜底：项目根目录或子目录中的 Go 应用
		if fileExists(filepath.Join(root, "go.mod")) {
			entries := findGoEntries(root)
			if len(entries) == 0 {
				s.fail(p.ID, r, "未找到可运行的 main 包（项目可能只有库代码）")
				return
			}
			chosen, found := selectGoEntry(entries, entry)
			if !found {
				s.fail(p.ID, r, "指定的启动目标不存在："+entry)
				return
			}
			if !chosen.HasHTTP {
				s.fail(p.ID, r, "该 Go 项目未检测到 HTTP 服务，暂不支持网页预览")
				return
			}
			// 端口修正：源码里写的端口可能和 kilnix 撞了（比如硬写 :8080），这里强制替换
			chosen.Port = s.safePort(chosen.Port, 8080)
			dir := chosen.Dir
			target := "./" + dir
			runDir := root
			if dir == "." {
				target = "."
			} else if fileExists(filepath.Join(root, filepath.FromSlash(dir), "go.mod")) {
				// 子目录是独立模块，需要进入该目录运行
				runDir = filepath.Join(root, filepath.FromSlash(dir))
				target = "."
			}
			// 改写源码里的硬编码端口（比如 ListenAndServe(":8080")），防止代码根本不读 PORT 环境变量
			if modified := s.patchGoHardcodedPort(runDir, chosen.Port); len(modified) > 0 {
				s.log(p.ID, r, fmt.Sprintf("[runner] 📌 已将源码硬编码端口改写为 %d: %s", chosen.Port, strings.Join(modified, ", ")))
			}
			s.setEntry(p.ID, r, dir)
			s.log(p.ID, r, "[app] 启动 Go 服务（"+dir+"，go run "+target+"）...")
			if err := s.startCmdWithPort(p.ID, r, runDir, "[app] ", chosen.Port, "go", "run", target); err != nil {
				s.fail(p.ID, r, "启动失败: "+err.Error())
				return
			}
			s.addURL(p.ID, r, fmt.Sprintf("http://localhost:%d", chosen.Port))
			s.addPort(p.ID, r, chosen.Port)
			if waitPortReady(chosen.Port, 30) {
				s.setState(p.ID, r, "running")
			} else {
				s.log(p.ID, r, fmt.Sprintf("[app] ⚠️ 端口 %d 在 30s 内未就绪，状态保持 starting（应用可能监听在其它端口）", chosen.Port))
				s.setState(p.ID, r, "failed")
			}
			return
		}
		if fileExists(filepath.Join(root, "package.json")) {
			if err := s.ensureNodeModules(p.ID, r, root); err != nil {
				s.fail(p.ID, r, "依赖安装失败: "+err.Error())
				return
			}
			port := s.pickPort(5173)
			if err := s.startCmd(p.ID, r, root, "[app] ", "npm", "run", "dev", "--", "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--strictPort"); err != nil {
				s.fail(p.ID, r, "启动失败: "+err.Error())
				return
			}
			s.addURL(p.ID, r, fmt.Sprintf("http://localhost:%d", port))
			s.addPort(p.ID, r, port)
			if waitPortReady(port, 30) {
				s.setState(p.ID, r, "running")
			} else {
				s.log(p.ID, r, fmt.Sprintf("[app] ⚠️ 端口 %d 在 30s 内未就绪", port))
				s.setState(p.ID, r, "failed")
			}
			return
		}
		s.fail(p.ID, r, "未找到可运行工程：需要 backend/、server/、frontend/、client/ 等目录，或包含 main 包的 Go 项目")
		return
	}

	// 后端（Go / Java）
	backendPort := 0
	if hasBackendGo {
		runTarget := "."
		if dirExists(filepath.Join(backendGoDir, "cmd")) {
			runTarget = "./cmd"
		}
		backendPort = s.pickPort(8081) // 兜底，避免和 kilnix 自己的 8080 撞
		if entries := findGoEntries(backendGoDir); len(entries) > 0 {
			if chosen, ok := selectGoEntry(entries, ""); ok {
				backendPort = chosen.Port
			}
		}
		s.log(p.ID, r, "[backend] 启动 Go 服务（"+filepath.Base(backendGoDir)+"，go run "+runTarget+"，端口 "+strconv.Itoa(backendPort)+"）...")
		if err := s.startCmdWithPort(p.ID, r, backendGoDir, "[backend] ", backendPort, "go", "run", runTarget); err != nil {
			s.log(p.ID, r, "[backend] 启动失败: "+err.Error())
			backendPort = 0
		}
	} else if hasBackendJava {
		backendPort = s.pickPort(8081)
		s.log(p.ID, r, "[backend] 启动 Spring Boot（mvn spring-boot:run，端口 "+strconv.Itoa(backendPort)+"）...")
		if err := s.startCmdWithPort(p.ID, r, backendJavaDir, "[backend] ", backendPort, "mvn", "spring-boot:run"); err != nil {
			s.log(p.ID, r, "[backend] 启动失败: "+err.Error())
			backendPort = 0
		}
	}

	// 前端
	frontendPort := 0
	if hasFrontend {
		if err := s.ensureNodeModules(p.ID, r, frontendDir); err != nil {
			s.fail(p.ID, r, "前端依赖安装失败: "+err.Error())
			return
		}
		if !s.active(p.ID, r) {
			return
		}
		frontendPort = s.pickPort(5173)
		s.log(p.ID, r, fmt.Sprintf("[frontend] 启动 Vite 开发服务器（%s）:%d ...", filepath.Base(frontendDir), frontendPort))
		if err := s.startCmd(p.ID, r, frontendDir, "[frontend] ", "npm", "run", "dev", "--", "--host", "127.0.0.1", "--port", strconv.Itoa(frontendPort), "--strictPort"); err != nil {
			s.fail(p.ID, r, "前端启动失败: "+err.Error())
			return
		}
		s.addURL(p.ID, r, fmt.Sprintf("http://localhost:%d", frontendPort))
		s.addPort(p.ID, r, frontendPort)
	}

	if backendPort > 0 {
		s.addURL(p.ID, r, fmt.Sprintf("http://localhost:%d", backendPort))
		s.addPort(p.ID, r, backendPort)
	}

	// 等端口真起来了再标记 running
	go func() {
		timeout := 30 * time.Second
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			backendUp := backendPort == 0 || checkPort(backendPort)
			frontendUp := frontendPort == 0 || checkPort(frontendPort)
			if backendUp && frontendUp {
				s.setState(p.ID, r, "running")
				s.log(p.ID, r, "✅ 应用已启动")
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		s.setState(p.ID, r, "failed")
		s.log(p.ID, r, "⚠️ 应用启动超时（30s 内端口未就绪），可能监听在其它端口或启动失败")
	}()
}

func (s *Service) launchWindows(p *model.Project, r *run) {
	s.log(p.ID, r, "[app] 启动 Wails 开发模式（wails dev）...")
	if err := s.startCmd(p.ID, r, p.GitPath, "[app] ", "wails", "dev"); err != nil {
		s.fail(p.ID, r, "启动失败（需要先安装 wails CLI）: "+err.Error())
		return
	}
	s.addURL(p.ID, r, "http://localhost:34115")
	s.setState(p.ID, r, "running")
}

func (s *Service) ensureNodeModules(id uint, r *run, dir string) error {
	if dirExists(filepath.Join(dir, "node_modules")) {
		return nil
	}
	s.log(id, r, "[npm] 首次运行，安装前端依赖（npm install）...")
	cmd := exec.Command("npm", "install", "--no-audit", "--no-fund")
	cmd.Dir = dir
	w := newLineWriter(s, id, r, "[npm] ")
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}

func (s *Service) startCmd(id uint, r *run, dir, prefix, name string, args ...string) error {
	return s.startCmdWithPort(id, r, dir, prefix, 0, name, args...)
}

// startCmdWithPort 启动命令，并向子进程注入 PORT 环境变量（Go/Node/Python/Java 等都支持）。
// port <= 0 时不注入 PORT。
func (s *Service) startCmdWithPort(id uint, r *run, dir, prefix string, port int, name string, args ...string) error {
	// Harness PreToolUse guard: 拦截危险命令
	cmdText := name + " " + strings.Join(args, " ")
	if gerr := harness.CheckCommand(cmdText); gerr != nil {
		s.mu.Lock()
		s.appendLogLocked(id, r, "🚫 harness guard 拦截: "+gerr.Error())
		s.mu.Unlock()
		harness.Write(harness.TraceEntry{
			Agent: "runner", Action: "block", Target: fmt.Sprintf("project_%d", id),
			Status: "block", Detail: map[string]any{"command": cmdText, "reason": gerr.Error()},
		})
		return fmt.Errorf("harness guard: %w", gerr)
	}

	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	// 继承当前环境 + 注入 PORT
	cmd.Env = os.Environ()
	if port > 0 {
		cmd.Env = append(cmd.Env,
			fmt.Sprintf("PORT=%d", port),
			fmt.Sprintf("SERVER_PORT=%d", port),
		)
	}
	w := newLineWriter(s, id, r, prefix)
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		return err
	}
	s.mu.Lock()
	if s.runs[id] == r {
		r.cmds = append(r.cmds, cmd)
	}
	s.mu.Unlock()
	harness.Write(harness.TraceEntry{
		Agent: "runner", Action: "start", Target: fmt.Sprintf("project_%d", id),
		Status: "ok", Detail: map[string]any{"command": cmdText, "port": port},
	})
	go s.watch(id, r, cmd, prefix)
	return nil
}

// checkPort 检测指定端口是否有进程在监听。
func checkPort(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// waitPortReady 轮询端口直到就绪或超时（秒）。
func waitPortReady(port, timeoutSec int) bool {
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	for time.Now().Before(deadline) {
		if checkPort(port) {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

func (s *Service) watch(id uint, r *run, cmd *exec.Cmd, prefix string) {
	err := cmd.Wait()
	if err != nil {
		s.log(id, r, prefix+"进程退出: "+err.Error())
	} else {
		s.log(id, r, prefix+"进程已退出")
	}
	s.mu.Lock()
	if s.runs[id] == r && r.state == "running" {
		r.state = "failed"
	}
	s.mu.Unlock()
}

func (s *Service) fail(id uint, r *run, msg string) {
	s.appendLog(id, r, "❌ "+msg)
	s.mu.Lock()
	if s.runs[id] == r && r.state != "stopped" {
		r.state = "failed"
	}
	s.mu.Unlock()
}

func (s *Service) setState(id uint, r *run, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs[id] != r {
		return
	}
	if state == "running" && r.state != "starting" {
		return
	}
	r.state = state
}

func (s *Service) addURL(id uint, r *run, url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs[id] == r {
		r.urls = append(r.urls, url)
	}
}

func (s *Service) addPort(id uint, r *run, port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs[id] == r {
		r.ports = append(r.ports, port)
	}
}

func (s *Service) setEntry(id uint, r *run, entry string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs[id] == r {
		r.entry = entry
	}
}

// active 判断运行实例是否仍处于启动流程中。
func (s *Service) active(id uint, r *run) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[id] == r && r.state == "starting"
}

func (s *Service) log(id uint, r *run, line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLogLocked(id, r, line)
}

func (s *Service) appendLog(id uint, r *run, line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLogLocked(id, r, line)
}

func (s *Service) appendLogLocked(id uint, r *run, line string) {
	if s.runs[id] != r {
		return
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	r.logs = append(r.logs, line)
	if len(r.logs) > maxLogLines {
		r.logs = r.logs[len(r.logs)-maxLogLines:]
	}
}

// lineWriter 按行写入日志缓冲。
type lineWriter struct {
	s      *Service
	id     uint
	r      *run
	prefix string
	mu     sync.Mutex
	buf    bytes.Buffer
}

func newLineWriter(s *Service, id uint, r *run, prefix string) *lineWriter {
	return &lineWriter{s: s, id: id, r: r, prefix: prefix}
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		data := w.buf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := string(data[:idx])
		w.buf.Next(idx + 1)
		w.s.log(w.id, w.r, w.prefix+line)
	}
	return len(p), nil
}

// ---------- 工具函数 ----------

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// pickPort 从 start 开始，找一个未被监听且不在 excludePorts 里的空闲端口。
func (s *Service) pickPort(start int) int {
	for port := start; port < start+200; port++ {
		if s.excludePorts[port] {
			continue
		}
		if checkPort(port) {
			continue
		}
		ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			_ = ln.Close()
			return port
		}
	}
	return start
}

// safePort 确认 port 可用（三重检测）：
//  1) 不在 kilnix 的 excludePorts 里
//  2) 没有其他进程实际在监听（checkPort）
//  3) net.Listen 抢一下确认能绑定（race 兜底）
// 任一检测不通过就从 start 开始 pickPort 挑一个空闲端口。
func (s *Service) safePort(port, start int) int {
	if port <= 0 {
		return s.pickPort(start)
	}
	if s.excludePorts[port] {
		return s.pickPort(start)
	}
	if checkPort(port) {
		return s.pickPort(start)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return s.pickPort(start)
	}
	_ = ln.Close()
	return port
}

var (
	mainPackageRe = regexp.MustCompile(`(?m)^\s*package\s+main\b`)
	listenPortRe  = regexp.MustCompile(`:([0-9]{4,5})\b`)
)

var runnerSkipDirs = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true,
	"target": true, "vendor": true, ".idea": true, ".vscode": true,
	".kilnix": true, "__pycache__": true,
}

// detectWebDirs 识别前后端分离的项目目录。
// 支持 backend/server/api + frontend/web/client/ui，也支持根目录后端 + 子目录前端。
func detectWebDirs(root string) (goDir, javaDir, feDir string) {
	for _, name := range []string{"backend", "server", "api"} {
		d := filepath.Join(root, name)
		if fileExists(filepath.Join(d, "go.mod")) {
			goDir = d
			break
		}
	}
	if goDir == "" {
		for _, name := range []string{"backend", "server", "api"} {
			d := filepath.Join(root, name)
			if fileExists(filepath.Join(d, "pom.xml")) {
				javaDir = d
				break
			}
		}
	}
	for _, name := range []string{"frontend", "web", "client", "ui"} {
		d := filepath.Join(root, name)
		if fileExists(filepath.Join(d, "package.json")) {
			feDir = d
			break
		}
	}
	hasBackend := goDir != "" || javaDir != ""
	// 根目录是后端，前端在子目录
	if !hasBackend && feDir != "" && fileExists(filepath.Join(root, "go.mod")) {
		goDir = root
		hasBackend = true
	}
	// 后端在子目录，前端在根目录
	if hasBackend && feDir == "" && fileExists(filepath.Join(root, "package.json")) {
		feDir = root
	}
	return goDir, javaDir, feDir
}

// findGoEntries 扫描 Go 项目中所有可运行的 main 包，按优先级排序（HTTP 服务优先、层级更浅优先）。
func findGoEntries(root string) []GoEntry {
	type item struct {
		entry GoEntry
		depth int
	}
	var items []item
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && runnerSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "main.go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || !mainPackageRe.Match(data) {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return nil
		}
		dir := filepath.ToSlash(rel)
		if dir == "" {
			dir = "."
		}
		text := string(data)
		port := 0 // 未知，调用方用 safePort 兜底到 pickPort(8080)
		if m := listenPortRe.FindStringSubmatch(text); len(m) == 2 {
			if p, err := strconv.Atoi(m[1]); err == nil && p > 0 {
				port = p
			}
		}
		hasHTTP := strings.Contains(text, "ListenAndServe") ||
			strings.Contains(text, "http.Server") ||
			strings.Contains(text, ".Run(")
		items = append(items, item{
			entry: GoEntry{Dir: dir, Port: port, HasHTTP: hasHTTP},
			depth: strings.Count(dir, "/"),
		})
		return nil
	})
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].entry.HasHTTP != items[j].entry.HasHTTP {
			return items[i].entry.HasHTTP
		}
		if items[i].depth != items[j].depth {
			return items[i].depth < items[j].depth
		}
		return items[i].entry.Dir < items[j].entry.Dir
	})
	entries := make([]GoEntry, 0, len(items))
	for _, it := range items {
		entries = append(entries, it.entry)
	}
	return entries
}

// selectGoEntry 按用户指定目录选择入口；未指定时使用排序后的第一个。
func selectGoEntry(entries []GoEntry, wanted string) (GoEntry, bool) {
	if wanted != "" {
		for _, e := range entries {
			if e.Dir == wanted {
				return e, true
			}
		}
		return GoEntry{}, false
	}
	if len(entries) == 0 {
		return GoEntry{}, false
	}
	return entries[0], true
}

// killTree 结束进程及其子进程。
func killTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if runtime.GOOS == "windows" {
		_ = exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
		return
	}
	_ = cmd.Process.Kill()
}

// killPortListeners 结束占用指定端口的进程（用于清理脱离父进程的 npm/vite 子进程）。
func killPortListeners(port int) {
	if runtime.GOOS != "windows" {
		_ = exec.Command("sh", "-c", fmt.Sprintf("lsof -ti :%d | xargs -r kill -9", port)).Run()
		return
	}
	out, err := exec.Command("netstat", "-ano", "-p", "tcp").Output()
	if err != nil {
		return
	}
	suffix := ":" + strconv.Itoa(port)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[3] != "LISTENING" {
			continue
		}
		if !strings.HasSuffix(fields[1], suffix) {
			continue
		}
		pid, err := strconv.Atoi(fields[4])
		if err != nil || pid <= 0 {
			continue
		}
		_ = exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
	}
}

// addNodeScript 为 Node 项目追加测试或构建命令。
func addNodeScript(dir string, jobs *[]cmdJob) {
	if hasNpmScript(filepath.Join(dir, "package.json"), "test") {
		*jobs = append(*jobs, cmdJob{dir: dir, name: "npm", args: []string{"test", "--", "--run"}})
		return
	}
	*jobs = append(*jobs, cmdJob{dir: dir, name: "npm", args: []string{"run", "build"}})
}

func hasNpmScript(path, name string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	_, ok := pkg.Scripts[name]
	return ok
}

// patchGoHardcodedPort 扫描 dir 下所有 .go 文件，把 HTTP 监听相关的硬编码端口替换成 newPort。
// 返回被修改的相对路径列表；如果返回空说明没找到需要改写的地方。
// 匹配模式（常见写法）：
//   - ListenAndServe(":XXXX", ...)  /  http.ListenAndServe(":XXXX", ...)
//   - .Run(":XXXX")                 (gin.Engine.Run)
//   - Addr: ":XXXX"  /  Addr = ":XXXX"
//   - net.Listen("tcp", ":XXXX")
func (s *Service) patchGoHardcodedPort(dir string, newPort int) []string {
	portStr := strconv.Itoa(newPort)
	// 每个正则把源码中的硬编码端口替换成 newPort。
	// Go regexp 不支持 PCRE 条件语法 (?(?=...))...，只用 Go 兼容的特性。
	type rule struct {
		re   *regexp.Regexp
		repl string
	}
	rules := []rule{
		// 1. ListenAndServe(":XXXX" ...)  — 直接字面量
		{regexp.MustCompile(`((?:http\.)?ListenAndServe\s*\(\s*")(:)\d+(")`), "${1}:" + portStr + "${3}"},
		// 2. .Run(":XXXX")  (gin.Engine.Run)
		{regexp.MustCompile(`(\.Run\s*\(\s*")(:)\d+(")`), "${1}:" + portStr + "${3}"},
		// 3. net.Listen("tcp", ":XXXX")
		{regexp.MustCompile(`(net\.Listen\s*\(\s*"[^"]*"\s*,\s*")(:)\d+(")`), "${1}:" + portStr + "${3}"},
		// 4. Addr 字段/赋值 — Addr: ":XXXX" 或 Addr = ":XXXX"
		{regexp.MustCompile(`((?:\b|\.)Addr\s*[:=]\s*")(:)\d+(")`), "${1}:" + portStr + "${3}"},
		// 5. flag 默认值 — flag.String("name", "host:XXXX", ...)  /  flag.String("name", ":XXXX", ...)
		//    替换后保持 host 部分不变，只改端口号
		{regexp.MustCompile(`(flag\.\w+\s*\(\s*"[^"]+"\s*,\s*")([^":]*):(\d+)(")`), "${1}${2}:" + portStr + "${4}"},
		// 6. 变量声明 — addr := "host:XXXX"  /  defaultAddr = ":XXXX"
		{regexp.MustCompile(`(\b(?:addr|listenAddr|httpAddr|listen|host|url|port|defaultAddr)\w*\s*[:=]\s*")([^":]*):(\d+)(")`), "${1}${2}:" + portStr + "${4}"},
	}

	var modified []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && runnerSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		original := data
		for _, r := range rules {
			data = r.re.ReplaceAll(data, []byte(r.repl))
		}
		if !bytes.Equal(data, original) {
			if err := os.WriteFile(path, data, 0644); err == nil {
				rel, _ := filepath.Rel(dir, path)
				modified = append(modified, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	return modified
}
