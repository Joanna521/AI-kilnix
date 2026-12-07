package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/kilnix/kilnix/internal/model"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// FileHandler 项目文件浏览与编辑。
type FileHandler struct {
	ProjectSvc *projectsvc.Service
}

// NewFileHandler 构造。
func NewFileHandler(ps *projectsvc.Service) *FileHandler {
	return &FileHandler{ProjectSvc: ps}
}

// 文件树中忽略的目录，避免暴露依赖和构建产物。
var ignoredDirs = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true,
	"target": true, ".idea": true, ".vscode": true, "__pycache__": true,
	".next": true, ".cache": true, "vendor": true,
}

// Tree 返回项目的文件列表与默认启动文件。
// GET /api/v1/projects/:id/files
func (h *FileHandler) Tree(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	files := make([]string, 0, 64)
	_ = filepath.Walk(p.GitPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != p.GitPath && ignoredDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(p.GitPath, path)
		if err != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(files)
	c.JSON(http.StatusOK, gin.H{"files": files, "entry": detectEntry(p, files)})
}

// Read 读取单个文件内容。
// GET /api/v1/projects/:id/file?path=xxx
func (h *FileHandler) Read(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	full, err := safePath(p.GitPath, c.Query("path"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	if info.Size() > 1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件超过 1MB，暂不支持在线查看"})
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !utf8.Valid(data) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "二进制文件暂不支持在线查看"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"path":    filepath.ToSlash(filepath.Clean(c.Query("path"))),
		"content": string(data),
	})
}

// Save 保存单个文件内容。
// PUT /api/v1/projects/:id/file
func (h *FileHandler) Save(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	var body struct {
		Path    string `json:"path" binding:"required"`
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	full, err := safePath(p.GitPath, body.Path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	if err := os.WriteFile(full, []byte(body.Content), 0o644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "path": filepath.ToSlash(filepath.Clean(body.Path))})
}

func (h *FileHandler) project(c *gin.Context) (*model.Project, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return nil, false
	}
	p, err := h.ProjectSvc.Get(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return nil, false
	}
	return p, true
}

// Page 可预览的前端页面。
type Page struct {
	Path  string `json:"path"`
	Label string `json:"label"`
}

var (
	pagePathRe = regexp.MustCompile(`path\s*[:=]\s*['"]([^'"]+)['"]`)
	pageNameRe = regexp.MustCompile(`name\s*[:=]\s*['"]([^'"]+)['"]`)
)

var routerFiles = []string{
	"frontend/src/router/index.ts",
	"frontend/src/router/index.js",
	"frontend/src/router/index.tsx",
	"frontend/src/router.ts",
	"frontend/src/router.tsx",
	"frontend/src/App.tsx",
	"frontend/src/main.tsx",
	"src/router/index.ts",
	"src/router.ts",
	"src/router.tsx",
}

// Pages 返回前端可预览的功能页面列表。
// GET /api/v1/projects/:id/pages
func (h *FileHandler) Pages(c *gin.Context) {
	p, ok := h.project(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"pages": detectPages(p.GitPath)})
}

func detectPages(root string) []Page {
	seen := map[string]bool{}
	pages := make([]Page, 0, 8)
	for _, rel := range routerFiles {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			m := pagePathRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			route := normalizeRoute(m[1])
			if route == "" || seen[route] {
				continue
			}
			seen[route] = true
			name := ""
			if nm := pageNameRe.FindStringSubmatch(line); nm != nil {
				name = nm[1]
			}
			pages = append(pages, Page{Path: route, Label: pageLabel(route, name)})
			if len(pages) >= 30 {
				break
			}
		}
	}

	// 首页固定在最前
	home := Page{Path: "/", Label: "首页"}
	if !seen["/"] {
		pages = append([]Page{home}, pages...)
	} else {
		for i, pg := range pages {
			if pg.Path == "/" {
				pages[0], pages[i] = pages[i], pages[0]
				break
			}
		}
	}
	return pages
}

