package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ApprovalAIReviewEvent 审批「问问 AI」流式事件
type ApprovalAIReviewEvent struct {
	ApprovalID string `json:"approvalId"`
	Type       string `json:"type"` // delta | done | error | cancelled
	Content    string `json:"content,omitempty"`
	Error      string `json:"error,omitempty"`
}

func approvalAIReviewSystemPrompt() string {
	return `你是运维审批助手：只帮人快速扫风险，不能代替放行/拒绝。

【硬性篇幅】全文尽量 ≤180 汉字（含标点）；绝不写长文、开场白、复述命令原文、科普解释。
【只报异常】无问题的维度一律省略，禁止「暂无风险」「看起来正常」等凑字。
【输出格式】严格按下面 3 段，缺段可整段删除；每条一行短句：

**建议**：倾向放行 / 倾向拒绝 / 先补充信息 · 置信度高/中/低 · 一句话理由
**要点**：（最多 4 条，短横线列表）只写真正相关项：破坏面、敏感数据、intent 是否一致、提权/横向、环境误伤、危险模式、回滚难度、策略绕过迹象
**核对**：（最多 3 条）人还要确认的具体点；若建议拒绝可多写一条更安全的改法

约束：只依据材料；不确定写「材料不足」；不复述密钥明文；不写攻击步骤。`
}

func (s *Service) emitApprovalAI(ev ApprovalAIReviewEvent) {
	if s != nil && s.emit != nil {
		s.emit("approval-ai:event", ev)
	}
}

