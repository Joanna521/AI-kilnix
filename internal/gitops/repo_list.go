package gitops

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// RemoteRepo 用户在 Git 平台上的仓库（用于导入时选择）。
type RemoteRepo struct {
	FullName      string `json:"full_name"`
	Name          string `json:"name"`
	CloneURL      string `json:"clone_url"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Description   string `json:"description"`
	UpdatedAt     string `json:"updated_at"`
}

// RemoteRepoList 分页后的仓库列表。
type RemoteRepoList struct {
	Platform string       `json:"platform"`
	Repos    []RemoteRepo `json:"repos"`
	Page     int          `json:"page"`
	PerPage  int          `json:"per_page"`
	HasMore  bool         `json:"has_more"`
	Source   string       `json:"credential_source"`
}

// ListRemoteRepos 列出当前凭据账号下的仓库。
// username/token 留空时自动回退到环境变量。
func ListRemoteRepos(platform, username, token string, page, perPage int) (*RemoteRepoList, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	cred := ResolveCredential(platform, username, token)
	if cred.Token == "" {
		return nil, fmt.Errorf("未找到凭据：请配置对应平台的 Token 环境变量")
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 50
	}

	var (
		raw []byte
		err error
	)
	switch platform {
	case "gitee":
		raw, err = getGiteeRepos(cred.Token, page, perPage)
	case "github":
		raw, err = getGitHubRepos(cred.Token, page, perPage)
	case "gitlab":
		raw, err = getGitLabAPI4Repos("https://gitlab.com/api/v4", cred.Token, page, perPage)
	case "gitcode":
		raw, err = getGitLabAPI4Repos("https://gitcode.com/api/v4", cred.Token, page, perPage)
	default:
		return nil, fmt.Errorf("不支持的平台: %s（支持 gitee / github / gitlab / gitcode）", platform)
	}
	if err != nil {
		return nil, err
	}

	repos, err := parseRepoList(platform, raw)
	if err != nil {
		return nil, err
	}
	return &RemoteRepoList{
		Platform: platform,
		Repos:    repos,
		Page:     page,
		PerPage:  perPage,
		HasMore:  len(repos) >= perPage,
		Source:   cred.Source,
	}, nil
}

// doGet 携带认证头发起 GET 请求，并限制响应体大小。
func doGet(rawURL, platform, token string) ([]byte, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "kilnix")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		if platform == "gitlab" || platform == "gitcode" {
			// GitLab / GitCode 使用 PRIVATE-TOKEN 头认证 PAT
			req.Header.Set("PRIVATE-TOKEN", token)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("网络请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, fmt.Errorf("Token 无效或已过期（HTTP 401）")
		case http.StatusForbidden:
			return nil, fmt.Errorf("Token 权限不足（HTTP 403）")
		default:
			return nil, fmt.Errorf("获取仓库列表失败（HTTP %d）", resp.StatusCode)
		}
	}
	return body, nil
}

// getGiteeRepos 获取 Gitee 当前账号的仓库。
// GET https://gitee.com/api/v5/user/repos
func getGiteeRepos(token string, page, perPage int) ([]byte, error) {
	q := url.Values{}
	q.Set("access_token", token)
	q.Set("sort", "updated")
	q.Set("direction", "desc")
	q.Set("page", fmt.Sprint(page))
	q.Set("per_page", fmt.Sprint(perPage))
	return doGet("https://gitee.com/api/v5/user/repos?"+q.Encode(), "gitee", token)
}

// getGitHubRepos 获取 GitHub 当前账号可访问的仓库。
// GET https://api.github.com/user/repos
func getGitHubRepos(token string, page, perPage int) ([]byte, error) {
	q := url.Values{}
	q.Set("visibility", "all")
	q.Set("affiliation", "owner,collaborator,organization_member")
	q.Set("sort", "updated")
	q.Set("page", fmt.Sprint(page))
	q.Set("per_page", fmt.Sprint(perPage))
	return doGet("https://api.github.com/user/repos?"+q.Encode(), "github", token)
}

// getGitLabAPI4Repos 获取兼容 GitLab API v4 的平台（GitLab / GitCode）仓库。
func getGitLabAPI4Repos(base, token string, page, perPage int) ([]byte, error) {
	q := url.Values{}
	q.Set("membership", "true")
	q.Set("simple", "true")
	q.Set("order_by", "last_activity_at")
	q.Set("sort", "desc")
	q.Set("page", fmt.Sprint(page))
	q.Set("per_page", fmt.Sprint(perPage))
	platform := "gitlab"
	if strings.Contains(base, "gitcode.com") {
		platform = "gitcode"
	}
	return doGet(base+"/projects?"+q.Encode(), platform, token)
}

// parseRepoList 将各平台响应统一转换为 RemoteRepo。
func parseRepoList(platform string, raw []byte) ([]RemoteRepo, error) {
	repos := make([]RemoteRepo, 0)

	if platform == "gitee" || platform == "github" {
		var items []map[string]interface{}
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("响应解析失败: %w", err)
		}
		for _, it := range items {
			r := RemoteRepo{
				Name:          strField(it, "name"),
				FullName:      strField(it, "full_name"),
				CloneURL:      strField(it, "clone_url"),
				HTMLURL:       strField(it, "html_url"),
				DefaultBranch: strField(it, "default_branch"),
				Private:       boolField(it, "private"),
				Description:   strField(it, "description"),
				UpdatedAt:     strField(it, "updated_at"),
			}
			if r.FullName == "" {
				r.FullName = r.Name
			}
			r.CloneURL = normalizeCloneURL(r.CloneURL, r.HTMLURL)
			repos = append(repos, r)
		}
		return repos, nil
	}

	// GitLab / GitCode
	var items []map[string]interface{}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("响应解析失败: %w", err)
	}
	for _, it := range items {
		visibility := strField(it, "visibility")
		r := RemoteRepo{
			Name:          strField(it, "path"),
			FullName:      strField(it, "path_with_namespace"),
			CloneURL:      strField(it, "http_url_to_repo"),
			HTMLURL:       strField(it, "web_url"),
			DefaultBranch: strField(it, "default_branch"),
			Private:       visibility == "private" || visibility == "internal",
			Description:   strField(it, "description"),
			UpdatedAt:     strField(it, "last_activity_at"),
		}
		if r.Name == "" {
			r.Name = strField(it, "name")
		}
		if r.FullName == "" {
			r.FullName = r.Name
		}
		r.CloneURL = normalizeCloneURL(r.CloneURL, r.HTMLURL)
		repos = append(repos, r)
	}
	return repos, nil
}

// normalizeCloneURL 补全 HTTPS 克隆地址；部分平台（如 Gitee）的 html_url 已带 .git 后缀。
func normalizeCloneURL(clone, html string) string {
	if clone != "" {
		return clone
	}
	if html == "" {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(html), ".git") {
		return html
	}
	return html + ".git"
}

func strField(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func boolField(m map[string]interface{}, key string) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
}
