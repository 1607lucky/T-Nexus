package approve

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	"github.com/google/uuid"
)

type pending struct {
	item      Item
	expiresAt time.Time
	ch        chan Decision
}

// Hub 审批队列
type Hub struct {
	mu        sync.Mutex
	pending   map[string]*pending
	emit      func(event string, data any)
	onTimeout func(Item)
	onPending func(ctx context.Context, item Item)
	onQueued  func(item Item)
	timeout   time.Duration
	forward   Forwarder
	toolDesc  func(name string) string
}

// NewHub 新建（默认超时 5 分钟）
func NewHub() *Hub {
	return &Hub{pending: map[string]*pending{}, timeout: 5 * time.Minute}
}

// SetToolDesc 工具说明（来自 mcp 工具目录）
func (h *Hub) SetToolDesc(fn func(name string) string) {
	h.mu.Lock()
	h.toolDesc = fn
	h.mu.Unlock()
}

// SetEmitter 事件广播
func (h *Hub) SetEmitter(fn func(event string, data any)) {
	h.mu.Lock()
	h.emit = fn
	h.mu.Unlock()
}

// SetTimeout 审批超时
func (h *Hub) SetTimeout(d time.Duration) {
	h.mu.Lock()
	if d > 0 {
		h.timeout = d
	}
	h.mu.Unlock()
}

// SetTimeoutHandler 超时回调
func (h *Hub) SetTimeoutHandler(fn func(Item)) {
	h.mu.Lock()
	h.onTimeout = fn
	h.mu.Unlock()
}

// SetPendingHandler 入队回调（含 Request ctx）
func (h *Hub) SetPendingHandler(fn func(ctx context.Context, item Item)) {
	h.mu.Lock()
	h.onPending = fn
	h.mu.Unlock()
}

// SetQueuedHandler 入队通知（Webhook 等）
func (h *Hub) SetQueuedHandler(fn func(item Item)) {
	h.mu.Lock()
	h.onQueued = fn
	h.mu.Unlock()
}

// SetForwarder 侧车转发桌面
func (h *Hub) SetForwarder(fn Forwarder) {
	h.mu.Lock()
	h.forward = fn
	h.mu.Unlock()
}

// List 待批列表
func (h *Hub) List() []Item {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Item, 0, len(h.pending))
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

func (h *Hub) emitResolved(id, decision, source string) {
	h.mu.Lock()
	emit := h.emit
	h.mu.Unlock()
	if emit != nil {
		emit("approval:resolved", map[string]any{
			"id": id, "decision": decision, "source": source,
		})
	}
}

// Resolve 人工放行/拒绝
func (h *Hub) Resolve(id string, allow bool, reason string) error {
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
	case p.ch <- Decision{Allow: allow, RejectReason: reason}:
	default:
	}
	dec := "denied"
	if allow {
		dec = "approved"
	}
	h.emitResolved(id, dec, source)
	return nil
}

// Enqueue 入队并返回 id 与决策通道
func (h *Hub) Enqueue(req Request) (string, <-chan Decision) {
	h.mu.Lock()
	timeout := h.timeout
	desc := ""
	if h.toolDesc != nil {
		desc = h.toolDesc(req.Tool)
	}
	id := "ap_" + uuid.NewString()[:8]
	now := time.Now()
	expires := now.Add(timeout)
	item := Item{
		ID: id, Tool: req.Tool, ToolDesc: desc, Server: req.Server,
		Preview: req.Preview, Summary: storekit.Clip(req.Preview, 200),
		Intent: IntentFromJSON(req.ParamsJSON), ParamsJSON: storekit.Clip(req.ParamsJSON, 4000),
		Source: req.Source, Reason: req.Reason,
		CreatedAt: now.Format(time.RFC3339), ExpiresAt: expires.Format(time.RFC3339),
		IsDanger: req.IsDanger, Pipeline: req.Pipeline,
	}
	p := &pending{item: item, expiresAt: expires, ch: make(chan Decision, 1)}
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

// PendingItem 取一条待批
func (h *Hub) PendingItem(id string) (Item, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, ok := h.pending[id]
	if !ok {
		return Item{}, false
	}
	return p.item, true
}

// Request 阻塞等待审批（或侧车转发）
func (h *Hub) Request(ctx context.Context, tool, server, preview, paramsJSON, source, reason string, isDanger bool, pipePreview any) (bool, string, error) {
	req := Request{
		Tool: tool, Server: server, Preview: preview, ParamsJSON: paramsJSON,
		Source: source, Reason: reason, IsDanger: isDanger, Pipeline: pipePreview,
	}
	h.mu.Lock()
	fwd := h.forward
	h.mu.Unlock()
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
			return false, why, storekit.WrapErr("[denied]", why)
		}
		return true, reason + " → 人工已批准", nil
	}

	id, ch := h.Enqueue(req)
	h.mu.Lock()
	timeout := h.timeout
	onTimeout := h.onTimeout
	onPending := h.onPending
	item := Item{}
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
		return false, "", storekit.WrapErr("[cancelled]", "审批已取消")
	case <-timer.C:
		h.mu.Lock()
		_, existed := h.pending[id]
		delete(h.pending, id)
		h.mu.Unlock()
		if !existed {
			return false, "", storekit.WrapErr("[denied]", "审批已结束")
		}
		if onTimeout != nil {
			onTimeout(item)
		}
		h.emitResolved(id, "expired", item.Source)
		return false, "", storekit.WrapErr("[denied]", "审批超时，已自动拒绝")
	case d := <-ch:
		if !d.Allow {
			why := "用户拒绝了该操作"
			if d.RejectReason != "" {
				why = why + ": " + d.RejectReason
			}
			return false, why, storekit.WrapErr("[denied]", why)
		}
		return true, reason + " → 人工已批准", nil
	}
}

// ResolveBatch 批量决议
func ResolveBatch(h *Hub, ids []string, allow bool, reason string) BatchResult {
	var out BatchResult
	if h == nil {
		return out
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if err := h.Resolve(id, allow, reason); err != nil {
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
