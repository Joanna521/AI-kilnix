// Package safepath 提供路径安全工具，防止用户输入或 AI 生成的文件名逃逸出工作目录。
package safepath

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

const maxProjectNameRunes = 64

// CleanProjectName 清洗并校验用户提供的项目名。
// 允许中英文、数字、空格与常见符号，但禁止路径分隔符、控制字符和 ".."。
func CleanProjectName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fmt.Errorf("项目名不能为空")
	}
	// 合并连续空白，避免生成带多个空格的目录名。
	trimmed = strings.Join(strings.Fields(trimmed), " ")
	if len([]rune(trimmed)) > maxProjectNameRunes {
		return "", fmt.Errorf("项目名过长（最多 %d 个字符）", maxProjectNameRunes)
	}
	if trimmed == "." || trimmed == ".." {
		return "", fmt.Errorf("项目名不合法")
	}
	for _, r := range trimmed {
		if r == '/' || r == '\\' || r == 0 || unicode.IsControl(r) {
			return "", fmt.Errorf("项目名不能包含路径分隔符或控制字符")
		}
	}
	return trimmed, nil
}

// ProjectDir 校验项目名并返回 <root>/<userID>_<name>，确保结果位于 root 内。
func ProjectDir(root string, userID uint, name string) (string, error) {
	clean, err := CleanProjectName(name)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, fmt.Sprintf("%d_%s", userID, clean))
	if err := EnsureWithin(root, dir); err != nil {
		return "", err
	}
	return dir, nil
}

// ResolveWithin 把相对路径 rel 解析到 base 之下，拒绝绝对路径与 ../ 逃逸。
func ResolveWithin(base, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return "", fmt.Errorf("文件路径不能为空")
	}
	if strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("文件路径包含非法字符")
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", fmt.Errorf("不允许使用绝对路径: %s", rel)
	}
	cleaned := filepath.Clean(rel)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("文件路径越界: %s", rel)
	}
	full := filepath.Join(base, cleaned)
	if err := EnsureWithin(base, full); err != nil {
		return "", err
	}
	return full, nil
}

// EnsureWithin 校验 target 是否位于 base 目录内（含 base 本身）。
func EnsureWithin(base, target string) error {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return fmt.Errorf("解析目录失败: %w", err)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("解析路径失败: %w", err)
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return fmt.Errorf("路径不在允许目录内: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("路径越界: %s", target)
	}
	return nil
}
