// Package gitops 封装 go-git，为 Kilnix 项目提供 Git 仓库操作。
// 每个 Project 对应一个独立的本地 Git 仓库，所有 AI 改动都是真实 commit。
package gitops

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
)

// ---------- Clone / Open ----------

// CloneOptions Clone 的可选参数。
type CloneOptions struct {
	URL      string
	Dir      string
	Username string
	Token    string
	Branch   string
}

// Clone 从远端 Clone 一个仓库到本地。
func Clone(opts CloneOptions) (string, error) {
	if opts.URL == "" {
		return "", fmt.Errorf("URL 不能为空")
	}
	if opts.Dir == "" {
		opts.Dir = InferDirFromURL(opts.URL)
	}
	if err := os.MkdirAll(filepath.Dir(opts.Dir), 0o755); err != nil {
		return "", fmt.Errorf("创建父目录失败: %w", err)
	}
	if _, err := os.Stat(opts.Dir); err == nil {
		return "", fmt.Errorf("目录 %s 已存在", opts.Dir)
	}

	auth := &http.BasicAuth{Username: opts.Username, Password: opts.Token}

	var refName plumbing.ReferenceName
	if opts.Branch != "" {
		refName = plumbing.NewBranchReferenceName(opts.Branch)
	}

	_, err := git.PlainClone(opts.Dir, false, &git.CloneOptions{
		URL:           opts.URL,
		Auth:          auth,
		ReferenceName: refName,
		SingleBranch:  opts.Branch != "",
	})
	if err != nil {
		os.RemoveAll(opts.Dir)
		return "", fmt.Errorf("Clone 失败: %w", err)
	}
	return opts.Dir, nil
}

// InferDirFromURL 从 git URL 推断本地目录名。
func InferDirFromURL(remoteURL string) string {
	parts := strings.Split(remoteURL, "/")
	name := parts[len(parts)-1]
	name = strings.TrimSuffix(name, ".git")
	if strings.Contains(name, ":") {
		parts = strings.Split(name, ":")
		name = parts[len(parts)-1]
		name = strings.TrimSuffix(name, ".git")
	}
	return name
}

// URLParse 解析远端 URL。
func URLParse(raw string) (*url.URL, error) {
	if strings.HasPrefix(raw, "git@") {
		raw = "ssh://" + strings.Replace(raw, ":", "/", 1)
	}
	return url.Parse(raw)
}

// ProviderFromURL 推断托管平台。
func ProviderFromURL(raw string) string {
	u, err := URLParse(raw)
	if err != nil {
		return "unknown"
	}
	host := strings.ToLower(u.Host)
	switch {
	case strings.Contains(host, "gitee"):
		return "gitee"
	case strings.Contains(host, "github"):
		return "github"
	case strings.Contains(host, "gitlab"):
		return "gitlab"
	case strings.Contains(host, "gitcode"):
		return "gitcode" // 华为云 Gitee / 华为云 GitCode
	default:
		return host
	}
}

// ---------- Remote 管理 ----------

// RemoteInfo 远端信息。
type RemoteInfo struct {
	Name string   `json:"name"`
	URLs []string `json:"urls"`
}

// ListRemotes 列出仓库的所有 remote。
func ListRemotes(path string) ([]RemoteInfo, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	cfg, err := r.Config()
	if err != nil {
		return nil, err
	}
	var remotes []RemoteInfo
	for name, urls := range cfg.Remotes {
		remotes = append(remotes, RemoteInfo{Name: name, URLs: urls.URLs})
	}
	return remotes, nil
}

// AddRemote 添加或更新一个 remote。
func AddRemote(path, name, remoteURL string) error {
	r, err := git.PlainOpen(path)
	if err != nil {
		return err
	}
	_ = r.DeleteRemote(name) // 可能不存在，忽略错误
	_, err = r.CreateRemote(&config.RemoteConfig{
		Name: name,
		URLs: []string{remoteURL},
	})
	return err
}

// ---------- Push / Pull ----------

// PushOptions Push / Pull 的可选参数。
type PushOptions struct {
	Remote   string
	Username string
	Token    string
}

// Push 推送到远端。
func Push(path string, opts PushOptions) error {
	r, err := git.PlainOpen(path)
	if err != nil {
		return fmt.Errorf("打开仓库失败: %w", err)
	}
	if opts.Remote == "" {
		opts.Remote = "origin"
	}
	auth := &http.BasicAuth{Username: opts.Username, Password: opts.Token}
	return r.Push(&git.PushOptions{
		RemoteName: opts.Remote,
		Auth:       auth,
	})
}

