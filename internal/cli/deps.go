package cli

import (
	"fmt"

	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
	"github.com/kilnix/kilnix/internal/service/generator"
	projectsvc "github.com/kilnix/kilnix/internal/service/project"
)

// initDBCLI 给 CLI 单独初始化数据库（CLI 默认和 server 共用 ./data/kilnix.db）。
func initDBCLI() error {
	return repo.Init(repo.Config{Path: "./data/kilnix.db"})
}

// ensureRepoInit 给 doctor 用的轻量 DB 检查。
func ensureRepoInit() error {
	return initDBCLI()
}

// modelAll 返回需要迁移的所有模型。
func modelAll() []interface{} {
	return model.AllModels()
}

// newProjectService 创建项目服务实例（CLI + AutoMigrate）。
func newProjectService() *projectsvc.Service {
	if err := initDBCLI(); err != nil {
		panic(fmt.Sprintf("初始化数据库失败: %v", err))
	}
	_ = repo.AutoMigrate(model.AllModels()...)
	return projectsvc.New("./workspace")
}

// newGeneratorService 创建演进服务实例。CLI 暂用模板（nil 表示不启用 LLM）。
func newGeneratorService() *generator.Service {
	ps := newProjectService()
	return generator.New(ps, nil, "")
}

// projectCreateReq 构造 CreateRequest。
func projectCreateReq(name, desc, stack string) projectsvc.CreateRequest {
	return projectsvc.CreateRequest{
		UserID:      1, // CLI 单机模式固定 user_id=1
		Name:        name,
		Description: desc,
		TechStack:   stack,
	}
}

// evolveReq 构造 EvolveRequest。
func evolveReq(projectID uint, instruction, triggerType string) generator.EvolveRequest {
	return generator.EvolveRequest{
		ProjectID:   projectID,
		Instruction: instruction,
		TriggerType: triggerType,
	}
}
