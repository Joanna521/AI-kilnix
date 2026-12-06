// Package repo 封装数据库连接与 SQLite 特有的初始化配置。
// 使用 pure-Go 的 modernc.org/sqlite，CGO_ENABLED=0 也能编译（Windows 友好）。
package repo

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	sqlitedial "gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	_ "modernc.org/sqlite" // 注册 "sqlite" driver（pure Go，无 CGO 依赖）
)

// DB 全局数据库句柄，服务启动时初始化一次。
var DB *gorm.DB

// Config 数据库配置。
type Config struct {
	Path  string // SQLite 文件路径，默认 ./data/kilnix.db
	Debug bool   // 开启 GORM 调试日志
}

// Init 初始化 SQLite 连接 + 关键 pragma + AutoMigrate。
// 使用 WAL + busy_timeout + foreign_keys 组合，降低写入冲突概率。
// modernc.org/sqlite 的 DSN 格式：文件路径?pragma=xxx&pragma=yyy
func Init(cfg Config) error {
	if cfg.Path == "" {
		cfg.Path = "./data/kilnix.db"
	}

	dir := filepath.Dir(cfg.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 SQLite 目录 %s 失败: %w", dir, err)
	}

	// modernc DSN：多个 pragma 通过 query string 传入
	dsn := fmt.Sprintf("%s?pragma=journal_mode(WAL)&pragma=busy_timeout(5000)&pragma=foreign_keys(ON)&pragma=synchronous(NORMAL)", cfg.Path)

	// 先用 database/sql 打开（走 modernc driver），拿到 *sql.DB
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	// WAL 模式下读可以并发，写由 SQLite + busy_timeout 串行化；
	// 保留少量连接池可避免长任务期间读请求被全部阻塞。
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	logLevel := logger.Warn
	if cfg.Debug {
		logLevel = logger.Info
	}

	// 把已打开的 *sql.DB 交给 GORM sqlite Dialector
	db, err := gorm.Open(&sqlitedial.Dialector{Conn: sqlDB}, &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	})
	if err != nil {
		return fmt.Errorf("GORM 打开 SQLite 失败: %w", err)
	}

	DB = db
	return nil
}

// AutoMigrate 自动建表。
func AutoMigrate(models ...interface{}) error {
	if DB == nil {
		return fmt.Errorf("数据库未初始化")
	}
	return DB.AutoMigrate(models...)
}

// Healthy 检查数据库连接是否可用。
func Healthy() bool {
	if DB == nil {
		return false
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return false
	}
	return sqlDB.Ping() == nil
}
