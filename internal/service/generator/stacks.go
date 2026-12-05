package generator

// TechComponent 技术栈中的一个具体选型。
// Category 取值：language | framework | orm | database | storage | cache | registry |
// config | gateway | mq | ai | vector | frontend | build | state | network
type TechComponent struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Note     string `json:"note,omitempty"`
}

// StackDetail 一套后端/平台技术栈的明细（不含 Web 前端，Web 前端单独选择）。
type StackDetail struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	AppType    string          `json:"app_type"`
	Summary    string          `json:"summary"`
	Components []TechComponent `json:"components"`
}

// UIOption 前端 UI 组件库。
type UIOption struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// FrontendDetail 前端主框架及其生态（仅 Web）。
type FrontendDetail struct {
	ID         string          `json:"id"` // vue | react
	Name       string          `json:"name"`
	Version    string          `json:"version"`
	Summary    string          `json:"summary"`
	Components []TechComponent `json:"components"`
	UIs        []UIOption      `json:"uis"`
}

// AllStackDetails 返回所有可选后端/平台技术栈。
// 版本号与脚手架保持一致，修改脚手架时请同步更新。
func AllStackDetails() []StackDetail {
	return []StackDetail{
		{
			ID: "go-vue3", Name: "Go + Vue3", AppType: "web",
			Summary: "Go 1.22 · net/http · 内存存储",
			Components: []TechComponent{
				{"language", "Go", "1.22", ""},
				{"framework", "net/http", "标准库", "HTTP 服务"},
				{"storage", "内存", "-", "无持久化"},
			},
		},
		{
			ID: "go-vue3-sqlite", Name: "Go + Vue3 + SQLite", AppType: "web",
			Summary: "Go 1.22 · Gin 1.10 · SQLite 3.45 · GORM 1.25",
			Components: []TechComponent{
				{"language", "Go", "1.22", ""},
				{"framework", "Gin", "1.10", "HTTP 框架"},
				{"orm", "GORM", "1.25", "ORM"},
				{"database", "SQLite", "3.45", "单文件数据库"},
				{"storage", "本地文件系统", "-", "上传文件落盘"},
			},
		},
		{
			ID: "go-vue3-postgres", Name: "Go + Vue3 + Postgres", AppType: "web",
			Summary: "Go 1.22 · Gin 1.10 · PostgreSQL 16 · GORM 1.25",
			Components: []TechComponent{
				{"language", "Go", "1.22", ""},
				{"framework", "Gin", "1.10", "HTTP 框架"},
				{"orm", "GORM", "1.25", "ORM"},
				{"database", "PostgreSQL", "16", "关系型数据库"},
				{"storage", "本地文件系统", "-", "上传文件落盘"},
			},
		},
		{
			ID: "java-springboot-mp", Name: "Spring Boot + MyBatis-Plus", AppType: "web",
			Summary: "Java 17 · Spring Boot 3.3.5 · MyBatis-Plus 3.5.7 · MySQL 8.0 · Redis 7.2",
			Components: []TechComponent{
				{"language", "Java", "17", "LTS"},
				{"framework", "Spring Boot", "3.3.5", ""},
				{"framework", "Spring Web MVC", "6.1.x", "REST 接口"},
				{"orm", "MyBatis-Plus", "3.5.7", "ORM / 分页插件"},
				{"database", "MySQL", "8.0", "关系型数据库"},
				{"cache", "Redis", "7.2", "会话与热点缓存"},
				{"storage", "MinIO", "RELEASE.2024-10-13", "对象存储（可选）"},
			},
		},
		{
			ID: "java-springcloud-alibaba", Name: "Spring Cloud Alibaba", AppType: "web",
			Summary: "Java 17 · Boot 3.2.9 · SCA 2023.0.3.2 · Nacos 2.3.2 · Redis 7.2 · RocketMQ 5.1.4",
			Components: []TechComponent{
				{"language", "Java", "17", "LTS"},
				{"framework", "Spring Boot", "3.2.9", ""},
				{"framework", "Spring Cloud", "2023.0.3", ""},
				{"framework", "Spring Cloud Alibaba", "2023.0.3.2", ""},
				{"gateway", "Spring Cloud Gateway", "4.1.x", "API 网关"},
				{"framework", "OpenFeign", "4.1.x", "服务间调用"},
				{"orm", "MyBatis-Plus", "3.5.7", "ORM"},
				{"database", "MySQL", "8.0", "关系型数据库"},
				{"cache", "Redis", "7.2", "分布式缓存"},
				{"registry", "Nacos", "2.3.2", "服务注册与发现"},
				{"config", "Nacos Config", "2.3.2", "配置中心"},
				{"mq", "RocketMQ", "5.1.4", "消息队列"},
				{"storage", "MinIO", "RELEASE.2024-10-13", "对象存储"},
			},
		},
		{
			ID: "java-spring-ai", Name: "Spring Boot + Spring AI", AppType: "web",
			Summary: "Java 17 · Boot 3.4.5 · Spring AI 1.0.0 · OpenAI 兼容 · PGVector 0.7",
			Components: []TechComponent{
				{"language", "Java", "17", "LTS"},
				{"framework", "Spring Boot", "3.4.5", ""},
				{"framework", "Spring AI", "1.0.0", "ChatClient / 提示词"},
				{"ai", "OpenAI 兼容模型", "gpt-4o-mini / qwen 系列", "通过 OPENAI_BASE_URL 切换"},
				{"database", "MySQL", "8.0", "会话与业务数据（可选）"},
				{"vector", "PGVector", "0.7.4", "RAG 向量检索（可选）"},
				{"storage", "MinIO", "RELEASE.2024-10-13", "知识库文件存储（可选）"},
			},
		},
		{
			ID: "wechat-native", Name: "原生微信小程序", AppType: "wechat",
			Summary: "微信基础库 3.5 · WXML / WXSS / JS",
			Components: []TechComponent{
				{"language", "JavaScript", "ES6", ""},
				{"framework", "微信小程序基础库", "3.5.x", "WXML / WXSS 运行时"},
				{"network", "wx.request", "-", "网络请求"},
				{"backend", "自建 API", "-", "需单独部署后端"},
				{"storage", "wx.setStorage", "10MB", "本地缓存"},
			},
		},
		{
			ID: "android-kotlin-compose", Name: "Kotlin + Jetpack Compose", AppType: "android",
			Summary: "Kotlin 2.0.20 · Compose BOM 2024.09 · AGP 8.5.2 · minSdk 24",
			Components: []TechComponent{
				{"language", "Kotlin", "2.0.20", ""},
				{"framework", "Jetpack Compose", "BOM 2024.09.00", "Material 3"},
				{"build", "Android Gradle Plugin", "8.5.2", "minSdk 24 / targetSdk 34"},
				{"network", "Retrofit", "2.11", "HTTP 客户端（可选）"},
				{"database", "Room", "2.6.1", "本地数据库（可选）"},
				{"storage", "App 私有目录", "-", "文件存储"},
			},
		},
		{
			ID: "wails-vue3", Name: "Wails v2（Go + Vue3）", AppType: "windows",
			Summary: "Wails 2.9.1 · Go 1.22 · Vue 3.5",
			Components: []TechComponent{
				{"language", "Go", "1.22", ""},
				{"framework", "Wails", "2.9.1", "桌面运行时"},
				{"frontend", "Vue", "3.5", "桌面界面"},
				{"storage", "本地文件系统", "-", "直接读写磁盘"},
			},
		},
	}
}

