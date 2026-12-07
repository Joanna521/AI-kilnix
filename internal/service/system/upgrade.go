package system

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const restartScript = `param(
  [int]$OldPid,
  [string]$Exe,
  [string]$WorkDir,
  [string]$Previous,
  [string]$Addr,
  [string]$DB,
  [string]$Workspace,
  [string]$Web,
  [string]$Config,
  [string]$HealthURL
)
$log = Join-Path $WorkDir 'data\upgrade\restart.log'
function Log($m) { Add-Content -Path $log -Value ("[" + (Get-Date -Format 'HH:mm:ss') + "] " + $m) }
try { Wait-Process -Id $OldPid -Timeout 20 -ErrorAction SilentlyContinue } catch {}
if (-not (Test-Path $Exe)) { Log "new exe missing"; exit 1 }
$serverArgs = @('-addr', $Addr, '-db', $DB, '-workspace', $Workspace, '-web', $Web, '-config', $Config)
Log ("starting " + $Exe)
Start-Process -FilePath $Exe -WorkingDirectory $WorkDir -ArgumentList $serverArgs -WindowStyle Hidden -RedirectStandardOutput (Join-Path $WorkDir 'data\upgrade\server.log') -RedirectStandardError (Join-Path $WorkDir 'data\upgrade\server.err.log')
$ok = $false
for ($i = 0; $i -lt 40; $i++) {
  Start-Sleep -Milliseconds 500
  try {
    $resp = Invoke-WebRequest -Uri $HealthURL -TimeoutSec 2 -UseBasicParsing
    if ($resp.StatusCode -eq 200) { $ok = $true; break }
  } catch {}
}
Log ("health ok=" + $ok)
if (-not $ok -and (Test-Path $Previous)) {
  Log "rollback to previous"
  Start-Process -FilePath $Previous -WorkingDirectory $WorkDir -ArgumentList $serverArgs -WindowStyle Hidden
}
`

const restartScriptSh = `#!/bin/sh
OLD=$1
EXE=$2
WORKDIR=$3
PREV=$4
ADDR=$5
DB=$6
WS=$7
WEB=$8
CONFIG=${9}
HEALTH=${10}
while kill -0 "$OLD" 2>/dev/null; do sleep 0.2; done
cd "$WORKDIR" || exit 1
"$EXE" -addr "$ADDR" -db "$DB" -workspace "$WS" -web "$WEB" -config "$CONFIG" &
ok=0
i=0
while [ $i -lt 40 ]; do
  sleep 0.5
  if command -v curl >/dev/null 2>&1; then
    if curl -fsS "$HEALTH" >/dev/null 2>&1; then ok=1; break; fi
  fi
  i=$((i+1))
done
if [ $ok -eq 0 ] && [ -x "$PREV" ]; then
  "$PREV" -addr "$ADDR" -db "$DB" -workspace "$WS" -web "$WEB" -config "$CONFIG" &
fi
`

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func (s *Service) healthURL() string {
	addr := s.opts.Addr
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr + "/health"
	}
	return "http://" + addr + "/health"
}

// buildServer 编译当前源码为新的服务端可执行文件。
func (s *Service) buildServer() (string, error) {
	outDir := filepath.Join(s.opts.DataDir, "upgrade")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	exe := filepath.Join(outDir, "kilnix-"+time.Now().Format("20060102-150405")+exeSuffix())
	cmd := exec.Command("go", "build", "-trimpath", "-o", exe, "./cmd/server")
	cmd.Dir = s.opts.RepoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, truncate(string(out), 3000))
	}
	return exe, nil
}

// Restart 编译并平滑重启：先启动守护脚本，等待当前进程退出后再拉起新版本。
func (s *Service) Restart() error {
	exe, err := s.buildServer()
	if err != nil {
		return fmt.Errorf("编译新版本失败: %w", err)
	}
	dir := filepath.Dir(exe)
	prev := filepath.Join(dir, "previous"+exeSuffix())
	if cur, err := os.Executable(); err == nil {
		_ = copyFile(cur, prev)
	}

	if runtime.GOOS == "windows" {
		script := filepath.Join(dir, "restart.ps1")
		if err := os.WriteFile(script, []byte(restartScript), 0o644); err != nil {
			return err
		}
		makeCmd := func() *exec.Cmd {
			c := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script,
				"-OldPid", strconv.Itoa(os.Getpid()),
				"-Exe", exe,
				"-WorkDir", s.opts.RepoRoot,
				"-Previous", prev,
				"-Addr", s.opts.Addr,
				"-DB", s.opts.DBPath,
				"-Workspace", s.opts.Workspace,
				"-Web", s.opts.WebDir,
				"-Config", s.opts.ConfigPath,
				"-HealthURL", s.healthURL(),
			)
			c.Dir = s.opts.RepoRoot
			return c
		}
		// 优先尝试脱离父进程 Job，避免父进程退出时守护脚本被回收
		cmd := makeCmd()
		cmd.SysProcAttr = procAttr(true)
		if err := cmd.Start(); err != nil {
			cmd = makeCmd()
			cmd.SysProcAttr = procAttr(false)
			if err := cmd.Start(); err != nil {
				return err
			}
		}
		go func() { _ = cmd.Wait() }()
	} else {
		script := filepath.Join(dir, "restart.sh")
		if err := os.WriteFile(script, []byte(restartScriptSh), 0o755); err != nil {
			return err
		}
		cmd := exec.Command("sh", script,
			strconv.Itoa(os.Getpid()), exe, s.opts.RepoRoot, prev,
			s.opts.Addr, s.opts.DBPath, s.opts.Workspace, s.opts.WebDir, s.opts.ConfigPath, s.healthURL())
		cmd.Dir = s.opts.RepoRoot
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
	}

	// 给 HTTP 响应留出时间后退出当前进程
	time.AfterFunc(800*time.Millisecond, func() { os.Exit(0) })
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
