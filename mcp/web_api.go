package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"TNexus/mcp/webstatic"

	"github.com/go-webauthn/webauthn/protocol"
	"golang.org/x/crypto/bcrypt"
)

func (s *Service) webMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/web/health", s.handleWebHealth)
	mux.HandleFunc("/api/web/login", s.handleWebLogin)
	mux.HandleFunc("/api/web/logout", s.handleWebLogout)
	mux.HandleFunc("/api/web/me", s.withWebAuth(s.handleWebMe))
	mux.HandleFunc("/api/web/me/notify-test", s.withWebAuth(s.handleWebNotifyTest))
	mux.HandleFunc("/api/web/me/notify-log", s.withWebAuth(s.handleWebNotifyLog))
	mux.HandleFunc("/api/web/push/vapid", s.withWebAuth(s.handleWebPushVAPID))
	mux.HandleFunc("/api/web/push/subscribe", s.withWebAuth(s.handleWebPushSubscribe))
	mux.HandleFunc("/api/web/push/test", s.withWebAuth(s.handleWebPushTest))
	mux.HandleFunc("/api/web/overview", s.withWebAuth(s.handleWebOverview))
	mux.HandleFunc("/api/web/audit", s.withWebAuth(s.handleWebAudit))
	mux.HandleFunc("/api/web/events", s.withWebAuth(s.handleWebEvents))
	mux.HandleFunc("/api/web/sessions", s.withWebAuth(s.handleWebSessions))
	mux.HandleFunc("/api/web/sessions/", s.withWebAuth(s.handleWebSessionItem))
	mux.HandleFunc("/api/web/approvals", s.withWebAuth(s.handleWebApprovals))
	mux.HandleFunc("/api/web/approvals/", s.withWebAuth(s.handleWebApprovalItem))
	mux.HandleFunc("/api/web/gates", s.withWebAuth(s.handleWebGates))
	mux.HandleFunc("/api/web/gates/", s.withWebAuth(s.handleWebGateItem))
	mux.HandleFunc("/api/web/pipeline-runs", s.withWebAuth(s.handleWebPipelineRuns))
	mux.HandleFunc("/api/web/pipeline-runs/", s.withWebAuth(s.handleWebPipelineRunItem))
	mux.HandleFunc("/api/web/webauthn/credentials", s.withWebAuth(s.handleWebAuthnCredentials))
	mux.HandleFunc("/api/web/webauthn/credentials/", s.withWebAuth(s.handleWebAuthnCredentialItem))
	mux.HandleFunc("/api/web/webauthn/register/begin", s.withWebAuth(s.handleWebAuthnRegBegin))
	mux.HandleFunc("/api/web/webauthn/register/finish", s.withWebAuth(s.handleWebAuthnRegFinish))
	mux.HandleFunc("/api/web/webauthn/login/begin", s.handleWebAuthnLoginBegin)
	mux.HandleFunc("/api/web/webauthn/login/finish", s.handleWebAuthnLoginFinish)
	mux.Handle("/", webstatic.Handler())
	return mux
}

func writeWebJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeWebErr(w http.ResponseWriter, status int, msg string) {
	writeWebJSON(w, status, map[string]string{"error": msg})
}

func readWebJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(dst)
}

func (s *Service) withWebAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.webSessionFromRequest(r); !ok {
			writeWebErr(w, http.StatusUnauthorized, "未登录或会话已失效")
			return
		}
		next(w, r)
	}
}

func (s *Service) handleWebHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	st := s.GetWebConsoleStatus()
	cfg := s.GetWebConsoleSettings()
	writeWebJSON(w, http.StatusOK, map[string]any{
		"ok": true, "online": st.Online, "port": st.Port,
		"requirePasskey": cfg.RequirePasskey,
	})
}

func (s *Service) webLoginLocked(username string) bool {
	_, ok := s.webLoginLockUntil(username)
	return ok
}

