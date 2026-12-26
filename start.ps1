# 祥龙物流 TMS 启动脚本
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path

Write-Host "==> 祥龙物流 TMS 启动中..." -ForegroundColor Red

if (-not (Test-Path "$Root\data\xl_tms.db")) {
    Write-Host "==> 未检测到数据库，正在导入 52 辆车历史轨迹数据..." -ForegroundColor Yellow
    if (-not (Test-Path "$Root\data\importer.exe")) {
        Push-Location "$Root\backend"
        go build -o "$Root\data\importer.exe" ./cmd/importer
        Pop-Location
    }
    & "$Root\data\importer.exe" -reset=true -coord=wgs84
}

if (-not (Test-Path "$Root\data\server.exe")) {
    Write-Host "==> 编译 Go 后端服务..." -ForegroundColor Yellow
    Push-Location "$Root\backend"
    go build -o "$Root\data\server.exe" ./cmd/server
    Pop-Location
}

if (-not (Test-Path "$Root\frontend\dist\index.html")) {
    Write-Host "==> 构建 Vue 3 前端静态资源..." -ForegroundColor Yellow
    Push-Location "$Root\frontend"
    pnpm run build
    Pop-Location
}

Write-Host "==> 服务已启动: http://localhost:8080" -ForegroundColor Green
& "$Root\data\server.exe"
