// Package api HTTP 层：Gin 路由 + handler + 前端静态文件挂载。
package api

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kilnix/kilnix/internal/api/handlers"
	"github.com/kilnix/kilnix/internal/api/middleware"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/safepath"
	"github.com/kilnix/kilnix/internal/service/debugger"
	"github.com/kilnix/kilnix/internal/service/generator"
	"github.com/kilnix/kilnix/internal/service/packager"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
	"github.com/kilnix/kilnix/internal/service/runner"
	"github.com/kilnix/kilnix/internal/service/system"
)

const (
	serverVersion = "0.0.1"
	maxBodyBytes  = 2 << 20 // 2MB，API 请求体上限
)

// RouterOpt Router 的可选配置。
type RouterOpt struct {
	// WebDir 前端构建产物目录（相对或绝对），例如 ./web/dist
	// 设为空则使用内置欢迎页
	WebDir string
	// CORSOrigin 允许的跨域来源，空则使用 *
	CORSOrigin string
}

// Router 构建 Gin 引擎并挂载所有路由。
func Router(ps *projectsvc.Service, gs *generator.Service, rs *runner.Service, pk *packager.Service, sys *system.Service, dm *debugger.Manager, opt RouterOpt) *gin.Engine {
	r := gin.Default()
	_ = r.SetTrustedProxies(nil)

	// CORS：默认允许所有来源（本地单机工具）；可由 config.yaml 的 cors_origin 收紧。
	allowedOrigin := opt.CORSOrigin
	if allowedOrigin == "" {
		allowedOrigin = "*"
	}
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", allowedOrigin)
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization")
		c.Header("Vary", "Origin")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	// 限制请求体大小，避免恶意/误操作的大请求耗尽内存。
	r.Use(func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch:
			if c.Request.Body != nil {
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
			}
		}
		c.Next()
	})

	r.GET("/health", func(c *gin.Context) {
		healthy := repo.Healthy()
		status := http.StatusOK
		if !healthy {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{
			"status":   map[bool]string{true: "ok", false: "degraded"}[healthy],
			"database": healthy,
			"version":  serverVersion,
		})
	})

	v1 := r.Group("/api/v1")
	ah := handlers.NewAuthHandler()
	v1.POST("/auth/login", ah.Login) // 公开：登录
	sysh := handlers.NewSystemHandler(sys)
	// 公开：系统状态快照（未登录场景下的健康探测/登录页轮询，返回结构与受保护接口一致）
	v1.GET("/system/status", sysh.Status)

	// 以下接口需要登录
	api := v1.Group("")
	api.Use(middleware.AuthRequired())
	{
		api.GET("/auth/me", ah.Me)

		ph := handlers.NewProjectHandler(ps)
		api.POST("/projects", ph.Create)
		api.GET("/projects", ph.List)
		api.GET("/projects/:id", ph.Get)
		api.DELETE("/projects/:id", ph.Delete)

		gh := handlers.NewGeneratorHandler(ps, gs)
		api.GET("/stacks", gh.Stacks)             // 技术栈明细（含版本）
		api.POST("/projects/suggest", gh.Suggest) // AI 推荐项目名称与技术栈
		api.POST("/projects/:id/evolve", gh.Evolve)
		api.GET("/projects/:id/evolutions", gh.ListEvolutions)
		api.GET("/projects/:id/design", gh.GetDesign)       // 系统详细设计图（缓存）
		api.POST("/projects/:id/design", gh.GenerateDesign) // 生成系统详细设计图
		api.GET("/projects/:id/git/log", gh.GitLog)
		api.GET("/projects/:id/git/diff", gh.GitDiff)

		fh := handlers.NewFileHandler(ps)
		api.GET("/projects/:id/files", fh.Tree)  // 项目文件树 + 默认启动文件
		api.GET("/projects/:id/file", fh.Read)   // 读取单个文件
		api.PUT("/projects/:id/file", fh.Save)   // 保存单个文件
		api.GET("/projects/:id/pages", fh.Pages) // 可预览的功能页面

		rh := handlers.NewRunnerHandler(ps, rs)
		api.POST("/projects/:id/run", rh.Start)      // 启动项目
		api.POST("/projects/:id/stop", rh.Stop)      // 停止项目
		api.GET("/projects/:id/run", rh.Status)      // 运行状态与日志
		api.POST("/projects/:id/test", rh.Test)      // 运行测试 / 构建
		api.GET("/projects/:id/entries", rh.Entries) // 可选 Go 启动目标

		dh := handlers.NewDebugHandler(dm, rs)
		api.POST("/projects/:id/debug/start", dh.Start)  // 启动 dlv 调试
		api.POST("/projects/:id/debug/stop", dh.Stop)    // 停止调试
		api.GET("/projects/:id/debug/status", dh.Status) // 调试会话状态
		api.GET("/projects/:id/debug/ws", dh.WS)         // WebSocket ↔ dlv TCP 桥（JSON-RPC 透传）

		pkh := handlers.NewPackageHandler(ps, pk)
		api.POST("/projects/:id/package", pkh.Start)            // 开始打包
		api.GET("/projects/:id/package", pkh.Status)            // 打包状态与日志
		api.GET("/projects/:id/package/download", pkh.Download) // 下载打包产物

		gith := handlers.NewGitHandler(ps)
		api.GET("/git/credentials", gith.Credentials)    // 环境变量凭据探测（只返回布尔值）
		api.GET("/git/accounts", gith.Accounts)          // 环境变量中的 Git 账号信息
		api.GET("/git/repos", gith.ListRepos)            // 已配置账号下的仓库列表（导入时选择）
		api.GET("/git/overview", gith.Overview)          // 应用仓库目录与远端绑定状态
		api.POST("/git/token/test", gith.TestToken)      // 检测 Token 是否有效
		api.POST("/projects/import", gith.Import)        // 从 Gitee/GitHub 导入
		api.POST("/projects/import-all", gith.ImportAll) // 按平台批量导入全部仓库（同名略过）
		api.POST("/projects/:id/remotes", gith.AddRemote)
		api.GET("/projects/:id/remotes", gith.ListRemotes)
		api.POST("/projects/:id/push", gith.Push)          // 推送到远端
		api.POST("/projects/:id/sync-git", gith.SyncToGit) // 未绑定应用同步到 Git
		api.GET("/projects/:id/branch", gith.CurrentBranch)

		// 超管专属：系统配置 + 对话改源码
		api.GET("/system/model", sysh.ModelInfo) // 当前使用的模型（所有登录用户可见）

		super := api.Group("/system")
		super.Use(middleware.SuperAdminOnly())
		{
			super.GET("/config", sysh.GetConfig)
			super.PUT("/config", sysh.SaveConfig)
			super.POST("/restart", sysh.Restart)
			super.GET("/selfdev", sysh.SelfDevStatus)
			super.POST("/selfdev", sysh.SelfDevStart)
			super.GET("/self-files", sysh.SelfFiles)
			super.GET("/self-file", sysh.SelfRead)
			super.GET("/models", sysh.ListModels)           // 前端点"刷新模型列表"按钮时调用
			super.POST("/test-provider", sysh.TestProvider) // 前端点"测试连接"按钮时调用
		}
	}

	// --- 系统运行状态（首页应用卡片右上角状态徽标）---
	// 受保护的 /api 分组：与 /api/v1 共用同一套鉴权中间件（AuthRequired），
	// 同时兼容前端以 /api/system/status（不带 v1 前缀）方式调用。
	// /api/system/app-status 为首页卡片状态标识的首选路径（web/src/api/index.ts 的 getAppStatus），
	// /api/system/status 作为旧命名回退，两者返回结构完全一致。
	apiRoot := r.Group("/api")
	apiRoot.Use(middleware.AuthRequired())
	{
		apiRoot.GET("/system/app-status", sysh.GetAppStatus) // 应用运行状态：进程存活/端口监听/uptime/PID/版本/内存/协程数/内置服务可用性
		apiRoot.GET("/system/status", sysh.SystemStatus)     // 系统运行状态（旧命名，等价于 app-status）
	}

	// --- 前端静态文件（挂在所有 API 之后） ---
	if opt.WebDir != "" {
		if info, err := os.Stat(opt.WebDir); err == nil && info.IsDir() {
			distPath, _ := filepath.Abs(opt.WebDir)
			serve := staticHandler(distPath)
			r.NoRoute(serve)
			r.GET("/", serve)
		} else {
			welcomeRoute(r)
		}
	} else {
		welcomeRoute(r)
	}

	return r
}

