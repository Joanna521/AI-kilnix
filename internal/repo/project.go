package repo

import (
	"github.com/kilnix/kilnix/internal/model"
)

// CreateProject 创建项目。
func CreateProject(p *model.Project) error {
	return DB.Create(p).Error
}

// GetProject 按 ID 查询项目。
func GetProject(id uint) (*model.Project, error) {
	var p model.Project
	if err := DB.First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// ListProjects 返回项目列表。userID=0 表示超管，返回全部。
func ListProjects(userID uint) ([]model.Project, error) {
	var projects []model.Project
	q := DB.Order("updated_at desc")
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	if err := q.Find(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}

// UpdateProject 更新项目字段。
func UpdateProject(p *model.Project) error {
	return DB.Save(p).Error
}

// DeleteProject 软删除项目。
func DeleteProject(id uint) error {
	return DB.Delete(&model.Project{}, id).Error
}
