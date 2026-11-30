#!/bin/bash
# 发布 macOS DMG：打包 → 生成升级清单 → 归拢成固定产物名，供流水线用字面量路径上传 OSS
#
# 用法：
#   APP_VERSION=0.1.1 NOTES="本次更新说明" sh scripts/release-dmg.sh
#   OSS_BASE_URL=https://oss-sys.oss-cn-shanghai.aliyuncs.com/t-nexus sh scripts/release-dmg.sh
#
# 环境变量：
#   APP_VERSION    发布版本号（不含 v）；空则取最近的 git tag，其次 wails.json
#   NOTES          更新说明，写入清单 notes
#   OSS_BASE_URL   公共读访问前缀，清单里的下载地址以此拼接
#   ASSET_NAME     上传后的固定对象名，默认 T-Nexus.dmg
#   MANDATORY      置 1 表示强制更新（客户端不允许跳过）
#   MIN_SUPPORTED  最低可用版本，低于它的客户端必须升级
#
# 产物（流水线只需上传这两个固定名字的文件）：
#   dist/release/T-Nexus.dmg
#   dist/release/latest.json
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

PUBLIC_BASE="${OSS_BASE_URL:-https://oss-sys.oss-cn-shanghai.aliyuncs.com/t-nexus}"
ASSET_NAME="${ASSET_NAME:-T-Nexus.dmg}"

# 版本号为空时交给 scripts/version.sh 解析（APP_VERSION > git tag > wails.json）
if [ -n "${APP_VERSION:-}" ]; then
  export APP_VERSION
fi

echo "==> 1/3 打包 DMG"
sh scripts/package-dmg.sh

# 注册架构名与 package-dmg.sh 保持一致，用于挑出本次产物
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  arm64|aarch64) ARCH_NAME="Arm64" ;;
  x86_64|amd64) ARCH_NAME="Amd64" ;;
  *) ARCH_NAME="$ARCH_RAW" ;;
esac

VERSION="${APP_VERSION:-}"
if [ -z "$VERSION" ]; then
  VERSION=$(sh scripts/version.sh)
fi
VERSION="${VERSION#v}"

DMG="dist/T-Nexus-${VERSION}-MacOS-${ARCH_NAME}.dmg"
if [ ! -f "$DMG" ]; then
  echo "错误: 未找到本次产物 $DMG" >&2
  ls -lah dist 2>/dev/null || true
  exit 1
fi

echo "==> 2/3 生成升级清单（对象名 ${ASSET_NAME}）"
APP_VERSION="$VERSION" sh scripts/gen-update-manifest.sh "$PUBLIC_BASE" "${NOTES:-}" "$ASSET_NAME"

echo "==> 3/3 归拢固定产物名"
mkdir -p dist/release
cp -f "$DMG" "dist/release/${ASSET_NAME}"
cp -f dist/latest.json dist/release/latest.json
rm -f dist/latest.json

# package-dmg.sh 会把包内版本与 wails.json 同步为本次发布版本，
# 这里复核一次，避免包内版本与清单版本不一致导致显示混乱。
BUNDLE_VERSION=$(/usr/libexec/PlistBuddy -c "Print :CFBundleShortVersionString" build/bin/T-Nexus.app/Contents/Info.plist 2>/dev/null || echo "")
if [ -n "$BUNDLE_VERSION" ] && [ "${BUNDLE_VERSION#v}" != "$VERSION" ]; then
  echo "错误: 包内版本 ${BUNDLE_VERSION} 与发布版本 ${VERSION} 不一致" >&2
  exit 1
fi
echo "包内版本: ${BUNDLE_VERSION:-未知}（与发布版本一致）"

echo ""
echo "产物:"
ls -lah "dist/release/${ASSET_NAME}" dist/release/latest.json
echo ""
echo "上传目标（OSS 公共读前缀）: ${PUBLIC_BASE}"
echo "  安装包 -> ${PUBLIC_BASE}/${ASSET_NAME}"
echo "  清单   -> ${PUBLIC_BASE}/latest.json"
