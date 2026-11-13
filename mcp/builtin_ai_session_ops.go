package mcp

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// RenameBuiltinAISession 重命名会话标题
func (s *Service) RenameBuiltinAISession(id, title string) (BuiltinAISession, error) {
	s.ensureBuiltinAIRuntime()
	id = strings.TrimSpace(id)
	title = strings.TrimSpace(title)
	if id == "" {
		return BuiltinAISession{}, wrapErr("[notfound]", "会话 id 为空")
	}
	if title == "" {
		return BuiltinAISession{}, wrapErr("[denied]", "标题不能为空")
	}
	if len([]rune(title)) > 80 {
		title = string([]rune(title)[:80])
	}
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	sess := s.builtinAI.sessions[id]
	if sess == nil {
		return BuiltinAISession{}, wrapErr("[notfound]", "会话不存在")
	}
	sess.Title = title
	sess.UpdatedAt = time.Now().Format(time.RFC3339)
	s.persistBuiltinAISessionsLocked()
	cp := *sess
	cp.Preview = builtinAISessionPreview(sess)
	return cp, nil
}

// SetBuiltinAISessionPinned 置顶 / 取消置顶
func (s *Service) SetBuiltinAISessionPinned(id string, pinned bool) (BuiltinAISession, error) {
	s.ensureBuiltinAIRuntime()
	id = strings.TrimSpace(id)
	if id == "" {
		return BuiltinAISession{}, wrapErr("[notfound]", "会话 id 为空")
	}
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	sess := s.builtinAI.sessions[id]
	if sess == nil {
		return BuiltinAISession{}, wrapErr("[notfound]", "会话不存在")
	}
	sess.Pinned = pinned
	sess.UpdatedAt = time.Now().Format(time.RFC3339)
	s.persistBuiltinAISessionsLocked()
	cp := *sess
	cp.Preview = builtinAISessionPreview(sess)
	return cp, nil
}

// RegenerateBuiltinAIChat 从某条助手消息对应的用户提问重新生成（截掉其后所有消息）
func (s *Service) RegenerateBuiltinAIChat(sessionID, assistantMsgID string) error {
	s.ensureBuiltinAIRuntime()
	sessionID = strings.TrimSpace(sessionID)
	assistantMsgID = strings.TrimSpace(assistantMsgID)
	if sessionID == "" || assistantMsgID == "" {
		return wrapErr("[denied]", "参数不完整")
	}
	s.builtinAI.mu.Lock()
	sess := s.builtinAI.sessions[sessionID]
	if sess == nil {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "会话不存在")
	}
	if sess.Running {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "当前会话正在生成，请先停止")
	}
	idx := -1
	for i, m := range sess.Messages {
		if m.ID == assistantMsgID && m.Role == "assistant" {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "找不到要重新生成的助手消息")
	}
	userIdx := -1
	for i := idx - 1; i >= 0; i-- {
		if sess.Messages[i].Role == "user" {
			userIdx = i
			break
		}
	}
	if userIdx < 0 {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "找不到对应的用户提问")
	}
	userText := strings.TrimSpace(sess.Messages[userIdx].Content)
	sess.Messages = append([]BuiltinAIChatMsg{}, sess.Messages[:userIdx]...)
	sess.LastError = ""
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.mu.Unlock()
	return s.StartBuiltinAIChat(sessionID, userText)
}

// EditAndResendBuiltinAIChat 编辑某条用户消息并截断其后，重新发送
func (s *Service) EditAndResendBuiltinAIChat(sessionID, userMsgID, newText string) error {
	s.ensureBuiltinAIRuntime()
	sessionID = strings.TrimSpace(sessionID)
	userMsgID = strings.TrimSpace(userMsgID)
	newText = strings.TrimSpace(newText)
	if sessionID == "" || userMsgID == "" {
		return wrapErr("[denied]", "参数不完整")
	}
	if newText == "" {
		return wrapErr("[denied]", "请输入内容")
	}
	s.builtinAI.mu.Lock()
	sess := s.builtinAI.sessions[sessionID]
	if sess == nil {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "会话不存在")
	}
	if sess.Running {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "当前会话正在生成，请先停止")
	}
	idx := -1
	for i, m := range sess.Messages {
		if m.ID == userMsgID && m.Role == "user" {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "找不到要编辑的用户消息")
	}
	sess.Messages = append([]BuiltinAIChatMsg{}, sess.Messages[:idx]...)
	sess.LastError = ""
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.mu.Unlock()
	return s.StartBuiltinAIChat(sessionID, newText)
}

