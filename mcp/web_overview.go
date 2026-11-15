package mcp

import (
	"net/http"

	"TNexus/crypto"
)

// WebOverview 远程审核只读态势
type WebOverview struct {
	VaultLocked      bool                 `json:"vaultLocked"`
	Digest           TodayDigest          `json:"digest"`
	PendingApprovals int                  `json:"pendingApprovals"`
	PendingGates     int                  `json:"pendingGates"`
	TimedOut         []TimedOutApproval   `json:"timedOut"`
	RecentFailed     []PipelineRunSummary `json:"recentFailed"`
	RecentAudit      []WebAuditRow        `json:"recentAudit"`
	Stats7d          AuditStats           `json:"stats7d"`
}

// WebAuditRow 审计摘要行（缩短参数，避免手机页过重）
type WebAuditRow struct {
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

func (s *Service) buildWebOverview() WebOverview {
	pending := s.ListApprovals()
	gates := s.ListPipelineGates()
	timed := s.ListTimedOutApprovals()
	if len(timed) > 8 {
		timed = timed[:8]
	}
	failed := make([]PipelineRunSummary, 0, 8)
	for _, r := range s.ListPipelineRuns("", 40) {
		if r.Status == RunStatusFailed || r.Status == RunStatusCancelled {
			failed = append(failed, r)
			if len(failed) >= 8 {
				break
			}
		}
	}
	raw := s.QueryAuditFilter(AuditFilter{Limit: 24})
	rows := make([]WebAuditRow, 0, len(raw))
	for i := len(raw) - 1; i >= 0 && len(rows) < 20; i-- {
		e := raw[i]
		rows = append(rows, WebAuditRow{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: clip(e.Reason, 120), Ms: e.Ms,
			Params: clip(e.Params, 160),
		})
	}
	return WebOverview{
		VaultLocked:      crypto.IsLocked(),
		Digest:           s.TodayDigest(),
		PendingApprovals: len(pending),
		PendingGates:     len(gates),
		TimedOut:         timed,
		RecentFailed:     failed,
		RecentAudit:      rows,
		Stats7d:          s.Stats(7),
	}
}

func (s *Service) webRequireUnlocked(w http.ResponseWriter) bool {
	if crypto.IsLocked() {
		writeWebErr(w, http.StatusLocked, "本机已锁定，请先在桌面解锁后再操作")
		return false
	}
	return true
}

func (s *Service) sanitizeAuditForWeb(limit int) []WebAuditRow {
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}
	raw := s.QueryAuditFilter(AuditFilter{Limit: limit})
	out := make([]WebAuditRow, 0, len(raw))
	for i := len(raw) - 1; i >= 0; i-- {
		e := raw[i]
		out = append(out, WebAuditRow{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: clip(e.Reason, 160), Ms: e.Ms,
			Params: clip(e.Params, 200),
		})
	}
	return out
}

