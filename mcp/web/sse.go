package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
)

// SSEHub 远程审核浏览器 SSE 扇出
type SSEHub struct {
	mu      sync.Mutex
	nextID  atomic.Uint64
	clients map[uint64]chan SSEEvent
}

// SSEEvent 一条推送
type SSEEvent struct {
	Name string
	Data any
}

// NewSSEHub 新建扇出中心
func NewSSEHub() *SSEHub {
	return &SSEHub{clients: map[uint64]chan SSEEvent{}}
}

// Subscribe 订阅
func (h *SSEHub) Subscribe() (uint64, <-chan SSEEvent) {
	id := h.nextID.Add(1)
	ch := make(chan SSEEvent, 16)
	h.mu.Lock()
	h.clients[id] = ch
	h.mu.Unlock()
	return id, ch
}

// Unsubscribe 取消订阅
func (h *SSEHub) Unsubscribe(id uint64) {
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

// Publish 向所有订阅端推送；缓冲满则丢弃该客户端的该条
func (h *SSEHub) Publish(name string, data any) {
	if h == nil || name == "" {
		return
	}
	switch name {
	case "approval:queued", "approval:resolved", "pipeline:gate", "pipeline:finished", "vault:status":
	default:
		return
	}
	ev := SSEEvent{Name: name, Data: data}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.clients {
		select {
		case ch <- ev:
		default:
		}
	}
}

// ClientCount 当前连接数
func (h *SSEHub) ClientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// WriteSSE 写一条 SSE 帧
func WriteSSE(w http.ResponseWriter, flusher http.Flusher, event string, data any) error {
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
