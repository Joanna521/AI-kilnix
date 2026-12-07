// Package packager 把生成的项目构建成可直接运行/分发的压缩包。
package packager

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kilnix/kilnix/internal/model"
)

//go:embed launcher.go.txt
var launcherSource string

// Status 打包状态。
type Status struct {
	ProjectID   uint      `json:"project_id"`
	State       string    `json:"state"` // idle | building | success | failed
	Logs        []string  `json:"logs"`
	Artifact    string    `json:"artifact"`
	Size        int64     `json:"size"`
	DownloadURL string    `json:"download_url"`
	StartedAt   time.Time `json:"started_at"`
}

type job struct {
	state        string
	logs         []string
	artifactPath string
	artifactName string
	size         int64
	startedAt    time.Time
}

// Service 管理打包任务。
type Service struct {
	mu   sync.Mutex
	jobs map[uint]*job
}

// New 构造打包服务。
func New() *Service {
	return &Service{jobs: make(map[uint]*job)}
}

// Start 开始打包（异步）。
func (s *Service) Start(p *model.Project) Status {
	s.mu.Lock()
	if old := s.jobs[p.ID]; old != nil && old.state == "building" {
		s.mu.Unlock()
		return s.Status(p.ID)
	}
	j := &job{state: "building", startedAt: time.Now()}
	s.jobs[p.ID] = j
	s.mu.Unlock()

	go s.build(p, j)
	return s.Status(p.ID)
}

// Status 查询打包状态。
func (s *Service) Status(id uint) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil {
		return Status{ProjectID: id, State: "idle", Logs: []string{}}
	}
	st := Status{
		ProjectID: id,
		State:     j.state,
		Logs:      append([]string{}, j.logs...),
		Artifact:  j.artifactName,
		Size:      j.size,
		StartedAt: j.startedAt,
	}
	if j.state == "success" && j.artifactPath != "" {
		st.DownloadURL = fmt.Sprintf("/api/v1/projects/%d/package/download", id)
	}
	return st
}

// Artifact 返回最新打包产物路径与文件名。
func (s *Service) Artifact(id uint) (string, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.artifactPath == "" {
		return "", "", false
	}
	if _, err := os.Stat(j.artifactPath); err != nil {
		return "", "", false
	}
	return j.artifactPath, j.artifactName, true
}

// ---------- 构建流程 ----------

func (s *Service) build(p *model.Project, j *job) {
	staging, err := os.MkdirTemp("", "kilnix-package-*")
	if err != nil {
		s.fail(p.ID, j, "创建临时目录失败: "+err.Error())
		return
	}
	defer os.RemoveAll(staging)

	switch p.AppType {
	case model.AppTypeWeb:
		s.buildWeb(p, j, staging)
	case model.AppTypeWindows:
		s.buildWindows(p, j, staging)
	case model.AppTypeWechat:
		s.buildWechat(p, j, staging)
	case model.AppTypeAndroid:
		s.buildAndroid(p, j, staging)
	default:
		s.fail(p.ID, j, "暂不支持该应用类型打包")
		return
	}

	if j.state == "building" {
		s.finish(p, j, staging)
	}
}

