package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"TNexus/mcp/builtinai"

	"github.com/google/uuid"
)

type ctxKeyBuiltinSession struct{}
type ctxKeyBuiltinGen struct{}
type ctxKeyBuiltinApprovalSink struct{}

// builtinEmitFlushInterval 流式增量的合并节拍。
// 取 60ms：人眼已看不出停顿，但推送次数降到逐 token 的十分之一以下。
const builtinEmitFlushInterval = 60 * time.Millisecond

func defaultBuiltinSystemPrompt() string { return builtinai.DefaultSystemPrompt() }

func (s *Service) ListBuiltinAISessions() []BuiltinAISession {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	out := make([]BuiltinAISession, 0, len(s.builtinAI.Sessions))
	for _, sess := range s.builtinAI.Sessions {
		cp := *sess
		cp.Preview = builtinAISessionPreview(sess)
		cp.MsgCount = len(sess.Messages)
		cp.Messages = nil // 列表不带全文，减负
		out = append(out, cp)
	}
	builtinai.SortSessions(out)
	return out
}

func sessionListLess(a, b BuiltinAISession) bool { return builtinai.SessionListLess(a, b) }

func builtinAISessionPreview(sess *BuiltinAISession) string {
	return builtinai.SessionPreview(sess)
}

func (s *Service) GetBuiltinAISession(id string) (BuiltinAISession, error) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	sess, ok := s.builtinAI.Sessions[id]
	if !ok {
		return BuiltinAISession{}, wrapErr("[notfound]", "会话不存在")
	}
	cp := *sess
	cp.Preview = builtinAISessionPreview(sess)
	cp.MsgCount = len(sess.Messages)
	return cp, nil
}

func (s *Service) DeleteBuiltinAISession(id string) error {
	return s.DeleteBuiltinAISessions([]string{id})
}

// DeleteBuiltinAISessions 批量删除会话
func (s *Service) DeleteBuiltinAISessions(ids []string) error {
	s.ensureBuiltinAIRuntime()
	seen := map[string]struct{}{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		s.CancelBuiltinAIChat(id)
	}
	if len(seen) == 0 {
		return nil
	}
	s.builtinAI.Mu.Lock()
	for id := range seen {
		delete(s.builtinAI.Sessions, id)
	}
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.Mu.Unlock()
	return nil
}

func (s *Service) NewBuiltinAISession() BuiltinAISession {
	s.ensureBuiltinAIRuntime()
	now := time.Now().Format(time.RFC3339)
	sess := &BuiltinAISession{
		ID:        uuid.NewString(),
		Title:     "新对话",
		CreatedAt: now,
		UpdatedAt: now,
		Messages:  []BuiltinAIChatMsg{},
	}
	s.builtinAI.Mu.Lock()
	s.builtinAI.Sessions[sess.ID] = sess
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.Mu.Unlock()
	return *sess
}

func (s *Service) CancelBuiltinAIChat(sessionID string) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	cancel := s.builtinAI.Cancels[sessionID]
	if sess := s.builtinAI.Sessions[sessionID]; sess != nil {
		sess.Running = false
	}
	s.builtinAI.Mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// StartBuiltinAIChat 异步跑一轮用户消息（含可选工具循环），进度经 emit 推送。
// interrupt=true 时先取消当前生成再启动，供「马上发送」。
func (s *Service) StartBuiltinAIChat(sessionID, userText string) error {
	return s.startBuiltinAIChat(sessionID, userText, false)
}

// StartBuiltinAIChatNow 打断当前生成并立刻发送
func (s *Service) StartBuiltinAIChatNow(sessionID, userText string) error {
	return s.startBuiltinAIChat(sessionID, userText, true)
}

