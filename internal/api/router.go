// Package api HTTP 层：Gin 路由 + handler + 前端静态文件挂载。
package api

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/api/handlers"
	"github.com/kilnix/kilnix/internal/service/generator"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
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

	// CORS
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	r.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })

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
			r.NoRoute(func(c *gin.Context) {
				// 尝试直接匹配文件
				f := filepath.Join(distPath, c.Request.URL.Path)
				if info, err := os.Stat(f); err == nil && !info.IsDir() {
					c.File(f)
					return
				}
				// 否则回退到 index.html（SPA 路由）
				c.File(filepath.Join(distPath, "index.html"))
			})
			r.GET("/", func(c *gin.Context) {
				c.File(filepath.Join(distPath, "index.html"))
			})
		} else {
			welcomeRoute(r)
		}
	} else {
		welcomeRoute(r)
	}

	return r
}

// welcomeRoute 无前端时的内置欢迎页（占位）。
func welcomeRoute(r *gin.Engine) {
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "Kilnix Server 已启动。\nAPI 文档: GET /health\n请先执行 npm run build in web/ 再重启 server。")
	})
}
