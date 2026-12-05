package generator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/model"
)

// DesignDiagram 一张系统设计图。
// Type 取值：architecture | module | er | sequence
type DesignDiagram struct {
	Title       string `json:"title"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Mermaid     string `json:"mermaid"`
}

// DesignResult 系统详细设计结果。
type DesignResult struct {
	Overview    string          `json:"overview"`
	Diagrams    []DesignDiagram `json:"diagrams"`
	GeneratedAt string          `json:"generated_at"`
	Model       string          `json:"model"`
}

const designSystemPrompt = `你是 Kilnix 的资深系统架构师。你的任务是根据项目信息输出可渲染的 Mermaid 系统详细设计图。
要求：
- 只输出严格 JSON，不要 Markdown 包裹、不要解释文字
- 所有图使用 Mermaid 语法，必须能被 mermaid v11 正确解析
- 节点 ID 只能使用 ASCII 字母、数字和下划线；中文写在标签中
- 标签中如包含括号、冒号、斜杠、逗号等特殊字符，必须用双引号包裹，例如 A["用户（浏览器）"]
- 不要使用 click、style、classDef 等交互或复杂语法；不要使用 HTML 标签
- erDiagram 的实体名与字段名使用英文，关系说明可用中文
- 每张图保持简洁清晰，节点数量控制在 20 个以内
`

const designTaskPrompt = `
## 任务
请输出系统详细设计，diagrams 至少包含以下 4 张图（按顺序）：
1. 系统架构图：type=architecture，使用 flowchart TD 或 LR，展示客户端/前端、后端服务、数据库、缓存、消息队列、外部服务等以及调用关系；web 项目需体现前端框架与 UI 组件库
2. 功能模块图：type=module，使用 flowchart TD，按需求中的核心功能拆解模块与子模块
3. 数据模型图：type=er，使用 erDiagram，给出至少 4 个核心实体、主要字段及实体关系（1:N、N:M 等）
4. 核心业务流程时序图：type=sequence，使用 sequenceDiagram，展示用户从前端发起请求到后端处理并落库的完整链路

## Mermaid 要求
- mermaid 字段只放图代码本身，不要包含 Markdown 代码块标记
- flowchart 的换行使用 \n；标签里不要出现未转义的双引号
- sequenceDiagram 的 participant 名称如含中文可直接使用，但避免特殊符号

## 输出格式（严格 JSON）
{
  "overview": "一段话概述系统整体设计思路（100 字以内）",
  "diagrams": [
    {
      "title": "系统架构图",
      "type": "architecture",
      "description": "一句话说明这张图重点",
      "mermaid": "flowchart TD\n  A[用户浏览器] --> B[前端]"
    }
  ]
}
`

// GenerateDesign 调用 LLM 生成系统详细设计图，并写入项目缓存与 docs/design.md。
func (s *Service) GenerateDesign(projectID uint) (*DesignResult, error) {
	if s.LLM == nil {
		return nil, fmt.Errorf("未配置 LLM，无法生成设计图")
	}
	p, err := s.ProjectService.Get(projectID)
	if err != nil {
		return nil, fmt.Errorf("项目不存在: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()

	fileList, _, prd := s.buildContext(p, s.projectHasCode(p))
	msgs := []llm.ChatMessage{
		{Role: "system", Content: designSystemPrompt},
		{Role: "user", Content: renderDesignPrompt(p, fileList, prd)},
	}

	var resp struct {
		Overview string          `json:"overview"`
		Diagrams []DesignDiagram `json:"diagrams"`
	}
	if err := s.LLM.ChatJSON(ctx, msgs, &resp); err != nil {
		return nil, fmt.Errorf("生成设计图失败: %w", err)
	}

	diagrams := normalizeDesignDiagrams(resp.Diagrams)
	if len(diagrams) == 0 {
		return nil, fmt.Errorf("LLM 未返回有效的设计图")
	}

	result := &DesignResult{
		Overview:    strings.TrimSpace(resp.Overview),
		Diagrams:    diagrams,
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
		Model:       s.LLMModel,
	}
	// 缓存失败不影响本次返回
	_ = saveDesignCache(p, result)
	return result, nil
}

// GetDesign 读取项目已生成的设计图缓存；不存在时返回 (nil, nil)。
func (s *Service) GetDesign(projectID uint) (*DesignResult, error) {
	p, err := s.ProjectService.Get(projectID)
	if err != nil {
		return nil, fmt.Errorf("项目不存在: %w", err)
	}
	data, err := os.ReadFile(designCachePath(p))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var result DesignResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, nil
	}
	if len(result.Diagrams) == 0 {
		return nil, nil
	}
	return &result, nil
}

func renderDesignPrompt(p *model.Project, fileList, prd string) string {
	var b strings.Builder
	b.WriteString("## 项目信息\n")
	fmt.Fprintf(&b, "- 项目名: %s\n", p.Name)
	fmt.Fprintf(&b, "- 应用类型: %s（web=网站 | wechat=微信小程序 | android=安卓应用 | windows=Windows桌面应用）\n", p.AppType)
	fmt.Fprintf(&b, "- 后端技术栈: %s\n", p.TechStack)
	if p.AppType == model.AppTypeWeb {
		fmt.Fprintf(&b, "- 前端主框架: %s\n", p.Frontend)
		fmt.Fprintf(&b, "- UI 组件库: %s\n", p.UI)
	}
	if strings.TrimSpace(prd) != "" {
		b.WriteString("\n## 需求与 PRD\n")
		b.WriteString(truncate(prd, 4000))
		b.WriteString("\n")
	}
	if strings.TrimSpace(fileList) != "" {
		b.WriteString("\n## 现有文件（用于对齐模块划分，最多 80 个）\n")
		b.WriteString(truncate(fileList, 3000))
		b.WriteString("\n")
	}
	if custom := customTechText(p); custom != "" {
		b.WriteString("\n## 用户自定义技术选型（优先遵循）\n")
		b.WriteString(custom)
	}
	b.WriteString(designTaskPrompt)
	return b.String()
}

// normalizeDesignDiagrams 清洗模型输出：去代码块、去空图、规范类型与标题。
func normalizeDesignDiagrams(in []DesignDiagram) []DesignDiagram {
	validTypes := map[string]bool{
		"architecture": true,
		"module":       true,
		"er":           true,
		"sequence":     true,
	}
	var out []DesignDiagram
	for _, d := range in {
		d.Title = strings.TrimSpace(d.Title)
		d.Description = strings.TrimSpace(d.Description)
		d.Type = strings.ToLower(strings.TrimSpace(d.Type))
		d.Mermaid = cleanMermaid(d.Mermaid)
		if d.Mermaid == "" {
			continue
		}
		if !validTypes[d.Type] {
			d.Type = "architecture"
		}
		if d.Title == "" {
			d.Title = "系统设计图"
		}
		out = append(out, d)
		if len(out) == 8 {
			break
		}
	}
	return out
}

// cleanMermaid 去掉模型可能附带的 Markdown 代码块标记。
func cleanMermaid(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		} else {
			s = ""
		}
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	return strings.TrimSpace(s)
}

func designCachePath(p *model.Project) string {
	return filepath.Join(p.GitPath, ".kilnix", "design.json")
}

func saveDesignCache(p *model.Project, result *DesignResult) error {
	cachePath := designCachePath(p)
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(cachePath, data, 0o644); err != nil {
		return err
	}

	// 同时输出 docs/design.md，方便纳入项目文档
	docPath := filepath.Join(p.GitPath, "docs", "design.md")
	if err := os.MkdirAll(filepath.Dir(docPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(docPath, []byte(renderDesignMarkdown(result)), 0o644)
}

func renderDesignMarkdown(result *DesignResult) string {
	var b strings.Builder
	b.WriteString("# 系统详细设计\n\n")
	if result.Overview != "" {
		b.WriteString(result.Overview)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "> 生成时间：%s · 模型：%s\n\n", result.GeneratedAt, result.Model)
	for _, d := range result.Diagrams {
		fmt.Fprintf(&b, "## %s\n\n", d.Title)
		if d.Description != "" {
			b.WriteString(d.Description)
			b.WriteString("\n\n")
		}
		b.WriteString("```mermaid\n")
		b.WriteString(d.Mermaid)
		b.WriteString("\n```\n\n")
	}
	return b.String()
}
