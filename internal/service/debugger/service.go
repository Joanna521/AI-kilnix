// Package debugger 负责以 delve 启动 Go 项目，并为前端提供 WebSocket ↔ dlv TCP 桥。
//
// dlv 的 JSON-RPC 协议帧格式为：
//
//	Content-Length: <n>\r\n
//	\r\n
//	<以 \r\n 结尾的 JSON>
//
// bridge.go 会同时从 WebSocket 帧（浏览器发的就是 JSON 对象）和 dlv TCP 读、写这种 framing。
package debugger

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

	"github.com/kilnix/kilnix/internal/model"
)

// Session 一个项目的 dlv 会话。
type Session struct {
	mu      sync.Mutex
	Cmd     *exec.Cmd
	DlvPort int
	AppPort int
	State   string // starting | listening | connected | halted | stopped | failed
	Err     string
	Started time.Time
	subs    map[chan json.RawMessage]struct{}
}

// Status 暴露给前端的状态对象。
type Status struct {
	ProjectID uint   `json:"project_id"`
	State     string `json:"state"`
	DlvPort   int    `json:"dlv_port"`
	AppPort   int    `json:"app_port"`
	URL       string `json:"url"`
	Error     string `json:"error,omitempty"`
}

// Manager 管理所有 dlv 会话。
type Manager struct {
	mu   sync.Mutex
	sess map[uint]*Session
}

func NewManager() *Manager {
	return &Manager{sess: make(map[uint]*Session)}
}

// Start 编译带 -gcflags 的目标二进制并用 dlv debug 启动。
// goDir: 项目 Go 根目录（含 go.mod）。
func (m *Manager) Start(p *model.Project, goDir string, appPort int) (*Session, error) {
	m.mu.Lock()
	if old, ok := m.sess[p.ID]; ok {
		if old.State != "stopped" && old.State != "failed" {
			m.mu.Unlock()
			return nil, fmt.Errorf("该项目已有调试会话，先停止再启动")
		}
	}
	m.mu.Unlock()

	dlvPort := pickPort(30000)
	sess := &Session{
		DlvPort: dlvPort,
		AppPort: appPort,
		State:   "starting",
		Started: time.Now(),
		subs:    make(map[chan json.RawMessage]struct{}),
	}

	cwd := goDir
	if cwd == "" {
		cwd = p.GitPath
	}

	target := "."
	if fileExists(filepath.Join(cwd, "cmd", "server", "main.go")) {
		target = "./cmd/server"
	} else if fileExists(filepath.Join(cwd, "cmd", "main", "main.go")) {
		target = "./cmd/main"
	}

	args := []string{
		"debug", target,
		"--headless",
		"--listen=127.0.0.1:" + strconv.Itoa(dlvPort),
		"--api-version=2",
		"--accept-multiclient",
		"--log",
		"--build-flags=-gcflags=all=-N -l",
	}
	cmd := exec.Command("dlv", args...)
	cmd.Dir = cwd
	sess.Cmd = cmd

	if err := cmd.Start(); err != nil {
		sess.State = "failed"
		sess.Err = err.Error()
		return nil, err
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		ln, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(dlvPort), 500*time.Millisecond)
		if err == nil {
			_ = ln.Close()
			sess.State = "listening"
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if sess.State != "listening" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		sess.State = "failed"
		sess.Err = "dlv 端口 30s 内未就绪"
		return nil, fmt.Errorf("dlv 端口未就绪")
	}

	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		if s, ok := m.sess[p.ID]; ok && s == sess {
			s.mu.Lock()
			s.State = "stopped"
			s.mu.Unlock()
			delete(m.sess, p.ID)
		}
		m.mu.Unlock()
	}()

	m.mu.Lock()
	m.sess[p.ID] = sess
	m.mu.Unlock()
	return sess, nil
}

// Stop 杀掉 dlv 会话。
func (m *Manager) Stop(id uint) error {
	m.mu.Lock()
	sess, ok := m.sess[id]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	delete(m.sess, id)
	m.mu.Unlock()

	sess.mu.Lock()
	sess.State = "stopped"
	sess.mu.Unlock()

	if sess.Cmd != nil && sess.Cmd.Process != nil {
		_ = sess.Cmd.Process.Kill()
		_ = sess.Cmd.Wait()
	}
	killLocalPort(sess.DlvPort)
	return nil
}

// Get 返回会话（可能为 nil）。
func (m *Manager) Get(id uint) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sess[id]
}

// snapshot 在持有 s.mu 的前提下复制会话状态，避免与写入方产生数据竞争。
func (s *Session) snapshot() (state, errMsg string, dlvPort, appPort int, started time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.State, s.Err, s.DlvPort, s.AppPort, s.Started
}

// StatusOf 组装 Status 对象。
func (m *Manager) StatusOf(id uint) Status {
	s := m.Get(id)
	if s == nil {
		return Status{ProjectID: id, State: "stopped"}
	}
	state, errMsg, dlvPort, appPort, _ := s.snapshot()
	return Status{
		ProjectID: id,
		State:     state,
		DlvPort:   dlvPort,
		AppPort:   appPort,
		URL:       fmt.Sprintf("/api/v1/projects/%d/debug/ws", id),
		Error:     errMsg,
	}
}

// ---------- 会话内的通知订阅 ----------

func (s *Session) Subscribe() chan json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan json.RawMessage, 16)
	s.subs[ch] = struct{}{}
	return ch
}

func (s *Session) Unsubscribe(ch chan json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subs, ch)
}

func (s *Session) Broadcast(event json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

// ---------- 辅助 ----------

func pickPort(start int) int {
	for port := start; port < start+200; port++ {
		ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			_ = ln.Close()
			return port
		}
	}
	return start
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func killLocalPort(port int) {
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