// Pull 从远端拉取。
func Pull(path string, opts PushOptions) error {
	r, err := git.PlainOpen(path)
	if err != nil {
		return fmt.Errorf("打开仓库失败: %w", err)
	}
	w, err := r.Worktree()
	if err != nil {
		return fmt.Errorf("获取 worktree 失败: %w", err)
	}
	if opts.Remote == "" {
		opts.Remote = "origin"
	}
	auth := &http.BasicAuth{Username: opts.Username, Password: opts.Token}
	return w.Pull(&git.PullOptions{
		RemoteName: opts.Remote,
		Auth:       auth,
	})
}

// ---------- Branch ----------

// CurrentBranch 返回当前分支短名。
func CurrentBranch(path string) (string, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return "", err
	}
	ref, err := r.Head()
	if err != nil {
		return "", err
	}
	full := ref.Name().String() // refs/heads/main
	const prefix = "refs/heads/"
	if strings.HasPrefix(full, prefix) {
		return strings.TrimPrefix(full, prefix), nil
	}
	return full, nil
}

// ---------- 基础封装 ----------

// Open 打开或初始化一个本地 Git 仓库。
func Open(path string) (*git.Repository, error) {
	if path == "" {
		return nil, fmt.Errorf("git path 不能为空")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建父目录失败: %w", err)
	}
	gitDir := filepath.Join(path, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		return git.PlainOpen(path)
	}
	r, err := git.PlainInit(path, false)
	if err != nil {
		return nil, fmt.Errorf("初始化 git 仓库失败: %w", err)
	}
	return r, nil
}

// CommitOptions Commit 的可选参数。
type CommitOptions struct {
	Message string
	Author  string
	Email   string
	Files   []string
	All     bool
}

// Commit 执行 add + commit，返回新 commit hash。
func Commit(path string, opts CommitOptions) (string, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return "", fmt.Errorf("打开仓库失败: %w", err)
	}
	w, err := r.Worktree()
	if err != nil {
		return "", fmt.Errorf("获取 worktree 失败: %w", err)
	}
	if opts.All {
		if err := w.AddGlob("."); err != nil {
			return "", fmt.Errorf("git add -A 失败: %w", err)
		}
	} else if len(opts.Files) > 0 {
		for _, f := range opts.Files {
			if _, err := w.Add(f); err != nil {
				return "", fmt.Errorf("git add %s 失败: %w", f, err)
			}
		}
	} else {
		if err := w.AddGlob("."); err != nil {
			return "", fmt.Errorf("git add . 失败: %w", err)
		}
	}
	author := opts.Author
	if author == "" {
		author = "Kilnix AI"
	}
	email := opts.Email
	if email == "" {
		email = "kilnix@local"
	}
	msg := opts.Message
	if msg == "" {
		msg = "kilnix auto commit"
	}
	hash, err := w.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{Name: author, Email: email, When: time.Now()},
	})
	if err != nil {
		return "", fmt.Errorf("commit 失败: %w", err)
	}
	return hash.String(), nil
}

// HeadCommitHash 返回当前 HEAD 的 commit hash。仓库为空时返回空字符串。
func HeadCommitHash(path string) (string, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return "", err
	}
	ref, err := r.Head()
	if err == plumbing.ErrReferenceNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return ref.Hash().String(), nil
}

// Log 列出最近 n 条 commit。
func Log(path string, n int) ([]object.Commit, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	ref, err := r.Head()
	if err != nil {
		return nil, err
	}
	cIter, err := r.Log(&git.LogOptions{From: ref.Hash()})
	if err != nil {
		return nil, err
	}
	var commits []object.Commit
	i := 0
	_ = cIter.ForEach(func(c *object.Commit) error {
		if n > 0 && i >= n {
			return fmt.Errorf("stop")
		}
		commits = append(commits, *c)
		i++
		return nil
	})
	return commits, nil
}

// ShowDiff 展示两个 commit 之间的 diff 文本。
func ShowDiff(path string, commitA, commitB string) (string, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return "", err
	}
	var ha, hb plumbing.Hash
	if commitA != "" {
		ha = plumbing.NewHash(commitA)
	} else {
		ref, _ := r.Head()
		ha = ref.Hash()
	}
	if commitB != "" {
		hb = plumbing.NewHash(commitB)
	} else {
		ref, _ := r.Head()
		hb = ref.Hash()
	}
	ca, err := r.CommitObject(ha)
	if err != nil {
		return "", fmt.Errorf("找不到 commit %s: %w", ha, err)
	}
	cb, err := r.CommitObject(hb)
	if err != nil {
		return "", fmt.Errorf("找不到 commit %s: %w", hb, err)
	}
	treeA, _ := ca.Tree()
	treeB, _ := cb.Tree()
	patch, err := treeA.Patch(treeB)
	if err != nil {
		return "", err
	}
	return patch.String(), nil
}
