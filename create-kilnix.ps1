# ============================================================
#  Kilnix 项目脚手架生成脚本 (Windows / PowerShell)
#  用法:
#    1) 把本脚本放到 E:\project\ 下 (或任意目录)
#    2) 打开 PowerShell, cd 到该目录
#    3) 执行:  powershell -ExecutionPolicy Bypass -File .\create-kilnix.ps1
#  会在当前目录创建 kilnix\ 并写入全部项目文件。
#  若已存在 E:\project\kilnix, 脚本会提示是否覆盖。
# ============================================================

$ErrorActionPreference = "Stop"
$Root = Join-Path (Get-Location) "kilnix"

if (Test-Path $Root) {
    $ans = Read-Host "目录 $Root 已存在, 是否覆盖? (y/N)"
    if ($ans -ne "y" -and $ans -ne "Y") { Write-Host "已取消"; exit 0 }
    Remove-Item -Recurse -Force $Root
}
New-Item -ItemType Directory -Force -Path $Root | Out-Null

function Write-File($relPath, $content) {
    $full = Join-Path $Root $relPath
    $dir = Split-Path $full -Parent
    if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    # 用 UTF-8 无 BOM 写入
    $enc = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($full, $content, $enc)
    Write-Host "  + $relPath"
}

Write-Host "==> 正在生成 Kilnix 项目文件到 $Root"

# ---------------- go.mod ----------------
Write-File "go.mod" @'
module github.com/kilnix/kilnix

go 1.22

require (
	github.com/spf13/cobra v1.8.1
)
'@

# ---------------- cmd/kilnix/main.go ----------------
Write-File "cmd/kilnix/main.go" @'
package main

import (
	"fmt"
	"os"

	"github.com/kilnix/kilnix/internal/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
'@

# ---------------- internal/cli/root.go ----------------
Write-File "internal/cli/root.go" @'
package cli

import (
	"github.com/spf13/cobra"
)

// NewRootCmd 构造 kilnix 根命令并挂载所有子命令。
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "kilnix",
		Short:         "Kilnix — 把想法烧制成可上线的软件产品",
		Long:          "Kilnix 是一个面向开发者的 AI 代码工坊。需求进，可维护的 Go+Vue3 工程出。\n\n不是一次性 Demo 生成器：每个文件可改、每一层可审查。",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		newNewCmd(),
		newBuildCmd(),
		newDeployCmd(),
		newDoctorCmd(),
		newVersionCmd(),
	)
	return root
}
'@

# ---------------- internal/cli/new.go ----------------
Write-File "internal/cli/new.go" @'
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newNewCmd: kilnix new <name> —— 问答收集需求, 生成 PRD + 数据模型 (kilnix.yaml)
func newNewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "new <name>",
		Short: "新建项目: 收集需求 → 生成 PRD + 数据模型",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			fmt.Printf("🔥 Kilnix: 正在为项目 [%s] 收集需求...\n", name)
			fmt.Println("   (占位实现) 后续将: 交互式问答 → 生成 kilnix.yaml(PRD+数据模型)")
			return nil
		},
	}
}
'@

# ---------------- internal/cli/build.go ----------------
Write-File "internal/cli/build.go" @'
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newBuildCmd: kilnix build —— 分层生成代码, 沙箱编译, 自动修复
func newBuildCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "build",
		Short: "分层生成代码, 沙箱编译, 自动修复 (最多2轮)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("🔥 Kilnix: 开始构建...")
			fmt.Println("   (占位实现) 后续将: 读取 kilnix.yaml → 分层生成 → 沙箱 go build → 自动修复")
			return nil
		},
	}
}
'@

# ---------------- internal/cli/deploy.go ----------------
Write-File "internal/cli/deploy.go" @'
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newDeployCmd: kilnix deploy —— 产出可部署产物
func newDeployCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "deploy",
		Short: "产出可部署产物 (docker-compose / 云端)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("🔥 Kilnix: 正在生成部署产物...")
			fmt.Println("   (占位实现) 后续将: 生成 docker-compose / 部署包")
			return nil
		},
	}
}
'@

