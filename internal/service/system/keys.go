package system

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/kilnix/kilnix/internal/model"
	"github.com/kilnix/kilnix/internal/repo"
)

// masterKey 32 字节，AES-256-GCM。
var (
	masterKeyOnce sync.Once
	masterKey     []byte
	masterKeyErr  error
)

// ensureMasterKey 确保 data/.secret 存在且加载到内存；
// 首次启动自动生成 32 字节随机值并以 0o600 写入。
func ensureMasterKey(dataDir string) ([]byte, error) {
	masterKeyOnce.Do(func() {
		path := filepath.Join(dataDir, ".secret")
		if data, err := os.ReadFile(path); err == nil && len(data) == 32 {
			masterKey = data
			return
		}
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			masterKeyErr = fmt.Errorf("创建 secret 目录失败: %w", err)
			return
		}
		masterKey = make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, masterKey); err != nil {
			masterKeyErr = err
			return
		}
		if err := os.WriteFile(path, masterKey, 0o600); err != nil {
			masterKeyErr = err
		}
	})
	return masterKey, masterKeyErr
}

// encryptKey AES-256-GCM 加密；输出 = base64(nonce_12_bytes || ciphertext_with_tag)。
func encryptKey(key, plaintext string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptKey 反向操作。
func decryptKey(key, ciphertextB64 string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("密文过短")
	}
	nonce, ct := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("解密失败(密钥不匹配或数据损坏): %w", err)
	}
	return string(pt), nil
}

// SaveProviderKey 把明文 key 加密后存入 DB；空字符串表示删除。
// 真正的原子 Upsert：ON CONFLICT(provider) DO UPDATE。
func SaveProviderKey(provider, plaintext, dataDir string) error {
	if repo.DB == nil {
		return errors.New("数据库未初始化")
	}
	mk, err := ensureMasterKey(dataDir)
	if err != nil {
		return err
	}
	if plaintext == "" {
		return repo.DB.Where("provider = ?", provider).Delete(&model.ProviderKey{}).Error
	}
	cipher, err := encryptKey(string(mk), plaintext)
	if err != nil {
		return err
	}
	pk := model.ProviderKey{Provider: provider, KeyCipher: cipher}
	return repo.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "provider"}},
		DoUpdates: clause.AssignmentColumns([]string{"key_cipher", "updated_at"}),
	}).Create(&pk).Error
}

// LoadProviderKey 从 DB 读取并解密；找不到返回 ("", nil)。
func LoadProviderKey(provider, dataDir string) (string, error) {
	if repo.DB == nil {
		return "", nil
	}
	mk, err := ensureMasterKey(dataDir)
	if err != nil {
		return "", err
	}
	var row model.ProviderKey
	if err := repo.DB.Where("provider = ?", provider).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	return decryptKey(string(mk), row.KeyCipher)
}

// HasProviderKey 判断 DB 里有没有这个 provider 的 key（不解密）。
func HasProviderKey(provider string) bool {
	if repo.DB == nil {
		return false
	}
	var cnt int64
	repo.DB.Model(&model.ProviderKey{}).Where("provider = ?", provider).Count(&cnt)
	return cnt > 0
}
