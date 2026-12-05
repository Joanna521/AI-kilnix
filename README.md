# Kilnix

> **把想法，烧制成可上线的软件产品。**

Kilnix 是一个面向开发者的 **AI 软件工坊**。你描述想做什么，Kilnix 会为你
锻造出一个**完整、可运行、可维护**的工程——而不是一段跑不起来的 Demo。
每个文件都能改，每一层都能审查，产出的是一个你能直接接手、持续迭代的真实 Git 仓库。

## 为什么是 Kilnix

- **结构化，而非变魔术** —— 先把一句话需求变成可编辑的 PRD + 数据模型，再动代码。
- **分层清晰，而非一团乱麻** —— 严格生成 `handler → service → dao` 三层，符合 gofmt。
- **能跑，而非看着像** —— 隔离沙箱编译，编译不过自动修复（最多 2 轮）。
- **属于你，而非黑盒** —— 标准 Go + Vue3 工程，Git 仓库交付，无锁定。

## 目录结构

```
kilnix/
├── cmd/kilnix/main.go        # 入口
├── internal/cli/             # 子命令实现
│   ├── root.go
│   ├── new.go
│   ├── build.go
│   ├── deploy.go
│   ├── doctor.go
│   └── version.go
├── go.mod
├── Makefile
├── README.md
└── .gitignore
```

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

> 国内网络若拉不到依赖，先设代理：`go env -w GOPROXY=https://goproxy.cn,direct`

## 许可证

MIT © Kilnix contributors