func (s *Service) startBuiltinAIChat(sessionID, userText string, interrupt bool) error {
	st := loadBuiltinAISettings()
	if !st.Enabled {
		return wrapErr("[denied]", "内置 AI 未启用，请先在设置中开启")
	}
	userText = strings.TrimSpace(userText)
	if userText == "" {
		return wrapErr("[denied]", "请输入内容")
	}
	key, err := s.builtinAIAPIKey()
	if err != nil {
		return err
	}
	s.ensureBuiltinAIRuntime()
	if interrupt {
		s.CancelBuiltinAIChat(sessionID)
	}
	s.builtinAI.Mu.Lock()
	sess := s.builtinAI.Sessions[sessionID]
	if sess == nil {
		s.builtinAI.Mu.Unlock()
		return wrapErr("[notfound]", "会话不存在")
	}
	if sess.Running {
		s.builtinAI.Mu.Unlock()
		return wrapErr("[denied]", "当前会话正在生成，请先停止、加入队列或选择马上发送")
	}
	if err := s.checkBuiltinAIChatQuota(st); err != nil {
		s.builtinAI.Mu.Unlock()
		return err
	}
	sess.Running = true
	sess.LastError = ""
	s.builtinAI.NextGen++
	gen := s.builtinAI.NextGen
	s.builtinAI.Gens[sessionID] = gen
	now := time.Now().Format(time.RFC3339)
	sess.Messages = append(sess.Messages, BuiltinAIChatMsg{
		ID: uuid.NewString(), Role: "user", Content: userText, At: now,
	})
	if sess.Title == "新对话" || sess.Title == "" {
		// 按 rune 截断：字节截断会切断多字节字符（中文/emoji）生成乱码；
		// 上限放宽到 40 字，主区标题栏有足够宽度完整展示。
		sess.Title = builtinai.ClipRunes(userText, 40)
	}
	sess.UpdatedAt = now
	s.persistBuiltinAISessionsLocked()
	base := context.Background()
	var ctx context.Context
	var cancel context.CancelFunc
	if st.TotalTimeoutSecs > 0 {
		ctx, cancel = context.WithTimeout(base, time.Duration(st.TotalTimeoutSecs)*time.Second)
	} else {
		ctx, cancel = context.WithCancel(base)
	}
	s.builtinAI.Cancels[sessionID] = cancel
	s.builtinAI.Mu.Unlock()

	go s.runBuiltinAIChat(ctx, sessionID, key, st, gen)
	return nil
}

// emitBuiltin 向界面推送内置 AI 事件。
// delta / reasoning 逐 token 上报，合并后再推：模型快时每秒可达数百条，
// 每条都要过一次 WebView 的 JS 执行，主线程会被吃满（表现就是切会话卡住）。
func (s *Service) emitBuiltin(ev BuiltinAIChatEvent) {
	if s == nil {
		return
	}
	if ev.Type == "delta" || ev.Type == "reasoning" {
		s.bufferBuiltinDelta(ev)
		return
	}
	// 其它事件必须先把自己这一路的增量推完，保证界面上「先有正文再有结论」
	s.flushBuiltinDeltas(ev.SessionID)
	s.emitBuiltinNow(ev)
}

// emitBuiltinNow 直接推送单条事件（不参与合并）
func (s *Service) emitBuiltinNow(ev BuiltinAIChatEvent) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit("builtin-ai:event", ev)
}

// bufferBuiltinDelta 把流式增量攒进待推送缓冲，攒够一个节拍再统一推送
func (s *Service) bufferBuiltinDelta(ev BuiltinAIChatEvent) {
	var stale []BuiltinAIChatEvent
	s.builtinEmitMu.Lock()
	if s.builtinEmitPending == nil {
		s.builtinEmitPending = map[string]*BuiltinAIChatEvent{}
	}
	if cur := s.builtinEmitPending[ev.SessionID]; cur != nil {
		// 同一轮同类型才可合并；轮次或类型变了先把旧的推出去，避免正文串轮
		if cur.Gen == ev.Gen && cur.Type == ev.Type {
			cur.Content += ev.Content
			cur.Reasoning += ev.Reasoning
			s.builtinEmitMu.Unlock()
			return
		}
		stale = append(stale, *cur)
	}
	cp := ev
	s.builtinEmitPending[ev.SessionID] = &cp
	if s.builtinEmitTimer == nil {
		s.builtinEmitTimer = time.AfterFunc(builtinEmitFlushInterval, s.flushBuiltinDeltasAsync)
	}
	s.builtinEmitMu.Unlock()
	for _, e := range stale {
		s.emitBuiltinNow(e)
	}
}

// flushBuiltinDeltasAsync 定时器回调：把等待中的增量推出去
func (s *Service) flushBuiltinDeltasAsync() {
	s.flushBuiltinDeltas("")
}

// flushBuiltinDeltas 推送等待中的增量；sessionID 为空表示全部推送
func (s *Service) flushBuiltinDeltas(sessionID string) {
	s.builtinEmitMu.Lock()
	out := make([]BuiltinAIChatEvent, 0, len(s.builtinEmitPending))
	if sessionID == "" {
		for id, ev := range s.builtinEmitPending {
			out = append(out, *ev)
			delete(s.builtinEmitPending, id)
		}
	} else if ev := s.builtinEmitPending[sessionID]; ev != nil {
		out = append(out, *ev)
		delete(s.builtinEmitPending, sessionID)
	}
	if len(s.builtinEmitPending) == 0 && s.builtinEmitTimer != nil {
		s.builtinEmitTimer.Stop()
		s.builtinEmitTimer = nil
	}
	s.builtinEmitMu.Unlock()
	for _, e := range out {
		s.emitBuiltinNow(e)
	}
}

