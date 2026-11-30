package web

import (
	"net/http"
	"strings"
)

// ApprovalHTTPHost 审批队列 HTTP 依赖（条目类型由 mcp 提供，此处用 any 避免环依赖）
type ApprovalHTTPHost interface {
	RequireUnlocked(w http.ResponseWriter) bool
	ListPendingApprovals() any
	BatchResolveApprovals(ids []string, allow bool, reason string) any
	PendingApproval(id string) (item any, ok bool)
	SimilarApprovalIDs(id string) []string
	ResolveApproval(id string, allow bool, reason string) error
}

// GateHTTPHost 流水线人工卡点 HTTP 依赖
type GateHTTPHost interface {
	RequireUnlocked(w http.ResponseWriter) bool
	ListPendingGates() any
	GateDetail(runID string) (detail any, ok bool)
	ResolveGate(runID string, allow bool, reason string, vars map[string]string) error
}

// HandleApprovals GET 列表 / POST 批量
func HandleApprovals(h ApprovalHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			list := h.ListPendingApprovals()
			if list == nil {
				list = []any{}
			}
			WriteJSON(w, http.StatusOK, list)
			return
		}
		if r.Method == http.MethodPost {
			if !h.RequireUnlocked(w) {
				return
			}
			var req struct {
				IDs    []string `json:"ids"`
				Allow  bool     `json:"allow"`
				Reason string   `json:"reason"`
			}
			if err := ReadJSON(r, &req); err != nil {
				WriteErr(w, http.StatusBadRequest, "请求无效")
				return
			}
			if len(req.IDs) == 0 {
				WriteErr(w, http.StatusBadRequest, "请选择审批项")
				return
			}
			WriteJSON(w, http.StatusOK, h.BatchResolveApprovals(req.IDs, req.Allow, strings.TrimSpace(req.Reason)))
			return
		}
		WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
	}
}

// HandleApprovalItem GET / similar / resolve
func HandleApprovalItem(h ApprovalHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/web/approvals/")
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) == 0 || parts[0] == "" {
			WriteErr(w, http.StatusNotFound, "未找到")
			return
		}
		id := parts[0]
		if len(parts) == 1 && r.Method == http.MethodGet {
			item, ok := h.PendingApproval(id)
			if !ok {
				WriteErr(w, http.StatusNotFound, "审批项不存在或已结束")
				return
			}
			WriteJSON(w, http.StatusOK, item)
			return
		}
		if len(parts) == 2 && parts[1] == "similar" && r.Method == http.MethodGet {
			ids := h.SimilarApprovalIDs(id)
			if ids == nil {
				ids = []string{}
			}
			WriteJSON(w, http.StatusOK, map[string]any{"ids": ids})
			return
		}
		if len(parts) == 2 && parts[1] == "resolve" && r.Method == http.MethodPost {
			if !h.RequireUnlocked(w) {
				return
			}
			var req struct {
				Allow  bool   `json:"allow"`
				Reason string `json:"reason"`
			}
			if err := ReadJSON(r, &req); err != nil {
				WriteErr(w, http.StatusBadRequest, "请求无效")
				return
			}
			if err := h.ResolveApproval(id, req.Allow, strings.TrimSpace(req.Reason)); err != nil {
				WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		WriteErr(w, http.StatusNotFound, "未找到")
	}
}

// HandleGates GET 卡点列表
func HandleGates(h GateHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		list := h.ListPendingGates()
		if list == nil {
			list = []any{}
		}
		WriteJSON(w, http.StatusOK, list)
	}
}

// HandleGateItem GET 详情 / POST resolve
func HandleGateItem(h GateHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/web/gates/")
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) == 0 || parts[0] == "" {
			WriteErr(w, http.StatusNotFound, "未找到")
			return
		}
		runID := parts[0]
		if len(parts) == 1 && r.Method == http.MethodGet {
			detail, ok := h.GateDetail(runID)
			if !ok {
				WriteErr(w, http.StatusNotFound, "卡点不存在或已结束")
				return
			}
			WriteJSON(w, http.StatusOK, detail)
			return
		}
		if len(parts) == 2 && parts[1] == "resolve" && r.Method == http.MethodPost {
			if !h.RequireUnlocked(w) {
				return
			}
			var req struct {
				Allow  bool              `json:"allow"`
				Reason string            `json:"reason"`
				Vars   map[string]string `json:"vars"`
			}
			if err := ReadJSON(r, &req); err != nil {
				WriteErr(w, http.StatusBadRequest, "请求无效")
				return
			}
			if err := h.ResolveGate(runID, req.Allow, strings.TrimSpace(req.Reason), req.Vars); err != nil {
				WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		WriteErr(w, http.StatusNotFound, "未找到")
	}
}
