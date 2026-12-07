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
	"gitee":   {"GITEE_TOKEN"},
	"github":  {"GITHUB_TOKEN", "GH_TOKEN"},
	"gitlab":  {"GITLAB_TOKEN"},
	"gitcode": {"GITCODE_TOKEN"},
}

// usernameEnvs 各平台读取用户名的环境变量名。
var usernameEnvs = map[string][]string{
	"gitee":   {"GITEE_USERNAME"},
	"github":  {"GITHUB_USERNAME"},
	"gitlab":  {"GITLAB_USERNAME"},
	"gitcode": {"GITCODE_USERNAME"},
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
	} else if v := strings.TrimSpace(os.Getenv("GIT_TOKEN")); v != "" {
		c.Token, c.Source = v, "env"
	} else {
		c.Source = "none"
	}

	if c.Username == "" {
		c.Username = lookupEnv(usernameEnvs[platform]...)
	}
	if c.Username == "" {
		c.Username = strings.TrimSpace(os.Getenv("GIT_USERNAME"))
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
		out[p] = lookupEnv(tokenEnvs[p]...) != "" || os.Getenv("GIT_TOKEN") != ""
	}
	out["generic"] = os.Getenv("GIT_TOKEN") != ""
	return out
}

// AccountInfo 单个平台的 Git 账号信息（不含 token）。
type AccountInfo struct {
	Platform string `json:"platform"`
	Username string `json:"username"`
	HasToken bool   `json:"has_token"`
	// TokenEnv 命中的 token 环境变量名，便于用户排查配置（不含 token 值）。
	TokenEnv string `json:"token_env,omitempty"`
}

// AccountInfoList 所有平台的 Git 账号信息汇总。
type AccountInfoList struct {
	// GenericUsername 通用账号名（GIT_USERNAME）。
	GenericUsername string        `json:"generic_username"`
	Accounts        []AccountInfo `json:"accounts"`
}

// AccountInfos 汇总环境变量中的 Git 账号信息，仅返回账号名与是否配置凭据。
func AccountInfos() AccountInfoList {
	generic := strings.TrimSpace(os.Getenv("GIT_USERNAME"))
	platforms := []string{"gitee", "github", "gitlab", "gitcode"}
	accounts := make([]AccountInfo, 0, len(platforms))
	for _, p := range platforms {
		envName := firstEnvName(tokenEnvs[p]...)
		if envName == "" {
			if strings.TrimSpace(os.Getenv("GIT_TOKEN")) != "" {
				envName = "GIT_TOKEN"
			}
		}
		hasToken := envName != ""

		username := lookupEnv(usernameEnvs[p]...)
		if username == "" {
			username = generic
		}
		if username == "" && hasToken {
			username = defaultUsername(p)
		}

		accounts = append(accounts, AccountInfo{
			Platform: p,
			Username: username,
			HasToken: hasToken,
			TokenEnv: envName,
		})
	}
	return AccountInfoList{GenericUsername: generic, Accounts: accounts}
}

// firstEnvName 返回第一个已设置的环境变量名。
func firstEnvName(keys ...string) string {
	for _, k := range keys {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			return k
		}
	}
	return ""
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
