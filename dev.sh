#!/bin/bash

# T-Nexus 开发脚本

echo "启动 T-Nexus 开发模式..."

# 检查 Wails 是否安装
if ! command -v wails &> /dev/null; then
    echo "错误: Wails 未安装"
    echo "请运行: go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0"
    exit 1
fi

# 检查前端依赖
if [ ! -d "frontend/node_modules" ]; then
    echo "安装前端依赖..."
    cd frontend
    npm install
    cd ..
fi

# 启动开发模式
# 只读解析版本，不写回 wails.json / package.json（避免每次 dev 弄脏工作区）。
# 发布/打包请走 build.sh、package-dmg.sh（它们会 --apply）。
VERSION=$(sh ./scripts/version.sh)
if [ -z "$VERSION" ]; then
    echo "错误: 版本号解析失败"
    exit 1
fi
echo "版本号: ${VERSION}"
wails dev -ldflags "-X TNexus/version.Value=${VERSION}"