func (s *Service) buildWeb(p *model.Project, j *job, staging string) {
	root := p.GitPath
	backendDir := filepath.Join(root, "backend")
	frontendDir := filepath.Join(root, "frontend")
	hasGoBackend := fileExists(filepath.Join(backendDir, "go.mod"))
	hasJavaBackend := fileExists(filepath.Join(backendDir, "pom.xml"))
	hasFrontend := fileExists(filepath.Join(frontendDir, "package.json"))

	// 根目录就是可运行的 Go 应用
	if !hasGoBackend && !hasJavaBackend && !hasFrontend {
		if fileExists(filepath.Join(root, "main.go")) {
			s.packageRootGo(p, j, staging)
			return
		}
		if fileExists(filepath.Join(root, "go.mod")) {
			s.log(p.ID, j, "[source] 根目录未找到 main.go，改为打包源码...")
			if err := copyProject(root, staging); err != nil {
				s.fail(p.ID, j, "复制源码失败: "+err.Error())
				return
			}
			writeReadme(staging, sourceReadme(p.Name))
			return
		}
		if fileExists(filepath.Join(root, "package.json")) {
			s.packageRootNode(p, j, staging)
			return
		}
		s.fail(p.ID, j, "未找到可打包的工程（需要 backend/、frontend/ 或根目录 main.go/package.json）")
		return
	}

	backendCmd := ""
	if hasGoBackend {
		s.log(p.ID, j, "[backend] 编译 Go 后端...")
		binName := "backend" + exeSuffix()
		out := filepath.Join(staging, binName)
		entry := "./cmd"
		if !dirExists(filepath.Join(backendDir, "cmd")) {
			entry = "."
		}
		if err := s.execCmd(p.ID, j, backendDir, "[backend] ", "go", "build", "-trimpath", "-o", out, entry); err != nil {
			s.fail(p.ID, j, "后端编译失败: "+err.Error())
			return
		}
		if runtime.GOOS == "windows" {
			backendCmd = binName
		} else {
			backendCmd = "./" + binName
		}
	} else if hasJavaBackend {
		s.log(p.ID, j, "[backend] 打包 Java 后端（mvn package）...")
		if err := s.execCmd(p.ID, j, backendDir, "[backend] ", "mvn", "-q", "-DskipTests", "package"); err != nil {
			s.fail(p.ID, j, "后端打包失败: "+err.Error())
			return
		}
		jar, err := findJar(filepath.Join(backendDir, "target"))
		if err != nil {
			s.fail(p.ID, j, err.Error())
			return
		}
		if err := copyFile(jar, filepath.Join(staging, "backend.jar")); err != nil {
			s.fail(p.ID, j, "复制 jar 失败: "+err.Error())
			return
		}
		backendCmd = "java -jar backend.jar"
	}

	if hasFrontend {
		s.log(p.ID, j, "[frontend] 构建前端...")
		dist, err := s.buildFrontend(p.ID, j, frontendDir)
		if err != nil {
			s.fail(p.ID, j, "前端构建失败: "+err.Error())
			return
		}
		if err := copyDir(dist, filepath.Join(staging, "web")); err != nil {
			s.fail(p.ID, j, "复制前端产物失败: "+err.Error())
			return
		}
	}

	if hasFrontend {
		s.log(p.ID, j, "[launcher] 生成一键启动器...")
		launcherName := "app" + exeSuffix()
		if err := buildLauncher(filepath.Join(staging, launcherName)); err != nil {
			s.fail(p.ID, j, "启动器编译失败: "+err.Error())
			return
		}
		args := fmt.Sprintf("-web web -port 3000 -api http://127.0.0.1:8080")
		if backendCmd != "" {
			args += fmt.Sprintf(" -backend %q", backendCmd)
		}
		writeWebScripts(staging, launcherName, args)
		writeReadme(staging, webReadme(p.Name))
	} else if hasJavaBackend {
		// 只有 Java 后端：直接用 java -jar 启动
		writeJavaScripts(staging)
		writeReadme(staging, javaOnlyReadme(p.Name))
	} else {
		// 只有 Go 后端：直接运行二进制
		binName := "backend" + exeSuffix()
		writeBackendScripts(staging, binName)
		writeReadme(staging, backendOnlyReadme(p.Name))
	}
}

func (s *Service) packageRootGo(p *model.Project, j *job, staging string) {
	root := p.GitPath
	s.log(p.ID, j, "[app] 编译 Go 应用...")
	binName := "app" + exeSuffix()
	out := filepath.Join(staging, binName)
	if err := s.execCmd(p.ID, j, root, "[app] ", "go", "build", "-trimpath", "-o", out, "."); err != nil {
		s.fail(p.ID, j, "编译失败: "+err.Error())
		return
	}
	writeBackendScripts(staging, binName)
	writeReadme(staging, backendOnlyReadme(p.Name))
}

