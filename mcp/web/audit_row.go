package web

import "TNexus/mcp/storekit"

// AuditRow 审计摘要行（缩短参数，避免手机页过重）
type AuditRow struct {
	ID       string `json:"id,omitempty"`
	Time     string `json:"time"`
	Source   string `json:"source,omitempty"`
	Tool     string `json:"tool"`
	Server   string `json:"server,omitempty"`
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Ms       int64  `json:"ms,omitempty"`
	Params   string `json:"params,omitempty"`
}

// AuditEntryInput 构造摘要行所需最小字段
type AuditEntryInput struct {
	ID       string
	Time     string
	Source   string
	Tool     string
	Server   string
	Decision string
	Reason   string
	Ms       int64
	Params   string
}

// BuildAuditRowsNewestFirst 从旧→新的原始列表取最新若干条（反转后截断）
func BuildAuditRowsNewestFirst(raw []AuditEntryInput, limit, maxReason, maxParams int) []AuditRow {
	if limit <= 0 {
		limit = 40
	}
	out := make([]AuditRow, 0, limit)
	for i := len(raw) - 1; i >= 0 && len(out) < limit; i-- {
		e := raw[i]
		out = append(out, AuditRow{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: storekit.Clip(e.Reason, maxReason), Ms: e.Ms,
			Params: storekit.Clip(e.Params, maxParams),
		})
	}
	return out
}

// CapSlice 截取前 n 项（n<=0 原样；超出则拷贝前缀）
func CapSlice[T any](in []T, n int) []T {
	if n <= 0 || len(in) <= n {
		return in
	}
	return in[:n]
}
