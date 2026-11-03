package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 桌面端接收 stdio 侧车转交的审批请求：
// 入队到本地审批中心 → UI 弹审批框 → 侧车轮询结果。
// 这样 Claude Code / Qoder / Codex 的改动型操作也能被人看见并放行。

const (
	remoteApprovalMaxPending = 32
	remoteApprovalTTL        = 10 * time.Minute
)

type remoteApprovalResult struct {
	status    string // pending | allow | deny | expired
	reason    string
	createdAt time.Time
}

type remoteApprovalStore struct {
	mu   sync.Mutex
	seen map[string]*remoteApprovalResult
}

func newRemoteApprovalStore() *remoteApprovalStore {
	return &remoteApprovalStore{seen: map[string]*remoteApprovalResult{}}
}

func (st *remoteApprovalStore) set(id string, r remoteApprovalResult) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.purgeLocked()
	r.createdAt = time.Now()
	st.seen[id] = &r
}

func (st *remoteApprovalStore) get(id string) (remoteApprovalResult, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.purgeLocked()
	r, ok := st.seen[id]
	if !ok {
		return remoteApprovalResult{}, false
	}
	return *r, true
}

func (st *remoteApprovalStore) countPending() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	n := 0
	for _, r := range st.seen {
		if r.status == "pending" {
			n++
		}
	}
	return n
}

func (st *remoteApprovalStore) purgeLocked() {
	cutoff := time.Now().Add(-remoteApprovalTTL)
	for id, r := range st.seen {
		if r.createdAt.Before(cutoff) {
			delete(st.seen, id)
		}
	}
}

// registerApprovalRoutes 注册远程审批端点（走 MCP Token 鉴权）
func (s *Service) registerApprovalRoutes(mux *http.ServeMux) {
	mux.Handle("/approvals", s.authMiddleware(http.HandlerFunc(s.handleRemoteApprovalCreate)))
	mux.Handle("/approvals/", s.authMiddleware(http.HandlerFunc(s.handleRemoteApprovalGet)))
}

func (s *Service) handleRemoteApprovalCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.remoteApprovals.countPending() >= remoteApprovalMaxPending {
		http.Error(w, "too many pending approvals", http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	var req ApprovalRequest
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Tool) == "" {
		http.Error(w, "invalid approval request", http.StatusBadRequest)
		return
	}
	s.approvals.SetTimeout(s.approvalTimeout())
	id, ch := s.approvals.Enqueue(req)
	s.remoteApprovals.set(id, remoteApprovalResult{status: "pending"})
	go func() {
		timer := time.NewTimer(s.approvalTimeout())
		defer timer.Stop()
		select {
		case d := <-ch:
			status := "deny"
			if d.allow {
				status = "allow"
			}
			s.remoteApprovals.set(id, remoteApprovalResult{status: status, reason: d.rejectReason})
		case <-timer.C:
			s.remoteApprovals.set(id, remoteApprovalResult{status: "expired"})
		}
	}()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": id})
}

func (s *Service) handleRemoteApprovalGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/approvals/")
	id = strings.TrimSpace(id)
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	res, ok := s.remoteApprovals.get(id)
	if !ok {
		// 桌面端重启或记录已过期：让侧车按超时处理，不要一直挂着
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if res.status == "pending" {
		if _, stillPending := s.approvals.PendingItem(id); !stillPending {
			// 审批项已被处理但结果没落到表里（例如进程内清空）：按拒绝处理，失败关闭
			res = remoteApprovalResult{status: "expired"}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"status": res.status, "reason": res.reason})
}
