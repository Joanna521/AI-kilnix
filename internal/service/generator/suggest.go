package generator

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/model"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// Suggestion AI 推荐的项目方案。
// Frontend / UI 仅 Web 项目有效。
type Suggestion struct {
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	AppType   string   `json:"app_type"`
	TechStack string   `json:"tech_stack"`
	Frontend  string   `json:"frontend,omitempty"`
	UI        string   `json:"ui,omitempty"`
	Reason    string   `json:"reason"`
	Features  []string `json:"features"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)

// Suggest 根据用户想法推荐 3 个项目方案。
// appType 为空或 "auto" 时，由模型根据想法自动判断应用类型；
// 否则固定为指定类型。LLM 不可用或返回非法数据时自动降级为本地兜底方案。
func (s *Service) Suggest(idea, appType string) ([]Suggestion, error) {
	idea = strings.TrimSpace(idea)
	if idea == "" {
		return nil, fmt.Errorf("想法不能为空")
	}

	appType = strings.ToLower(strings.TrimSpace(appType))
	auto := appType == "" || appType == "auto"
	if !auto {
		appType = normalizeAppType(appType)
	} else {
		appType = ""
	}

	if s.LLM != nil {
		list, err := s.suggestWithLLM(idea, appType)
		if err == nil && len(list) > 0 {
			return list, nil
		}
		if err != nil {
			fmt.Printf("⚠️  LLM 方案推荐失败，使用本地兜底: %v\n", err)
		}
	}
	return fallbackSuggestions(idea, appType), nil
}

func (s *Service) suggestWithLLM(idea, appType string) ([]Suggestion, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()

	sys := llm.SystemPromptAuto()
	if appType != "" {
		sys = llm.SystemPromptFor(appType)
	}
	msgs := []llm.ChatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: llm.SuggestPrompt(idea, appType, appTypeLabel(appType), stackOptionsText(appType), defaultStackFor(appType))},
	}
	var resp struct {
		Suggestions []Suggestion `json:"suggestions"`
	}
	if err := s.LLM.ChatJSON(ctx, msgs, &resp); err != nil {
		return nil, err
	}
	return normalizeSuggestions(resp.Suggestions, appType), nil
}

// normalizeAppType 把未知类型回落到 web。
func normalizeAppType(t string) string {
	switch t {
	case model.AppTypeWechat, model.AppTypeAndroid, model.AppTypeWindows:
		return t
	default:
		return model.AppTypeWeb
	}
}

func appTypeLabel(t string) string {
	switch t {
	case model.AppTypeWeb:
		return "Web 网站（web）"
	case model.AppTypeWechat:
		return "微信小程序（wechat）"
	case model.AppTypeAndroid:
		return "安卓手机应用（android）"
	case model.AppTypeWindows:
		return "Windows 桌面应用（windows）"
	default:
		return "自动判断（web / wechat / android / windows）"
	}
}

func stackOptionsText(t string) string {
	switch t {
	case model.AppTypeWechat:
		return "- wechat-native: 原生微信小程序（WXML / WXSS / JS），无需额外构建工具"
	case model.AppTypeAndroid:
		return "- android-kotlin-compose: Kotlin + Jetpack Compose（Material 3）"
	case model.AppTypeWindows:
		return "- wails-vue3: Wails v2（Go 后端 + Vue3 前端），构建为 Windows 桌面 exe"
	case model.AppTypeWeb:
		return "- go-vue3: Go 后端 + Vue3 前端，轻量，无数据库\n" +
			"- go-vue3-sqlite: Go + Vue3 + SQLite，单机持久化，适合中小项目\n" +
			"- go-vue3-postgres: Go + Vue3 + PostgreSQL，生产级数据库\n" +
			"- java-springboot-mp: Spring Boot 3 + MyBatis-Plus + MySQL + Vue3，Java 单体应用\n" +
			"- java-springcloud-alibaba: Spring Cloud Alibaba 微服务（Nacos + Gateway + OpenFeign）+ Vue3\n" +
			"- java-spring-ai: Spring Boot 3 + Spring AI 大模型应用 + Vue3"
	default:
		return "- web: go-vue3 / go-vue3-sqlite / go-vue3-postgres / java-springboot-mp / java-springcloud-alibaba / java-spring-ai\n" +
			"- wechat: wechat-native\n" +
			"- android: android-kotlin-compose\n" +
			"- windows: wails-vue3"
	}
}

func defaultStackFor(t string) string {
	switch t {
	case model.AppTypeWechat:
		return "wechat-native"
	case model.AppTypeAndroid:
		return "android-kotlin-compose"
	case model.AppTypeWindows:
		return "wails-vue3"
	default:
		return "go-vue3"
	}
}

func allowedStacksFor(t string) map[string]bool {
	switch t {
	case model.AppTypeWechat:
		return map[string]bool{"wechat-native": true}
	case model.AppTypeAndroid:
		return map[string]bool{"android-kotlin-compose": true}
	case model.AppTypeWindows:
		return map[string]bool{"wails-vue3": true}
	default:
		return map[string]bool{
			"go-vue3":                  true,
			"go-vue3-sqlite":           true,
			"go-vue3-postgres":         true,
			"java-springboot-mp":       true,
			"java-springcloud-alibaba": true,
			"java-spring-ai":           true,
		}
	}
}

// normalizeSuggestions 清洗 LLM 输出：合法名称、合法类型与技术栈、去重、最多 3 个。
// fixedAppType 非空时强制覆盖模型返回的应用类型。
func normalizeSuggestions(in []Suggestion, fixedAppType string) []Suggestion {
	var out []Suggestion
	seen := map[string]bool{}
	for _, s := range in {
		s.Name = normalizeName(s.Name)
		if s.Name == "" || seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		if strings.TrimSpace(s.Title) == "" {
			s.Title = s.Name
		}
		if fixedAppType != "" {
			s.AppType = fixedAppType
		} else {
			s.AppType = normalizeAppType(strings.ToLower(strings.TrimSpace(s.AppType)))
		}
		if !allowedStacksFor(s.AppType)[s.TechStack] {
			s.TechStack = defaultStackFor(s.AppType)
		}
		if s.AppType == model.AppTypeWeb {
			s.Frontend = projectsvc.NormalizeFrontend(s.Frontend)
			s.UI = projectsvc.NormalizeUI(s.Frontend, s.UI)
		} else {
			s.Frontend = ""
			s.UI = ""
		}
		if len(s.Features) > 6 {
			s.Features = s.Features[:6]
		}
		out = append(out, s)
		if len(out) == 3 {
			break
		}
	}
	return out
}

// normalizeName 把模型返回的名字规范成合法目录名。
func normalizeName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	prevDash := false
	for _, r := range n {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	n = strings.Trim(b.String(), "-")
	if len(n) > 32 {
		n = strings.Trim(n[:32], "-")
	}
	if !namePattern.MatchString(n) {
		return ""
	}
	return n
}

// fallbackSuggestions LLM 不可用时的本地兜底。
// appType 为空时，先根据想法关键词推断类型。
func fallbackSuggestions(idea, appType string) []Suggestion {
	if appType == "" {
		appType = inferAppTypeFromIdea(idea)
	}
	base := slugFromIdea(idea)

	if appType == model.AppTypeWeb {
		return withAppType(model.AppTypeWeb, []Suggestion{
			{
				Name:      base,
				Title:     "轻量版",
				TechStack: "go-vue3",
				Frontend:  "vue",
				UI:        "element-plus",
				Reason:    "无数据库依赖，最快跑起来",
				Features:  []string{"核心页面", "基础接口", "一键预览"},
			},
			{
				Name:      base + "-db",
				Title:     "标准版",
				TechStack: "go-vue3-sqlite",
				Frontend:  "vue",
				UI:        "element-plus",
				Reason:    "带本地持久化，适合中小项目",
				Features:  []string{"核心页面", "数据持久化", "用户管理"},
			},
			{
				Name:      base + "-pro",
				Title:     "生产版",
				TechStack: "go-vue3-postgres",
				Frontend:  "vue",
				UI:        "element-plus",
				Reason:    "生产级数据库，便于扩展",
				Features:  []string{"核心页面", "PostgreSQL", "可扩展架构"},
			},
		})
	}

	stack := defaultStackFor(appType)
	return withAppType(appType, []Suggestion{
		{
			Name:      base,
			Title:     "轻量版",
			TechStack: stack,
			Reason:    "先跑通核心流程，快速验证想法",
			Features:  []string{"核心页面", "基础交互", "本地数据"},
		},
		{
			Name:      base + "-plus",
			Title:     "标准版",
			TechStack: stack,
			Reason:    "补齐常用页面与数据流",
			Features:  []string{"完整页面", "数据管理", "设置页"},
		},
		{
			Name:      base + "-pro",
			Title:     "完整版",
			TechStack: stack,
			Reason:    "覆盖完整业务闭环，便于后续维护",
			Features:  []string{"完整业务闭环", "状态管理", "可扩展结构"},
		},
	})
}

func withAppType(appType string, list []Suggestion) []Suggestion {
	for i := range list {
		list[i].AppType = appType
	}
	return list
}

// inferAppTypeFromIdea 关键词兜底推断应用类型。
func inferAppTypeFromIdea(idea string) string {
	lower := strings.ToLower(idea)
	switch {
	case containsAny(lower, "小程序", "微信", "wechat", "公众号"):
		return model.AppTypeWechat
	case containsAny(lower, "安卓", "android", "apk", "手机app", "手机 app", "移动端"):
		return model.AppTypeAndroid
	case containsAny(lower, "桌面", "windows", "exe", "客户端", "装机", "本地工具", "批量重命名"):
		return model.AppTypeWindows
	default:
		return model.AppTypeWeb
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// slugFromIdea 从想法中提取 ASCII 片段作为项目名。
func slugFromIdea(idea string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(idea) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	n := strings.Trim(b.String(), "-")
	if len(n) > 26 {
		n = strings.Trim(n[:26], "-")
	}
	if !namePattern.MatchString(n) {
		n = "my-app"
	}
	return n
}