# ---------------- internal/cli/doctor.go ----------------
Write-File "internal/cli/doctor.go" @'
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newDoctorCmd: kilnix doctor —— 检查环境/沙箱/API Key
func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "检查环境、沙箱、API Key",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("🔥 Kilnix doctor")
			fmt.Println("   - Go toolchain : (待检测)")
			fmt.Println("   - Docker 沙箱  : (待检测)")
			fmt.Println("   - LLM API Key  : (待检测)")
			return nil
		},
	}
}
'@

# ---------------- internal/cli/version.go ----------------
Write-File "internal/cli/version.go" @'
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

const version = "0.0.1"

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "打印 Kilnix 版本",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Printf("kilnix %s\n", version)
			return nil
		},
	}
}
'@

# ---------------- Makefile ----------------
Write-File "Makefile" @'
BINARY := kilnix
PKG := ./cmd/kilnix

.PHONY: build run tidy clean fmt vet test

build:
	go build -o $(BINARY) $(PKG)

run:
	go run $(PKG) $(ARGS)

tidy:
	go mod tidy

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -f $(BINARY)
'@

# ---------------- .gitignore ----------------
Write-File ".gitignore" @'
# Go
/bin/
/dist/
/kilnix
*.exe
*.test
*.out
*.log

# 生成物 / 缓存
/tmp/
*.tmp

# 环境变量 / 密钥
.env
.env.*

# IDE
.idea/
.vscode/
*.swp

# OS
.DS_Store
Thumbs.db
'@

# ---------------- README.md (中文) ----------------
Write-File "README.md" @'
# Kilnix

> **把想法，烧制成可上线的软件产品。**

Kilnix 是一个面向开发者的 **AI 代码工坊**。你描述想做什么，Kilnix 会为你
锻造出一个**完整、可运行、可维护**的工程——而不是一段跑不起来的 Demo。
每个文件都能改，每一层都能审查，产出的是一个你能直接接手、持续迭代的真实 Git 仓库。

## 为什么是 Kilnix

- **结构化，而非变魔术** —— 先把一句话需求变成可编辑的 PRD + 数据模型，再动代码。
- **分层清晰，而非一团乱麻** —— 严格生成 `handler → service → dao` 三层，符合 gofmt。
- **能跑，而非看着像** —— 隔离沙箱编译，编译不过自动修复（最多 2 轮）。
- **属于你，而非黑盒** —— 标准 Go + Vue3 工程，Git 仓库交付，无锁定。

## 安装

```bash
go install github.com/kilnix/kilnix@latest
```

## 快速开始

```bash
kilnix new my-app      # 1. 描述应用 → 生成 kilnix.yaml
kilnix build           # 2. 分层生成 + 沙箱编译 + 自动修复
kilnix deploy          # 3. 产出部署产物
```

## 命令

| 命令 | 作用 |
|---|---|
| `kilnix new <name>` | 新建项目：问答 → PRD + 数据模型 |
| `kilnix build` | 分层生成、沙箱编译、自动修复 |
| `kilnix deploy` | 产出可部署产物 |
| `kilnix doctor` | 检查环境、沙箱、API Key |
| `kilnix version` | 打印版本 |

## 本地开发

```bash
go mod tidy
go run ./cmd/kilnix --help
make build
```

## 许可证

MIT © Kilnix contributors
'@

Write-Host ""
Write-Host "==> 生成完成 ✅"
Write-Host ""
Write-Host "下一步:"
Write-Host "  cd $Root"
Write-Host "  go mod tidy"
Write-Host "  go run ./cmd/kilnix --help"
Write-Host ""
Write-Host "提示: 若 go mod tidy 拉不到 cobra, 请确认已配置 GOPROXY (如 https://goproxy.cn)"
