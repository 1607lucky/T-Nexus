package app

import (
	"context"
	"fmt"
	"time"

	"TNexus/mcp"
)

// GetBuiltinAISettings 内置 AI 配置（不含明文 Key）
func (ai *BuiltinAIAPI) GetBuiltinAISettings() mcp.BuiltinAISettings {
	if ai.app.mcpSvc == nil {
		return mcp.BuiltinAISettings{}
	}
	return ai.app.mcpSvc.GetBuiltinAISettings()
}

// SaveBuiltinAISettings 保存内置 AI 配置；apiKey 空=保留，"-"=清空
func (ai *BuiltinAIAPI) SaveBuiltinAISettings(in mcp.BuiltinAISettings) (mcp.BuiltinAISettings, error) {
	empty := mcp.BuiltinAISettings{}
	if err := ai.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if ai.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.SaveBuiltinAISettings(in)
}

// TestBuiltinAI 测连 OpenAI 兼容接口
func (ai *BuiltinAIAPI) TestBuiltinAI() (mcp.BuiltinAITestResult, error) {
	empty := mcp.BuiltinAITestResult{}
	if err := ai.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if ai.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return ai.app.mcpSvc.TestBuiltinAI(ctx)
}

// ListBuiltinAISessions 会话列表
func (ai *BuiltinAIAPI) ListBuiltinAISessions() []mcp.BuiltinAISession {
	if ai.app.mcpSvc == nil {
		return nil
	}
	ai.app.mcpSvc.ReloadBuiltinAISessionsAfterUnlock()
	return ai.app.mcpSvc.ListBuiltinAISessions()
}

// GetBuiltinAISession 会话详情
func (ai *BuiltinAIAPI) GetBuiltinAISession(id string) (mcp.BuiltinAISession, error) {
	empty := mcp.BuiltinAISession{}
	if ai.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.GetBuiltinAISession(id)
}

// NewBuiltinAISession 新建会话
func (ai *BuiltinAIAPI) NewBuiltinAISession() (mcp.BuiltinAISession, error) {
	empty := mcp.BuiltinAISession{}
	if err := ai.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if ai.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.NewBuiltinAISession(), nil
}

// DeleteBuiltinAISession 删除会话
func (ai *BuiltinAIAPI) DeleteBuiltinAISession(id string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.DeleteBuiltinAISession(id)
}

// DeleteBuiltinAISessions 批量删除会话
func (ai *BuiltinAIAPI) DeleteBuiltinAISessions(ids []string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.DeleteBuiltinAISessions(ids)
}

// StartBuiltinAIChat 发送用户消息并开始生成
func (ai *BuiltinAIAPI) StartBuiltinAIChat(sessionID, text string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.StartBuiltinAIChat(sessionID, text)
}

// StartBuiltinAIChatNow 打断当前生成并立刻发送
func (ai *BuiltinAIAPI) StartBuiltinAIChatNow(sessionID, text string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.StartBuiltinAIChatNow(sessionID, text)
}

// CancelBuiltinAIChat 停止生成
func (ai *BuiltinAIAPI) CancelBuiltinAIChat(sessionID string) error {
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	ai.app.mcpSvc.CancelBuiltinAIChat(sessionID)
	return nil
}

// RenameBuiltinAISession 重命名会话
func (ai *BuiltinAIAPI) RenameBuiltinAISession(id, title string) (mcp.BuiltinAISession, error) {
	empty := mcp.BuiltinAISession{}
	if err := ai.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if ai.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.RenameBuiltinAISession(id, title)
}

// SetBuiltinAISessionPinned 置顶 / 取消置顶
func (ai *BuiltinAIAPI) SetBuiltinAISessionPinned(id string, pinned bool) (mcp.BuiltinAISession, error) {
	empty := mcp.BuiltinAISession{}
	if err := ai.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if ai.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.SetBuiltinAISessionPinned(id, pinned)
}

// RegenerateBuiltinAIChat 重新生成某条助手回复
func (ai *BuiltinAIAPI) RegenerateBuiltinAIChat(sessionID, assistantMsgID string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.RegenerateBuiltinAIChat(sessionID, assistantMsgID)
}

// EditAndResendBuiltinAIChat 编辑用户消息并重发
func (ai *BuiltinAIAPI) EditAndResendBuiltinAIChat(sessionID, userMsgID, newText string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.EditAndResendBuiltinAIChat(sessionID, userMsgID, newText)
}

// RetryBuiltinAIChat 用最后一条用户消息重试
func (ai *BuiltinAIAPI) RetryBuiltinAIChat(sessionID string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.RetryBuiltinAIChat(sessionID)
}

// ContinueBuiltinAIChat 保留上下文继续（不截断重试）
func (ai *BuiltinAIAPI) ContinueBuiltinAIChat(sessionID, note string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.ContinueBuiltinAIChat(sessionID, note)
}

// StartApprovalAIReview 对一条待审批发起 AI 辅助审核（流式事件 approval-ai:event）
func (ai *BuiltinAIAPI) StartApprovalAIReview(approvalID string) error {
	if err := ai.app.requireUnlocked(); err != nil {
		return err
	}
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return ai.app.mcpSvc.StartApprovalAIReview(approvalID)
}

// CancelApprovalAIReview 停止审批 AI 分析
func (ai *BuiltinAIAPI) CancelApprovalAIReview(approvalID string) error {
	if ai.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	ai.app.mcpSvc.CancelApprovalAIReview(approvalID)
	return nil
}