func (s *Service) webLoginLockUntil(username string) (time.Time, bool) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	f, ok := s.webLoginFail[strings.ToLower(username)]
	if !ok || !time.Now().Before(f.LockedUntil) {
		return time.Time{}, false
	}
	return f.LockedUntil, true
}

func (s *Service) webLoginFailBump(username string) (locked bool, left int) {
	key := strings.ToLower(username)
	s.webMu.Lock()
	defer s.webMu.Unlock()
	f := s.webLoginFail[key]
	f.Count++
	if f.Count >= webMaxLoginFail {
		f.LockedUntil = time.Now().Add(time.Duration(webLoginLockMins) * time.Minute)
		f.Count = 0
		s.webLoginFail[key] = f
		return true, 0
	}
	left = webMaxLoginFail - f.Count
	s.webLoginFail[key] = f
	return false, left
}

func (s *Service) webLoginFailClear(username string) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	delete(s.webLoginFail, strings.ToLower(username))
}

func (s *Service) webCookieSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return strings.HasPrefix(strings.ToLower(s.GetWebConsoleSettings().PublicOrigin), "https")
}

func (s *Service) issueWebSession(w http.ResponseWriter, r *http.Request, u WebUser) {
	sess := s.webSessions.create(u, r)
	setWebSessionCookie(w, sess.ID, s.webCookieSecure(r))
	writeWebJSON(w, http.StatusOK, map[string]any{
		"token": sess.ID,
		"user":  u.view(),
	})
}

