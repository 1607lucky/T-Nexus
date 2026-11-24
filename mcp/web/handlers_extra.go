package web

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// OverviewHTTPHost 态势页
type OverviewHTTPHost interface {
	BuildOverviewPayload() map[string]any
}

// AuditHTTPHost 审计列表
type AuditHTTPHost interface {
	QueryAuditPage(tool, server, source, decision, keyword string, limit, offset int) (items any, total int)
}

// NotifyHTTPHost 通知测试与投递日志
type NotifyHTTPHost interface {
	SessionFromRequest(r *http.Request) (*Session, bool)
	TestNotify(userID string) error
	ListNotifyLog(userID string) any
}

// PipelineRunsHTTPHost 流水线运行只读
type PipelineRunsHTTPHost interface {
	ListRuns(limit int) any
	GetRun(id string) (any, error)
}

// HandleOverview GET 态势
func HandleOverview(h OverviewHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		WriteJSON(w, http.StatusOK, h.BuildOverviewPayload())
	}
}

// HandleAudit GET 审计分页
func HandleAudit(h AuditHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		if limit <= 0 {
			limit = 40
		}
		if limit > 100 {
			limit = 100
		}
		items, total := h.QueryAuditPage(
			strings.TrimSpace(q.Get("tool")),
			strings.TrimSpace(q.Get("server")),
			strings.TrimSpace(q.Get("source")),
			strings.TrimSpace(q.Get("decision")),
			strings.TrimSpace(q.Get("keyword")),
			limit, offset,
		)
		WriteJSON(w, http.StatusOK, map[string]any{
			"items": items, "total": total, "limit": limit, "offset": offset,
		})
	}
}

// HandleNotifyTest POST
func HandleNotifyTest(h NotifyHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		if err := h.TestNotify(sess.UserID); err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// HandleNotifyLog GET
func HandleNotifyLog(h NotifyHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		WriteJSON(w, http.StatusOK, h.ListNotifyLog(sess.UserID))
	}
}

// HandlePipelineRuns GET 列表
func HandlePipelineRuns(h PipelineRunsHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 40
		}
		if limit > 100 {
			limit = 100
		}
		list := h.ListRuns(limit)
		if list == nil {
			list = []any{}
		}
		WriteJSON(w, http.StatusOK, list)
	}
}

// HandlePipelineRunItem GET 详情
func HandlePipelineRunItem(h PipelineRunsHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/web/pipeline-runs/"), "/")
		if id == "" {
			WriteErr(w, http.StatusNotFound, "未找到")
			return
		}
		run, err := h.GetRun(id)
		if err != nil {
			WriteErr(w, http.StatusNotFound, "运行不存在")
			return
		}
		WriteJSON(w, http.StatusOK, run)
	}
}

// OverviewServerTime 态势响应用的服务器时间字段
func OverviewServerTime() string { return time.Now().Format(time.RFC3339) }
