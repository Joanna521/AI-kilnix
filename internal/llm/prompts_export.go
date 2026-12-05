package llm

import "strings"

// SystemPrompt 返回默认（Web）system prompt。
func SystemPrompt() string { return systemPromptWeb }

// SystemPromptFor 按应用类型返回对应的 system prompt。
// appType: web | wechat | android | windows
func SystemPromptFor(appType string) string {
	switch appType {
	case "wechat":
		return systemPromptWechat
	case "android":
		return systemPromptAndroid
	case "windows":
		return systemPromptWindows
	default:
		return systemPromptWeb
	}
}

// SystemPromptAuto 返回「自动判断应用类型」场景的 system prompt。
func SystemPromptAuto() string { return systemPromptAuto }

// SystemPromptForStack 按应用类型 + 技术栈返回 system prompt。
// Java 技术栈优先匹配，其它情况回落到按应用类型的默认约定。
func SystemPromptForStack(appType, techStack string) string {
	switch techStack {
	case "java-springboot-mp":
		return systemPromptJavaSpringBoot
	case "java-springcloud-alibaba":
		return systemPromptJavaCloud
	case "java-spring-ai":
		return systemPromptJavaSpringAI
	}
	return SystemPromptFor(appType)
}

// SystemPromptForProject 在技术栈基础上拼接前端框架与 UI 组件库约定。
// 仅 Web 项目需要前端约定；非 Web 类型原样返回。
func SystemPromptForProject(appType, techStack, frontend, ui string) string {
	base := SystemPromptForStack(appType, techStack)
	if appType != "web" {
		return base
	}
	if frontend == "react" {
		return base + frontendPromptReact
	}
	uiLabel := "Element Plus 2.x"
	if ui == "ant-design-vue" {
		uiLabel = "Ant Design Vue 4.x"
	}
	return base + strings.ReplaceAll(frontendPromptVue, "{{UI}}", uiLabel)
}

// SystemPromptForProjectWithCustom 在项目提示词基础上追加用户自定义技术选型。
// custom 是已格式化的技术选型文本，为空时不追加。
func SystemPromptForProjectWithCustom(appType, techStack, frontend, ui, custom string) string {
	base := SystemPromptForProject(appType, techStack, frontend, ui)
	if strings.TrimSpace(custom) == "" {
		return base
	}
	return base + "\n## 用户自定义技术选型（优先遵循）\n" + custom + "\n"
}

// PlanUserPrompt 返回 Plan 轮的 user prompt 模板（含 {{.xxx}} 占位符）。
func PlanUserPrompt() string { return planUserPrompt }

// FileUserPrompt 返回逐文件轮的 user prompt 模板。
func FileUserPrompt() string { return fileUserPrompt }

// SuggestPrompt 渲染固定应用类型的方案推荐 prompt。
// appTypeValue 是固定的类型值（web/wechat/android/windows），空表示自动推荐。
func SuggestPrompt(idea, appTypeValue, appTypeLabel, stackOptions, defaultStack string) string {
	if strings.TrimSpace(appTypeValue) == "" {
		return strings.ReplaceAll(suggestAutoPrompt, "{{.Idea}}", idea)
	}
	p := strings.ReplaceAll(suggestPrompt, "{{.Idea}}", idea)
	p = strings.ReplaceAll(p, "{{.AppTypeLabel}}", appTypeLabel)
	p = strings.ReplaceAll(p, "{{.AppTypeValue}}", appTypeValue)
	p = strings.ReplaceAll(p, "{{.StackOptions}}", stackOptions)
	p = strings.ReplaceAll(p, "{{.DefaultStack}}", defaultStack)
	return p
}
