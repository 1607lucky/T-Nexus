package mcp

import mcpaudit "TNexus/mcp/audit"

type (
	AuditEntry      = mcpaudit.AuditEntry
	AuditFilter     = mcpaudit.AuditFilter
	AuditLog        = mcpaudit.AuditLog
	AuditStorage    = mcpaudit.AuditStorage
	AuditStatBucket = mcpaudit.AuditStatBucket
	AuditStats      = mcpaudit.AuditStats
)

const (
	auditRotateBytes = mcpaudit.RotateBytes
	auditArchiveKeep = mcpaudit.ArchiveKeep
)

func newAuditLog() *AuditLog { return mcpaudit.NewLog() }

// Stats 面板统计入口：聚合最近 days 天的审计（days<=0 视为全部）
func (s *Service) Stats(days int) AuditStats {
	if s == nil || s.audit == nil {
		return AuditStats{}
	}
	return s.audit.Stats(days)
}