// staticHandler 安全地提供前端静态文件：阻止 ../ 路径穿越，并为缺失的 API 返回 JSON 404。
func staticHandler(distPath string) gin.HandlerFunc {
	indexFile := filepath.Join(distPath, "index.html")
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		// 统一分隔符后再 Clean，兼容 Windows 下反斜杠路径。
		cleanPath := path.Clean("/" + strings.ReplaceAll(c.Request.URL.Path, "\\", "/"))
		rel := strings.TrimPrefix(cleanPath, "/")
		if rel != "" && rel != "." {
			full := filepath.Join(distPath, filepath.FromSlash(rel))
			if safepath.EnsureWithin(distPath, full) == nil {
				if info, err := os.Stat(full); err == nil && !info.IsDir() {
					c.File(full)
					return
				}
			}
			// 带扩展名的静态资源缺失时返回 404，避免把 JS/CSS 请求回退成 HTML。
			if path.Ext(rel) != "" {
				c.Status(http.StatusNotFound)
				return
			}
		}
		// 其他路径回退到 index.html（SPA 路由）；不缓存，确保系统升级后立即加载新资源。
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.Header("Pragma", "no-cache")
		c.File(indexFile)
	}
}

// welcomeRoute 无前端时的内置欢迎页（占位）。
func welcomeRoute(r *gin.Engine) {
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "Kilnix Server 已启动。\nAPI 文档: GET /health\n请先执行 npm run build in web/ 再重启 server。")
	})
}
