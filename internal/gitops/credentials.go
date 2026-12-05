package gitops

import (
	"os"
	"strings"
)

// Credential 远端仓库认证凭据。
// Source 表示来源：request（请求体传入）| env（环境变量）| none（未提供）。
type Credential struct {
	Username string
	Token    string
	Source   string
}

// tokenEnvs 各平台读取 token 的环境变量名，按优先级从高到低。
var tokenEnvs = map[string][]string{
	"gitee":   {"KILNIX_GITEE_TOKEN", "GITEE_TOKEN"},
	"github":  {"KILNIX_GITHUB_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"},
	"gitlab":  {"KILNIX_GITLAB_TOKEN", "GITLAB_TOKEN"},
	"gitcode": {"KILNIX_GITCODE_TOKEN", "GITCODE_TOKEN"},
}

// usernameEnvs 各平台读取用户名的环境变量名。
var usernameEnvs = map[string][]string{
	"gitee":   {"KILNIX_GITEE_USERNAME", "GITEE_USERNAME"},
	"github":  {"KILNIX_GITHUB_USERNAME", "GITHUB_USERNAME"},
	"gitlab":  {"KILNIX_GITLAB_USERNAME", "GITLAB_USERNAME"},
	"gitcode": {"KILNIX_GITCODE_USERNAME", "GITCODE_USERNAME"},
}

// ResolveCredential 按「请求体 > 平台专用环境变量 > 通用环境变量」的顺序解析凭据。
func ResolveCredential(platform, username, token string) Credential {
	platform = strings.ToLower(strings.TrimSpace(platform))
	c := Credential{
		Username: strings.TrimSpace(username),
		Token:    strings.TrimSpace(token),
	}

	if c.Token != "" {
		c.Source = "request"
	} else if v := lookupEnv(tokenEnvs[platform]...); v != "" {
		c.Token, c.Source = v, "env"
	} else if v := strings.TrimSpace(os.Getenv("KILNIX_GIT_TOKEN")); v != "" {
		c.Token, c.Source = v, "env"
	} else {
		c.Source = "none"
	}

	if c.Username == "" {
		c.Username = lookupEnv(usernameEnvs[platform]...)
	}
	if c.Username == "" {
		c.Username = strings.TrimSpace(os.Getenv("KILNIX_GIT_USERNAME"))
	}
	if c.Username == "" && c.Token != "" {
		c.Username = defaultUsername(platform)
	}
	return c
}

// CredentialStatus 返回各平台是否已从环境变量读到凭据。
// 只返回布尔值，绝不暴露 token 内容。
func CredentialStatus() map[string]bool {
	out := make(map[string]bool, 5)
	for _, p := range []string{"gitee", "github", "gitlab", "gitcode"} {
		out[p] = lookupEnv(tokenEnvs[p]...) != "" || os.Getenv("KILNIX_GIT_TOKEN") != ""
	}
	out["generic"] = os.Getenv("KILNIX_GIT_TOKEN") != ""
	return out
}

func lookupEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// defaultUsername 某些平台用 PAT 推送时需要固定的占位用户名。
func defaultUsername(platform string) string {
	switch platform {
	case "github":
		return "x-access-token"
	case "gitlab", "gitcode":
		return "oauth2"
	}
	// Gitee 必须使用真实账号名，没有默认值
	return ""
}
