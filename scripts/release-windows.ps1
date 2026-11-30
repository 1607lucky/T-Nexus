# 发布 Windows 安装包：打包 → 生成升级清单 → 归拢成固定产物名
#
# 必须在 Windows 上运行（wails 交叉编译 Windows 需要 WebView2 与资源工具，macOS 上不可靠）。
#
# 用法（PowerShell）：
#   $env:APP_VERSION="0.1.3"; $env:NOTES="本次更新说明"; .\scripts\release-windows.ps1
#   $env:MANDATORY="1"; $env:MIN_SUPPORTED="0.1.0"; .\scripts\release-windows.ps1
#
# 环境变量：
#   APP_VERSION    发布版本号（不含 v）；空则取最近的 git tag，其次 wails.json
#   NOTES          更新说明，写入清单 notes
#   OSS_BASE_URL   公共读访问前缀，默认 https://oss-sys.oss-cn-shanghai.aliyuncs.com/t-nexus
#   ASSET_NAME     上传后的固定对象名，默认 T-Nexus-Setup.exe
#   MANDATORY      置 1 表示强制更新
#   MIN_SUPPORTED  最低可用版本
#
# 产物（流水线只需上传这两个固定名字的文件）：
#   dist/release/T-Nexus-Setup.exe
#   dist/release/latest.json
$ErrorActionPreference = "Stop"

$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $root

$publicBase = if ($env:OSS_BASE_URL) { $env:OSS_BASE_URL.TrimEnd('/') } else { "https://oss-sys.oss-cn-shanghai.aliyuncs.com/t-nexus" }
$assetName = if ($env:ASSET_NAME) { $env:ASSET_NAME } else { "T-Nexus-Setup.exe" }

$wailsPath = Join-Path $root "wails.json"

$version = $env:APP_VERSION
if (-not $version -and (Get-Command git -ErrorAction SilentlyContinue)) {
    $version = (& git describe --tags --abbrev=0 2>$null)
}
$version = ("$version" -replace '^v', '').Trim()
if ($version -notmatch '^\d') {
    $version = ([System.IO.File]::ReadAllText($wailsPath, [System.Text.Encoding]::UTF8) | ConvertFrom-Json).info.productVersion
    $version = ("$version" -replace '^v', '').Trim()
}
if (-not $version) { throw "无法解析版本号：请设置 APP_VERSION 或先打 git tag" }

# 同步 wails.json，exe 文件属性与 NSIS 安装包版本才会跟本次构建一致
$wailsJson = [System.IO.File]::ReadAllText($wailsPath, [System.Text.Encoding]::UTF8)
$synced = $wailsJson -replace '("productVersion"\s*:\s*")[^"]*(")', ('${1}' + $version + '${2}')
if ($synced -ne $wailsJson) {
    [System.IO.File]::WriteAllText($wailsPath, $synced, (New-Object System.Text.UTF8Encoding($false)))
    Write-Host "已同步 wails.json productVersion -> $version"
}

# 架构标记与 gen-update-manifest.sh 保持一致
$archName = switch ($env:PROCESSOR_ARCHITECTURE) {
    "ARM64" { "Arm64" }
    "AMD64" { "Amd64" }
    default { "Amd64" }
}

foreach ($tool in @("go", "npm", "wails")) {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
        throw "未找到 $tool，请先安装并加入 PATH"
    }
}

Write-Host "==> 1/3 打包 Windows 安装包（版本 $version）"
$ldflags = "-X TNexus/version.Value=$version"
& wails build -platform windows/amd64 -nsis -ldflags $ldflags
if ($LASTEXITCODE -ne 0) { throw "wails build 失败" }

# wails -nsis 产物名形如 <product>-amd64-installer.exe
$installer = Get-ChildItem "build/bin" -Filter "*installer.exe" | Select-Object -First 1
if (-not $installer) {
    $installer = Get-ChildItem "build/bin" -Filter "*.exe" | Select-Object -First 1
}
if (-not $installer) { throw "build/bin 下没有找到 .exe 安装包" }

$target = "dist/T-Nexus-$version-Windows-$archName.exe"
New-Item -ItemType Directory -Force -Path dist | Out-Null
Copy-Item $installer.FullName $target -Force

Write-Host "==> 2/3 生成升级清单"
$manifestPath = "dist/latest.json"
if (Test-Path $manifestPath) {
    $manifest = Get-Content $manifestPath -Raw | ConvertFrom-Json
} else {
    $manifest = [pscustomobject]@{ version = $version; files = [pscustomobject]@{} }
}
if (-not $manifest.files) { $manifest | Add-Member -NotePropertyName files -NotePropertyValue ([pscustomobject]@{}) }
$manifest.version = $version
$manifest | Add-Member -NotePropertyName pubDate -NotePropertyValue (Get-Date -Format "yyyy-MM-dd") -Force
if ($env:NOTES) {
    $manifest | Add-Member -NotePropertyName notes -NotePropertyValue $env:NOTES -Force
}
if ($env:MANDATORY -in @("1", "true", "yes")) {
    $manifest | Add-Member -NotePropertyName mandatory -NotePropertyValue $true -Force
}
if ($env:MIN_SUPPORTED) {
    $manifest | Add-Member -NotePropertyName minSupported -NotePropertyValue ($env:MIN_SUPPORTED -replace '^v', '') -Force
}

$sha = (Get-FileHash $target -Algorithm SHA256).Hash.ToLower()
$size = (Get-Item $target).Length
$platformKey = "windows-amd64"
$manifest.files | Add-Member -NotePropertyName $platformKey -NotePropertyValue ([pscustomobject]@{
    url    = "$publicBase/$assetName"
    size   = $size
    sha256 = $sha
}) -Force

$manifest | ConvertTo-Json -Depth 6 | Set-Content $manifestPath -Encoding UTF8

Write-Host "==> 3/3 归拢固定产物名"
New-Item -ItemType Directory -Force -Path "dist/release" | Out-Null
Copy-Item $target "dist/release/$assetName" -Force
Copy-Item $manifestPath "dist/release/latest.json" -Force
Remove-Item $manifestPath -Force

Write-Host ""
Write-Host "产物:"
Get-ChildItem "dist/release" | Format-Table Name, Length
Write-Host "上传目标: $publicBase/$assetName 与 $publicBase/latest.json"
