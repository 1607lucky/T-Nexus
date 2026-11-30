#!/bin/sh
# 版本号统一出口：发布只需要打 git tag（例如 v0.2.0），不再手改任何版本字段。
#
# 解析顺序：APP_VERSION 环境变量 > 最近的 git tag > wails.json 的 info.productVersion > 0.0.0-dev
#
# 用法：
#   VERSION=$(sh scripts/version.sh)           只输出版本号（不含 v）；dev.sh 用这个，避免弄脏工作区
#   VERSION=$(sh scripts/version.sh --apply)   取值并把 wails.json / 前端 package 版本同步过去（仅 build/发布）
set -e

root=$(cd "$(dirname "$0")/.." && pwd)
raw=""

if [ -n "${APP_VERSION:-}" ]; then
    raw=$APP_VERSION
elif command -v git >/dev/null 2>&1 && git -C "$root" rev-parse --git-dir >/dev/null 2>&1; then
    raw=$(git -C "$root" describe --tags --abbrev=0 2>/dev/null || true)
fi

# tag 不是 vX.Y.Z 形状时忽略，避免把 nightly 之类的标签写进包版本
case "$raw" in
    v[0-9]*|[0-9]*) ;;
    *) raw="" ;;
esac

if [ -z "$raw" ] && [ -f "$root/wails.json" ]; then
    if command -v python3 >/dev/null 2>&1; then
        raw=$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['info']['productVersion'])" "$root/wails.json" 2>/dev/null || true)
    else
        # 没装 python3 时用 sed 兼容读取，不让构建静默退化成 0.0.0-dev
        raw=$(sed -n 's/.*"productVersion"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$root/wails.json" | head -n 1)
    fi
fi

version=$(printf '%s' "${raw#v}" | tr -d '[:space:]')
[ -n "$version" ] || version="0.0.0-dev"

if [ "${1:-}" = "--apply" ]; then
    if command -v python3 >/dev/null 2>&1 && [ -f "$root/wails.json" ]; then
        python3 - "$root" "$version" <<'PY'
import os
import re
import sys

root, version = sys.argv[1], sys.argv[2]


def bump(rel, pattern, flags=0):
    """替换匹配到的版本字段，保留原有排版；返回是否有改动"""
    path = os.path.join(root, rel)
    if not os.path.exists(path):
        return False
    with open(path, encoding="utf-8") as f:
        text = f.read()
    new = re.sub(pattern, lambda m: m.group(1) + version + m.group(2),
                 text, count=1, flags=flags)
    if new == text:
        return False
    with open(path, "w", encoding="utf-8") as f:
        f.write(new)
    print(f"已同步 {rel} -> {version}", file=sys.stderr)
    return True


bump("wails.json", r'("productVersion"\s*:\s*")[^"]*(")')
bump("frontend/package.json", r'^([ \t]*"version"\s*:\s*")[^"]*(")', re.M)
# package-lock 只需同步根版本与 packages[""] 版本，依赖的版本不能碰
bump("frontend/package-lock.json", r'^([ \t]*"version"\s*:\s*")[^"]*(")', re.M)
bump("frontend/package-lock.json",
     r'("packages"\s*:\s*\{\s*""\s*:\s*\{[^{}]*?"version"\s*:\s*")[^"]*(")', re.S)
PY
    else
        echo "警告: 缺少 python3 或 wails.json，未同步包版本" >&2
    fi
fi

printf '%s\n' "$version"