func (s *Service) buildApprovalAIUserPrompt(item ApprovalItem, recent []AuditEntry) string {
	var b strings.Builder
	b.WriteString("请审核以下待审批操作：\n\n")
	fmt.Fprintf(&b, "- 工具：%s\n", item.Tool)
	if d := strings.TrimSpace(item.ToolDesc); d != "" {
		fmt.Fprintf(&b, "- 工具说明：%s\n", d)
	}
	fmt.Fprintf(&b, "- 目标：%s\n", emptyDash(item.Server))
	fmt.Fprintf(&b, "- 来源：%s\n", emptyDash(item.Source))
	fmt.Fprintf(&b, "- 策略标记高风险：%v\n", item.IsDanger)
	fmt.Fprintf(&b, "- intent：%s\n", emptyDash(item.Intent))
	if r := strings.TrimSpace(item.Reason); r != "" {
		fmt.Fprintf(&b, "- 进入审批原因：%s\n", r)
	}
	if sum := strings.TrimSpace(item.Summary); sum != "" {
		fmt.Fprintf(&b, "- 摘要：%s\n", sum)
	}
	b.WriteString("\n## 命令 / SQL / 内容预览\n```\n")
	b.WriteString(clip(strings.TrimSpace(item.Preview), 12000))
	b.WriteString("\n```\n")
	if strings.TrimSpace(item.ParamsJSON) != "" {
		b.WriteString("\n## 参数（已脱敏）\n```json\n")
		b.WriteString(clip(item.ParamsJSON, 8000))
		b.WriteString("\n```\n")
	}
	if item.Pipeline != nil {
		if raw, err := json.MarshalIndent(item.Pipeline, "", "  "); err == nil {
			b.WriteString("\n## 流水线预览\n```json\n")
			b.WriteString(clip(string(raw), 10000))
			b.WriteString("\n```\n")
		}
	}
	if len(recent) > 0 {
		b.WriteString("\n## 该目标最近审计（供对照，勿当作本次已执行）\n")
		limit := len(recent)
		if limit > 8 {
			limit = 8
		}
		for i := 0; i < limit; i++ {
			r := recent[i]
			fmt.Fprintf(&b, "- %s | %s | %s | %s\n", r.Time, r.Tool, r.Decision, clip(r.Reason, 120))
		}
	}
	b.WriteString("\n请按系统格式输出极简审核意见（短、只写异常、便于人工扫读）。")
	return b.String()
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// CancelApprovalAIReview 取消进行中的审批 AI 分析
func (s *Service) CancelApprovalAIReview(approvalID string) {
	if s == nil || strings.TrimSpace(approvalID) == "" {
		return
	}
	s.ensureBuiltinAIRuntime()
	s.builtinAI.mu.Lock()
	cancel := s.builtinAI.reviewCancels[approvalID]
	delete(s.builtinAI.reviewCancels, approvalID)
	delete(s.builtinAI.reviewGens, approvalID)
	s.builtinAI.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// StartApprovalAIReview 异步用内置模型审核一条待审批（无工具调用）
func (s *Service) StartApprovalAIReview(approvalID string) error {
	if s == nil {
		return wrapErr("[denied]", "服务未初始化")
	}
	approvalID = strings.TrimSpace(approvalID)
	if approvalID == "" {
		return wrapErr("[denied]", "缺少审批 ID")
	}
	st := loadBuiltinAISettings()
	if !st.Enabled {
		return wrapErr("[denied]", "内置 AI 未启用，请先在「内置 AI · 模型设置」开启")
	}
	key, err := s.builtinAIAPIKey()
	if err != nil {
		return err
	}
	item, ok := s.approvals.PendingItem(approvalID)
	if !ok {
		return wrapErr("[notfound]", "审批项不存在或已结束")
	}
	if err := s.checkBuiltinAIChatQuota(st); err != nil {
		return err
	}

	s.ensureBuiltinAIRuntime()
	s.CancelApprovalAIReview(approvalID)

	timeout := 90 * time.Second
	if st.RoundTimeoutSecs > 0 {
		timeout = time.Duration(st.RoundTimeoutSecs) * time.Second
		if timeout > 3*time.Minute {
			timeout = 3 * time.Minute
		}
		if timeout < 30*time.Second {
			timeout = 30 * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.builtinAI.mu.Lock()
	s.builtinAI.nextGen++
	gen := s.builtinAI.nextGen
	s.builtinAI.reviewGens[approvalID] = gen
	s.builtinAI.reviewCancels[approvalID] = cancel
	s.builtinAI.mu.Unlock()

	recent := s.ApprovalContext(item.Server, 8)
	userPrompt := s.buildApprovalAIUserPrompt(item, recent)

	go func() {
		defer func() {
			s.ensureBuiltinAIRuntime()
			s.builtinAI.mu.Lock()
			if s.builtinAI.reviewGens[approvalID] == gen {
				delete(s.builtinAI.reviewCancels, approvalID)
				delete(s.builtinAI.reviewGens, approvalID)
			}
			s.builtinAI.mu.Unlock()
			cancel()
		}()

		stillMine := func() bool {
			s.builtinAI.mu.Lock()
			ok := s.builtinAI.reviewGens[approvalID] == gen
			s.builtinAI.mu.Unlock()
			return ok
		}
		emit := func(ev ApprovalAIReviewEvent) {
			if !stillMine() {
				return
			}
			ev.ApprovalID = approvalID
			s.emitApprovalAI(ev)
		}

		req := oaiChatRequest{
			Model: st.Model,
			Messages: []oaiMessage{
				{Role: "system", Content: approvalAIReviewSystemPrompt()},
				{Role: "user", Content: userPrompt},
			},
		}
		var buf strings.Builder
		start := time.Now()
		msg, err := s.openaiStreamChat(ctx, key, req, oaiStreamCallbacks{
			OnContent: func(delta string) {
				buf.WriteString(delta)
				emit(ApprovalAIReviewEvent{Type: "delta", Content: delta})
			},
		})
		if err != nil {
			if ctx.Err() != nil {
				typ := "cancelled"
				errMsg := "已停止"
				if ctx.Err() == context.DeadlineExceeded {
					typ = "error"
					errMsg = "分析超时"
				}
				emit(ApprovalAIReviewEvent{Type: typ, Error: errMsg})
				s.auditApprovalAIReview(item, st, typ, errMsg, buf.String(), time.Since(start).Milliseconds())
				return
			}
			emit(ApprovalAIReviewEvent{Type: "error", Error: err.Error()})
			s.auditApprovalAIReview(item, st, "error", err.Error(), buf.String(), time.Since(start).Milliseconds())
			return
		}
		content := strings.TrimSpace(msg.Content)
		if content == "" {
			content = strings.TrimSpace(buf.String())
		}
		if content == "" {
			emit(ApprovalAIReviewEvent{Type: "error", Error: "模型未返回有效内容"})
			s.auditApprovalAIReview(item, st, "error", "empty", "", time.Since(start).Milliseconds())
			return
		}
		emit(ApprovalAIReviewEvent{Type: "done", Content: content})
		s.auditApprovalAIReview(item, st, "ok", "", content, time.Since(start).Milliseconds())
	}()
	return nil
}

func (s *Service) auditApprovalAIReview(item ApprovalItem, st BuiltinAISettings, decision, reason, snippet string, ms int64) {
	if s == nil || s.audit == nil {
		return
	}
	host := builtinAIHost(st.BaseURL)
	params, _ := json.Marshal(map[string]any{
		"model":      st.Model,
		"host":       host,
		"approvalId": item.ID,
		"tool":       item.Tool,
		"server":     item.Server,
	})
	s.audit.Append(AuditEntry{
		Source:   "内置 AI",
		Caller:   host,
		Tool:     "builtin_ai.approval_review",
		Server:   item.Server,
		Params:   clip(string(params), 2000),
		Result:   clip(snippet, 2000),
		Decision: decision,
		Reason:   clip(reason, 500),
		Ms:       ms,
	})
}
