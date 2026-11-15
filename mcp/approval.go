package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ApprovalItem 待审批操作
type ApprovalItem struct {
	ID            string `json:"id"`
	Tool          string `json:"tool"`
	ToolDesc      string `json:"toolDesc,omitempty"`
	Server        string `json:"server"`
	Preview       string `json:"preview"`
	Summary       string `json:"summary"`
	Intent        string `json:"intent,omitempty"`
	ParamsJSON    string `json:"paramsJson,omitempty"`
	Source        string `json:"source"`
	Reason        string `json:"reason,omitempty"`
	CreatedAt     string `json:"createdAt"`
	ExpiresAt     string `json:"expiresAt"`
	RemainingSecs int    `json:"remainingSecs"`
	IsDanger      bool   `json:"isDanger"`
	// Pipeline 为流水线类工具的可视化预览（新建/更新/删除/运行），其他工具为空
	Pipeline *PipelineApprovalPreview `json:"pipeline,omitempty"`
}

type approvalDecision struct {
	allow        bool
	rejectReason string
}

type pendingApproval struct {
	item      ApprovalItem
	expiresAt time.Time
	ch        chan approvalDecision
}

type ApprovalHub struct {
	mu        sync.Mutex
	pending   map[string]*pendingApproval
	emit      func(event string, data any)
	onTimeout func(ApprovalItem)
	// onPending 入队后回调（内置 AI 用来推「等待审批」；带上 Request 的 ctx）
	onPending func(ctx context.Context, item ApprovalItem)
	// onQueued 任意入队后回调（远程审核 Webhook 等；不依赖 Request ctx）
	onQueued func(item ApprovalItem)
	timeout  time.Duration
	// forward 非空时把审批转交桌面应用（stdio 侧车用）
	forward ApprovalForwarder
}

func newApprovalHub() *ApprovalHub {
	return &ApprovalHub{pending: map[string]*pendingApproval{}, timeout: 5 * time.Minute}
}

func (h *ApprovalHub) SetEmitter(fn func(event string, data any)) {
	h.mu.Lock()
	h.emit = fn
	h.mu.Unlock()
}

func (h *ApprovalHub) SetTimeout(d time.Duration) {
	h.mu.Lock()
	if d > 0 {
		h.timeout = d
	}
	h.mu.Unlock()
}

func (h *ApprovalHub) SetTimeoutHandler(fn func(ApprovalItem)) {
	h.mu.Lock()
	h.onTimeout = fn
	h.mu.Unlock()
}

// SetPendingHandler 审批入队回调
func (h *ApprovalHub) SetPendingHandler(fn func(ctx context.Context, item ApprovalItem)) {
	h.mu.Lock()
	h.onPending = fn
	h.mu.Unlock()
}

// SetQueuedHandler 任意审批入队后的通知回调（Webhook 等）
func (h *ApprovalHub) SetQueuedHandler(fn func(item ApprovalItem)) {
	h.mu.Lock()
	h.onQueued = fn
	h.mu.Unlock()
}

func (h *ApprovalHub) List() []ApprovalItem {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]ApprovalItem, 0, len(h.pending))
	now := time.Now()
	for _, p := range h.pending {
		item := p.item
		item.ExpiresAt = p.expiresAt.Format(time.RFC3339)
		sec := int(p.expiresAt.Sub(now).Seconds())
		if sec < 0 {
			sec = 0
		}
		item.RemainingSecs = sec
		out = append(out, item)
	}
	return out
}

// emitResolved 广播审批结束。超时/取消也要发：否则界面只能靠轮询才知道条目已失效。
// source 用于前端判断是否从内置 AI 跳回会话。
func (h *ApprovalHub) emitResolved(id, decision, source string) {
	h.mu.Lock()
	emit := h.emit
	h.mu.Unlock()
	if emit != nil {
		emit("approval:resolved", map[string]any{
			"id": id, "decision": decision, "source": source,
		})
	}
}

func (h *ApprovalHub) Resolve(id string, allow bool, reason string) error {
	h.mu.Lock()
	p, ok := h.pending[id]
	if !ok {
		h.mu.Unlock()
		return fmt.Errorf("审批项不存在或已结束")
	}
	source := p.item.Source
	delete(h.pending, id)
	h.mu.Unlock()
	select {
	case p.ch <- approvalDecision{allow: allow, rejectReason: reason}:
	default:
	}
	dec := "denied"
	if allow {
		dec = "approved"
	}
	h.emitResolved(id, dec, source)
	return nil
}

// ApprovalRequest 一次待审批操作的完整描述。
// stdio 侧车会把它原样转交给桌面应用，让审批弹窗出现在有 UI 的一端。
type ApprovalRequest struct {
	Tool       string                   `json:"tool"`
	Server     string                   `json:"server"`
	Preview    string                   `json:"preview"`
	ParamsJSON string                   `json:"paramsJson"`
	Source     string                   `json:"source"`
	Reason     string                   `json:"reason"`
	IsDanger   bool                     `json:"isDanger"`
	Pipeline   *PipelineApprovalPreview `json:"pipeline,omitempty"`
}

// ApprovalForwarder 把审批转交给 T-Nexus 桌面应用处理。
// stdio 侧车没有界面，自己排队只会在超时后被自动拒绝，必须由桌面端出审批。
type ApprovalForwarder func(ctx context.Context, req ApprovalRequest) (allow bool, reason string, err error)

