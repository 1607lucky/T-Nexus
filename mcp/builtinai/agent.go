package builtinai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"TNexus/mcp/storekit"
)

// AgentHost 流式对话轮次依赖的运行时能力（由 mcp.Service 实现）
type AgentHost interface {
	StillCurrent(sessionID string, gen uint64) bool
	Emit(ev ChatEvent)
	SkillsHint() string
	ToolDefs(allowMutating bool) []ToolDef
	StreamChat(ctx context.Context, apiKey string, req ChatRequest, cb StreamCallbacks) (Message, error)
	AppendAssistant(sessionID, content, reasoning string, toolCalls []ToolCall, gen uint64, interrupted bool) (id string, ok bool)
	AppendTool(sessionID, tool, toolCallID, content, toolArgs, approvalID string, gen uint64) (id string, ok bool)
	AppendPartialOnCancel(sessionID, content, reasoning string, gen uint64)
	SetLastError(sessionID, msg string, gen uint64)
	SetPaused(sessionID, msg string, gen uint64)
	CallTool(ctx context.Context, sessionID string, gen uint64, name, argsJSON string) (result, approvalID string, err error)
	FinishTurn(sessionID string, gen uint64) // 清 running / cancel / gen
	AuditChat(sessionID string, st Settings, tools []string, decision, reason, snippet string, ms int64)
	SessionHistory(sessionID string) []Message
	DefaultSystemPrompt() string
}

// UsageHost 可选接口：累计会话 Token 用量
type UsageHost interface {
	AddSessionUsage(sessionID string, u TokenUsage, gen uint64)
}

// RunChat 流式多轮：模型 → 工具 → 再模型；工具轮次用尽则暂停
func RunChat(ctx context.Context, host AgentHost, sessionID, apiKey string, st Settings, gen uint64) {
	start := time.Now()
	toolsUsed := make([]string, 0, 8)
	finalDecision := "auto"
	finalReason := ""
	finalSnippet := ""
	defer func() {
		host.FinishTurn(sessionID, gen)
		host.AuditChat(sessionID, st, toolsUsed, finalDecision, finalReason, finalSnippet, time.Since(start).Milliseconds())
	}()
	emit := func(ev ChatEvent) {
		if !host.StillCurrent(sessionID, gen) {
			return
		}
		ev.SessionID = sessionID
		ev.Gen = gen
		host.Emit(ev)
	}

	sys := strings.TrimSpace(st.SystemPrompt)
	if sys == "" {
		sys = host.DefaultSystemPrompt()
	}
	if st.AllowTools {
		sys = WithSkillsHint(sys, host.SkillsHint())
	}
	hist := host.SessionHistory(sessionID)
	messages := make([]Message, 0, 1+len(hist))
	messages = append(messages, Message{Role: "system", Content: sys})
	messages = append(messages, hist...)

	tools := []ToolDef{}
	if st.AllowTools {
		tools = host.ToolDefs(st.AllowMutating)
	}

	assistantBuf := strings.Builder{}
	reasoningBuf := strings.Builder{}
	flushPartial := func() {
		host.AppendPartialOnCancel(sessionID, assistantBuf.String(), reasoningBuf.String(), gen)
	}
	for round := 0; round < st.MaxRounds; round++ {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				msg := fmt.Sprintf("总耗时超时（%d 秒）", st.TotalTimeoutSecs)
				finalDecision = "timeout"
				finalReason = msg
				flushPartial()
				host.SetLastError(sessionID, msg, gen)
				emit(ChatEvent{Type: "error", Error: msg, Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
			} else {
				finalDecision = "cancelled"
				finalReason = "已停止"
				flushPartial()
				emit(ChatEvent{Type: "cancelled", Error: "已停止", Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
			}
			return
		}
		req := ChatRequest{Model: st.Model, Messages: messages, Tools: tools}
		roundCtx := ctx
		var roundCancel context.CancelFunc
		if st.RoundTimeoutSecs > 0 {
			roundCtx, roundCancel = context.WithTimeout(ctx, time.Duration(st.RoundTimeoutSecs)*time.Second)
		}
		msg, err := host.StreamChat(roundCtx, apiKey, req, StreamCallbacks{
			OnContent: func(delta string) {
				assistantBuf.WriteString(delta)
				emit(ChatEvent{Type: "delta", Content: delta})
			},
			OnReasoning: func(delta string) {
				reasoningBuf.WriteString(delta)
				emit(ChatEvent{Type: "reasoning", Reasoning: delta})
			},
			OnUsage: func(u TokenUsage) {
				if uh, ok := host.(UsageHost); ok {
					uh.AddSessionUsage(sessionID, u, gen)
				}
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
				emit(ChatEvent{Type: "cancelled", Error: "已停止", Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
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
			host.SetLastError(sessionID, errMsg, gen)
			emit(ChatEvent{Type: "error", Error: errMsg, Content: assistantBuf.String(), Reasoning: reasoningBuf.String()})
			return
		}
		reasoning := strings.TrimSpace(msg.ReasoningContent)
		if reasoning == "" {
			reasoning = strings.TrimSpace(reasoningBuf.String())
		}
		msg.ReasoningContent = ""
		if len(msg.ToolCalls) == 0 {
			content := msg.Content
			if content == "" {
				content = assistantBuf.String()
			}
			finalSnippet = content
			msgID, ok := host.AppendAssistant(sessionID, content, reasoning, nil, gen, false)
			if !ok {
				return
			}
			emit(ChatEvent{Type: "done", Content: content, Reasoning: reasoning, MessageID: msgID})
			return
		}
		EnsureToolCallIDs(msg.ToolCalls)
		summary := msg.Content
		if summary == "" {
			summary = "正在调用工具…"
		}
		if _, ok := host.AppendAssistant(sessionID, summary, reasoning, msg.ToolCalls, gen, false); !ok {
			return
		}
		messages = append(messages, msg)
		for _, tc := range msg.ToolCalls {
			if !host.StillCurrent(sessionID, gen) || ctx.Err() != nil {
				return
			}
			name := tc.Function.Name
			args := tc.Function.Arguments
			argsPreview := storekit.Clip(strings.TrimSpace(args), 800)
			toolsUsed = append(toolsUsed, name)
			emit(ChatEvent{
				Type: "tool", Tool: name, ToolCallID: tc.ID,
				ToolArgs: argsPreview, Content: "调用中",
			})
			result, approvalID, terr := host.CallTool(ctx, sessionID, gen, name, args)
			if terr != nil {
				result = terr.Error()
			}
			msgID, ok := host.AppendTool(sessionID, name, tc.ID, result, argsPreview, approvalID, gen)
			if !ok {
				return
			}
			emit(ChatEvent{
				Type: "tool", Tool: name, ToolCallID: tc.ID, ToolArgs: argsPreview,
				ApprovalID: approvalID, MessageID: msgID, Content: storekit.Clip(result, 2000),
			})
			messages = append(messages, Message{
				Role: "tool", Content: result, ToolCallID: tc.ID, Name: name,
			})
		}
		assistantBuf.Reset()
		reasoningBuf.Reset()
	}
	finalDecision = "denied"
	finalReason = "达到工具轮次上限"
	pauseMsg := PauseRoundsMessage(st.MaxRounds)
	host.SetPaused(sessionID, pauseMsg, gen)
	emit(ChatEvent{Type: "paused", Error: pauseMsg, Content: pauseMsg})
}
