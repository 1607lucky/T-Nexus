#!/bin/bash
# 打包 macOS DMG 安装包（create-dmg 流程）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export PATH="${HOME}/sdk/go1.23.0/bin:${HOME}/go/bin:${PATH:-}"
if [ -d "${HOME}/sdk/go1.23.0" ]; then
  export GOROOT="${HOME}/sdk/go1.23.0"
fi

# 从 GUI 应用（T-Nexus 流水线）拉起时 PATH 只有系统目录，Homebrew / node / nvm 都不可见，
# wails build 会因找不到 npm 失败。这里按常见安装位置补齐，并兜底 nvm 当前默认版本。
ensure_tool_paths() {
  local extra=""
  for dir in /opt/homebrew/bin /opt/homebrew/sbin /usr/local/bin /usr/local/sbin "${HOME}/.local/bin"; do
    [ -d "$dir" ] && extra="${extra}${dir}:"
  done
  # nvm：取 default 别名，缺失则取最新已装版本目录
  local nvm_dir="${NVM_DIR:-${HOME}/.nvm}"
  if [ -d "${nvm_dir}/versions/node" ]; then
    local node_bin=""
    if [ -d "${nvm_dir}/alias" ] && [ -f "${nvm_dir}/alias/default" ]; then
      local alias_name
      alias_name="$(tr -d '[:space:]' < "${nvm_dir}/alias/default")"
      node_bin="$(ls -d "${nvm_dir}/versions/node/${alias_name}"*/bin 2>/dev/null | head -n 1 || true)"
    fi
    if [ -z "$node_bin" ]; then
      node_bin="$(ls -d "${nvm_dir}/versions/node"/*/bin 2>/dev/null | sort -V | tail -n 1 || true)"
    fi
    [ -n "$node_bin" ] && [ -d "$node_bin" ] && extra="${extra}${node_bin}:"
  fi
  if [ -n "$extra" ]; then
    export PATH="${extra}${PATH}"
  fi
}
ensure_tool_paths

# 版本号统一从 scripts/version.sh 取（APP_VERSION > 最近 git tag > wails.json），
# 并同步 wails.json，保证包信息与内置版本一致
VERSION=$(sh scripts/version.sh --apply)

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
# wails build 会调用 npm 构建前端；缺失时先报明确原因，避免只看到 npm not found
if ! command -v npm >/dev/null 2>&1; then
  echo "错误: 未找到 npm。wails build 需要 npm 构建前端。" >&2
  echo "      请确认已安装 Node.js，或 npm 所在目录不在 PATH 中（当前 PATH=${PATH}）" >&2
  exit 1
fi
if ! command -v go >/dev/null 2>&1; then
  echo "错误: 未找到 go 命令（当前 PATH=${PATH}）" >&2
  exit 1
fi

# 注入版本号（version.Value 是唯一来源，app.Version 由其镜像）
LDFLAGS="-X TNexus/version.Value=${VERSION}"
wails build -ldflags "$LDFLAGS"

APP_PATH=$(find build/bin -maxdepth 2 -name 'T-Nexus.app' | head -n 1)
if [ -z "$APP_PATH" ]; then
  echo "错误: 未找到 build/bin/T-Nexus.app"
  ls -laR build/bin || true
  exit 1
fi

# wails 从 wails.json 的 productVersion 生成 Info.plist（上面已自动同步）；
# 这里再兜底对齐一次包内版本，保证 Finder「显示简介」与客户端内版本号相同。
echo "==> 对齐包内版本号 -> ${VERSION}"
PLIST="${APP_PATH}/Contents/Info.plist"
if [ -f "$PLIST" ]; then
  if ! /usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString ${VERSION}" "$PLIST" 2>/dev/null; then
    /usr/libexec/PlistBuddy -c "Add :CFBundleShortVersionString string ${VERSION}" "$PLIST" 2>/dev/null || true
  fi
  if ! /usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${VERSION}" "$PLIST" 2>/dev/null; then
    /usr/libexec/PlistBuddy -c "Add :CFBundleVersion string ${VERSION}" "$PLIST" 2>/dev/null || true
  fi
  echo "    CFBundleShortVersionString=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$PLIST" 2>/dev/null || echo '?')"
  echo "    CFBundleVersion=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleVersion' "$PLIST" 2>/dev/null || echo '?')"
else
  echo "警告: 未找到 Info.plist，跳过包内版本对齐"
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
APP_NAME=$(basename "$APP_PATH")

# create-dmg 需要「含 .app 的目录」作源；直接传 .app 会把包内 Contents 摊到卷根
STAGE=$(mktemp -d "${TMPDIR:-/tmp}/tnexus-dmg-stage.XXXXXX")
cleanup_stage() { rm -rf "$STAGE"; }
trap cleanup_stage EXIT
cp -R "$APP_PATH" "$STAGE/$APP_NAME"

# macOS 15+/26 Finder 拒改 statusbar，create-dmg 的美化 AppleScript 会失败退出；
# --skip-jenkins 跳过排版，仍会写入 .app + Applications 快捷方式。
set +e
create-dmg \
  --volname "T-Nexus ${VERSION}" \
  --skip-jenkins \
  --app-drop-link 480 185 \
  "$OUT_PATH" \
  "$STAGE"
CREATE_DMG_RC=$?
set -e

if [ ! -f "$OUT_PATH" ]; then
  echo "create-dmg 失败 (exit=${CREATE_DMG_RC})，回退到 hdiutil 纯打包"
  STAGE2=$(mktemp -d "${TMPDIR:-/tmp}/tnexus-dmg-hdiutil.XXXXXX")
  cp -R "$APP_PATH" "$STAGE2/$APP_NAME"
  ln -s /Applications "$STAGE2/Applications"
  TMP_DMG="${OUT_DIR}/.rw.${OUT_NAME}"
  rm -f "$TMP_DMG"
  hdiutil create -volname "T-Nexus ${VERSION}" -srcfolder "$STAGE2" -ov -format UDRW "$TMP_DMG"
  hdiutil convert "$TMP_DMG" -format UDZO -imagekey zlib-level=9 -o "$OUT_PATH"
  rm -f "$TMP_DMG"
  rm -rf "$STAGE2"
fi
if [ ! -f "$OUT_PATH" ]; then
  echo "错误: 未能生成 DMG"
  exit 1
fi
if [ "${CREATE_DMG_RC:-0}" -ne 0 ] && [ -f "$OUT_PATH" ]; then
  echo "提示: create-dmg 返回 ${CREATE_DMG_RC}，已使用可用产物继续"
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