// SetForwarder 设置远程审批转发器（仅 stdio 侧车使用；桌面端保持为空，走本地审批队列）
func (h *ApprovalHub) SetForwarder(fn ApprovalForwarder) {
	h.mu.Lock()
	h.forward = fn
	h.mu.Unlock()
}

// Enqueue 入队并立即返回审批 id 与决策通道，由调用方自行等待结果（远程审批用）
func (h *ApprovalHub) Enqueue(req ApprovalRequest) (string, <-chan approvalDecision) {
	h.mu.Lock()
	timeout := h.timeout
	id := "ap_" + uuid.NewString()[:8]
	now := time.Now()
	expires := now.Add(timeout)
	item := ApprovalItem{
		ID:         id,
		Tool:       req.Tool,
		ToolDesc:   toolDescription(req.Tool),
		Server:     req.Server,
		Preview:    req.Preview,
		Summary:    clip(req.Preview, 200),
		Intent:     intentFromJSON(req.ParamsJSON),
		ParamsJSON: clip(req.ParamsJSON, 4000),
		Source:     req.Source,
		Reason:     req.Reason,
		CreatedAt:  now.Format(time.RFC3339),
		ExpiresAt:  expires.Format(time.RFC3339),
		IsDanger:   req.IsDanger,
		Pipeline:   req.Pipeline,
	}
	p := &pendingApproval{item: item, expiresAt: expires, ch: make(chan approvalDecision, 1)}
	h.pending[id] = p
	emit := h.emit
	onQueued := h.onQueued
	h.mu.Unlock()

	if emit != nil {
		b, _ := json.Marshal(item)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		emit("approval:queued", m)
		emit("mcp:approval", m)
	}
	if onQueued != nil {
		onQueued(item)
	}
	return id, p.ch
}

// PendingItem 取一条待审批项（远程审批查询状态用）
func (h *ApprovalHub) PendingItem(id string) (ApprovalItem, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, ok := h.pending[id]
	if !ok {
		return ApprovalItem{}, false
	}
	return p.item, true
}

func (h *ApprovalHub) Request(ctx context.Context, tool, server, preview, paramsJSON, source, reason string, isDanger bool, pipePreview *PipelineApprovalPreview) (bool, string, error) {
	req := ApprovalRequest{
		Tool: tool, Server: server, Preview: preview, ParamsJSON: paramsJSON,
		Source: source, Reason: reason, IsDanger: isDanger, Pipeline: pipePreview,
	}
	h.mu.Lock()
	fwd := h.forward
	h.mu.Unlock()
	// 侧车：交给桌面端审批；桌面端不可达时直接报错，避免空转到超时
	if fwd != nil {
		allow, remoteReason, err := fwd(ctx, req)
		if err != nil {
			return false, "", err
		}
		if !allow {
			why := "用户拒绝了该操作"
			if remoteReason != "" {
				why = why + ": " + remoteReason
			}
			return false, why, wrapErr("[denied]", why)
		}
		return true, reason + " → 人工已批准", nil
	}

	id, ch := h.Enqueue(req)
	h.mu.Lock()
	timeout := h.timeout
	onTimeout := h.onTimeout
	onPending := h.onPending
	item := ApprovalItem{}
	if p, ok := h.pending[id]; ok {
		item = p.item
	}
	h.mu.Unlock()
	if onPending != nil {
		onPending(ctx, item)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		h.mu.Lock()
		_, existed := h.pending[id]
		delete(h.pending, id)
		h.mu.Unlock()
		if existed {
			h.emitResolved(id, "cancelled", item.Source)
		}
		return false, "", wrapErr("[cancelled]", "审批已取消")
	case <-timer.C:
		h.mu.Lock()
		_, existed := h.pending[id]
		delete(h.pending, id)
		h.mu.Unlock()
		if !existed {
			// 已被人工处理：Resolve 已经发过 resolved 事件，这里不重复报
			return false, "", wrapErr("[denied]", "审批已结束")
		}
		if onTimeout != nil {
			onTimeout(item)
		}
		h.emitResolved(id, "expired", item.Source)
		return false, "", wrapErr("[denied]", "审批超时，已自动拒绝")
	case d := <-ch:
		if !d.allow {
			why := "用户拒绝了该操作"
			if d.rejectReason != "" {
				why = why + ": " + d.rejectReason
			}
			return false, why, wrapErr("[denied]", why)
		}
		return true, reason + " → 人工已批准", nil
	}
}

func intentFromParams(params any) string {
	b, err := json.Marshal(params)
	if err != nil {
		return ""
	}
	return intentFromJSON(string(b))
}

func intentFromJSON(paramsJSON string) string {
	paramsJSON = strings.TrimSpace(paramsJSON)
	if paramsJSON == "" {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(paramsJSON), &m); err != nil {
		return ""
	}
	if v, ok := m["intent"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// ApprovalBatchResult 批量审批结果：单项失败（例如已超时、已被其他窗口处理）
// 不影响其余项，调用方据此提示部分成功。
type ApprovalBatchResult struct {
	Resolved int      `json:"resolved"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors,omitempty"`
}

// ResolveApprovalBatch 逐条处理审批，不在第一个错误处中断
func (s *Service) ResolveApprovalBatch(ids []string, allow bool, reason string) ApprovalBatchResult {
	var out ApprovalBatchResult
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if err := s.approvals.Resolve(id, allow, reason); err != nil {
			out.Failed++
			if len(out.Errors) < 5 {
				out.Errors = append(out.Errors, err.Error())
			}
			continue
		}
		out.Resolved++
	}
	return out
}
