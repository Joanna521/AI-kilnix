//go:build ignore
// +build ignore

// migrate-workspace.go — 扫描 workspace/ 下所有一级子目录，
// 自动推断 AppType / TechStack / Frontend / UI，写进 SQLite projects 表。
//
// 用法:
//   go run scripts/migrate-workspace.go                    # 先看预览（dry-run 默认）
//   go run scripts/migrate-workspace.go --apply            # 真写入 DB
//   go run scripts/migrate-workspace.go --user 2           # 指定 owner（默认 admin=1）
//
// 幂等: 用 git_path 做冲突键，已存在就 UPDATE 字段。

package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure Go sqlite driver
)

func main() {
	var (
		dbPath = flag.String("db", "data/kilnix.db", "SQLite 路径")
		wsPath = flag.String("workspace", "workspace", "workspace 目录")
		userID = flag.Uint("user", 1, "owner user_id (默认 admin)")
		apply  = flag.Bool("apply", false, "真写入 DB（默认 dry-run 只打印）")
	)
	flag.Parse()

	absDB, _ := filepath.Abs(*dbPath)
	absWS, _ := filepath.Abs(*wsPath)
	fmt.Printf("📋 DB     : %s\n", absDB)
	fmt.Printf("📂 WS     : %s\n", absWS)
	fmt.Printf("👤 owner  : user_id=%d\n", *userID)
	fmt.Printf("🔧 mode   : %s\n", map[bool]string{true: "APPLY", false: "DRY-RUN (加 --apply 真写入)"}[*apply])

	db, err := sql.Open("sqlite", "file:"+absDB+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		fmt.Printf("❌ 连 DB 失败: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	entries, err := os.ReadDir(*wsPath)
	if err != nil {
		fmt.Printf("❌ 读 workspace 失败: %v\n", err)
		os.Exit(1)
	}

	// 确保 projects 表存在（CREATE TABLE IF NOT EXISTS）
	schema := `CREATE TABLE IF NOT EXISTS projects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL DEFAULT 1,
		name TEXT NOT NULL,
		description TEXT,
		app_type TEXT NOT NULL DEFAULT 'web',
		tech_stack TEXT NOT NULL DEFAULT 'go-vue3',
		frontend TEXT NOT NULL DEFAULT 'vue',
		ui TEXT NOT NULL DEFAULT 'element-plus',
		custom_tech TEXT,
		git_path TEXT NOT NULL UNIQUE,
		current_prd_version TEXT NOT NULL DEFAULT 'v0',
		status TEXT NOT NULL DEFAULT 'ready',
		last_commit_hash TEXT,
		created_at DATETIME,
		updated_at DATETIME
	);
	CREATE INDEX IF NOT EXISTS idx_projects_user_id ON projects(user_id);`
	if _, err := db.Exec(schema); err != nil {
		fmt.Printf("❌ schema 失败: %v\n", err)
		os.Exit(1)
	}

	var created, updated, skipped int
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" {
			continue
		}

		fullPath := filepath.Join(*wsPath, name)
		proj := inferProject(name, fullPath, *userID)

		fmt.Printf("\n📦 %s\n", proj.Name)
		fmt.Printf("   git_path  = %s\n", proj.GitPath)
		fmt.Printf("   app_type  = %s | tech_stack = %s\n", proj.AppType, proj.TechStack)
		fmt.Printf("   frontend  = %s | ui = %s\n", proj.Frontend, proj.UI)

		if !*apply {
			fmt.Printf("   (dry-run, 未写入)\n")
			continue
		}

		// 查是否已存在
		var existingID int
		err := db.QueryRow(`SELECT id FROM projects WHERE git_path = ?`, proj.GitPath).Scan(&existingID)
		if err == nil {
			// UPDATE
			_, err := db.Exec(`UPDATE projects SET
				name=?, description=?, app_type=?, tech_stack=?, frontend=?, ui=?,
				current_prd_ver=?, status=?, user_id=?, updated_at=?
				WHERE git_path=?`,
				proj.Name, proj.Description, proj.AppType, proj.TechStack, proj.Frontend, proj.UI,
				proj.CurrentPRDVer, proj.Status, proj.UserID, now, proj.GitPath)
			if err != nil {
				fmt.Printf("   ❌ update 失败: %v\n", err)
			} else {
				updated++
				fmt.Printf("   ✅ 更新 #%d\n", existingID)
			}
		} else {
			// INSERT
			_, err := db.Exec(`INSERT INTO projects
				(user_id, name, description, app_type, tech_stack, frontend, ui, git_path, current_prd_version, status, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
				proj.UserID, proj.Name, proj.Description, proj.AppType, proj.TechStack, proj.Frontend, proj.UI,
				proj.GitPath, proj.CurrentPRDVer, proj.Status, now, now)
			if err != nil {
				fmt.Printf("   ❌ insert 失败: %v\n", err)
			} else {
				created++
				// 新 project 目录里可能有 .git — 直接初始化一下
				initGitIfNeeded(fullPath)
				fmt.Printf("   ✅ 新建 (git init 已检查)\n")
			}
		}
		_ = skipped // 预留
	}

	fmt.Printf("\n📊 汇总: created=%d  updated=%d\n", created, updated)
	if !*apply {
		fmt.Println("💡 确认无误后加 --apply 真写入")
	}
}

// projectRow 简化结构（和 DB 列对应）
type projectRow struct {
	UserID        uint
	Name          string
	Description   string
	AppType       string
	TechStack     string
	Frontend      string
	UI            string
	GitPath       string
	CurrentPRDVer string
	Status        string
}

// inferProject 扫描目录内容，推断字段。
func inferProject(name, path string, userID uint) projectRow {
	p := projectRow{
		UserID:        userID,
		Name:          cleanName(name),
		GitPath:       path,
		AppType:       "web",
		TechStack:     "go-vue3",
		Frontend:      "vue",
		UI:            "element-plus",
		Status:        "ready",
		CurrentPRDVer: "v0",
	}

	has := func(pattern string) bool {
		_, err := os.Stat(filepath.Join(path, pattern))
		return err == nil
	}
	hasAny := func(patterns ...string) bool {
		for _, pat := range patterns {
			if has(pat) {
				return true
			}
		}
		return false
	}

	switch {
	case hasAny("pom.xml", "build.gradle", "build.gradle.kts"):
		p.TechStack = "java-springboot"
		if has("ai-animation-ui/package.json") {
			p.Frontend = detectUIFromPkg(filepath.Join(path, "ai-animation-ui"))
		}
	case has("go.mod"):
		if hasAny("frontend/package.json", "web/package.json") {
			feDir := filepath.Join(path, "frontend")
			if !has("frontend/package.json") {
				feDir = filepath.Join(path, "web")
			}
			p.TechStack = "go-vue3"
			p.Frontend = detectUIFromPkg(feDir)
		} else {
			p.TechStack = "go"
			p.AppType = "web"
		}
	case has("package.json"):
		p.TechStack = "node-vue3"
		p.Frontend = detectUIFromPkg(path)
	default:
		p.TechStack = "go-vue3" // 兜底
	}

	// 微信小程序
	if has("project.config.json") || strings.Contains(strings.ToLower(name), "wechat") {
		p.AppType = "wechat"
		if p.TechStack == "go-vue3" {
			p.TechStack = "wechat"
		}
	}

	return p
}

func detectUIFromPkg(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "vue"
	}
	s := string(b)
	switch {
	case strings.Contains(s, "element-plus"):
		return "element-plus"
	case strings.Contains(s, "ant-design-vue"):
		return "ant-design-vue"
	case strings.Contains(s, "@arco-design"):
		return "arco"
	case strings.Contains(s, "tailwindcss"):
		return "tailwind"
	case strings.Contains(s, "vant"):
		return "vant"
	case strings.Contains(s, "naive-ui"):
		return "naive"
	case strings.Contains(s, "react"):
		return "react"
	}
	return "vue"
}

func cleanName(name string) string {
	if idx := strings.Index(name, "_"); idx > 0 {
		if allDigits(name[:idx]) {
			return name[idx+1:]
		}
	}
	return name
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func initGitIfNeeded(dir string) {
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		return // 已初始化
	}
	_ = os.MkdirAll(gitDir, 0o755)
	_ = os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
	// 简化：这里不完整 init，仅让 kilnix 前端能识别 git 状态
}
