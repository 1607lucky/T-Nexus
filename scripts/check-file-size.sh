#!/bin/sh
# 前端文件体积护栏：防止页面再长回「一个 SFC 两千多行」。
#
# 规则（与 AGENTS.md「前端体积与拆分」一致）：
#   - 单个 .vue / .js 超过 600 行：警告并列出，需在 PR 说明拆分计划
#   - 单个 .vue / .js 超过 800 行：直接失败
# 阈值刻意放在 600/800：一个文件到 600 行基本意味着它已经在承担多个改动理由。
#
# 历史遗留：scripts/file-size-baseline.txt 里登记的文件在「行数不增长」时放行
# （只允许变少，用于先把护栏立起来，再逐个拆）。新增文件或老文件变长都会失败。
#
# 用法：sh scripts/check-file-size.sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
SRC="$ROOT/frontend/src"
BASELINE_FILE="$ROOT/scripts/file-size-baseline.txt"
WARN_LINES=600
FAIL_LINES=800

if [ ! -d "$SRC" ]; then
  echo "找不到 frontend/src，脚本位置不对？" >&2
  exit 1
fi

# 基线形如 "frontend/src/views/Foo.vue 900"：只允许降到该值以下
baseline_of() {
  [ -f "$BASELINE_FILE" ] || return 1
  awk -v want="$1" '$1 == want { print $2; found = 1 } END { if (!found) exit 1 }' "$BASELINE_FILE"
}

warns=""
fails=""

# 只统计源码：排除生成物与依赖
for f in $(find "$SRC" -type f \( -name '*.vue' -o -name '*.js' \) \
  ! -path '*/node_modules/*' ! -path '*/dist/*' | sort); do
  n=$(wc -l < "$f" | tr -d ' ')
  rel=${f#"$ROOT"/}
  if [ "$n" -gt "$FAIL_LINES" ]; then
    if base=$(baseline_of "$rel") && [ "$n" -le "$base" ]; then
      warns="$warns$rel: $n 行（基线 ${base}，待拆分）\n"
    else
      fails="$fails$rel: $n 行\n"
    fi
  elif [ "$n" -gt "$WARN_LINES" ]; then
    warns="$warns$rel: $n 行\n"
  fi
done

if [ -n "$warns" ]; then
  echo "== 前端文件体积提示（> $WARN_LINES 行）=="
  printf "%b" "$warns"
fi

if [ -n "$fails" ]; then
  echo "== 前端文件体积超限（> $FAIL_LINES 行，且不在基线内或已变长）=="
  printf "%b" "$fails"
  echo "请按 AGENTS.md「前端体积与拆分」拆分后再提交。" >&2
  exit 1
fi

echo "前端文件体积检查通过"
