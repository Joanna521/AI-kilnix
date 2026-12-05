package repo

import (
	"github.com/kilnix/kilnix/internal/model"
)

// CreateEvolution 创建演进记录。
func CreateEvolution(e *model.Evolution) error {
	return DB.Create(e).Error
}

// ListEvolutions 列出项目的演进历史（按时间倒序）。
func ListEvolutions(projectID uint, limit int) ([]model.Evolution, error) {
	var evos []model.Evolution
	q := DB.Where("project_id = ?", projectID).Order("created_at desc")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Find(&evos).Error; err != nil {
		return nil, err
	}
	return evos, nil
}

// CreatePRDVersion 保存 PRD 快照。
func CreatePRDVersion(v *model.PRDVersion) error {
	return DB.Create(v).Error
}

// GetLatestPRD 获取项目最新 PRD 版本。
func GetLatestPRD(projectID uint) (*model.PRDVersion, error) {
	var v model.PRDVersion
	if err := DB.Where("project_id = ?", projectID).Order("created_at desc").First(&v).Error; err != nil {
		return nil, err
	}
	return &v, nil
}

// CreateBuild 保存构建记录。
func CreateBuild(b *model.Build) error {
	return DB.Create(b).Error
}
