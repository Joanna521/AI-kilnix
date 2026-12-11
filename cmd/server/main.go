// Command server 启动 Kilnix Web 服务。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kilnix/kilnix/internal/api"
	"github.com/kilnix/kilnix/internal/auth"
	appconfig "github.com/kilnix/kilnix/internal/config"
	"github.com/kilnix/kilnix/internal/harness"
	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/service/debugger"
	"github.com/kilnix/kilnix/internal/service/generator"
	"github.com/kilnix/kilnix/internal/service/packager"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
	"github.com/kilnix/kilnix/internal/service/runner"
	"github.com/kilnix/kilnix/internal/service/system"
)

func main() {
	var (
		configPath string
		dbPath     string
		addr       string
		workspace  string
		webDir     string
		debug      bool
	)
	flag.StringVar(&configPath, "config", "./config.yaml", "项目配置文件路径")
	flag.StringVar(&dbPath, "db", "./data/kilnix.db", "SQLite 文件路径")
	// 默认使用 9000，把 8080 留给生成项目的后端服务
	flag.StringVar(&addr, "addr", ":9000", "监听地址")
	flag.StringVar(&workspace, "workspace", "./workspace", "项目 Git 仓库根目录")
	flag.StringVar(&webDir, "web", "./web/dist", "前端构建产物目录")
	flag.BoolVar(&debug, "debug", false, "开启 GORM 调试日志")
	flag.Parse()

	// 配置文件提供默认值，命令行参数可覆盖
	appCfg, err := appconfig.Load(configPath)
	if err != nil {
		log.Fatalf("读取配置文件失败: %v", err)
	}
	setFlags := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })
	if !setFlags["db"] && appCfg.DB != "" {
		dbPath = appCfg.DB
	}
	if !setFlags["addr"] && appCfg.Addr != "" {
		addr = appCfg.Addr
	}
	if !setFlags["workspace"] && appCfg.Workspace != "" {
		workspace = appCfg.Workspace
	}
	if !setFlags["web"] && appCfg.Web != "" {
		webDir = appCfg.Web
	}
	fmt.Printf("   ✅ 配置文件: %s\n", configPath)

	fmt.Println("🔥 Kilnix Server 启动中...")

	// 1. 数据库
	if err := repo.Init(repo.Config{Path: dbPath, Debug: debug}); err != nil {
		log.Fatalf("数据库初始化失败: %v", err)
	}
	if err := repo.AutoMigrate(model.AllModels()...); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}
	fmt.Printf("   ✅ SQLite: %s\n", dbPath)

	// 2. 登录密钥与默认账号
	if err := auth.Init(filepath.Dir(dbPath)); err != nil {
		log.Fatalf("认证初始化失败: %v", err)
	}
	if err := auth.SeedUsers(); err != nil {
		log.Fatalf("初始化默认账号失败: %v", err)
	}
	fmt.Println("   ✅ 默认账号：admin / admin123（超管），user / user123（普通用户）")

	// 3. 系统服务（配置 + 系统升级）
	sys := system.New(system.Options{
		RepoRoot:   ".",
		DataDir:    filepath.Dir(dbPath),
		DBPath:     dbPath,
		Workspace:  workspace,
		WebDir:     webDir,
		Addr:       addr,
		ConfigPath: configPath,
		LLM:        appCfg.LLM,
	})

	// Harness trace 初始化（PostToolUse hook 基础设施）
	if terr := harness.InitTrace(filepath.Dir(dbPath)); terr != nil {
		log.Printf("[harness] trace init warn: %v (降级到 stderr)", terr)
	}

	// 4. LLM（可选，未配置自动 fallback 模板）
	cfg := sys.LLMConfig()
	var llmCli llm.Client
	var llmModelName string
	if cfg.Enabled {
		var err error
		llmCli, err = llm.NewOpenAIClient(cfg)
		if err != nil {
			log.Printf("   ⚠️ LLM 初始化失败，fallback 模板: %v", err)
		} else {
			llmModelName = cfg.Model
			fmt.Printf("   ✅ LLM: %s @ %s\n", cfg.Model, cfg.BaseURL)
		}
	} else {
		fmt.Println("   ⏳ LLM 未配置，使用模板生成（设置 DASHSCOPE_API_KEY 启用 AI）")
	}

	// 5. 服务层
	ps := projectsvc.New(workspace)
	gs := generator.New(ps, llmCli, llmModelName)
	rs := runner.New(listenPort(addr))
	pk := packager.New()
	dm := debugger.NewManager()

	// 6. 路由
	r := api.Router(ps, gs, rs, pk, sys, dm, api.RouterOpt{WebDir: webDir, CORSOrigin: appCfg.CORSOrigin})

	fmt.Printf("   ✅ Workspace: %s\n", workspace)
	if webDir != "" {
		fmt.Printf("   ✅ Web Frontend: %s\n", webDir)
	}
	fmt.Printf("   ✅ HTTP 监听: %s\n", addr)
	fmt.Println("🚀 Kilnix Server 已就绪，浏览器打开 http://localhost" + addr)

	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// WriteTimeout 设为 0：AI 演进是同步长请求，不能被固定写超时中断。
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务启动失败: %v", err)
		}
	}()

	<-ctx.Done()
	fmt.Println("\n🛑 收到退出信号，正在优雅关闭...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭超时: %v", err)
	}
	fmt.Println("👋 Kilnix Server 已退出")
}

// listenPort 从监听地址字符串中提取端口号。
// 支持 ":9000" / "localhost:9000" / "[::1]:9000" 等格式。
// 解析失败返回 0。
func listenPort(addr string) int {
	if _, port, err := net.SplitHostPort(addr); err == nil {
		if p, e := strconv.Atoi(port); e == nil && p > 0 {
			return p
		}
	}
	// 兜底：最后一个冒号后面的数字
	if idx := strings.LastIndex(addr, ":"); idx >= 0 {
		if p, err := strconv.Atoi(addr[idx+1:]); err == nil && p > 0 {
			return p
		}
	}
	return 0
}
