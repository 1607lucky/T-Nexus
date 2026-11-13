package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// BuiltinAISession 内置对话会话
type BuiltinAISession struct {
	ID        string             `json:"id"`
	Title     string             `json:"title"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
	Messages  []BuiltinAIChatMsg `json:"messages"`
	Running   bool               `json:"running"`
	// Pinned 置顶，列表排序优先
	Pinned bool `json:"pinned,omitempty"`
	// Truncated 历史消息曾被截断到上限
	Truncated bool `json:"truncated,omitempty"`
	// LastError 最近一次生成失败原因（成功开跑时清空）
	LastError string `json:"lastError,omitempty"`
	// Preview 列表摘要（首条用户话），不落盘时可现算
	Preview string `json:"preview,omitempty"`
	// MsgCount 当前消息条数（列表/详情展示上下文用量）
	MsgCount int `json:"msgCount,omitempty"`
}

// BuiltinAIChatMsg 会话消息（给前端）
type BuiltinAIChatMsg struct {
	ID      string `json:"id"`
	Role    string `json:"role"` // user / assistant / tool / system
	Content string `json:"content"`
	// Reasoning 模型思考过程（若接口返回）；只给界面看，不回放给下一轮模型
	Reasoning  string `json:"reasoning,omitempty"`
	Tool       string `json:"tool,omitempty"`
	ToolCallID string `json:"toolCallId,omitempty"`
	// ToolArgs 工具入参摘要（仅展示）
	ToolArgs string `json:"toolArgs,omitempty"`
	// ApprovalID 若该工具曾进入人工审批
	ApprovalID string `json:"approvalId,omitempty"`
	// Interrupted 用户停止导致的半截回复
	Interrupted bool `json:"interrupted,omitempty"`
	// ToolCallsJSON 助手发起工具时的 tool_calls 原文，供下一轮回放给模型
	ToolCallsJSON string `json:"toolCallsJson,omitempty"`
	At            string `json:"at"`
}

// BuiltinAIChatEvent 流式事件
type BuiltinAIChatEvent struct {
	SessionID  string `json:"sessionId"`
	Type       string `json:"type"` // reasoning | delta | tool | approval | done | error | cancelled | paused
	Content    string `json:"content,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Tool       string `json:"tool,omitempty"`
	ToolArgs   string `json:"toolArgs,omitempty"`
	ToolCallID string `json:"toolCallId,omitempty"`
	ApprovalID string `json:"approvalId,omitempty"`
	MessageID  string `json:"messageId,omitempty"`
	Error      string `json:"error,omitempty"`
	Gen        uint64 `json:"gen,omitempty"`
}

type ctxKeyBuiltinSession struct{}
type ctxKeyBuiltinGen struct{}
type ctxKeyBuiltinApprovalSink struct{}

func defaultBuiltinSystemPrompt() string {
	return `你是 T-Nexus 内置助手，运行在本机运维枢纽里。
规则：
1. 通过工具完成服务器/数据库/流水线等操作；不要编造执行结果。
2. 出口若出现 [REDACTED:…] 是脱敏占位，不是泄漏；不要索要密码明文。
3. 改动型操作必填 intent；危险命令可能被拦截或进入人工审批，请耐心说明。
4. 优先用 list_* / 只读工具摸底，再谨慎改动。
5. 回答简洁，用中文。`
}

func (s *Service) ListBuiltinAISessions() []BuiltinAISession {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	out := make([]BuiltinAISession, 0, len(s.builtinAI.sessions))
	for _, sess := range s.builtinAI.sessions {
		cp := *sess
		cp.Preview = builtinAISessionPreview(sess)
		cp.MsgCount = len(sess.Messages)
		cp.Messages = nil // 列表不带全文，减负
		out = append(out, cp)
	}
	// 置顶优先，其次更新时间新→旧
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if sessionListLess(out[j], out[i]) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func sessionListLess(a, b BuiltinAISession) bool {
	if a.Pinned != b.Pinned {
		return a.Pinned
	}
	return a.UpdatedAt > b.UpdatedAt
}

func builtinAISessionPreview(sess *BuiltinAISession) string {
	if sess == nil {
		return ""
	}
	for _, m := range sess.Messages {
		if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
			return clip(m.Content, 48)
		}
	}
	return ""
}

func (s *Service) GetBuiltinAISession(id string) (BuiltinAISession, error) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	sess, ok := s.builtinAI.sessions[id]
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
	s.builtinAI.mu.Lock()
	for id := range seen {
		delete(s.builtinAI.sessions, id)
	}
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.mu.Unlock()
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
	s.builtinAI.mu.Lock()
	s.builtinAI.sessions[sess.ID] = sess
	s.persistBuiltinAISessionsLocked()
	s.builtinAI.mu.Unlock()
	return *sess
}