func (s *Service) handleWebLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readWebJSON(r, &req); err != nil {
		writeWebErr(w, http.StatusBadRequest, "请求无效")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		writeWebErr(w, http.StatusBadRequest, "请填写用户名与密码")
		return
	}
	if until, locked := s.webLoginLockUntil(username); locked {
		mins := int(time.Until(until).Minutes()) + 1
		if mins < 1 {
			mins = 1
		}
		writeWebErr(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请约 %d 分钟后再试", mins))
		return
	}
	u, ok := s.findWebUserByUsername(username)
	if !ok || !u.Enabled {
		locked, left := s.webLoginFailBump(username)
		if locked {
			writeWebErr(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请约 %d 分钟后再试", webLoginLockMins))
		} else {
			writeWebErr(w, http.StatusUnauthorized, fmt.Sprintf("用户名或密码错误（还可尝试 %d 次）", left))
		}
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		locked, left := s.webLoginFailBump(username)
		if locked {
			writeWebErr(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请约 %d 分钟后再试", webLoginLockMins))
		} else {
			writeWebErr(w, http.StatusUnauthorized, fmt.Sprintf("用户名或密码错误（还可尝试 %d 次）", left))
		}
		return
	}
	if s.GetWebConsoleSettings().RequirePasskey && len(u.WebAuthnCreds) > 0 {
		writeWebErr(w, http.StatusUnauthorized, "已开启强制通行密钥，请使用通行密钥登录")
		return
	}
	s.webLoginFailClear(username)
	s.issueWebSession(w, r, u)
}

func (s *Service) handleWebLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	if sess, ok := s.webSessionFromRequest(r); ok {
		s.webSessions.revoke(sess.ID)
	}
	clearWebSessionCookie(w)
	writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) handleWebMe(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	u, ok := s.findWebUserByID(sess.UserID)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	if r.Method == http.MethodGet {
		writeWebJSON(w, http.StatusOK, u.view())
		return
	}
	if r.Method == http.MethodPatch || r.Method == http.MethodPost {
		var req struct {
			WebhookURL         *string `json:"webhookUrl"`
			NotifyFormat       *string `json:"notifyFormat"`
			WebhookSecret      *string `json:"webhookSecret"`
			ClearWebhookSecret bool    `json:"clearWebhookSecret"`
			NotifyOnApproval   *bool   `json:"notifyOnApproval"`
			NotifyOnGate       *bool   `json:"notifyOnGate"`
			CurrentPassword    string  `json:"currentPassword"`
			NewPassword        string  `json:"newPassword"`
		}
		if err := readWebJSON(r, &req); err != nil {
			writeWebErr(w, http.StatusBadRequest, "请求无效")
			return
		}
		view := u.view()
		webhook := view.WebhookURL
		if req.WebhookURL != nil {
			webhook = *req.WebhookURL
		}
		format := view.NotifyFormat
		if req.NotifyFormat != nil {
			format = *req.NotifyFormat
		}
		na, ng := view.NotifyOnApproval, view.NotifyOnGate
		if req.NotifyOnApproval != nil {
			na = *req.NotifyOnApproval
		}
		if req.NotifyOnGate != nil {
			ng = *req.NotifyOnGate
		}
		secret := ""
		if req.WebhookSecret != nil {
			secret = *req.WebhookSecret
		}
		out, err := s.UpdateWebUserSelf(sess.UserID, webhook, format, na, ng, secret, req.ClearWebhookSecret, req.CurrentPassword, req.NewPassword, sess.ID)
		if err != nil {
			writeWebErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeWebJSON(w, http.StatusOK, out)
		return
	}
	writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
}

func (s *Service) handleWebSessions(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	if r.Method == http.MethodGet {
		writeWebJSON(w, http.StatusOK, s.webSessions.listUser(sess.UserID, sess.ID))
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Action string `json:"action"`
		}
		if err := readWebJSON(r, &req); err != nil {
			writeWebErr(w, http.StatusBadRequest, "请求无效")
			return
		}
		if req.Action == "revoke_others" {
			n := s.webSessions.revokeOthers(sess.UserID, sess.ID)
			writeWebJSON(w, http.StatusOK, map[string]any{"ok": true, "revoked": n})
			return
		}
		writeWebErr(w, http.StatusBadRequest, "未知操作")
		return
	}
	writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
}

func (s *Service) handleWebSessionItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/web/sessions/"), "/")
	if id == "" {
		writeWebErr(w, http.StatusNotFound, "未找到")
		return
	}
	if id == "revoke-others" {
		n := s.webSessions.revokeOthers(sess.UserID, sess.ID)
		writeWebJSON(w, http.StatusOK, map[string]any{"ok": true, "revoked": n})
		return
	}
	if id == sess.ID {
		writeWebErr(w, http.StatusBadRequest, "不能吊销当前会话，请直接退出登录")
		return
	}
	if !s.webSessions.owned(id, sess.UserID) {
		writeWebErr(w, http.StatusNotFound, "会话不存在")
		return
	}
	s.webSessions.revoke(id)
	writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) handleWebApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		list := s.ListApprovals()
		if list == nil {
			list = []ApprovalItem{}
		}
		writeWebJSON(w, http.StatusOK, list)
		return
	}
	if r.Method == http.MethodPost {
		// 批量审批：POST /api/web/approvals  body { ids, allow, reason }
		if !s.webRequireUnlocked(w) {
			return
		}
		var req struct {
			IDs    []string `json:"ids"`
			Allow  bool     `json:"allow"`
			Reason string   `json:"reason"`
		}
		if err := readWebJSON(r, &req); err != nil {
			writeWebErr(w, http.StatusBadRequest, "请求无效")
			return
		}
		if len(req.IDs) == 0 {
			writeWebErr(w, http.StatusBadRequest, "请选择审批项")
			return
		}
		res := s.ResolveApprovalBatch(req.IDs, req.Allow, strings.TrimSpace(req.Reason))
		writeWebJSON(w, http.StatusOK, res)
		return
	}
	writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
}