func (s *Service) packageRootNode(p *model.Project, j *job, staging string) {
	root := p.GitPath
	dist, err := s.buildFrontend(p.ID, j, root)
	if err != nil {
		s.fail(p.ID, j, "前端构建失败: "+err.Error())
		return
	}
	if err := copyDir(dist, filepath.Join(staging, "web")); err != nil {
		s.fail(p.ID, j, "复制前端产物失败: "+err.Error())
		return
	}
	launcherName := "app" + exeSuffix()
	if err := buildLauncher(filepath.Join(staging, launcherName)); err != nil {
		s.fail(p.ID, j, "启动器编译失败: "+err.Error())
		return
	}
	writeWebScripts(staging, launcherName, "-web web -port 3000")
	writeReadme(staging, webReadme(p.Name))
}

func (s *Service) buildWindows(p *model.Project, j *job, staging string) {
	if _, err := exec.LookPath("wails"); err != nil {
		s.fail(p.ID, j, "未检测到 wails CLI，请先安装：go install github.com/wailsapp/wails/v2/cmd/wails@latest")
		return
	}
	s.log(p.ID, j, "[app] 构建 Windows 桌面应用（wails build）...")
	if err := s.execCmd(p.ID, j, p.GitPath, "[app] ", "wails", "build"); err != nil {
		s.fail(p.ID, j, "wails 构建失败: "+err.Error())
		return
	}
	matches, _ := filepath.Glob(filepath.Join(p.GitPath, "build", "bin", "*.exe"))
	if len(matches) == 0 {
		s.fail(p.ID, j, "构建完成但未找到可执行文件（build/bin/*.exe）")
		return
	}
	for _, m := range matches {
		_ = copyFile(m, filepath.Join(staging, filepath.Base(m)))
	}
	writeReadme(staging, fmt.Sprintf(`%s - Windows 桌面应用

双击运行 %s 即可使用。
`, p.Name, filepath.Base(matches[0])))
}

func (s *Service) buildWechat(p *model.Project, j *job, staging string) {
	s.log(p.ID, j, "[source] 打包小程序源码（微信小程序需用开发者工具运行）...")
	if err := copyProject(p.GitPath, staging); err != nil {
		s.fail(p.ID, j, "复制源码失败: "+err.Error())
		return
	}
	writeReadme(staging, fmt.Sprintf(`%s - 微信小程序

运行方式：
1. 安装微信开发者工具
2. 导入本目录（appid 可在 project.config.json 中修改）
3. 点击「编译」即可在模拟器中预览、调试和上传
`, p.Name))
}

func (s *Service) buildAndroid(p *model.Project, j *job, staging string) {
	root := p.GitPath
	gradlew := filepath.Join(root, "gradlew.bat")
	if runtime.GOOS != "windows" {
		gradlew = filepath.Join(root, "gradlew")
	}
	if fileExists(gradlew) {
		s.log(p.ID, j, "[app] 构建 APK（gradlew assembleDebug）...")
		var err error
		if runtime.GOOS == "windows" {
			err = s.execCmd(p.ID, j, root, "[app] ", "cmd", "/c", "gradlew.bat", "assembleDebug")
		} else {
			err = s.execCmd(p.ID, j, root, "[app] ", "sh", "gradlew", "assembleDebug")
		}
		if err != nil {
			s.fail(p.ID, j, "APK 构建失败: "+err.Error())
			return
		}
		matches, _ := filepath.Glob(filepath.Join(root, "app", "build", "outputs", "apk", "debug", "*.apk"))
		if len(matches) == 0 {
			s.fail(p.ID, j, "构建完成但未找到 APK")
			return
		}
		for _, m := range matches {
			_ = copyFile(m, filepath.Join(staging, filepath.Base(m)))
		}
		writeReadme(staging, fmt.Sprintf(`%s - Android 应用

1. 将 APK 传到手机并安装
2. 打开应用即可使用
`, p.Name))
		return
	}
	// 没有 gradlew 时打包源码
	s.log(p.ID, j, "[source] 未找到 gradlew，改为打包源码...")
	if err := copyProject(root, staging); err != nil {
		s.fail(p.ID, j, "复制源码失败: "+err.Error())
		return
	}
	writeReadme(staging, fmt.Sprintf(`%s - Android 项目源码

1. 安装 Android Studio
2. 通过「Open」导入本目录
3. 等待 Gradle 同步后点击 Run 运行
`, p.Name))
}

