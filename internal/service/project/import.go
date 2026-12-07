package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kilnix/kilnix/internal/gitops"
	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/safepath"
)

// ImportFromGitRequest 从远端仓库导入的参数。
type ImportFromGitRequest struct {
	UserID   uint
	Name     string
	URL      string
	Username string
	Token    string
	Branch   string
}

// ImportFromGit 从远端 Git 仓库 Clone 进工作区并注册为 Project。
func (s *Service) ImportFromGit(req ImportFromGitRequest) (*model.Project, error) {
	if req.URL == "" {
		return nil, fmt.Errorf("URL 不能为空")
	}
	if req.UserID == 0 {
		req.UserID = 1
	}

	targetName := req.Name
	if targetName == "" {
		targetName = gitops.InferDirFromURL(req.URL)
	}
	cleanName, err := safepath.CleanProjectName(targetName)
	if err != nil {
		return nil, err
	}
	targetName = cleanName
	gitPath, err := safepath.ProjectDir(s.WorkspaceRoot, req.UserID, targetName)
	if err != nil {
		return nil, err
	}

	// 解析凭据：请求体 > 平台环境变量 > 通用环境变量
	platform := gitops.ProviderFromURL(req.URL)
	cred := gitops.ResolveCredential(platform, req.Username, req.Token)
	if cred.Token != "" && cred.Username == "" && platform == "gitee" {
		return nil, fmt.Errorf("Gitee 需要用户名：请填写用户名或设置环境变量 GITEE_USERNAME")
	}

	if _, err := gitops.Clone(gitops.CloneOptions{
		URL:      req.URL,
		Dir:      gitPath,
		Username: cred.Username,
		Token:    cred.Token,
		Branch:   req.Branch,
	}); err != nil {
		return nil, fmt.Errorf("Clone 失败: %w", err)
	}

	appType := detectAppType(gitPath)
	techStack := detectTechStack(gitPath)
	if appType != model.AppTypeWeb {
		techStack = DefaultTechStack(appType)
	}
	frontend, ui := "vue", "element-plus"
	if appType == model.AppTypeWeb {
		frontend, ui = detectFrontend(gitPath)
	}

	p := &model.Project{
		UserID:        req.UserID,
		Name:          targetName,
		Description:   fmt.Sprintf("导入自 %s", req.URL),
		AppType:       appType,
		TechStack:     techStack,
		Frontend:      frontend,
		UI:            ui,
		GitPath:       gitPath,
		CurrentPRDVer: "v0",
		Status:        "ready",
	}
	if err := repo.CreateProject(p); err != nil {
		return nil, fmt.Errorf("写 DB 失败: %w", err)
	}

	if h, _ := gitops.HeadCommitHash(gitPath); h != "" {
		p.LastCommitHash = h
		_ = repo.UpdateProject(p)
	}

	_ = repo.CreateEvolution(&model.Evolution{
		ProjectID:   p.ID,
		TriggerType: "create",
		TriggerText: fmt.Sprintf("从 %s 导入: %s", platform, req.URL),
		PRDVersion:  "v0",
		CommitHash:  p.LastCommitHash,
		CreatedAt:   time.Now(),
	})

	return p, nil
}

// ImportAllSuccess 批量导入成功的仓库。
type ImportAllSuccess struct {
	Name string `json:"name"`
	ID   uint   `json:"id"`
}

// ImportAllSkipped 批量导入时略过的仓库。
type ImportAllSkipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ImportAllFailed 批量导入失败的仓库。
type ImportAllFailed struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

// ImportAllResult 批量导入结果汇总。
type ImportAllResult struct {
	Platform string             `json:"platform"`
	Total    int                `json:"total"`
	Imported []ImportAllSuccess `json:"imported"`
	Skipped  []ImportAllSkipped `json:"skipped"`
	Failed   []ImportAllFailed  `json:"failed"`
}