// normalizeRoute 过滤动态路由与通配符，统一为以 / 开头的路径。
func normalizeRoute(raw string) string {
	route := strings.TrimSpace(raw)
	if route == "" || route == "*" || strings.Contains(route, "://") {
		return ""
	}
	if strings.Contains(route, ":") {
		return ""
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	if len(route) > 1 {
		route = strings.TrimRight(route, "/")
	}
	return route
}

func pageLabel(route, name string) string {
	if route == "/" {
		return "首页"
	}
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" || key == "index" || key == "home" {
		key = strings.ToLower(strings.Trim(route, "/"))
	}
	if i := strings.LastIndex(key, "/"); i >= 0 {
		key = key[i+1:]
	}
	labels := map[string]string{
		"home": "首页", "index": "首页", "login": "登录", "register": "注册", "signup": "注册",
		"profile": "个人中心", "user": "用户", "users": "用户管理", "admin": "管理后台",
		"dashboard": "仪表盘", "article": "文章", "articles": "文章列表", "post": "文章", "posts": "文章列表",
		"tag": "标签", "tags": "标签", "category": "分类", "categories": "分类",
		"editor": "编辑", "edit": "编辑", "create": "新建", "detail": "详情", "list": "列表",
		"search": "搜索", "settings": "设置", "setting": "设置", "comment": "评论", "comments": "评论",
		"chat": "聊天", "todo": "待办", "blog": "博客", "product": "商品", "products": "商品列表",
		"order": "订单", "orders": "订单", "notfound": "404 页面", "about": "关于", "contact": "联系",
	}
	if v, ok := labels[key]; ok {
		return v
	}
	if name != "" {
		return name
	}
	return route
}

// safePath 校验相对路径并拼接为项目内的绝对路径，防止目录穿越。
func safePath(root, rel string) (string, error) {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	if rel == "" {
		return "", fmt.Errorf("缺少文件路径")
	}
	clean := filepath.Clean(rel)
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("非法文件路径")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	full, err := filepath.Abs(filepath.Join(absRoot, clean))
	if err != nil {
		return "", err
	}
	if full != absRoot && !strings.HasPrefix(full, absRoot+string(filepath.Separator)) {
		return "", fmt.Errorf("非法文件路径")
	}
	return full, nil
}

// detectEntry 按应用类型与技术栈推断默认启动文件。
func detectEntry(p *model.Project, files []string) string {
	exists := func(path string) bool {
		for _, f := range files {
			if f == path {
				return true
			}
		}
		return false
	}

	var candidates []string
	switch p.AppType {
	case model.AppTypeWechat:
		candidates = []string{"app.js", "app.ts", "app.json"}
	case model.AppTypeAndroid:
		candidates = []string{"app/src/main/AndroidManifest.xml"}
	case model.AppTypeWindows:
		candidates = []string{"main.go", "wails.json", "app.go"}
	default:
		if strings.HasPrefix(p.TechStack, "java-") {
			for _, f := range files {
				if strings.HasSuffix(f, "Application.java") {
					candidates = append(candidates, f)
					break
				}
			}
			candidates = append(candidates,
				"backend/src/main/resources/application.yml",
				"backend/pom.xml",
			)
		} else {
			candidates = append(candidates, "backend/cmd/main.go")
		}
		if p.Frontend == "react" {
			candidates = append(candidates,
				"frontend/src/main.tsx",
				"frontend/src/App.tsx",
				"frontend/src/main.ts",
			)
		} else {
			candidates = append(candidates,
				"frontend/src/main.ts",
				"frontend/src/App.vue",
				"frontend/src/main.tsx",
			)
		}
		candidates = append(candidates, "frontend/index.html")
	}

	for _, c := range candidates {
		if exists(c) {
			return c
		}
	}

	// 通用兜底：扫描常见入口文件
	for _, f := range files {
		if f == "main.go" || f == "src/main.ts" || f == "src/main.tsx" || f == "src/main.js" {
			return f
		}
	}
	best := ""
	for _, f := range files {
		if strings.HasSuffix(f, "/main.go") && (best == "" || len(f) < len(best)) {
			best = f
		}
	}
	if best != "" {
		return best
	}

	for _, c := range []string{"kilnix.yaml", "package.json", "README.md"} {
		if exists(c) {
			return c
		}
	}
	if len(files) > 0 {
		return files[0]
	}
	return ""
}