// ---------- 公共步骤 ----------

func (s *Service) buildFrontend(id uint, j *job, dir string) (string, error) {
	if !dirExists(filepath.Join(dir, "node_modules")) {
		s.log(id, j, "[npm] 安装依赖（npm install）...")
		if err := s.execCmd(id, j, dir, "[npm] ", "npm", "install", "--no-audit", "--no-fund"); err != nil {
			return "", err
		}
	}
	s.log(id, j, "[frontend] 执行 npm run build ...")
	if err := s.execCmd(id, j, dir, "[frontend] ", "npm", "run", "build"); err != nil {
		return "", err
	}
	dist := filepath.Join(dir, "dist")
	if !dirExists(dist) {
		return "", fmt.Errorf("未找到构建产物 dist/")
	}
	return dist, nil
}

func (s *Service) finish(p *model.Project, j *job, staging string) {
	outDir := filepath.Join(p.GitPath, ".kilnix", "packages")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		s.fail(p.ID, j, "创建输出目录失败: "+err.Error())
		return
	}
	name := fmt.Sprintf("%s-%s.zip", safeName(p.Name), time.Now().Format("20060102-150405"))
	zipPath := filepath.Join(outDir, name)
	if err := zipDir(staging, zipPath); err != nil {
		s.fail(p.ID, j, "压缩失败: "+err.Error())
		return
	}
	info, err := os.Stat(zipPath)
	if err != nil {
		s.fail(p.ID, j, "读取压缩包失败: "+err.Error())
		return
	}
	s.mu.Lock()
	j.state = "success"
	j.artifactPath = zipPath
	j.artifactName = name
	j.size = info.Size()
	j.logs = append(j.logs, "✅ 打包完成："+name)
	s.mu.Unlock()
}

func (s *Service) execCmd(id uint, j *job, dir, prefix, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	w := &jobWriter{s: s, id: id, j: j, prefix: prefix}
	cmd.Stdout = w
	cmd.Stderr = w
	s.log(id, j, fmt.Sprintf("%s$ %s %s", prefix, name, strings.Join(args, " ")))
	err := cmd.Run()
	w.flush()
	return err
}

func (s *Service) log(id uint, j *job, line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLocked(id, j, line)
}

func (s *Service) appendLocked(id uint, j *job, line string) {
	if s.jobs[id] != j {
		return
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	j.logs = append(j.logs, line)
	if len(j.logs) > 1500 {
		j.logs = j.logs[len(j.logs)-1500:]
	}
}

func (s *Service) fail(id uint, j *job, msg string) {
	s.log(id, j, "❌ "+msg)
	s.mu.Lock()
	if s.jobs[id] == j {
		j.state = "failed"
	}
	s.mu.Unlock()
}

// ---------- 文件工具 ----------

type jobWriter struct {
	s      *Service
	id     uint
	j      *job
	prefix string
	mu     sync.Mutex
	buf    bytes.Buffer
}

func (w *jobWriter) Write(p []byte) (int, error) {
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
		w.s.log(w.id, w.j, w.prefix+line)
	}
	return len(p), nil
}

