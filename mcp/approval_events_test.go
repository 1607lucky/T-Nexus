package mcp

import (
	"context"
	"testing"
	"time"
)

// 审批结果必须通过事件广播：界面改成事件驱动后，超时/取消不发事件就会一直显示失效条目
func TestApprovalResolvedEvents(t *testing.T) {
	cases := []struct {
		name     string
		run      func(h *ApprovalHub) string
		decision string
	}{
		{
			name: "人工放行",
			run: func(h *ApprovalHub) string {
				id, _ := h.Enqueue(ApprovalRequest{Tool: "ssh_exec", Server: "web-1", Preview: "echo hi", Source: "test"})
				if err := h.Resolve(id, true, ""); err != nil {
					t.Fatalf("resolve: %v", err)
				}
				return id
			},
			decision: "approved",
		},
		{
			name: "超时",
			run: func(h *ApprovalHub) string {
				h.SetTimeout(80 * time.Millisecond)
				done := make(chan struct{})
				go func() {
					defer close(done)
					_, _, _ = h.Request(context.Background(), "ssh_exec", "web-1", "echo hi", "", "test", "", false, nil)
				}()
				// 超时由 Request 的计时器触发，先等条目入队再拿 id
				id := ""
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					if items := h.List(); len(items) == 1 {
						id = items[0].ID
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				if id == "" {
					t.Fatal("审批未入队")
				}
				<-done
				return id
			},
			decision: "expired",
		},
		{
			name: "调用方取消",
			run: func(h *ApprovalHub) string {
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
				defer cancel()
				_, _, _ = h.Request(ctx, "ssh_exec", "web-1", "echo hi", "", "test", "", false, nil)
				return ""
			},
			decision: "cancelled",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newApprovalHub()
			events := make(chan map[string]any, 8)
			h.SetEmitter(func(event string, payload any) {
				if event != "approval:resolved" {
					return
				}
				m, _ := payload.(map[string]any)
				events <- m
			})
			id := tc.run(h)
			deadline := time.After(3 * time.Second)
			for {
				select {
				case m := <-events:
					if tc.decision != m["decision"] {
						continue
					}
					if id != "" && m["id"] != id {
						t.Fatalf("事件 id=%v，期望 %s", m["id"], id)
					}
					return
				case <-deadline:
					t.Fatalf("没有收到 decision=%s 的 resolved 事件", tc.decision)
				}
			}
		})
	}
}
