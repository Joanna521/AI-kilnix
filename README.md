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

## Web 界面

```bash
cd web && npm install && npm run build && cd ..
go run ./cmd/server -db ./data/kilnix.db -workspace ./workspace -web ./web/dist
# 打开 http://localhost:8080
```

服务端支持优雅关闭、请求体大小限制、`/health` 健康检查（含数据库状态）与静态资源安全路径校验。

## Docker 部署（云服务器）

```bash
cp .env.example .env        # 可选：填写 LLM Key / 端口
docker compose up -d --build
curl http://127.0.0.1:8080/health
```

浏览器访问 `http://<服务器公网IP>:8080` 即可验收。数据持久化在 `kilnix-data` 卷，生成的 Git 项目保存在 `kilnix-workspace` 卷。

- 生产环境建议用 Nginx/Caddy 反向代理并启用 HTTPS，只暴露 80/443。
- SQLite 为单机存储，请保持单实例运行，不要水平扩容多个副本。
- 升级：`git pull && docker compose up -d --build`；数据库自动迁移。
- 查看日志：`docker compose logs -f kilnix`。

## 配置（环境变量）

| 变量 | 默认值 | 说明 |
|---|---|---|
| `KILNIX_LLM_PROVIDER` | `auto` | `dashscope` / `deepseek` / `openai` / `ollama` / `zhipu` |
| `KILNIX_LLM_API_KEY` | 空 | 也兼容各厂商标准变量（如 `DASHSCOPE_API_KEY`） |
| `KILNIX_LLM_BASE_URL` | 按厂商 | OpenAI 兼容端点 |
| `KILNIX_LLM_MODEL` | 按厂商 | 模型名 |
| `KILNIX_LLM_MAX_TOKENS` | `8192` | 单次响应最大 token 数 |
| `KILNIX_LLM_TIMEOUT` | `300` | 单次请求超时（秒） |
| `KILNIX_GITEE_TOKEN` / `KILNIX_GITHUB_TOKEN` | 空 | Git 推送凭据 |
| `KILNIX_CORS_ORIGIN` | `*` | 前端跨域来源，生产环境建议收紧 |

> 安全与并发：项目名与 AI 生成的文件路径都会校验并限制在工作目录内；同一项目的演进请求串行执行，避免并发写坏 Git 仓库；LLM 请求对 429/5xx 自动退避重试。

## 本地开发

```bash
go mod tidy
go run ./cmd/kilnix --help
make build
```

> 国内网络若拉不到依赖，先设代理：`go env -w GOPROXY=https://goproxy.cn,direct`

## 许可证

MIT © Kilnix contributors