// ImportAllFromGit 按平台批量导入当前账号下的全部仓库，同名项目自动略过。
func (s *Service) ImportAllFromGit(userID uint, platform string) (*ImportAllResult, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	if userID == 0 {
		userID = 1
	}
	if platform == "" {
		return nil, fmt.Errorf("请指定平台（gitee / github / gitlab / gitcode）")
	}

	// 1. 分页拉取该平台的全部仓库（最多 100 页，避免异常情况下无限循环）
	var repos []gitops.RemoteRepo
	for page := 1; page <= 100; page++ {
		res, err := gitops.ListRemoteRepos(platform, "", "", page, 100)
		if err != nil {
			return nil, err
		}
		repos = append(repos, res.Repos...)
		if !res.HasMore || len(res.Repos) == 0 {
			break
		}
	}

	// 2. 收集已存在的项目名（不区分大小写）
	existing, err := s.List(userID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(existing)+len(repos))
	for _, p := range existing {
		seen[strings.ToLower(p.Name)] = true
	}

	result := &ImportAllResult{
		Platform: platform,
		Total:    len(repos),
		Imported: make([]ImportAllSuccess, 0),
		Skipped:  make([]ImportAllSkipped, 0),
		Failed:   make([]ImportAllFailed, 0),
	}

	// 3. 逐个导入，重名或目标目录已存在时略过
	for _, r := range repos {
		name := strings.TrimSpace(r.Name)
		if name == "" || r.CloneURL == "" {
			result.Failed = append(result.Failed, ImportAllFailed{Name: name, Error: "仓库缺少名称或克隆地址"})
			continue
		}
		cleanName, err := safepath.CleanProjectName(name)
		if err != nil {
			result.Failed = append(result.Failed, ImportAllFailed{Name: name, Error: err.Error()})
			continue
		}
		key := strings.ToLower(cleanName)
		if seen[key] {
			result.Skipped = append(result.Skipped, ImportAllSkipped{Name: name, Reason: "同名项目已存在"})
			continue
		}
		if dir, err := safepath.ProjectDir(s.WorkspaceRoot, userID, cleanName); err == nil {
			if _, statErr := os.Stat(dir); statErr == nil {
				seen[key] = true
				result.Skipped = append(result.Skipped, ImportAllSkipped{Name: name, Reason: "目标目录已存在"})
				continue
			}
		}

		p, err := s.ImportFromGit(ImportFromGitRequest{
			UserID: userID,
			Name:   cleanName,
			URL:    r.CloneURL,
		})
		if err != nil {
			result.Failed = append(result.Failed, ImportAllFailed{Name: name, Error: err.Error()})
			continue
		}
		seen[key] = true
		result.Imported = append(result.Imported, ImportAllSuccess{Name: p.Name, ID: p.ID})
	}

	return result, nil
}

// detectAppType 根据仓库特征文件判断应用类型。
func detectAppType(gitPath string) string {
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(gitPath, rel))
		return err == nil
	}
	if exists("wails.json") {
		return model.AppTypeWindows
	}
	if exists("app.json") && (exists("project.config.json") || exists("app.wxss") || exists("app.js")) {
		return model.AppTypeWechat
	}
	if (exists("build.gradle") || exists("build.gradle.kts")) && exists("app/src/main/AndroidManifest.xml") {
		return model.AppTypeAndroid
	}
	return model.AppTypeWeb
}

// detectFrontend 从 package.json 推断前端主框架与 UI 组件库。
func detectFrontend(gitPath string) (string, string) {
	data, err := os.ReadFile(filepath.Join(gitPath, "package.json"))
	if err != nil {
		return "vue", "element-plus"
	}
	s := string(data)
	if strings.Contains(s, `"react"`) {
		return "react", "ant-design"
	}
	if strings.Contains(s, "ant-design-vue") {
		return "vue", "ant-design-vue"
	}
	return "vue", "element-plus"
}

// detectTechStack 根据根目录文件粗略探测技术栈。
func detectTechStack(gitPath string) string {
	checks := []struct {
		file  string
		stack string
	}{
		{"go.mod", "go"},
		{"package.json", "node"},
		{"pom.xml", "java"},
		{"Cargo.toml", "rust"},
		{"requirements.txt", "python"},
		{"pyproject.toml", "python"},
		{"Gemfile", "ruby"},
	}
	for _, c := range checks {
		if _, err := os.Stat(filepath.Join(gitPath, c.file)); err == nil {
			return c.stack
		}
	}
	return "unknown"
}
