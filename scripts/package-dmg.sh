#!/bin/bash
# 打包 macOS DMG 安装包（对齐 FlashShell create-dmg 流程）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export PATH="${HOME}/sdk/go1.23.0/bin:${HOME}/go/bin:${PATH:-}"
if [ -d "${HOME}/sdk/go1.23.0" ]; then
  export GOROOT="${HOME}/sdk/go1.23.0"
fi

VERSION="${APP_VERSION:-}"
if [ -z "$VERSION" ]; then
  VERSION=$(python3 -c "import json; print(json.load(open('wails.json'))['info']['productVersion'])" 2>/dev/null || echo "0.1.0")
fi
VERSION="${VERSION#v}"

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  arm64|aarch64) ARCH_NAME="Arm64" ;;
  x86_64|amd64) ARCH_NAME="Amd64" ;;
  *) ARCH_NAME="$ARCH_RAW" ;;
esac

OUT_DIR="${ROOT}/dist"
mkdir -p "$OUT_DIR"
OUT_NAME="T-Nexus-${VERSION}-MacOS-${ARCH_NAME}.dmg"
OUT_PATH="${OUT_DIR}/${OUT_NAME}"

echo "==> 构建 T-Nexus.app (version=${VERSION})"
if ! command -v wails >/dev/null 2>&1; then
  echo "错误: 未找到 wails，请先: go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0"
  exit 1
fi

# 注入版本号
LDFLAGS="-X TNexus/app.Version=${VERSION}"
wails build -ldflags "$LDFLAGS"

APP_PATH=$(find build/bin -maxdepth 2 -name 'T-Nexus.app' | head -n 1)
if [ -z "$APP_PATH" ]; then
  echo "错误: 未找到 build/bin/T-Nexus.app"
  ls -laR build/bin || true
  exit 1
fi

echo "==> 签名（ad-hoc）"
if command -v xattr >/dev/null 2>&1; then
  xattr -cr "$APP_PATH" || true
fi
codesign --force --deep --sign - "$APP_PATH" || true

if ! command -v create-dmg >/dev/null 2>&1; then
  echo "错误: 未找到 create-dmg"
  echo "请安装: brew install create-dmg"
  exit 1
fi

echo "==> 生成 DMG: ${OUT_PATH}"
rm -f "$OUT_PATH"
APP_DIR=$(dirname "$APP_PATH")
APP_NAME=$(basename "$APP_PATH")

set +e
create-dmg \
  --volname "T-Nexus ${VERSION}" \
  --window-pos 200 120 \
  --window-size 660 400 \
  --icon-size 100 \
  --icon "$APP_NAME" 180 190 \
  --hide-extension "$APP_NAME" \
  --app-drop-link 480 185 \
  "$OUT_PATH" \
  "$APP_DIR/$APP_NAME"
CREATE_DMG_RC=$?
set -e

if [ ! -f "$OUT_PATH" ]; then
  echo "create-dmg 失败 (exit=${CREATE_DMG_RC})，未生成 DMG"
  exit 1
fi
if [ "$CREATE_DMG_RC" -ne 0 ]; then
  echo "create-dmg 返回 ${CREATE_DMG_RC}，但 DMG 已生成，继续"
fi

# 校验
VERIFY_MOUNT=$(mktemp -d "${TMPDIR:-/tmp}/tnexus-dmg-verify.XXXXXX")
hdiutil attach -nobrowse -readonly -mountpoint "$VERIFY_MOUNT" "$OUT_PATH" >/dev/null
if [ ! -d "$VERIFY_MOUNT/T-Nexus.app" ] && [ -z "$(find "$VERIFY_MOUNT" -maxdepth 1 -name '*.app' | head -n 1)" ]; then
  echo "DMG 内未找到 .app"
  ls -la "$VERIFY_MOUNT"
  hdiutil detach "$VERIFY_MOUNT" -quiet >/dev/null 2>&1 || true
  exit 1
fi
hdiutil detach "$VERIFY_MOUNT" -quiet >/dev/null 2>&1 || true

ls -lah "$OUT_PATH"
echo ""
echo "完成: $OUT_PATH"
echo "安装: 打开 DMG，拖到「应用程序」"
echo "升级: 设置 → 选择 DMG 升级（保留 ~/.t-nexus）"
