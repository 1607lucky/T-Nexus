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
	timeout   time.Duration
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

func (h *ApprovalHub) Resolve(id string, allow bool, reason string) error {
	h.mu.Lock()
	p, ok := h.pending[id]
	if !ok {
		h.mu.Unlock()
		return fmt.Errorf("审批项不存在或已结束")
	}
	delete(h.pending, id)
	emit := h.emit
	h.mu.Unlock()
	select {
	case p.ch <- approvalDecision{allow: allow, rejectReason: reason}:
	default:
	}
	if emit != nil {
		dec := "denied"
		if allow {
			dec = "approved"
		}
		emit("approval:resolved", map[string]any{"id": id, "decision": dec})
	}
	return nil
}

func (h *ApprovalHub) Request(ctx context.Context, tool, server, preview, paramsJSON, source, reason string, isDanger bool) (bool, string, error) {
	h.mu.Lock()
	timeout := h.timeout
	id := "ap_" + uuid.NewString()[:8]
	now := time.Now()
	expires := now.Add(timeout)
	intent := intentFromJSON(paramsJSON)
	item := ApprovalItem{
		ID:         id,
		Tool:       tool,
		ToolDesc:   toolDescription(tool),
		Server:     server,
		Preview:    preview,
		Summary:    clip(preview, 200),
		Intent:     intent,
		ParamsJSON: clip(paramsJSON, 4000),
		Source:     source,
		Reason:     reason,
		CreatedAt:  now.Format(time.RFC3339),
		ExpiresAt:  expires.Format(time.RFC3339),
		IsDanger:   isDanger,
	}
	p := &pendingApproval{item: item, expiresAt: expires, ch: make(chan approvalDecision, 1)}
	h.pending[id] = p
	emit := h.emit
	onTimeout := h.onTimeout
	h.mu.Unlock()

	if emit != nil {
		b, _ := json.Marshal(item)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		emit("approval:queued", m)
		emit("mcp:approval", m)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
		return false, "", wrapErr("[cancelled]", "审批已取消")
	case <-timer.C:
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
		if onTimeout != nil {
			onTimeout(item)
		}
		return false, "", wrapErr("[denied]", "审批超时，已自动拒绝")
	case d := <-p.ch:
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
