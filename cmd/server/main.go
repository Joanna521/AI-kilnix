// Command server 启动 Kilnix Web 服务。
package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/kilnix/kilnix/internal/api"
	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/service/generator"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

func main() {
	var (
		dbPath    string
		addr      string
		workspace string
		webDir    string
		debug     bool
	)
	flag.StringVar(&dbPath, "db", "./data/kilnix.db", "SQLite 文件路径")
	flag.StringVar(&addr, "addr", ":8080", "监听地址")
	flag.StringVar(&workspace, "workspace", "./workspace", "项目 Git 仓库根目录")
	flag.StringVar(&webDir, "web", "./web/dist", "前端构建产物目录")
	flag.BoolVar(&debug, "debug", false, "开启 GORM 调试日志")
	flag.Parse()

	fmt.Println("🔥 Kilnix Server 启动中...")

	// 1. 数据库
	if err := repo.Init(repo.Config{Path: dbPath, Debug: debug}); err != nil {
		log.Fatalf("数据库初始化失败: %v", err)
	}
	if err := repo.AutoMigrate(model.AllModels()...); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}
	fmt.Printf("   ✅ SQLite: %s\n", dbPath)

	// 2. 默认用户
	if n, _ := repo.CountUsers(); n == 0 {
		if err := repo.CreateUser(&model.User{Username: "admin", Email: "admin@local"}); err != nil {
			log.Printf("   ⚠️ 创建默认用户失败: %v", err)
		} else {
			fmt.Println("   ✅ 默认用户 admin 已创建")
		}
	}

	// 3. LLM（可选，未配置自动 fallback 模板）
	cfg := llm.DefaultConfig()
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
		fmt.Println("   ⏳ LLM 未配置，使用模板生成（设置 KILNIX_LLM_API_KEY 启用 AI）")
	}

	// 4. 服务层
	ps := projectsvc.New(workspace)
	gs := generator.New(ps, llmCli, llmModelName)

	// 5. 路由
	r := api.Router(ps, gs, api.RouterOpt{WebDir: webDir})

	fmt.Printf("   ✅ Workspace: %s\n", workspace)
	if webDir != "" {
		fmt.Printf("   ✅ Web Frontend: %s\n", webDir)
	}
	fmt.Printf("   ✅ HTTP 监听: %s\n", addr)
	fmt.Println("🚀 Kilnix Server 已就绪，浏览器打开 http://localhost" + addr)

	if err := r.Run(addr); err != nil {
		log.Fatalf("HTTP 服务启动失败: %v", err)
	}
}
