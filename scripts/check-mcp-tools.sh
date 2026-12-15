#!/bin/sh
# 对照 mcp 注册的工具名与 docs/04-mcp-spec.md 是否覆盖（漏写则失败）。
# 用法：sh scripts/check-mcp-tools.sh
set -e
root=$(cd "$(dirname "$0")/.." && pwd)
doc="$root/docs/04-mcp-spec.md"
tools_go="$root/mcp/tools.go"
pipeline_go="$root/mcp/tools_pipeline.go"
s3_go="$root/mcp/tools_s3.go"
import_go="$root/mcp/tools_import.go"

if [ ! -f "$doc" ]; then
  echo "missing $doc" >&2
  exit 1
fi

# 从 addTool(s, "name", ...) 抽出工具名
extract() {
  # shellcheck disable=SC2016
  grep -E 'addTool\(s,[[:space:]]*"' "$@" 2>/dev/null \
    | sed -E 's/.*addTool\(s,[[:space:]]*"([^"]+)".*/\1/' \
    | sort -u
}

registered=$(extract "$tools_go" "$pipeline_go" "$s3_go" "$import_go")
if [ -z "$registered" ]; then
  echo "no tools found via addTool" >&2
  exit 1
fi

missing=""
for name in $registered; do
  # 文档里用反引号包工具名，或出现在表格里
  if ! grep -qE "\`${name}\`|\`${name} |${name}\`" "$doc" 2>/dev/null; then
    if ! grep -qF "$name" "$doc"; then
      missing="$missing $name"
    fi
  fi
done

if [ -n "$missing" ]; then
  echo "docs/04-mcp-spec.md 未覆盖以下已注册工具:$missing" >&2
  echo "请回写文档或更新本脚本的匹配规则。" >&2
  exit 1
fi

echo "MCP 工具契约：注册 $(echo "$registered" | wc -l | tr -d ' ') 个，文档已覆盖"
