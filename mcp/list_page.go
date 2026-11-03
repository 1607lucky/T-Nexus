package mcp

import (
	"strconv"
	"strings"
)

// 列表类工具的分页窗口：默认 50 条，单页上限 200，避免一次把整份清单塞进模型上下文
const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// pageWindow 归一化 limit/offset 入参
func pageWindow(limit, offset *int) (int, int) {
	l := defaultListLimit
	if limit != nil && *limit > 0 {
		l = *limit
	}
	if l > maxListLimit {
		l = maxListLimit
	}
	o := 0
	if offset != nil && *offset > 0 {
		o = *offset
	}
	return l, o
}

// optString 取可选字符串参数（nil 视为空）
func optString(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

// matchKeywords 空格分词后逐个命中任意字段（不区分大小写），支持 "web 生产" 这类组合筛选
func matchKeywords(query string, fields ...string) bool {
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

// hasTag 标签按整值匹配（不区分大小写），空条件视为不过滤
func hasTag(tags []string, want string) bool {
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

// pageList 把过滤后的完整列表裁成一页，并带上分页元信息
func pageList(items []map[string]any, limit, offset int) map[string]any {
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
