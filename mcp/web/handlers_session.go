package web

import (
	"net/http"
	"strings"
	"time"
)

// SessionHTTPHost 会话相关 HTTP 依赖
type SessionHTTPHost interface {
	SessionFromRequest(r *http.Request) (*Session, bool)
	RevokeSession(id string)
	ClearSessionCookie(w http.ResponseWriter)
	ListUserSessions(userID, currentID string) []SessionView
	RevokeOtherSessions(userID, keepID string) int
	RevokeSessionForUser(userID, sessionID string) bool
}

// HealthHTTPHost 健康检查依赖
type HealthHTTPHost interface {
	ConsoleOnline() bool
	ConsolePort() int
	RequirePasskey() bool
}

// HandleHealth GET /api/web/health
func HandleHealth(h HealthHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"ok": true, "online": h.ConsoleOnline(), "port": h.ConsolePort(),
			"requirePasskey": h.RequirePasskey(),
		})
	}
}

// HandleLogout POST /api/web/logout
func HandleLogout(h SessionHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		if sess, ok := h.SessionFromRequest(r); ok {
			h.RevokeSession(sess.ID)
		}
		h.ClearSessionCookie(w)
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// HandleSessions GET 列表 / POST revoke_others
func HandleSessions(h SessionHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		if r.Method == http.MethodGet {
			WriteJSON(w, http.StatusOK, h.ListUserSessions(sess.UserID, sess.ID))
			return
		}
		if r.Method == http.MethodPost {
			var req struct {
				Action string `json:"action"`
			}
			if err := ReadJSON(r, &req); err != nil {
				WriteErr(w, http.StatusBadRequest, "请求无效")
				return
			}
			if req.Action == "revoke_others" {
				n := h.RevokeOtherSessions(sess.UserID, sess.ID)
				WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "revoked": n})
				return
			}
			WriteErr(w, http.StatusBadRequest, "未知操作")
			return
		}
		WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
	}
}

// HandleSessionItem DELETE|POST /api/web/sessions/{id}；id=revoke-others 吊销其它会话
func HandleSessionItem(h SessionHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete && r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/web/sessions/"), "/")
		if id == "" {
			WriteErr(w, http.StatusNotFound, "未找到")
			return
		}
		if id == "revoke-others" {
			n := h.RevokeOtherSessions(sess.UserID, sess.ID)
			WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "revoked": n})
			return
		}
		if id == sess.ID {
			WriteErr(w, http.StatusBadRequest, "不能吊销当前会话，请直接退出登录")
			return
		}
		if !h.RevokeSessionForUser(sess.UserID, id) {
			WriteErr(w, http.StatusNotFound, "会话不存在")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// SetSessionCookie 写登录 cookie
func SetSessionCookie(w http.ResponseWriter, name, token string, ttl time.Duration, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   int(ttl.Seconds()),
	})
}

// ClearSessionCookie 清除登录 cookie
func ClearSessionCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})
}
