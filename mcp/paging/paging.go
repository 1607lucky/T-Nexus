// Package paging 提供 MCP 列表类工具的分页与关键词过滤（从 mcp 包拆出，降低上帝包体积）。
package paging

import (
	"strconv"
	"strings"
)

// 列表类工具的分页窗口：默认 50 条，单页上限 200，避免一次把整份清单塞进模型上下文
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Window 归一化 limit/offset 入参
func Window(limit, offset *int) (int, int) {
	l := DefaultLimit
	if limit != nil && *limit > 0 {
		l = *limit
	}
	if l > MaxLimit {
		l = MaxLimit
	}
	o := 0
	if offset != nil && *offset > 0 {
		o = *offset
	}
	return l, o
}

// OptString 取可选字符串参数（nil 视为空）
func OptString(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

// MatchKeywords 空格分词后逐个命中任意字段（不区分大小写），支持 "web 生产" 这类组合筛选
func MatchKeywords(query string, fields ...string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	hay := strings.ToLower(strings.Join(fields, "\x00"))
	for _, tok := range strings.Fields(query) {
		if !strings.Contains(hay, tok) {
			return false
		}
	}
	return true
}

// HasTag 标签按整值匹配（不区分大小写），空条件视为不过滤
func HasTag(tags []string, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return true
	}
	for _, t := range tags {
		if strings.ToLower(strings.TrimSpace(t)) == want {
			return true
		}
	}
	return false
}

// Slice 把过滤后的完整列表裁成一页，并带上分页元信息
func Slice(items []map[string]any, limit, offset int) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	start := offset
	if start > len(items) {
		start = len(items)
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	out := map[string]any{
		"total":    len(items),
		"offset":   offset,
		"limit":    limit,
		"returned": end - start,
		"hasMore":  end < len(items),
		"items":    items[start:end],
	}
	if end < len(items) {
		out["hint"] = "还有 " + strconv.Itoa(len(items)-end) + " 条未返回：加大 limit、用 offset 翻页，或用 query/tag 收窄条件。"
	}
	return out
}