func (s *Service) handleWebApprovalItem(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/web/approvals/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeWebErr(w, http.StatusNotFound, "未找到")
		return
	}
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		item, ok := s.approvals.PendingItem(id)
		if !ok {
			writeWebErr(w, http.StatusNotFound, "审批项不存在或已结束")
			return
		}
		writeWebJSON(w, http.StatusOK, item)
		return
	}
	if len(parts) == 2 && parts[1] == "similar" && r.Method == http.MethodGet {
		ids := s.SimilarApprovalIDs(id)
		if ids == nil {
			ids = []string{}
		}
		writeWebJSON(w, http.StatusOK, map[string]any{"ids": ids})
		return
	}
	if len(parts) == 2 && parts[1] == "resolve" && r.Method == http.MethodPost {
		if !s.webRequireUnlocked(w) {
			return
		}
		var req struct {
			Allow  bool   `json:"allow"`
			Reason string `json:"reason"`
		}
		if err := readWebJSON(r, &req); err != nil {
			writeWebErr(w, http.StatusBadRequest, "请求无效")
			return
		}
		if err := s.ResolveApproval(id, req.Allow, strings.TrimSpace(req.Reason)); err != nil {
			writeWebErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeWebErr(w, http.StatusNotFound, "未找到")
}

func (s *Service) handleWebGates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	list := s.ListPipelineGates()
	if list == nil {
		list = []PipelineGateInfo{}
	}
	writeWebJSON(w, http.StatusOK, list)
}

func (s *Service) handleWebGateItem(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/web/gates/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeWebErr(w, http.StatusNotFound, "未找到")
		return
	}
	runID := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		for _, g := range s.ListPipelineGates() {
			if g.RunID == runID {
				writeWebJSON(w, http.StatusOK, s.enrichGateDetail(g))
				return
			}
		}
		writeWebErr(w, http.StatusNotFound, "卡点不存在或已结束")
		return
	}
	if len(parts) == 2 && parts[1] == "resolve" && r.Method == http.MethodPost {
		if !s.webRequireUnlocked(w) {
			return
		}
		var req struct {
			Allow  bool              `json:"allow"`
			Reason string            `json:"reason"`
			Vars   map[string]string `json:"vars"`
		}
		if err := readWebJSON(r, &req); err != nil {
			writeWebErr(w, http.StatusBadRequest, "请求无效")
			return
		}
		if err := s.ResolvePipelineGate(runID, req.Allow, strings.TrimSpace(req.Reason), req.Vars); err != nil {
			writeWebErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeWebErr(w, http.StatusNotFound, "未找到")
}

func (s *Service) handleWebAuthnRegBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	options, err := s.beginWebAuthnRegister(sess.UserID)
	if err != nil {
		writeWebErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeWebJSON(w, http.StatusOK, options)
}

func (s *Service) handleWebAuthnRegFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(r.Body)
	if err != nil {
		writeWebErr(w, http.StatusBadRequest, "通行密钥响应无效")
		return
	}
	if err := s.finishWebAuthnRegister(sess.UserID, parsed); err != nil {
		writeWebErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) handleWebAuthnLoginBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	// 空 body 视为免用户名可发现登录
	_ = readWebJSON(r, &req)
	options, sessionID, err := s.beginWebAuthnLogin(strings.TrimSpace(req.Username))
	if err != nil {
		writeWebErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeWebJSON(w, http.StatusOK, map[string]any{
		"publicKey": options.Response,
		"sessionId": sessionID,
	})
}

func (s *Service) handleWebAuthnLoginFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	if sessionID == "" {
		sessionID = strings.TrimSpace(r.Header.Get("X-Web-Session-Id"))
	}
	// 兼容旧客户端曾传 userId（非可发现流程里曾等于用户 ID）
	if sessionID == "" {
		sessionID = strings.TrimSpace(r.URL.Query().Get("userId"))
	}
	if sessionID == "" {
		writeWebErr(w, http.StatusBadRequest, "缺少登录会话")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(r.Body)
	if err != nil {
		writeWebErr(w, http.StatusBadRequest, "通行密钥响应无效")
		return
	}
	u, err := s.finishWebAuthnLogin(sessionID, parsed)
	if err != nil {
		writeWebErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.webLoginFailClear(u.Username)
	s.issueWebSession(w, r, u)
}
