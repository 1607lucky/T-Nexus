package app

import (
	"fmt"

	"TNexus/mcp"
)

// GetMCPToolCatalog 工具目录：名称、中文短名、风险类别、作用域与是否只读。
// 供「MCP 工具」页展示人可见的工具面，与 tool annotations 同源。
func (a *App) GetMCPToolCatalog() []mcp.ToolCatalogEntry {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ToolCatalog()
}

// GetMCPPromptCatalog 提示词模板目录（MCP Prompts），供界面展示客户端可选的预设任务。
func (a *App) GetMCPPromptCatalog() []mcp.PromptCatalogEntry {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.PromptCatalog()
}

// GetMCPAuditStats 审计聚合（按工具/服务器/决策/日/拒绝原因）；days<=0 表示全部。
func (a *App) GetMCPAuditStats(days int) mcp.AuditStats {
	if a.mcpSvc == nil {
		return mcp.AuditStats{}
	}
	return a.mcpSvc.Stats(days)
}

// ExportDiagnostics 生成诊断包（运行环境/设置摘要/日志/崩溃日志/goroutine/审计统计），不含凭据明文。
func (a *App) ExportDiagnostics() (map[string]any, error) {
	if a.mcpSvc == nil {
		return nil, fmt.Errorf("MCP 服务未初始化")
	}
	res, err := a.mcpSvc.ExportDiagnostics()
	if err != nil {
		return nil, err
	}
	return map[string]any{"path": res.Path, "bytes": res.Bytes, "files": res.Files}, nil
}

// ListMCPNotifications 通知列表（最新在前）。
func (a *App) ListMCPNotifications(limit int) []mcp.Notification {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListNotifications(limit)
}

// UnreadMCPNotificationCount 未读数，用于铃铛角标。
func (a *App) UnreadMCPNotificationCount() int {
	if a.mcpSvc == nil {
		return 0
	}
	return a.mcpSvc.UnreadNotificationCount()
}

// MarkMCPNotificationsRead 标记已读；ids 为空表示全部已读。
func (a *App) MarkMCPNotificationsRead(ids []string) error {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.MarkNotificationsRead(ids)
}

// ClearMCPNotifications 清空通知。
func (a *App) ClearMCPNotifications() error {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ClearNotifications()
}

// GetMCPUsageToday 今日调用次数（tokenId → 次数，本机直连记为 local）。
func (a *App) GetMCPUsageToday() map[string]int {
	if a.mcpSvc == nil {
		return map[string]int{}
	}
	return a.mcpSvc.UsageSnapshot()
}

// PreviewPipelineSchedule 校验 cron 并返回接下来几次触发时刻（默认 8 次，便于日历式预览）。
func (a *App) PreviewPipelineSchedule(cron, timezone string) mcp.SchedulePreview {
	return mcp.PreviewPipelineSchedule(cron, timezone, 8)
}

// SetPipelineSchedule 开关/修改某条流水线的定时调度。仅界面可调，MCP 无对应工具。
// catchUp 为停机/休眠错过后的补偿策略（skip/once/all），catchUpWindowMins 为回看窗口。
func (a *App) SetPipelineSchedule(id string, enabled bool, cron, timezone, catchUp string, catchUpWindowMins int) (mcp.Pipeline, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.Pipeline{}, err
	}
	if a.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.SetPipelineSchedule(id, enabled, cron, timezone, catchUp, catchUpWindowMins)
}

// PipelineScheduleState 返回某条流水线的定时处理基准与上次补偿说明（只读）。
func (a *App) PipelineScheduleState(id string) mcp.PipelineScheduleState {
	if a.mcpSvc == nil {
		return mcp.PipelineScheduleState{PipelineID: id}
	}
	return a.mcpSvc.PipelineScheduleState(id)
}