func (s *Service) runBuiltinAIChat(ctx context.Context, sessionID, apiKey string, st BuiltinAISettings, gen uint64) {
	builtinai.RunChat(ctx, s, sessionID, apiKey, st, gen)
}

// --- builtinai.AgentHost ---

func (s *Service) StillCurrent(sessionID string, gen uint64) bool {
	s.builtinAI.Mu.Lock()
	ok := s.builtinAI.Gens[sessionID] == gen
	s.builtinAI.Mu.Unlock()
	return ok
}

func (s *Service) Emit(ev BuiltinAIChatEvent) { s.emitBuiltin(ev) }

func (s *Service) SkillsHint() string { return s.builtinAISkillsHint() }

func (s *Service) ToolDefs(allowMutating bool) []oaiToolDef {
	return s.builtinAIToolDefs(allowMutating)
}

func (s *Service) StreamChat(ctx context.Context, apiKey string, req oaiChatRequest, cb oaiStreamCallbacks) (oaiMessage, error) {
	return s.openaiStreamChat(ctx, apiKey, req, cb)
}

func (s *Service) AppendAssistant(sessionID, content, reasoning string, toolCalls []oaiToolCall, gen uint64, interrupted bool) (string, bool) {
	return s.appendBuiltinAssistant(sessionID, content, reasoning, toolCalls, gen, interrupted)
}

func (s *Service) AppendTool(sessionID, tool, toolCallID, content, toolArgs, approvalID string, gen uint64) (string, bool) {
	return s.appendBuiltinTool(sessionID, tool, toolCallID, content, toolArgs, approvalID, gen)
}

func (s *Service) AppendPartialOnCancel(sessionID, content, reasoning string, gen uint64) {
	s.appendBuiltinPartialOnCancel(sessionID, content, reasoning, gen)
}

func (s *Service) SetLastError(sessionID, msg string, gen uint64) {
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if s.builtinAI.Gens[sessionID] != gen {
		return
	}
	if sess := s.builtinAI.Sessions[sessionID]; sess != nil {
		sess.LastError = strings.TrimSpace(msg)
		sess.Messages = append(sess.Messages, builtinai.NewErrorMsg(msg))
		s.persistBuiltinAISessionsLocked()
	}
}

func (s *Service) SetPaused(sessionID, msg string, gen uint64) {
	s.setBuiltinPaused(sessionID, msg, gen)
}

func (s *Service) AddSessionUsage(sessionID string, u builtinai.TokenUsage, gen uint64) {
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if s.builtinAI.Gens[sessionID] != gen {
		return
	}
	if sess := s.builtinAI.Sessions[sessionID]; sess != nil {
		sess.PromptTokens += u.PromptTokens
		sess.CompletionTokens += u.CompletionTokens
		sess.TotalTokens += u.TotalTokens
		s.persistBuiltinAISessionsLocked()
	}
}

func (s *Service) CallTool(ctx context.Context, sessionID string, gen uint64, name, argsJSON string) (result, approvalID string, err error) {
	toolCtx := context.WithValue(ctx, ctxKeyBuiltinSession{}, sessionID)
	toolCtx = context.WithValue(toolCtx, ctxKeyBuiltinGen{}, gen)
	toolCtx = context.WithValue(toolCtx, ctxKeyBuiltinApprovalSink{}, &approvalID)
	result, err = s.callBuiltinTool(toolCtx, name, argsJSON)
	return result, approvalID, err
}

func (s *Service) FinishTurn(sessionID string, gen uint64) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if s.builtinAI.Gens[sessionID] != gen {
		return
	}
	if sess := s.builtinAI.Sessions[sessionID]; sess != nil {
		sess.Running = false
		sess.UpdatedAt = time.Now().Format(time.RFC3339)
		s.persistBuiltinAISessionsLocked()
	}
	delete(s.builtinAI.Cancels, sessionID)
	delete(s.builtinAI.Gens, sessionID)
}

func (s *Service) AuditChat(sessionID string, st BuiltinAISettings, tools []string, decision, reason, snippet string, ms int64) {
	s.auditBuiltinAIChat(sessionID, st, tools, decision, reason, snippet, ms)
}

