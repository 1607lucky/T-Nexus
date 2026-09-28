package app

import (
	"fmt"
	"strings"

	"TNexus/mcp"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// AddMCPOutboundHost 将 host 加入出站白名单
func (a *App) AddMCPOutboundHost(host string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.AddOutboundHost(host)
}

// ListMCPCustomDangerPatterns 自定义危险黑名单正则
func (a *App) ListMCPCustomDangerPatterns() []string {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListCustomDangerPatterns()
}

// ListMCPBuiltinDangerPatterns 内置危险黑名单（只读展示）
func (a *App) ListMCPBuiltinDangerPatterns() []mcp.DangerRule {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListBuiltinDangerPatterns()
}

// SaveMCPCustomDangerPatterns 保存自定义危险黑名单
func (a *App) SaveMCPCustomDangerPatterns(patterns []string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.SaveCustomDangerPatterns(patterns)
}

// ValidateMCPRegex 校验单条 Go 正则（自定义危险黑名单用）
func (a *App) ValidateMCPRegex(pattern string) error {
	return mcp.ValidateRegexPattern(pattern)
}

// ValidateMCPRegexBatch 批量校验；每项含 pattern / ok / error
func (a *App) ValidateMCPRegexBatch(patterns []string) []map[string]any {
	return mcp.ValidateRegexPatterns(patterns)
}

// QueryMCPAuditFiltered 带筛选的审计查询
func (a *App) QueryMCPAuditFiltered(filter mcp.AuditFilter) []mcp.AuditEntry {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.QueryAuditFilter(filter)
}

// ExportMCPAudit 导出当前过滤条件下的审计日志（csv / jsonl）
func (a *App) ExportMCPAudit(format string, filter mcp.AuditFilter) (string, error) {
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 未启动")
	}
	if a.ctx == nil {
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
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出审计日志",
		DefaultFilename: defName,
		Filters:         filters,
	})
	if err != nil || path == "" {
		return "", err
	}
	filter.Limit = 5000
	if format == "jsonl" {
		if err := a.mcpSvc.ExportAuditJSONL(path, filter); err != nil {
			return "", err
		}
		return path, nil
	}
	if err := a.mcpSvc.ExportAuditCSV(path, filter); err != nil {
		return "", err
	}
	return path, nil
}
