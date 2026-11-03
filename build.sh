#!/bin/bash

# T-Nexus 构建脚本（wails build）

echo "开始构建 T-Nexus..."

# 检查 Wails 是否安装
if ! command -v wails &> /dev/null; then
    echo "错误: Wails 未安装"
    echo "请运行: go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0"
    exit 1
fi

# 检查 Node.js 是否安装
if ! command -v node &> /dev/null; then
    echo "错误: Node.js 未安装"
    echo "请安装 Node.js: https://nodejs.org/"
    exit 1
fi

# 进入前端目录安装依赖
echo "安装前端依赖..."
cd frontend
npm install
if [ $? -ne 0 ]; then
    echo "错误: 前端依赖安装失败"
    exit 1
fi
cd ..

# 确保 macOS 圆角图标（透明四角），避免部分机器显示为直角方块
if [ -f build/icons/tnexus-icon-tn-01-fullbleed.png ]; then
  echo "生成圆角应用图标..."
  go run ./scripts/round-appicon.go || echo "警告: 圆角图标生成失败，继续使用现有 appicon.png"
fi

# 版本号：APP_VERSION > 最近的 git tag > wails.json；
# 顺便同步 wails.json 的 productVersion，包信息与内置版本就不会各写各的
echo "解析版本号..."
VERSION=$(sh ./scripts/version.sh --apply)
if [ -z "$VERSION" ]; then
    echo "错误: 版本号解析失败"
    exit 1
fi
echo "版本号: ${VERSION}"

# 构建应用
echo "构建应用..."
wails build -ldflags "-X TNexus/version.Value=${VERSION}"

if [ $? -eq 0 ]; then
    echo "构建成功!"
    echo "可执行文件位置: ./build/bin/"
else
    echo "构建失败!"
    exit 1
fi
