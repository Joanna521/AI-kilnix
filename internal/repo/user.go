package repo

import (
	"github.com/kilnix/kilnix/internal/model"
)

// CreateUser 创建用户。
func CreateUser(u *model.User) error {
	return DB.Create(u).Error
}

// GetUserByUsername 按用户名查询。
func GetUserByUsername(username string) (*model.User, error) {
	var u model.User
	if err := DB.Where("username = ?", username).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserByID 按 ID 查询。
func GetUserByID(id uint) (*model.User, error) {
	var u model.User
	if err := DB.First(&u, id).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

// UpdateUser 保存用户修改。
func UpdateUser(u *model.User) error {
	return DB.Save(u).Error
}

// CountUsers 统计用户数，用于判断是否需要初始化默认用户。
func CountUsers() (int64, error) {
	var n int64
	err := DB.Model(&model.User{}).Count(&n).Error
	return n, err
}
