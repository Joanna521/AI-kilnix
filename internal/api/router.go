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
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/safepath"
	"github.com/kilnix/kilnix/internal/service/generator"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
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
}

// Router 构建 Gin 引擎并挂载所有路由。
func Router(ps *projectsvc.Service, gs *generator.Service, opt RouterOpt) *gin.Engine {
	r := gin.Default()
	_ = r.SetTrustedProxies(nil)

	// CORS：默认允许所有来源（本地单机工具）；可通过 KILNIX_CORS_ORIGIN 收紧。
	allowedOrigin := os.Getenv("KILNIX_CORS_ORIGIN")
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
	{
		ph := handlers.NewProjectHandler(ps)
		v1.POST("/projects", ph.Create)
		v1.GET("/projects", ph.List)
		v1.GET("/projects/:id", ph.Get)
		v1.DELETE("/projects/:id", ph.Delete)

		gh := handlers.NewGeneratorHandler(ps, gs)
		v1.GET("/stacks", gh.Stacks)             // 技术栈明细（含版本）
		v1.POST("/projects/suggest", gh.Suggest) // AI 推荐项目名称与技术栈
		v1.POST("/projects/:id/evolve", gh.Evolve)
		v1.GET("/projects/:id/evolutions", gh.ListEvolutions)
		v1.GET("/projects/:id/design", gh.GetDesign)       // 系统详细设计图（缓存）
		v1.POST("/projects/:id/design", gh.GenerateDesign) // 生成系统详细设计图
		v1.GET("/projects/:id/git/log", gh.GitLog)
		v1.GET("/projects/:id/git/diff", gh.GitDiff)

		gith := handlers.NewGitHandler(ps)
		v1.GET("/git/credentials", gith.Credentials) // 环境变量凭据探测（只返回布尔值）
		v1.POST("/projects/import", gith.Import)     // 从 Gitee/GitHub 导入
		v1.POST("/projects/:id/remotes", gith.AddRemote)
		v1.GET("/projects/:id/remotes", gith.ListRemotes)
		v1.POST("/projects/:id/push", gith.Push) // 推送到远端
		v1.GET("/projects/:id/branch", gith.CurrentBranch)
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
		c.File(indexFile)
	}
}

// welcomeRoute 无前端时的内置欢迎页（占位）。
func welcomeRoute(r *gin.Engine) {
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "Kilnix Server 已启动。\nAPI 文档: GET /health\n请先执行 npm run build in web/ 再重启 server。")
	})
}
