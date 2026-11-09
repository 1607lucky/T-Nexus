package app

import (
	"fmt"
	"strings"

	"TNexus/mcp"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// AddMCPOutboundHost 将 host 加入出站白名单
func (ops *McpOpsAPI) AddMCPOutboundHost(host string) error {
	if err := ops.app.requireUnlocked(); err != nil {
		return err
	}
	if ops.app.mcpSvc == nil {
		return nil
	}
	return ops.app.mcpSvc.AddOutboundHost(host)
}

// ListMCPCustomDangerPatterns 自定义危险黑名单正则
func (ops *McpOpsAPI) ListMCPCustomDangerPatterns() []string {
	if ops.app.mcpSvc == nil {
		return nil
	}
	return ops.app.mcpSvc.ListCustomDangerPatterns()
}

// ListMCPBuiltinDangerPatterns 内置危险黑名单（只读展示）
func (ops *McpOpsAPI) ListMCPBuiltinDangerPatterns() []mcp.DangerRule {
	if ops.app.mcpSvc == nil {
		return nil
	}
	return ops.app.mcpSvc.ListBuiltinDangerPatterns()
}

// SaveMCPCustomDangerPatterns 保存自定义危险黑名单
func (ops *McpOpsAPI) SaveMCPCustomDangerPatterns(patterns []string) error {
	if err := ops.app.requireUnlocked(); err != nil {
		return err
	}
	if ops.app.mcpSvc == nil {
		return nil
	}
	return ops.app.mcpSvc.SaveCustomDangerPatterns(patterns)
}

// ValidateMCPRegex 校验单条 Go 正则（自定义危险黑名单用）
func (ops *McpOpsAPI) ValidateMCPRegex(pattern string) error {
	return mcp.ValidateRegexPattern(pattern)
}

// ValidateMCPRegexBatch 批量校验；每项含 pattern / ok / error
func (ops *McpOpsAPI) ValidateMCPRegexBatch(patterns []string) []map[string]any {
	return mcp.ValidateRegexPatterns(patterns)
}

// QueryMCPAuditFiltered 带筛选的审计查询
func (ops *McpOpsAPI) QueryMCPAuditFiltered(filter mcp.AuditFilter) []mcp.AuditEntry {
	if ops.app.mcpSvc == nil {
		return nil
	}
	return ops.app.mcpSvc.QueryAuditFilter(filter)
}

// ExportMCPAudit 导出当前过滤条件下的审计日志（csv / jsonl）
func (ops *McpOpsAPI) ExportMCPAudit(format string, filter mcp.AuditFilter) (string, error) {
	if ops.app.mcpSvc == nil {
		return "", fmt.Errorf("MCP 未启动")
	}
	if ops.app.ctx == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "csv"
	}
	defName := "t-nexus-audit." + format
	filters := []wailsRuntime.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}}
	if format == "jsonl" || format == "json" {
		format = "jsonl"
		defName = "t-nexus-audit.jsonl"
		filters = []wailsRuntime.FileFilter{{DisplayName: "JSONL", Pattern: "*.jsonl"}}
	}
	path, err := wailsRuntime.SaveFileDialog(ops.app.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出审计日志",
		DefaultFilename: defName,
		Filters:         filters,
	})
	if err != nil || path == "" {
		return "", err
	}
	filter.Limit = 5000
	if format == "jsonl" {
		if err := ops.app.mcpSvc.ExportAuditJSONL(path, filter); err != nil {
			return "", err
		}
		return path, nil
	}
	if err := ops.app.mcpSvc.ExportAuditCSV(path, filter); err != nil {
		return "", err
	}
	return path, nil
}
