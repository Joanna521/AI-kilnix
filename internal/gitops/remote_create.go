package gitops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ---------- 远端仓库创建 ----------

// CreateRemoteRepoRequest 调 Web API 创建远端仓库的请求参数。
type CreateRemoteRepoRequest struct {
	Platform    string // gitee | github | gitlab | gitcode
	Owner       string // 用户名 / 组织名（GitLab/GitCode 可选，默认当前用户）
	Name        string
	Description string
	Private     bool
	InitReadme  bool
	Username    string // HTTP Basic 用户名（Gitee/GitLab 需要）
	Token       string // PAT / Access Token
}

// CreateRemoteRepoResult 返回创建后的仓库 URL（HTTPS）。
type CreateRemoteRepoResult struct {
	HTMLURL string `json:"html_url"` // 浏览器访问地址
	GitURL  string `json:"git_url"`  // .git 克隆地址
	CloneURL string `json:"clone_url"`
}

// CreateRemoteRepo 调各平台 API 创建远端仓库，返回仓库 URL。
func CreateRemoteRepo(req CreateRemoteRepoRequest) (*CreateRemoteRepoResult, error) {
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	switch req.Platform {
	case "gitee", "":
		return createGiteeRepo(req)
	case "github":
		return createGitHubRepo(req)
	case "gitlab":
		return createGitLabRepo(req)
	case "gitcode":
		return createGitCodeRepo(req)
	default:
		return nil, fmt.Errorf("不支持的平台: %s（支持 gitee / github / gitlab / gitcode）", req.Platform)
	}
}

// ---------- HTTP helper ----------

func doPostJSON(url, token, username string, body interface{}) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	ctx := &http.Client{Timeout: 30 * time.Second}
	req, _ := http.NewRequest("POST", url, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if token != "" {
		// GitLab / GitCode 使用 PRIVATE-TOKEN 头认证 PAT（GitHub 会忽略该头）
		req.Header.Set("PRIVATE-TOKEN", token)
	}
	resp, err := ctx.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	return raw, nil
}

// ---------- Gitee ----------
// POST https://gitee.com/api/v5/user/repos
// https://gitee.com/api/v5/swagger#/postV5UserRepos
func createGiteeRepo(req CreateRemoteRepoRequest) (*CreateRemoteRepoResult, error) {
	body := map[string]interface{}{
		"access_token":  req.Token,
		"name":          req.Name,
		"description":   req.Description,
		"private":       req.Private,
		"auto_init":     req.InitReadme,
		"no_template":   true,
	}
	url := "https://gitee.com/api/v5/user/repos"
	if req.Owner != "" {
		// 组织仓库
		url = fmt.Sprintf("https://gitee.com/api/v5/orgs/%s/repos", req.Owner)
		body["access_token"] = req.Token
	}
	raw, err := doPostJSON(url, req.Token, req.Username, body)
	if err != nil {
		return nil, fmt.Errorf("Gitee 创建失败: %w", err)
	}
	var r map[string]interface{}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	cloneURL, _ := r["clone_url"].(string)
	htmlURL, _ := r["html_url"].(string)
	// clone_url 可能为空时拼
	if cloneURL == "" && htmlURL != "" {
		cloneURL = htmlURL + ".git"
	}
	return &CreateRemoteRepoResult{HTMLURL: htmlURL, CloneURL: cloneURL, GitURL: cloneURL}, nil
}

// ---------- GitHub ----------
// POST https://api.github.com/user/repos
func createGitHubRepo(req CreateRemoteRepoRequest) (*CreateRemoteRepoResult, error) {
	body := map[string]interface{}{
		"name":        req.Name,
		"description": req.Description,
		"private":     req.Private,
		"auto_init":   req.InitReadme,
	}
	url := "https://api.github.com/user/repos"
	if req.Owner != "" {
		url = fmt.Sprintf("https://api.github.com/orgs/%s/repos", req.Owner)
	}
	raw, err := doPostJSON(url, req.Token, req.Username, body)
	if err != nil {
		return nil, fmt.Errorf("GitHub 创建失败: %w", err)
	}
	var r map[string]interface{}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	htmlURL, _ := r["html_url"].(string)
	cloneURL, _ := r["clone_url"].(string)
	return &CreateRemoteRepoResult{HTMLURL: htmlURL, CloneURL: cloneURL, GitURL: cloneURL}, nil
}

// ---------- GitLab ----------
// POST https://gitlab.com/api/v4/projects
func createGitLabRepo(req CreateRemoteRepoRequest) (*CreateRemoteRepoResult, error) {
	body := map[string]interface{}{
		"name":             req.Name,
		"description":      req.Description,
		"visibility":       visibilityOf(req.Private),
		"initialize_with_readme": req.InitReadme,
	}
	url := "https://gitlab.com/api/v4/projects"
	if req.Owner != "" {
		body["namespace_id"] = req.Owner // 可以是 namespace id 或 path
	}
	raw, err := doPostJSON(url, req.Token, req.Username, body)
	if err != nil {
		return nil, fmt.Errorf("GitLab 创建失败: %w", err)
	}
	var r map[string]interface{}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	htmlURL, _ := r["web_url"].(string)
	cloneURL, _ := r["http_url_to_repo"].(string)
	return &CreateRemoteRepoResult{HTMLURL: htmlURL, CloneURL: cloneURL, GitURL: cloneURL}, nil
}

// ---------- GitCode（华为云）----------
// POST https://gitcode.com/api/v4/projects
// 华为云 GitCode 兼容 GitLab API
func createGitCodeRepo(req CreateRemoteRepoRequest) (*CreateRemoteRepoResult, error) {
	body := map[string]interface{}{
		"name":             req.Name,
		"description":      req.Description,
		"visibility":       visibilityOf(req.Private),
		"initialize_with_readme": req.InitReadme,
	}
	url := "https://gitcode.com/api/v4/projects"
	raw, err := doPostJSON(url, req.Token, req.Username, body)
	if err != nil {
		return nil, fmt.Errorf("GitCode 创建失败: %w", err)
	}
	var r map[string]interface{}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	htmlURL, _ := r["web_url"].(string)
	cloneURL, _ := r["http_url_to_repo"].(string)
	return &CreateRemoteRepoResult{HTMLURL: htmlURL, CloneURL: cloneURL, GitURL: cloneURL}, nil
}

func visibilityOf(private bool) string {
	if private {
		return "private"
	}
	return "public"
}
