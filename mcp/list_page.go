package mcp

import "TNexus/mcp/paging"

// 兼容旧常量名（单测与注释引用）
const (
	defaultListLimit = paging.DefaultLimit
	maxListLimit     = paging.MaxLimit
)

func pageWindow(limit, offset *int) (int, int) { return paging.Window(limit, offset) }
func optString(v *string) string               { return paging.OptString(v) }
func matchKeywords(query string, fields ...string) bool {
	return paging.MatchKeywords(query, fields...)
}
func hasTag(tags []string, want string) bool { return paging.HasTag(tags, want) }
func pageList(items []map[string]any, limit, offset int) map[string]any {
	return paging.Slice(items, limit, offset)
}
