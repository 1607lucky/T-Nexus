package mcp

import (
	"net/http"

	"TNexus/crypto"
	"TNexus/mcp/web"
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
type WebAuditRow = web.AuditRow

func (s *Service) buildWebOverview() WebOverview {
	pending := s.ListApprovals()
	gates := s.ListPipelineGates()
	timed := web.CapSlice(s.ListTimedOutApprovals(), 8)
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
	inputs := make([]web.AuditEntryInput, len(raw))
	for i, e := range raw {
		inputs[i] = web.AuditEntryInput{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: e.Reason, Ms: e.Ms, Params: e.Params,
		}
	}
	return WebOverview{
		VaultLocked:      crypto.IsLocked(),
		Digest:           s.TodayDigest(),
		PendingApprovals: len(pending),
		PendingGates:     len(gates),
		TimedOut:         timed,
		RecentFailed:     failed,
		RecentAudit:      web.BuildAuditRowsNewestFirst(inputs, 20, 120, 160),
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
	inputs := make([]web.AuditEntryInput, len(raw))
	for i, e := range raw {
		inputs[i] = web.AuditEntryInput{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: e.Reason, Ms: e.Ms, Params: e.Params,
		}
	}
	return web.BuildAuditRowsNewestFirst(inputs, limit, 160, 200)
}
