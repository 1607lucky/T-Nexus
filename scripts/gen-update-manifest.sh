#!/bin/bash
# 生成 OSS 公共读升级清单（latest.json）
#
# 用法：
#   sh scripts/gen-update-manifest.sh <对象 URL 前缀> [说明文字] [对象文件名]
# 示例：
#   sh scripts/gen-update-manifest.sh https://oss-sys.oss-cn-shanghai.aliyuncs.com/t-nexus "修复流水线状态不刷新"
#   sh scripts/gen-update-manifest.sh https://oss-sys.oss-cn-shanghai.aliyuncs.com/t-nexus "" T-Nexus.dmg
#
# 第 3 个参数指定上传后的对象名（固定名便于流水线走字面量路径）；不传则用带版本号的文件名。
# 前置：先跑 scripts/package-dmg.sh 生成 dist/*.dmg（Windows 包同理放在 dist/）
# 产物：dist/latest.json（连同安装包一起上传到同一前缀）
#
# 环境变量：
#   MANDATORY=1        标记本次为强制更新（客户端不允许跳过）
#   MIN_SUPPORTED=x.y.z 声明最低可用版本，低于它的客户端必须升级
#   PUB_DATE=YYYY-MM-DD 覆盖清单里的发布日期，默认取当天
#   APP_VERSION        发布版本号（不含 v），默认取最近的 git tag，其次 wails.json
#
# 签名：macOS 包若能读到 Developer ID（TeamIdentifier），会自动写进 teamId 字段，
#       客户端下载后会据此校验签名；ad-hoc 签名没有 Team ID，该字段留空表示跳过校验。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

BASE_URL="${1:-}"
NOTES="${2:-}"
ASSET_NAME="${3:-}"
if [ -z "$BASE_URL" ]; then
  echo "用法: sh scripts/gen-update-manifest.sh <对象 URL 前缀> [说明文字] [对象文件名]" >&2
  echo "例如: sh scripts/gen-update-manifest.sh https://bucket.oss-cn-shanghai.aliyuncs.com/t-nexus" >&2
  exit 1
fi
BASE_URL="${BASE_URL%/}"

VERSION="${APP_VERSION:-}"
if [ -z "$VERSION" ]; then
  VERSION=$(sh scripts/version.sh)
fi
VERSION="${VERSION#v}"

# 文件大小：BSD stat 优先，Linux 与 Git Bash 退回 wc -c
file_size() {
  stat -f%z "$1" 2>/dev/null || wc -c <"$1" | tr -d ' '
}

# 从已打包的 .app 读 Team ID；ad-hoc 签名会返回 "not set"，视为未签名
detect_team_id() {
  local app="build/bin/T-Nexus.app"
  [ -d "$app" ] || return 0
  local tid
  tid="$(/usr/bin/codesign -dv --verbose=4 "$app" 2>&1 | sed -n 's/^TeamIdentifier=//p' | head -1)"
  if [ "$tid" = "not set" ]; then
    tid=""
  fi
  printf '%s' "$tid"
}

shopt -s nullglob
DMGS=(dist/T-Nexus-"${VERSION}"-MacOS-*.dmg)
WINPKGS=(dist/T-Nexus-"${VERSION}"-Windows-*.exe dist/T-Nexus-"${VERSION}"-Windows-*.msi)
TOTAL=$(( ${#DMGS[@]} + ${#WINPKGS[@]} ))
if [ "$TOTAL" -eq 0 ]; then
  echo "错误: dist/ 下没有 T-Nexus-${VERSION}-MacOS-*.dmg 或 T-Nexus-${VERSION}-Windows-*.exe/.msi" >&2
  exit 1
fi
if [ -n "$ASSET_NAME" ] && [ "$TOTAL" -gt 1 ]; then
  echo "错误: 指定固定对象名时只能有一个安装包，当前有 ${TOTAL} 个" >&2
  exit 1
fi

TEAM_ID="$(detect_team_id)"
if [ -n "$TEAM_ID" ]; then
  echo "==> 检测到签名 Team ID: $TEAM_ID"
fi

echo "==> 生成清单 version=${VERSION} 条目数=${TOTAL}"

# write_entry <平台键> <文件路径> <对象名> <teamId 或空>
write_entry() {
  local platform="$1" file="$2" name="$3" team="$4"
  local size sha
  size="$(file_size "$file")"
  sha="$(shasum -a 256 "$file" | awk '{print $1}')"
  python3 - "$platform" "$name" "$size" "$sha" "$BASE_URL" "$VERSION" "$NOTES" "$team" <<'PY'
import json, os, sys, datetime
platform, name, size, sha, base, version, notes, team = sys.argv[1:9]
path = "dist/latest.json"
data = {"version": version, "files": {}}
if os.path.exists(path):
    try:
        data = json.load(open(path))
    except Exception:
        data = {"version": version, "files": {}}
data["version"] = version
data["pubDate"] = os.environ.get("PUB_DATE") or datetime.date.today().isoformat()
if notes:
    data["notes"] = notes
# 强制更新相关字段：只写显式声明的，避免给老客户端塞空值
mandatory = (os.environ.get("MANDATORY") or "").strip().lower()
if mandatory in ("1", "true", "yes"):
    data["mandatory"] = True
else:
    data.pop("mandatory", None)
min_supported = (os.environ.get("MIN_SUPPORTED") or "").strip().lstrip("v")
if min_supported:
    data["minSupported"] = min_supported
else:
    data.pop("minSupported", None)
entry = {"url": f"{base}/{name}", "size": int(size), "sha256": sha}
if team:
    entry["teamId"] = team
data.setdefault("files", {})[platform] = entry
with open(path, "w", encoding="utf-8") as f:
    json.dump(data, f, ensure_ascii=False, indent=2)
    f.write("\n")
PY
}

for dmg in ${DMGS[@]+"${DMGS[@]}"}; do
  case "$dmg" in
    *Arm64*) PLATFORM="darwin-arm64" ;;
    *Amd64*) PLATFORM="darwin-amd64" ;;
    *) echo "跳过未知架构: $dmg" >&2; continue ;;
  esac
  write_entry "$PLATFORM" "$dmg" "${ASSET_NAME:-$(basename "$dmg")}" "$TEAM_ID"
done

for pkg in ${WINPKGS[@]+"${WINPKGS[@]}"}; do
  case "$pkg" in
    *Arm64*) PLATFORM="windows-arm64" ;;
    *Amd64*) PLATFORM="windows-amd64" ;;
    *) echo "跳过未知架构: $pkg" >&2; continue ;;
  esac
  write_entry "$PLATFORM" "$pkg" "${ASSET_NAME:-$(basename "$pkg")}" ""
done

echo ""
cat dist/latest.json
echo ""
echo "完成: dist/latest.json"
echo "上传: 把 dist/latest.json 与对应安装包传到同一个 OSS 前缀（桶需公共读）"
