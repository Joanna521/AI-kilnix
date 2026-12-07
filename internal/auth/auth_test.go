package auth

import (
	"path/filepath"
	"testing"

	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
)

func TestPasswordAndToken(t *testing.T) {
	if err := Init(t.TempDir()); err != nil {
		t.Fatalf("init: %v", err)
	}
	hash, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !CheckPassword(hash, "admin123") {
		t.Fatal("正确密码校验失败")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("错误密码不应通过")
	}

	u := &model.User{ID: 1, Username: "admin", Role: model.RoleSuperAdmin}
	token, err := IssueToken(u)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	claims, err := ParseToken(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.UserID != 1 || claims.Username != "admin" || claims.Role != model.RoleSuperAdmin {
		t.Fatalf("claims 不正确: %+v", claims)
	}
	if _, err := ParseToken(token + "x"); err == nil {
		t.Fatal("篡改令牌应校验失败")
	}
}

func TestSeedUsers(t *testing.T) {
	dataDir := t.TempDir()
	if err := repo.Init(repo.Config{Path: filepath.Join(dataDir, "test.db")}); err != nil {
		t.Fatalf("db init: %v", err)
	}
	defer func() {
		if sqlDB, err := repo.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()
	if err := repo.AutoMigrate(model.AllModels()...); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := Init(dataDir); err != nil {
		t.Fatalf("auth init: %v", err)
	}
	if err := SeedUsers(); err != nil {
		t.Fatalf("seed: %v", err)
	}

	admin, err := repo.GetUserByUsername("admin")
	if err != nil {
		t.Fatalf("admin missing: %v", err)
	}
	if admin.Role != model.RoleSuperAdmin || !CheckPassword(admin.PasswordHash, "admin123") {
		t.Fatalf("超管账号不正确: role=%s", admin.Role)
	}

	user, err := repo.GetUserByUsername("user")
	if err != nil {
		t.Fatalf("user missing: %v", err)
	}
	if user.Role != model.RoleUser || !CheckPassword(user.PasswordHash, "user123") {
		t.Fatalf("普通账号不正确: role=%s", user.Role)
	}
}
