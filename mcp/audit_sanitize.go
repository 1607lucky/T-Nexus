package mcp

import mcpaudit "TNexus/mcp/audit"

func sanitizeAuditParams(params any) string { return mcpaudit.SanitizeParams(params) }
func looksSecretKey(lk string) bool         { return mcpaudit.LooksSecretKey(lk) }