func (s *Service) SessionHistory(sessionID string) []oaiMessage {
	s.builtinAI.Mu.Lock()
	sess := s.builtinAI.Sessions[sessionID]
	hist := builtinai.MessagesFromSession(sess)
	s.builtinAI.Mu.Unlock()
	return hist
}

func (s *Service) DefaultSystemPrompt() string { return defaultBuiltinSystemPrompt() }

func (s *Service) builtinAISkillsHint() string {
	if s.knowledge == nil {
		return ""
	}
	return builtinai.FormatSkillsHint(s.knowledge.ListSkillsCatalog())
}

func (s *Service) auditBuiltinAIChat(sessionID string, st BuiltinAISettings, tools []string, decision, reason, snippet string, ms int64) {
	if s.audit == nil {
		return
	}
	host := builtinAIHost(st.BaseURL)
	params, _ := json.Marshal(map[string]any{
		"model":     st.Model,
		"host":      host,
		"sessionId": sessionID,
		"tools":     tools,
	})
	s.audit.Append(AuditEntry{
		Source:   "内置 AI",
		Caller:   host,
		Tool:     "builtin_ai.chat",
		Server:   st.Model,
		Params:   clip(string(params), 2000),
		Result:   clip(snippet, 2000),
		Decision: decision,
		Reason:   clip(reason, 500),
		Ms:       ms,
	})
}

func (s *Service) appendBuiltinAssistant(sessionID, content, reasoning string, toolCalls []oaiToolCall, gen uint64, interrupted bool) (string, bool) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if s.builtinAI.Gens[sessionID] != gen {
		return "", false
	}
	sess := s.builtinAI.Sessions[sessionID]
	if sess == nil {
		return "", false
	}
	m := BuiltinAIChatMsg{
		ID: uuid.NewString(), Role: "assistant", Content: content,
		Reasoning: strings.TrimSpace(reasoning), Interrupted: interrupted,
		At: time.Now().Format(time.RFC3339),
	}
	if len(toolCalls) > 0 {
		if b, err := json.Marshal(toolCalls); err == nil {
			m.ToolCallsJSON = string(b)
		}
	}
	sess.Messages = append(sess.Messages, m)
	sess.UpdatedAt = time.Now().Format(time.RFC3339)
	s.persistBuiltinAISessionsLocked()
	return m.ID, true
}

func (s *Service) appendBuiltinTool(sessionID, tool, toolCallID, content, toolArgs, approvalID string, gen uint64) (string, bool) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if s.builtinAI.Gens[sessionID] != gen {
		return "", false
	}
	sess := s.builtinAI.Sessions[sessionID]
	if sess == nil {
		return "", false
	}
	m := BuiltinAIChatMsg{
		ID: uuid.NewString(), Role: "tool", Tool: tool, ToolCallID: toolCallID,
		Content: content, ToolArgs: strings.TrimSpace(toolArgs), ApprovalID: strings.TrimSpace(approvalID),
		At: time.Now().Format(time.RFC3339),
	}
	sess.Messages = append(sess.Messages, m)
	sess.UpdatedAt = time.Now().Format(time.RFC3339)
	s.persistBuiltinAISessionsLocked()
	return m.ID, true
}

func (s *Service) builtinAIToolDefs(allowMutating bool) []oaiToolDef {
	cat := s.ToolCatalog()
	out := make([]oaiToolDef, 0, len(cat))
	for _, e := range cat {
		if !allowMutating && e.Kind == kindMutating {
			continue
		}
		out = append(out, builtinai.NewToolDef(e.Name, e.Title, e.Description))
	}
	return out
}

func (s *Service) setBuiltinPaused(sessionID, msg string, gen uint64) {
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if s.builtinAI.Gens[sessionID] != gen {
		return
	}
	sess := s.builtinAI.Sessions[sessionID]
	if sess == nil {
		return
	}
	sess.LastError = strings.TrimSpace(msg)
	sess.Messages = append(sess.Messages, builtinai.NewPausedMsg(msg))
	s.persistBuiltinAISessionsLocked()
}

func (s *Service) callBuiltinTool(ctx context.Context, name, argsJSON string) (string, error) {
	// 审批/审计来源标明「内置 AI」（不走 HTTP Token）
	ctx = context.WithValue(ctx, ctxKeySource{}, "内置 AI")
	return builtinai.CallLocalTool(ctx, s.mcp, "t-nexus-builtin-ai", name, argsJSON)
}
