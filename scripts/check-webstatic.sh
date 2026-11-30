#!/bin/sh
# 远程审核静态页：必须有 embed 入口与 dist 核心文件（入库供 go:embed）。
set -e
root=$(cd "$(dirname "$0")/.." && pwd)
base="$root/mcp/webstatic"
need="embed.go dist/index.html dist/app.js dist/app.css dist/sw.js dist/manifest.webmanifest"

for f in $need; do
  if [ ! -e "$base/$f" ]; then
    echo "webstatic 缺少: $f" >&2
    echo "见 mcp/webstatic/README.md" >&2
    exit 1
  fi
done

echo "webstatic embed 文件齐全"
