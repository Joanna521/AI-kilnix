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

// TokenTestResult 单个平台 Git Token 的有效性检测结果（不包含 token 内容）。
type TokenTestResult struct {
	Platform   string `json:"platform"`
	OK         bool   `json:"ok"`
	Username   string `json:"username"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Source     string `json:"source"`
}

// TestToken 调用各平台用户信息接口验证 token 是否有效。
// username/token 为空时回退到环境变量。
func TestToken(platform, username, token string) TokenTestResult {
	platform = strings.ToLower(strings.TrimSpace(platform))
	cred := ResolveCredential(platform, username, token)
	res := TokenTestResult{Platform: platform, Source: cred.Source}
	if cred.Token == "" {
		res.Message = "未找到凭据：请配置对应的 Token 环境变量"
		return res
	}

	name, status, err := fetchAccount(platform, cred.Token)
	res.HTTPStatus = status
	if err != nil {
		res.Message = err.Error()
		return res
	}
	res.OK = true
	res.Username = name
	if name == "" {
		res.Message = "Token 有效"
	} else {
		res.Message = "Token 有效，账号：" + name
	}
	return res
}

// fetchAccount 请求平台用户信息接口，成功返回账号名。
func fetchAccount(platform, token string) (string, int, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
		// 无效凭据时部分平台会 302 到登录页，这里不跟随跳转，直接按状态码判断。
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	var (
		req *http.Request
		err error
	)
	switch platform {
	case "gitee":
		u := "https://gitee.com/api/v5/user?access_token=" + url.QueryEscape(token)
		req, err = http.NewRequest(http.MethodGet, u, nil)
	case "github":
		req, err = http.NewRequest(http.MethodGet, "https://api.github.com/user", nil)
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Accept", "application/vnd.github+json")
			req.Header.Set("User-Agent", "kilnix")
		}
	case "gitlab":
		req, err = http.NewRequest(http.MethodGet, "https://gitlab.com/api/v4/user", nil)
		if err == nil {
			req.Header.Set("PRIVATE-TOKEN", token)
		}
	case "gitcode":
		req, err = http.NewRequest(http.MethodGet, "https://gitcode.com/api/v4/user", nil)
		if err == nil {
			req.Header.Set("PRIVATE-TOKEN", token)
			req.Header.Set("Authorization", "Bearer "+token)
		}
	default:
		return "", 0, fmt.Errorf("不支持的平台: %s", platform)
	}
	if err != nil {
		return "", 0, fmt.Errorf("构造请求失败: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("网络请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return "", resp.StatusCode, fmt.Errorf("Token 无效或已过期（HTTP 401）")
		case http.StatusForbidden:
			return "", resp.StatusCode, fmt.Errorf("Token 权限不足（HTTP 403）")
		default:
			return "", resp.StatusCode, fmt.Errorf("校验失败（HTTP %d）", resp.StatusCode)
		}
	}

	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		return "", resp.StatusCode, fmt.Errorf("响应解析失败，返回的可能不是有效的 API 数据")
	}
	for _, key := range []string{"login", "username", "name"} {
		if v, ok := data[key].(string); ok && strings.TrimSpace(v) != "" {
			return v, resp.StatusCode, nil
		}
	}
	return "", resp.StatusCode, nil
}
