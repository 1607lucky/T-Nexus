package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"TNexus/crypto"
)

// webSSEHub 远程审核浏览器 SSE 扇出（审批/卡点等桌面事件同步到手机）
type webSSEHub struct {
	mu      sync.Mutex
	nextID  atomic.Uint64
	clients map[uint64]chan webSSEEvent
}

type webSSEEvent struct {
	Name string
	Data any
}

func newWebSSEHub() *webSSEHub {
	return &webSSEHub{clients: map[uint64]chan webSSEEvent{}}
}

func (h *webSSEHub) Subscribe() (uint64, <-chan webSSEEvent) {
	id := h.nextID.Add(1)
	ch := make(chan webSSEEvent, 16)
	h.mu.Lock()
	h.clients[id] = ch
	h.mu.Unlock()
	return id, ch
}

func (h *webSSEHub) Unsubscribe(id uint64) {
	h.mu.Lock()
	ch, ok := h.clients[id]
	if ok {
		delete(h.clients, id)
	}
	h.mu.Unlock()
	if ok {
		close(ch)
	}
}

// Publish 向所有订阅端推送；缓冲满则丢弃该客户端的该条（避免拖垮写入）
func (h *webSSEHub) Publish(name string, data any) {
	if h == nil || name == "" {
		return
	}
	// 只转发审核相关事件，避免把审计洪流打到手机
	switch name {
	case "approval:queued", "approval:resolved", "pipeline:gate", "pipeline:finished", "vault:status":
	default:
		return
	}
	ev := webSSEEvent{Name: name, Data: data}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.clients {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (h *webSSEHub) ClientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		payload = []byte(`{}`)
	}
	if event != "" {
		if _, err := fmt.Fprintf(w, "event: %s\n", event); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func (s *Service) handleWebEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeWebErr(w, http.StatusInternalServerError, "当前连接不支持实时推送")
		return
	}
	s.ensureWebConsole()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_ = writeSSE(w, flusher, "hello", map[string]any{
		"ok": true, "at": time.Now().Format(time.RFC3339),
	})
	id, ch := s.webSSE.Subscribe()
	defer s.webSSE.Unsubscribe(id)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := writeSSE(w, flusher, "ping", map[string]any{
				"at":          time.Now().Format(time.RFC3339),
				"vaultLocked": crypto.IsLocked(),
			}); err != nil {
				return
			}
		case ev, open := <-ch:
			if !open {
				return
			}
			if err := writeSSE(w, flusher, ev.Name, ev.Data); err != nil {
				return
			}
		}
	}
}