func (s *Service) CancelBuiltinAIChat(sessionID string) {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.mu.Lock()
	cancel := s.builtinAI.cancels[sessionID]
	if sess := s.builtinAI.sessions[sessionID]; sess != nil {
		sess.Running = false
	}
	s.builtinAI.mu.Unlock()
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
	s.builtinAI.mu.Lock()
	sess := s.builtinAI.sessions[sessionID]
	if sess == nil {
		s.builtinAI.mu.Unlock()
		return wrapErr("[notfound]", "会话不存在")
	}
	if sess.Running {
		s.builtinAI.mu.Unlock()
		return wrapErr("[denied]", "当前会话正在生成，请先停止、加入队列或选择马上发送")
	}
	if err := s.checkBuiltinAIChatQuota(st); err != nil {
		s.builtinAI.mu.Unlock()
		return err
	}
	sess.Running = true
	sess.LastError = ""
	s.builtinAI.nextGen++
	gen := s.builtinAI.nextGen
	s.builtinAI.gens[sessionID] = gen
	now := time.Now().Format(time.RFC3339)
	sess.Messages = append(sess.Messages, BuiltinAIChatMsg{
		ID: uuid.NewString(), Role: "user", Content: userText, At: now,
	})
	if sess.Title == "新对话" || sess.Title == "" {
		// 按 rune 截断：字节截断会切断多字节字符（中文/emoji）生成乱码；
		// 上限放宽到 40 字，主区标题栏有足够宽度完整展示。
		sess.Title = clipRunes(userText, 40)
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
	s.builtinAI.cancels[sessionID] = cancel
	s.builtinAI.mu.Unlock()

	go s.runBuiltinAIChat(ctx, sessionID, key, st, gen)
	return nil
}

func (s *Service) emitBuiltin(ev BuiltinAIChatEvent) {
	if s.emit != nil {
		s.emit("builtin-ai:event", ev)
	}
}

func (s *Service) runBuiltinAIChat(ctx context.Context, sessionID, apiKey string, st BuiltinAISettings, gen uint64) {
	start := time.Now()
	toolsUsed := make([]string, 0, 8)
	finalDecision := "auto"
	finalReason := ""
	finalSnippet := ""
	defer func() {
		s.ensureBuiltinAIRuntime()
		s.builtinAI.mu.Lock()
		stillMine := s.builtinAI.gens[sessionID] == gen
		if stillMine {
			if sess := s.builtinAI.sessions[sessionID]; sess != nil {
				sess.Running = false
				sess.UpdatedAt = time.Now().Format(time.RFC3339)
				s.persistBuiltinAISessionsLocked()
			}
			delete(s.builtinAI.cancels, sessionID)
			delete(s.builtinAI.gens, sessionID)
		}
		s.builtinAI.mu.Unlock()
		s.auditBuiltinAIChat(sessionID, st, toolsUsed, finalDecision, finalReason, finalSnippet, time.Since(start).Milliseconds())
	}()
	stillCurrent := func() bool {
		s.builtinAI.mu.Lock()
		ok := s.builtinAI.gens[sessionID] == gen
		s.builtinAI.mu.Unlock()
		return ok
	}
	emit := func(ev BuiltinAIChatEvent) {
		if !stillCurrent() {
			return
		}
		ev.SessionID = sessionID
		ev.Gen = gen
		s.emitBuiltin(ev)
	}

	sys := strings.TrimSpace(st.SystemPrompt)
	if sys == "" {
		sys = defaultBuiltinSystemPrompt()
	}
	if st.AllowTools {
		if hint := s.builtinAISkillsHint(); hint != "" {
			sys = sys + "\n\n" + hint
		}
	}
	messages := []oaiMessage{{Role: "system", Content: sys}}
	s.builtinAI.mu.Lock()
	sess := s.builtinAI.sessions[sessionID]
	if sess != nil {
		for _, m := range sess.Messages {
			switch m.Role {
			case "user":
				messages = append(messages, oaiMessage{Role: "user", Content: m.Content})
			case "assistant":
				am := oaiMessage{Role: "assistant", Content: m.Content}
				if strings.TrimSpace(m.ToolCallsJSON) != "" {
					_ = json.Unmarshal([]byte(m.ToolCallsJSON), &am.ToolCalls)
				}
				messages = append(messages, am)
			case "tool":
				callID := strings.TrimSpace(m.ToolCallID)
				if callID == "" {
					callID = "call_" + m.ID
				}
				messages = append(messages, oaiMessage{
					Role: "tool", Content: m.Content, Name: m.Tool, ToolCallID: callID,
				})
			}
		}
	}
	s.builtinAI.mu.Unlock()

	tools := []oaiToolDef{}
	if st.AllowTools {
		tools = s.builtinAIToolDefs(st.AllowMutating)
	}

	assistantBuf := strings.Builder{}
	reasoningBuf := strings.Builder{}
	flushPartial := func() {
		s.appendBuiltinPartialOnCancel(sessionID, assistantBuf.String(), reasoningBuf.String(), gen)
	}
	setLastError := func(msg string) {
		s.builtinAI.mu.Lock()
		if s.builtinAI.gens[sessionID] == gen {
			if sess := s.builtinAI.sessions[sessionID]; sess != nil {
				sess.LastError = strings.TrimSpace(msg)
				sess.Messages = append(sess.Messages, newErrorChatMsg(msg))
				s.persistBuiltinAISessionsLocked()
			}
		}
		s.builtinAI.mu.Unlock()
	}
	for round := 0; round < st.MaxRounds; round++ {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				msg := fmt.Sprintf("总耗时超时（%d 秒）", st.TotalTimeoutSecs)
				finalDecision = "timeout"
				finalReason = msg
				flushPartial()
				setLastError(msg)
				emit(BuiltinAIChatEvent{Type: "error", Error: msg, Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
			} else {
				finalDecision = "cancelled"
				finalReason = "已停止"
				flushPartial()
				emit(BuiltinAIChatEvent{Type: "cancelled", Error: "已停止", Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
			}
			return
		}
		req := oaiChatRequest{Model: st.Model, Messages: messages, Tools: tools}
		roundCtx := ctx
		var roundCancel context.CancelFunc
		if st.RoundTimeoutSecs > 0 {
			roundCtx, roundCancel = context.WithTimeout(ctx, time.Duration(st.RoundTimeoutSecs)*time.Second)
		}
		msg, err := s.openaiStreamChat(roundCtx, apiKey, req, oaiStreamCallbacks{
			OnContent: func(delta string) {
				assistantBuf.WriteString(delta)
				emit(BuiltinAIChatEvent{Type: "delta", Content: delta})
			},
			OnReasoning: func(delta string) {
				reasoningBuf.WriteString(delta)
				emit(BuiltinAIChatEvent{Type: "reasoning", Reasoning: delta})
			},
		})
		if roundCancel != nil {
			roundCancel()
		}
		if err != nil {
			if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				finalDecision = "cancelled"
				finalReason = "已停止"
				flushPartial()
				emit(BuiltinAIChatEvent{Type: "cancelled", Error: "已停止", Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
				return
			}
			errMsg := err.Error()
			finalDecision = "denied"
			if roundCtx.Err() != nil && errors.Is(roundCtx.Err(), context.DeadlineExceeded) && (ctx.Err() == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded)) {
				errMsg = fmt.Sprintf("单轮超时（%d 秒）", st.RoundTimeoutSecs)
				finalDecision = "timeout"
			} else if ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				errMsg = fmt.Sprintf("总耗时超时（%d 秒）", st.TotalTimeoutSecs)
				finalDecision = "timeout"
			}
			finalReason = errMsg
			flushPartial()
			setLastError(errMsg)
			emit(BuiltinAIChatEvent{Type: "error", Error: errMsg, Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
			return
		}
		reasoning := strings.TrimSpace(msg.ReasoningContent)
		if reasoning == "" {
			reasoning = strings.TrimSpace(reasoningBuf.String())
		}
		// 回放给模型时不带思考链，避免污染下一轮上下文
		msg.ReasoningContent = ""
		if len(msg.ToolCalls) == 0 {
			content := msg.Content
			if content == "" {
				content = assistantBuf.String()
			}
			finalSnippet = content
			msgID, ok := s.appendBuiltinAssistant(sessionID, content, reasoning, nil, gen, false)
			if !ok {
				return
			}
			emit(BuiltinAIChatEvent{Type: "done", Content: content, Reasoning: reasoning, MessageID: msgID})
			return
		}
		for i := range msg.ToolCalls {
			if strings.TrimSpace(msg.ToolCalls[i].ID) == "" {
				msg.ToolCalls[i].ID = "call_" + uuid.NewString()
			}
			if msg.ToolCalls[i].Type == "" {
				msg.ToolCalls[i].Type = "function"
			}
		}
		// 先落助手（含 tool_calls，供下一轮回放）
		summary := msg.Content
		if summary == "" {
			summary = "正在调用工具…"
		}
		if _, ok := s.appendBuiltinAssistant(sessionID, summary, reasoning, msg.ToolCalls, gen, false); !ok {
			return
		}
		messages = append(messages, msg)
		for _, tc := range msg.ToolCalls {
			if !stillCurrent() || ctx.Err() != nil {
				return
			}
			name := tc.Function.Name
			args := tc.Function.Arguments
			argsPreview := clip(strings.TrimSpace(args), 800)
			toolsUsed = append(toolsUsed, name)
			emit(BuiltinAIChatEvent{
				Type: "tool", Tool: name, ToolCallID: tc.ID,
				ToolArgs: argsPreview, Content: "调用中",
			})
			toolCtx := context.WithValue(ctx, ctxKeyBuiltinSession{}, sessionID)
			toolCtx = context.WithValue(toolCtx, ctxKeyBuiltinGen{}, gen)
			var approvalID string
			toolCtx = context.WithValue(toolCtx, ctxKeyBuiltinApprovalSink{}, &approvalID)
			result, terr := s.callBuiltinTool(toolCtx, name, args)
			if terr != nil {
				result = terr.Error()
			}
			msgID, ok := s.appendBuiltinTool(sessionID, name, tc.ID, result, argsPreview, approvalID, gen)
			if !ok {
				return
			}
			emit(BuiltinAIChatEvent{
				Type: "tool", Tool: name, ToolCallID: tc.ID, ToolArgs: argsPreview,
				ApprovalID: approvalID, MessageID: msgID, Content: clip(result, 2000),
			})
			messages = append(messages, oaiMessage{
				Role:       "tool",
				Content:    result,
				ToolCallID: tc.ID,
				Name:       name,
			})
		}
		assistantBuf.Reset()
		reasoningBuf.Reset()
	}
	// 工具轮次用尽：暂停让人选择「继续」保留上下文，而非只能截断重试
	finalDecision = "denied"
	finalReason = "达到工具轮次上限"
	pauseMsg := fmt.Sprintf("工具轮次已用尽（上限 %d）。可点「继续」在现有上下文上再跑，或点「重试」从头再来；也可在模型设置提高上限。", st.MaxRounds)
	s.setBuiltinPaused(sessionID, pauseMsg, gen)
	emit(BuiltinAIChatEvent{Type: "paused", Error: pauseMsg, Content: pauseMsg})
}

func (s *Service) builtinAISkillsHint() string {
	if s.knowledge == nil {
		return ""
	}
	cat := s.knowledge.ListSkillsCatalog()
	if len(cat) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("可用技能短目录（循序披露：先 evaluate_skills，再 get_skill(outline/full)，禁止一次拉多份全文）：\n")
	limit := len(cat)
	if limit > 24 {
		limit = 24
	}
	for i := 0; i < limit; i++ {
		name, _ := cat[i]["name"].(string)
		desc, _ := cat[i]["description"].(string)
		if name == "" {
			continue
		}
		b.WriteString("- ")
		b.WriteString(name)
		if desc != "" {
			b.WriteString("：")
			b.WriteString(desc)
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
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
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	if s.builtinAI.gens[sessionID] != gen {
		return "", false
	}
	sess := s.builtinAI.sessions[sessionID]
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
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	if s.builtinAI.gens[sessionID] != gen {
		return "", false
	}
	sess := s.builtinAI.sessions[sessionID]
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
		def := oaiToolDef{Type: "function"}
		def.Function.Name = e.Name
		def.Function.Description = e.Title + " — " + e.Description
		def.Function.Parameters = map[string]any{
			"type":                 "object",
			"additionalProperties": true,
		}
		out = append(out, def)
	}
	return out
}

func (s *Service) setBuiltinPaused(sessionID, msg string, gen uint64) {
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	if s.builtinAI.gens[sessionID] != gen {
		return
	}
	sess := s.builtinAI.sessions[sessionID]
	if sess == nil {
		return
	}
	sess.LastError = strings.TrimSpace(msg)
	sess.Messages = append(sess.Messages, newPausedChatMsg(msg))
	s.persistBuiltinAISessionsLocked()
}

func (s *Service) callBuiltinTool(ctx context.Context, name, argsJSON string) (string, error) {
	if s.mcp == nil {
		return "", fmt.Errorf("MCP 服务未就绪")
	}
	var args any
	if strings.TrimSpace(argsJSON) == "" {
		args = map[string]any{}
	} else if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		args = map[string]any{}
	}
	// 审批/审计来源标明「内置 AI」（不走 HTTP Token）
	ctx = context.WithValue(ctx, ctxKeySource{}, "内置 AI")
	serverT, clientT := mcpsdk.NewInMemoryTransports()
	go func() { _, _ = s.mcp.Connect(ctx, serverT, nil) }()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "t-nexus-builtin-ai", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientT, nil)
	if err != nil {
		return "", fmt.Errorf("连接本机工具面失败: %w", err)
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(res)
	text := string(raw)
	if res != nil && len(res.Content) > 0 {
		parts := make([]string, 0, len(res.Content))
		for _, c := range res.Content {
			if c == nil {
				continue
			}
			if t, ok := c.(*mcpsdk.TextContent); ok {
				parts = append(parts, t.Text)
			}
		}
		if len(parts) > 0 {
			text = strings.Join(parts, "\n")
		}
	}
	if res != nil && res.IsError {
		return text, fmt.Errorf("%s", text)
	}
	return text, nil
}
