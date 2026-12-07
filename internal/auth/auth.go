// Package auth 提供密码哈希、登录令牌与默认账号初始化。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
)

// TokenTTL 登录令牌有效期。
const TokenTTL = 7 * 24 * time.Hour

// Claims 登录令牌载荷。
type Claims struct {
	UserID   uint   `json:"uid"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Exp      int64  `json:"exp"`
}

var secret []byte

// Init 初始化令牌签名密钥，持久化到数据目录。
func Init(dataDir string) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dataDir, "auth_secret")
	data, err := os.ReadFile(path)
	if err == nil && len(data) >= 16 {
		secret = data
		return nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		return err
	}
	secret = buf
	return nil
}

// HashPassword 生成 bcrypt 哈希。
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckPassword 校验密码。
func CheckPassword(hash, password string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// IssueToken 为用户签发登录令牌。
func IssueToken(u *model.User) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("auth 尚未初始化")
	}
	claims := Claims{
		UserID:   u.ID,
		Username: u.Username,
		Role:     u.Role,
		Exp:      time.Now().Add(TokenTTL).Unix(),
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// ParseToken 校验并解析令牌。
func ParseToken(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid token")
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return nil, errors.New("invalid token signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("token expired")
	}
	return &claims, nil
}

// SeedUsers 确保超管与普通测试账号存在。
//   超管：admin / admin123（super_admin）
//   普通：user  / user123 （user）
var seedAccounts = []struct {
	Username string
	Password string
	Email    string
	Role     string
}{
	{"admin", "admin123", "admin@local", model.RoleSuperAdmin},
	{"user", "user123", "user@local", model.RoleUser},
}

// SeedUsers 创建或修正默认账号。
func SeedUsers() error {
	for _, acc := range seedAccounts {
		u, err := repo.GetUserByUsername(acc.Username)
		if err != nil {
			hash, herr := HashPassword(acc.Password)
			if herr != nil {
				return herr
			}
			if err := repo.CreateUser(&model.User{
				Username:     acc.Username,
				Email:        acc.Email,
				PasswordHash: hash,
				Role:         acc.Role,
			}); err != nil {
				return fmt.Errorf("创建用户 %s 失败: %w", acc.Username, err)
			}
			continue
		}
		changed := false
		if u.PasswordHash == "" {
			hash, herr := HashPassword(acc.Password)
			if herr != nil {
				return herr
			}
			u.PasswordHash = hash
			changed = true
		}
		if u.Role != acc.Role {
			u.Role = acc.Role
			changed = true
		}
		if u.Email == "" {
			u.Email = acc.Email
			changed = true
		}
		if changed {
			if err := repo.UpdateUser(u); err != nil {
				return err
			}
		}
	}
	return nil
}

// NewSecretForTest 仅用于测试。
func NewSecretForTest() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