// RetryBuiltinAIChat 用会话最后一条用户消息重试（用于错误气泡）
func (s *Service) RetryBuiltinAIChat(sessionID string) error {
	s.ensureBuiltinAIRuntime()
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return wrapErr("[denied]", "会话 id 为空")
	}
	s.builtinAI.mu.Lock()
	sess := s.builtinAI.sessions[sessionID]
	if sess == nil {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "会话不存在")
	}
	if sess.Running {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "当前会话正在生成，请先停止")
	}
	userText := ""
	userIdx := -1
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		if sess.Messages[i].Role == "user" {
			userText = strings.TrimSpace(sess.Messages[i].Content)
			userIdx = i
			break
		}
	}
	if userText == "" || userIdx < 0 {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "没有可重试的用户消息")
	}
	// 去掉末尾失败后的半截助手/工具，保留到该用户消息之前，再重发
	sess.Messages = append([]BuiltinAIChatMsg{}, sess.Messages[:userIdx]...)
	sess.LastError = ""
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.mu.Unlock()
	return s.StartBuiltinAIChat(sessionID, userText)
}

const defaultBuiltinContinueNote = "工具轮次已重置，请根据当前上下文继续完成任务；不要无意义地重复刚失败的同一步。"

// ContinueBuiltinAIChat 保留已有对话与工具结果（含被拒记录），追加继续指引后再跑一轮
func (s *Service) ContinueBuiltinAIChat(sessionID, note string) error {
	s.ensureBuiltinAIRuntime()
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return wrapErr("[denied]", "会话 id 为空")
	}
	note = strings.TrimSpace(note)
	if note == "" {
		note = defaultBuiltinContinueNote
	}
	s.builtinAI.mu.Lock()
	sess := s.builtinAI.sessions[sessionID]
	if sess == nil {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "会话不存在")
	}
	if sess.Running {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "当前会话正在生成，请先停止")
	}
	// 去掉末尾暂停/失败系统提示，保留工具拒绝上下文
	for len(sess.Messages) > 0 {
		last := sess.Messages[len(sess.Messages)-1]
		if last.Role == "system" && (strings.HasPrefix(last.Content, "已暂停") || strings.HasPrefix(last.Content, "生成失败")) {
			sess.Messages = sess.Messages[:len(sess.Messages)-1]
			continue
		}
		break
	}
	sess.LastError = ""
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.mu.Unlock()
	return s.StartBuiltinAIChat(sessionID, note)
}

// DefaultBuiltinAISystemPrompt 内置默认系统提示（设置页「恢复默认」）
func DefaultBuiltinAISystemPrompt() string {
	return defaultBuiltinSystemPrompt()
}

// BuiltinAILimits 给前端展示的容量提示
func BuiltinAILimits() map[string]int {
	return map[string]int{
		"maxSessions": builtinAIMaxSessions,
		"maxMessages": builtinAIMaxMsgs,
	}
}

// appendBuiltinPartialOnCancel 停止时若有半截输出，落成助手消息便于回看
func (s *Service) appendBuiltinPartialOnCancel(sessionID, content, reasoning string, gen uint64) {
	content = strings.TrimSpace(content)
	reasoning = strings.TrimSpace(reasoning)
	if content == "" && reasoning == "" {
		return
	}
	if content == "" {
		content = "（已停止）"
	}
	_, _ = s.appendBuiltinAssistant(sessionID, content, reasoning, nil, gen, true)
}

func newErrorChatMsg(errText string) BuiltinAIChatMsg {
	return BuiltinAIChatMsg{
		ID:      uuid.NewString(),
		Role:    "system",
		Content: "生成失败：" + strings.TrimSpace(errText),
		At:      time.Now().Format(time.RFC3339),
	}
}

func newPausedChatMsg(text string) BuiltinAIChatMsg {
	return BuiltinAIChatMsg{
		ID:      uuid.NewString(),
		Role:    "system",
		Content: "已暂停：" + strings.TrimSpace(text),
		At:      time.Now().Format(time.RFC3339),
	}
}
