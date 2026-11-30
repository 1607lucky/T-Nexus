#!/usr/bin/env bash
# 打发版 tag 并推到 GitHub，触发 Actions Release（macOS DMG + Windows EXE）
#
# 用法:
#   ./scripts/tag-release.sh              # 最新 v* 上 patch +1
#   ./scripts/tag-release.sh v0.2.13      # 指定版本
#   ./scripts/tag-release.sh --base v0.2.12
#   ./scripts/tag-release.sh v0.2.13 --base v0.2.12
#
# 环境变量:
#   REMOTE=github   默认推到 github；若要推 Codeup 可设 REMOTE=origin
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export REMOTE="${REMOTE:-github}"
export TAG_PREFIX="${TAG_PREFIX:-T-Nexus}"

if ! git remote get-url "$REMOTE" >/dev/null 2>&1; then
  echo "❌ 找不到远程「${REMOTE}」。请先: git remote add github git@github.com:1607lucky/T-Nexus.git" >&2
  exit 1
fi

exec "$ROOT/tools/bump-tag.sh" "$@"
