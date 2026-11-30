package web

import (
	"net/http"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
)

// AuthnHTTPHost 通行密钥 HTTP 依赖
type AuthnHTTPHost interface {
	SessionFromRequest(r *http.Request) (*Session, bool)
	BeginAuthnRegister(userID string) (any, error)
	FinishAuthnRegister(userID string, response *protocol.ParsedCredentialCreationData) error
	BeginAuthnLogin(username string) (publicKey any, sessionID string, err error)
	FinishAuthnLogin(sessionID string, response *protocol.ParsedCredentialAssertionData) (User, error)
	LoginFailClear(username string)
	IssueLoginSession(w http.ResponseWriter, r *http.Request, u User)
	ListPasskeys(userID string) (any, error)
	DeletePasskey(userID, credID string) error
}

// HandleAuthnRegBegin POST 登记开始
func HandleAuthnRegBegin(h AuthnHTTPHost) http.HandlerFunc {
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
		options, err := h.BeginAuthnRegister(sess.UserID)
		if err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, options)
	}
}

// HandleAuthnRegFinish POST 登记完成
func HandleAuthnRegFinish(h AuthnHTTPHost) http.HandlerFunc {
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
		parsed, err := protocol.ParseCredentialCreationResponseBody(r.Body)
		if err != nil {
			WriteErr(w, http.StatusBadRequest, "通行密钥响应无效")
			return
		}
		if err := h.FinishAuthnRegister(sess.UserID, parsed); err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// HandleAuthnLoginBegin POST 登录开始（username 可空）
func HandleAuthnLoginBegin(h AuthnHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		var req struct {
			Username string `json:"username"`
		}
		_ = ReadJSON(r, &req)
		options, sessionID, err := h.BeginAuthnLogin(strings.TrimSpace(req.Username))
		if err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"publicKey": options,
			"sessionId": sessionID,
		})
	}
}

// HandleAuthnLoginFinish POST 登录完成
func HandleAuthnLoginFinish(h AuthnHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		sessionID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
		if sessionID == "" {
			sessionID = strings.TrimSpace(r.Header.Get("X-Web-Session-Id"))
		}
		if sessionID == "" {
			sessionID = strings.TrimSpace(r.URL.Query().Get("userId"))
		}
		if sessionID == "" {
			WriteErr(w, http.StatusBadRequest, "缺少登录会话")
			return
		}
		parsed, err := protocol.ParseCredentialRequestResponseBody(r.Body)
		if err != nil {
			WriteErr(w, http.StatusBadRequest, "通行密钥响应无效")
			return
		}
		u, err := h.FinishAuthnLogin(sessionID, parsed)
		if err != nil {
			WriteErr(w, http.StatusUnauthorized, err.Error())
			return
		}
		h.LoginFailClear(u.Username)
		h.IssueLoginSession(w, r, u)
	}
}

// HandleAuthnCredentials GET 列表
func HandleAuthnCredentials(h AuthnHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		list, err := h.ListPasskeys(sess.UserID)
		if err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if list == nil {
			list = []any{}
		}
		WriteJSON(w, http.StatusOK, list)
	}
}

// HandleAuthnCredentialItem DELETE 删除
func HandleAuthnCredentialItem(h AuthnHTTPHost) http.HandlerFunc {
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
		id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/web/webauthn/credentials/"), "/")
		if id == "" {
			WriteErr(w, http.StatusNotFound, "未找到")
			return
		}
		if err := h.DeletePasskey(sess.UserID, id); err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
