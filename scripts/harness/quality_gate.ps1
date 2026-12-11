# quality_gate.ps1 — Stop hook（给外部 AI agent 用）。
# agent 说 done 前强制跑 go vet + go build + go test；前端 npm run build。
# 退出码 0 = 通过；非零 = 被 gate 拦住，agent 必须继续修。
# 支持 break recovery loops：从 stdin 读 payload 的 stop_hook_active=true 时直接放行。

$root = Split-Path $MyInvocation.MyCommand.Path -Parent | Split-Path -Parent | Split-Path -Parent
# 保险：如果上一步算出的目录没 go.mod，回退到 .
if (-not (Test-Path (Join-Path $root "go.mod"))) {
    $root = (Get-Location).Path
}

# --- 防循环：如果 hook 自己主动跑的，跳过 ---
$payload = ""
try { $payload = (Get-Content -Raw -LiteralPath "0" -ErrorAction SilentlyContinue) } catch {}
if ($payload -match '"stop_hook_active"\s*:\s*true') {
    Write-Host "⏭  stop_hook_active=true 跳过 gate（break recovery loop）"
    exit 0
}

Write-Host "🔒 Harness Quality Gate @ $root"
$failed = @()

# 1. Go vet
Write-Host "`n▶ go vet"
Push-Location $root
& go vet ./... 2>&1 | ForEach-Object { Write-Host "  $_" }
if ($LASTEXITCODE -ne 0) { $failed += "go vet" }
Pop-Location

# 2. Go build
Write-Host "`n▶ go build"
Push-Location $root
& go build ./... 2>&1 | ForEach-Object { Write-Host "  $_" }
if ($LASTEXITCODE -ne 0) { $failed += "go build" }
Pop-Location

# 3. Go test
Write-Host "`n▶ go test"
Push-Location $root
& go test -short ./... 2>&1 | ForEach-Object { Write-Host "  $_" }
if ($LASTEXITCODE -ne 0) { $failed += "go test" }
Pop-Location

# 4. Frontend（跳过找不到 package.json 的情况）
$webDir = Join-Path $root "web"
if (Test-Path (Join-Path $webDir "package.json")) {
    Write-Host "`n▶ npm run build"
    Push-Location $webDir
    & npm.cmd run build 2>&1 | ForEach-Object { Write-Host "  $_" }
    if ($LASTEXITCODE -ne 0) { $failed += "npm run build" }
    Pop-Location
}

if ($failed.Count -gt 0) {
    Write-Host "`n❌ GATE FAILED: $($failed -join ', ')"
    exit 1
}
Write-Host "`n✅ ALL GATES PASSED"
exit 0