// AllFrontendDetails 返回 Web 前端主框架与可选的 UI 组件库。
func AllFrontendDetails() []FrontendDetail {
	return []FrontendDetail{
		{
			ID: "vue", Name: "Vue", Version: "3.5",
			Summary: "Vue 3.5 · Vite 6 · Pinia 2.2",
			Components: []TechComponent{
				{"build", "Vite", "6.0", "构建工具"},
				{"state", "Pinia", "2.2", "状态管理"},
				{"network", "Axios", "1.7", "HTTP 客户端"},
			},
			UIs: []UIOption{
				{ID: "element-plus", Name: "Element Plus", Version: "2.9"},
				{ID: "ant-design-vue", Name: "Ant Design Vue", Version: "4.2"},
			},
		},
		{
			ID: "react", Name: "React", Version: "18.3",
			Summary: "React 18.3 · Vite 6 · Zustand 5",
			Components: []TechComponent{
				{"build", "Vite", "6.0", "构建工具"},
				{"state", "Zustand", "5.0", "状态管理"},
				{"network", "Axios", "1.7", "HTTP 客户端"},
				{"framework", "React Router", "6.28", "前端路由"},
			},
			UIs: []UIOption{
				{ID: "ant-design", Name: "Ant Design", Version: "5.21"},
			},
		},
	}
}

// StackDetailByID 按 ID 查找后端/平台技术栈明细。
func StackDetailByID(id string) *StackDetail {
	for _, s := range AllStackDetails() {
		if s.ID == id {
			copy := s
			return &copy
		}
	}
	return nil
}

// FrontendByID 按 ID 查找前端框架明细。
func FrontendByID(id string) *FrontendDetail {
	for _, f := range AllFrontendDetails() {
		if f.ID == id {
			copy := f
			return &copy
		}
	}
	return nil
}
