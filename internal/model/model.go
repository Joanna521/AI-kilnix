// Package model 定义 Kilnix 的核心数据模型，所有模型都通过 GORM 映射到 SQLite。
package model

import (
	"time"

	"gorm.io/gorm"
)

// 用户角色
const (
	RoleSuperAdmin = "super_admin" // 超管：全部功能 + 系统配置 + 对话改源码
	RoleUser       = "user"        // 普通用户：业务功能
)

// User 用户表。单机模式下可以只有一个用户；后续接入多用户时扩展。
type User struct {
	ID           uint           `gorm:"primarykey" json:"id"`
	Username     string         `gorm:"uniqueIndex;size:64;not null" json:"username"`
	Email        string         `gorm:"uniqueIndex;size:128;not null" json:"email"`
	PasswordHash string         `gorm:"size:255;not null" json:"-"`
	Role         string         `gorm:"size:32;not null;default:user" json:"role"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// 应用类型
const (
	AppTypeWeb     = "web"     // Web 网站
	AppTypeWechat  = "wechat"  // 微信小程序
	AppTypeAndroid = "android" // 安卓应用
	AppTypeWindows = "windows" // Windows 桌面应用
)

// TechItem 用户自定义的技术选型项（仅保存被覆盖的技术名与版本）。
type TechItem struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Note     string `json:"note,omitempty"`
}

// Project 一个 Project = 一个应用 + 一个内部 Git 仓库。
type Project struct {
	ID             uint           `gorm:"primarykey" json:"id"`
	UserID         uint           `gorm:"index;not null" json:"user_id"`
	Name           string         `gorm:"size:128;not null" json:"name"`
	Description    string         `gorm:"size:512" json:"description"`
	AppType        string         `gorm:"size:32;not null;default:web" json:"app_type"` // web | wechat | android | windows
	TechStack      string         `gorm:"size:64;not null;default:go-vue3" json:"tech_stack"`
	Frontend       string         `gorm:"size:32;not null;default:vue" json:"frontend"`    // vue | react（仅 web）
	UI             string         `gorm:"size:32;not null;default:element-plus" json:"ui"` // element-plus | ant-design-vue | ant-design
	CustomTech     string         `gorm:"type:text" json:"custom_tech"`                    // JSON 数组，用户自定义技术选型
	GitPath        string         `gorm:"size:512;not null" json:"git_path"`
	CurrentPRDVer  string         `gorm:"size:32;not null;default:v0" json:"current_prd_version"`
	Status         string         `gorm:"size:32;not null;default:init" json:"status"` // init | generating | ready | broken
	LastCommitHash string         `gorm:"size:64" json:"last_commit_hash"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

// Evolution 演进记录：AI 对项目的每一次改动都会留下一条记录。
// 比 git log 多了 AI 上下文（触发文本、模型、PRD 版本等）。
type Evolution struct {
	ID               uint      `gorm:"primarykey" json:"id"`
	ProjectID        uint      `gorm:"index;not null" json:"project_id"`
	TriggerType      string    `gorm:"size:32;not null" json:"trigger_type"` // create | maintain | fix | refactor
	TriggerText      string    `gorm:"size:2048" json:"trigger_text"`
	PRDVersion       string    `gorm:"size:32" json:"prd_version"`
	CommitHash       string    `gorm:"size:64;not null" json:"commit_hash"`
	ParentCommitHash string    `gorm:"size:64" json:"parent_commit_hash"`
	ChangedFiles     string    `gorm:"type:text" json:"changed_files"`                       // JSON 数组
	BuildStatus      string    `gorm:"size:16;not null;default:unknown" json:"build_status"` // success | failed | unknown
	TestResult       string    `gorm:"size:16;not null;default:unknown" json:"test_result"`
	AIModel          string    `gorm:"size:64" json:"ai_model"`
	CreatedAt        time.Time `json:"created_at"`
}

// PRDVersion PRD 的每个版本快照。
type PRDVersion struct {
	ID           uint      `gorm:"primarykey" json:"id"`
	ProjectID    uint      `gorm:"index;not null" json:"project_id"`
	Version      string    `gorm:"size:32;not null" json:"version"`
	Content      string    `gorm:"type:text;not null" json:"content"` // kilnix.yaml 原始文本
	DiffFromPrev string    `gorm:"type:text" json:"diff_from_prev"`
	CreatedAt    time.Time `json:"created_at"`
}

// Build 构建记录：每次沙箱编译的结果。
type Build struct {
	ID          uint      `gorm:"primarykey" json:"id"`
	ProjectID   uint      `gorm:"index;not null" json:"project_id"`
	EvolutionID uint      `gorm:"index" json:"evolution_id"`
	CommitHash  string    `gorm:"size:64;not null" json:"commit_hash"`
	Status      string    `gorm:"size:16;not null" json:"status"` // success | failed
	Log         string    `gorm:"type:text" json:"log"`
	DurationMs  int64     `json:"duration_ms"`
	CreatedAt   time.Time `json:"created_at"`
}

// ProviderKey 大模型供应商 API Key 的加密存储表。
// 每个 provider 最多一条（uniqueIndex）。
// KeyCipher = base64(nonce_12_bytes || aes-gcm-ciphertext)
// 主密钥存 data/.secret（0o600），首次启动自动生成。
type ProviderKey struct {
	ID        uint      `gorm:"primarykey" json:"-"`
	Provider  string    `gorm:"uniqueIndex;size:64;not null" json:"provider"`
	KeyCipher string    `gorm:"type:text;not null" json:"-"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AllModels 返回所有模型，用于 AutoMigrate。
func AllModels() []interface{} {
	return []interface{}{
		&User{},
		&Project{},
		&Evolution{},
		&PRDVersion{},
		&Build{},
		&ProviderKey{},
	}
}
