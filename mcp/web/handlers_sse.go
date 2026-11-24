package web

import (
	"net/http"
	"time"
)

// EventsHTTPHost SSE 实时事件流依赖
type EventsHTTPHost interface {
	EnsureConsole()
	SubscribeSSE() (id uint64, ch <-chan SSEEvent)
	UnsubscribeSSE(id uint64)
	VaultLocked() bool
}

// HandleEvents GET /api/web/events（SSE）
func HandleEvents(h EventsHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			WriteErr(w, http.StatusInternalServerError, "当前连接不支持实时推送")
			return
		}
		h.EnsureConsole()
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		_ = WriteSSE(w, flusher, "hello", map[string]any{
			"ok": true, "at": time.Now().Format(time.RFC3339),
		})
		id, ch := h.SubscribeSSE()
		defer h.UnsubscribeSSE(id)
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := WriteSSE(w, flusher, "ping", map[string]any{
					"at":          time.Now().Format(time.RFC3339),
					"vaultLocked": h.VaultLocked(),
				}); err != nil {
					return
				}
			case ev, open := <-ch:
				if !open {
					return
				}
				if err := WriteSSE(w, flusher, ev.Name, ev.Data); err != nil {
					return
				}
			}
		}
	}
}