func (w *jobWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len() > 0 {
		w.s.log(w.id, w.j, w.prefix+w.buf.String())
		w.buf.Reset()
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func safeName(name string) string {
	replacer := strings.NewReplacer("<", "_", ">", "_", ":", "_", "\"", "_", "/", "_", "\\", "_", "|", "_", "?", "_", "*", "_")
	name = strings.TrimSpace(replacer.Replace(name))
	if name == "" {
		name = "app"
	}
	return name
}

func findJar(targetDir string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(targetDir, "*.jar"))
	for _, m := range matches {
		base := strings.ToLower(filepath.Base(m))
		if strings.Contains(base, "sources") || strings.Contains(base, "javadoc") {
			continue
		}
		return m, nil
	}
	return "", fmt.Errorf("未找到可运行的 jar 包（target/*.jar）")
}

// buildLauncher 编译一键启动器。
func buildLauncher(dest string) error {
	dir, err := os.MkdirTemp("", "kilnix-launcher-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(launcherSource), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module kilnix-launcher\n\ngo 1.22\n"), 0o644); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-trimpath", "-o", dest, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// copyProject 复制项目源码，跳过依赖、构建产物与 Git 目录。
func copyProject(src, dst string) error {
	skip := map[string]bool{
		".git": true, "node_modules": true, "dist": true, "build": true,
		"target": true, ".idea": true, ".vscode": true, "__pycache__": true,
		".kilnix": true,
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if path != src && info.IsDir() && skip[info.Name()] {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
}

// zipDir 把目录内容压缩成 zip（相对路径位于压缩包根目录）。
func zipDir(src, dest string) error {
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	defer zw.Close()

	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == src {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			_, err := zw.Create(rel + "/")
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = rel
		header.Method = zip.Deflate
		writer, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(writer, in)
		return err
	})
}

func writeWebScripts(dir, launcher, args string) {
	bat := fmt.Sprintf(`@echo off
chcp 65001 >nul
cd /d "%%~dp0"
%s %s
pause
`, launcher, args)
	_ = os.WriteFile(filepath.Join(dir, "run.bat"), []byte(bat), 0o644)

	sh := fmt.Sprintf(`#!/bin/sh
cd "$(dirname "$0")"
./%s %s
`, launcher, args)
	_ = os.WriteFile(filepath.Join(dir, "run.sh"), []byte(sh), 0o755)
}

func writeBackendScripts(dir, binName string) {
	bat := fmt.Sprintf(`@echo off
chcp 65001 >nul
cd /d "%%~dp0"
%s
pause
`, binName)
	_ = os.WriteFile(filepath.Join(dir, "run.bat"), []byte(bat), 0o644)

	sh := fmt.Sprintf(`#!/bin/sh
cd "$(dirname "$0")"
./%s
`, binName)
	_ = os.WriteFile(filepath.Join(dir, "run.sh"), []byte(sh), 0o755)
}

func writeJavaScripts(dir string) {
	bat := `@echo off
chcp 65001 >nul
cd /d "%~dp0"
java -jar backend.jar
pause
`
	_ = os.WriteFile(filepath.Join(dir, "run.bat"), []byte(bat), 0o644)

	sh := `#!/bin/sh
cd "$(dirname "$0")"
java -jar backend.jar
`
	_ = os.WriteFile(filepath.Join(dir, "run.sh"), []byte(sh), 0o755)
}

func writeReadme(dir, content string) {
	_ = os.WriteFile(filepath.Join(dir, "README.txt"), []byte(content), 0o644)
}

func webReadme(name string) string {
	return fmt.Sprintf(`%s - 使用说明

1. 解压本压缩包到任意目录
2. Windows 双击 run.bat；macOS/Linux 执行 sh run.sh
3. 浏览器打开 http://localhost:3000
4. 按 Ctrl+C 或关闭窗口即可停止

目录说明：
- web/        前端静态文件
- run.bat      Windows 一键启动
- run.sh       macOS/Linux 一键启动
- app          Kilnix 启动器（托管前端并转发接口请求）

注意：默认使用 8080 端口运行后端，如被占用请先关闭占用程序。
`, name)
}

func backendOnlyReadme(name string) string {
	return fmt.Sprintf(`%s - 使用说明

1. 解压本压缩包到任意目录
2. Windows 双击 run.bat；macOS/Linux 执行 sh run.sh
3. 浏览器打开 http://localhost:8080
4. 按 Ctrl+C 或关闭窗口即可停止
`, name)
}

func javaOnlyReadme(name string) string {
	return fmt.Sprintf(`%s - 使用说明

1. 解压本压缩包到任意目录（需要本机已安装 Java 17+）
2. Windows 双击 run.bat；macOS/Linux 执行 sh run.sh
3. 浏览器打开 http://localhost:8080
4. 按 Ctrl+C 或关闭窗口即可停止
`, name)
}

func sourceReadme(name string) string {
	return fmt.Sprintf(`%s - 项目源码

本项目未识别到可直接构建的入口，已打包完整源码。

开发方式：
1. 安装对应语言/框架的开发环境
2. 在项目目录中执行构建或运行命令
`, name)
}
