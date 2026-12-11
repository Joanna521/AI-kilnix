# Agent North Star
kilnix — AI 驱动的项目生成与演进平台。写可维护、可运行、安全的代码，不破坏架构边界。

## Stack
- Backend: Go 1.26, Gin, GORM, SQLite (modernc.org/sqlite, CGO_ENABLED=0)
- Frontend: Vue 3 + TypeScript + Vite + Tailwind + Monaco
- CLI: cobra; Runner: os/exec + port picker; Security: AES-256-GCM keyring

## Entry Points
- 后端: `go run ./cmd/server/main.go` (config.yaml addr, 默认 :9000)
- 前端: `cd web && npm run dev` (vite) / `npm run build` (dist)
- 构建: `go build ./... && go vet ./...` 后端 + `npm run build` 前端
- 测试: `go test ./...` (6 个 *_test.go)

## Architecture Boundaries
- `internal/api/` — HTTP 层，只做路由/鉴权/参数校验，不写业务
- `internal/service/` — 业务层（generator / runner / system / project / debugger）
- `internal/repo/` — GORM DB 访问（project / evolution / user）
- `internal/llm/` — OpenAI 兼容客户端 + prompts，不知道具体 UI
- `internal/safepath/` — 路径越界防护，**所有**文件写入必经此处
- `workspace/` — AI 生成的项目，**不在**编译/版本控制范围内

## Hard Constraints
- 禁止推送到 `master` 分支（用 `feat/*` 或 `fix/*`）
- 禁止在 config.yaml / config.json 写 api_key（AES-256-GCM 存 SQLite provider_keys 表）
- 所有文件路径解析必须走 `safepath.ResolveWithin` / `safepath.EnsureWithin`
- runner 启动命令前必须经过 `guard.CheckCommand`（禁止 rm -rf / pipe-to-shell / chmod 777）
- 修改同一个 Go 包后必须 `go vet ./... && go build ./...` 通过才能算 done

## Stop Rules
- 同一报错修了 3 次？停下问人类
- 改了 safepath / guard 相关代码？必须手动跑 `go test ./internal/safepath/...` 和 trace 验证
- 涉及 runner 端口分配？必须确认 patchGoHardcodedPort 和 waitPortReady 没被破坏

## Harness Hooks Active
- **PreToolUse**: `scripts/harness/security_guard.go` 拦截危险 shell 命令
- **PostToolUse**: `internal/harness/trace.go` 每次 runner/generator/LLM 调用写 data/trace.jsonl
- **Stop**: `scripts/harness/quality_gate.ps1` 在 agent 说 done 前强制 go vet + go build + go test
- **Runtime**: `internal/service/runner/service.go` waitPortReady + patchGoHardcodedPort 端口护栏

## Quality Signals
- ✅ go vet 0 errors
- ✅ go build 0 errors
- ✅ go test ./... 通过
- ✅ npm run build 通过
- ✅ trace.jsonl 无异常 error 条目
