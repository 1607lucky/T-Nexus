package app

import (
	"fmt"

	"TNexus/mcp"
)

// GetWebConsoleSettings 远程审核设置
func (a *App) GetWebConsoleSettings() mcp.WebConsoleSettings {
	if a.mcpSvc == nil {
		return mcp.WebConsoleSettings{}
	}
	return a.mcpSvc.GetWebConsoleSettings()
}

// UpdateWebConsoleSettings 保存远程审核设置并启停服务
func (a *App) UpdateWebConsoleSettings(st mcp.WebConsoleSettings) (mcp.WebConsoleSettings, error) {
	if err := a.requireUnlocked(); err != nil {
		return st, err
	}
	if a.mcpSvc == nil {
		return st, fmt.Errorf("服务未就绪")
	}
	return a.mcpSvc.UpdateWebConsoleSettings(st)
}

// GetWebConsoleStatus 远程审核运行态
func (a *App) GetWebConsoleStatus() mcp.WebConsoleStatus {
	if a.mcpSvc == nil {
		return mcp.WebConsoleStatus{}
	}
	return a.mcpSvc.GetWebConsoleStatus()
}

// ListWebUsers 远程审核用户列表
func (a *App) ListWebUsers() []mcp.WebUserView {
	if a.mcpSvc == nil {
		return []mcp.WebUserView{}
	}
	return a.mcpSvc.ListWebUsers()
}

// CreateWebUser 新建远程审核用户
func (a *App) CreateWebUser(username, password, displayName string, isAdmin bool) (mcp.WebUserView, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.WebUserView{}, err
	}
	if a.mcpSvc == nil {
		return mcp.WebUserView{}, fmt.Errorf("服务未就绪")
	}
	return a.mcpSvc.CreateWebUser(username, password, displayName, isAdmin)
}

// UpdateWebUser 更新远程审核用户
func (a *App) UpdateWebUser(id, displayName, password, webhookURL string, enabled, isAdmin bool, notifyApproval, notifyGate bool) (mcp.WebUserView, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.WebUserView{}, err
	}
	if a.mcpSvc == nil {
		return mcp.WebUserView{}, fmt.Errorf("服务未就绪")
	}
	return a.mcpSvc.UpdateWebUser(id, displayName, password, webhookURL, enabled, isAdmin, notifyApproval, notifyGate)
}

// DeleteWebUser 删除远程审核用户
func (a *App) DeleteWebUser(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("服务未就绪")
	}
	return a.mcpSvc.DeleteWebUser(id)
}

// TestWebUserWebhook 测试用户通知地址
func (a *App) TestWebUserWebhook(userID string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("服务未就绪")
	}
	return a.mcpSvc.TestWebUserWebhook(userID)
}

// ListWebUserSessions 列出远程审核用户在线会话
func (a *App) ListWebUserSessions(userID string) []mcp.WebSessionView {
	if a.mcpSvc == nil {
		return []mcp.WebSessionView{}
	}
	return a.mcpSvc.ListWebUserSessions(userID)
}

// RevokeWebUserSessions 踢掉远程审核用户全部会话
func (a *App) RevokeWebUserSessions(userID string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("服务未就绪")
	}
	a.mcpSvc.RevokeWebUserSessions(userID)
	return nil
}
