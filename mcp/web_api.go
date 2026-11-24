package mcp

import (
	"net/http"
	"strings"
	"time"

	"TNexus/crypto"
	"TNexus/mcp/web"
	"TNexus/mcp/webstatic"

	"github.com/go-webauthn/webauthn/protocol"
)

func (s *Service) webMux() http.Handler {
	mux := http.NewServeMux()
	web.Mount(mux, web.Routes{
		Health:              web.HandleHealth(s),
		Login:               web.HandleLogin(s),
		Logout:              web.HandleLogout(s),
		Me:                  s.withWebAuth(web.HandleMe(s)),
		NotifyTest:          s.withWebAuth(web.HandleNotifyTest(s)),
		NotifyLog:           s.withWebAuth(web.HandleNotifyLog(s)),
		PushVAPID:           s.withWebAuth(web.HandlePushVAPID(s)),
		PushSubscribe:       s.withWebAuth(web.HandlePushSubscribe(s)),
		PushTest:            s.withWebAuth(web.HandlePushTest(s)),
		Overview:            s.withWebAuth(web.HandleOverview(s)),
		Audit:               s.withWebAuth(web.HandleAudit(s)),
		Events:              s.withWebAuth(web.HandleEvents(s)),
		Sessions:            s.withWebAuth(web.HandleSessions(s)),
		SessionItem:         s.withWebAuth(web.HandleSessionItem(s)),
		Approvals:           s.withWebAuth(web.HandleApprovals(s)),
		ApprovalItem:        s.withWebAuth(web.HandleApprovalItem(s)),
		Gates:               s.withWebAuth(web.HandleGates(s)),
		GateItem:            s.withWebAuth(web.HandleGateItem(s)),
		PipelineRuns:        s.withWebAuth(web.HandlePipelineRuns(s)),
		PipelineRunItem:     s.withWebAuth(web.HandlePipelineRunItem(s)),
		AuthnCredentials:    s.withWebAuth(web.HandleAuthnCredentials(s)),
		AuthnCredentialItem: s.withWebAuth(web.HandleAuthnCredentialItem(s)),
		AuthnRegBegin:       s.withWebAuth(web.HandleAuthnRegBegin(s)),
		AuthnRegFinish:      s.withWebAuth(web.HandleAuthnRegFinish(s)),
		AuthnLoginBegin:     web.HandleAuthnLoginBegin(s),
		AuthnLoginFinish:    web.HandleAuthnLoginFinish(s),
		Static:              webstatic.Handler(),
	})
	return mux
}

func writeWebJSON(w http.ResponseWriter, status int, v any) { web.WriteJSON(w, status, v) }
func writeWebErr(w http.ResponseWriter, status int, msg string) {
	web.WriteErr(w, status, msg)
}
func readWebJSON(r *http.Request, dst any) error { return web.ReadJSON(r, dst) }

func (s *Service) withWebAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.webSessionFromRequest(r); !ok {
			writeWebErr(w, http.StatusUnauthorized, "未登录或会话已失效")
			return
		}
		next(w, r)
	}
}

func (s *Service) ConsoleOnline() bool { return s.GetWebConsoleStatus().Online }
func (s *Service) ConsolePort() int    { return s.GetWebConsoleStatus().Port }
func (s *Service) RequirePasskey() bool {
	return s.GetWebConsoleSettings().RequirePasskey
}

func (s *Service) SessionFromRequest(r *http.Request) (*web.Session, bool) {
	return s.webSessionFromRequest(r)
}
func (s *Service) RevokeSession(id string) {
	s.ensureWebConsole()
	s.webSessions.Revoke(id)
}
func (s *Service) ClearSessionCookie(w http.ResponseWriter) { clearWebSessionCookie(w) }
func (s *Service) ListUserSessions(userID, currentID string) []web.SessionView {
	s.ensureWebConsole()
	return s.webSessions.ListUser(userID, currentID)
}
func (s *Service) RevokeOtherSessions(userID, keepID string) int {
	s.ensureWebConsole()
	return s.webSessions.RevokeOthers(userID, keepID)
}
func (s *Service) RevokeSessionForUser(userID, sessionID string) bool {
	s.ensureWebConsole()
	if !s.webSessions.Owned(sessionID, userID) {
		return false
	}
	s.webSessions.Revoke(sessionID)
	return true
}

func (s *Service) LoginLockUntil(username string) (time.Time, bool) {
	return s.webLoginLockUntil(username)
}
func (s *Service) LoginFailBump(username string) (bool, int) { return s.webLoginFailBump(username) }
func (s *Service) LoginFailClear(username string)            { s.webLoginFailClear(username) }
func (s *Service) LoginLockMins() int                        { return webLoginLockMins }
func (s *Service) FindEnabledUserByUsername(username string) (web.User, bool) {
	u, ok := s.findWebUserByUsername(username)
	if !ok || !u.Enabled {
		return web.User{}, false
	}
	return u, true
}
func (s *Service) IssueLoginSession(w http.ResponseWriter, r *http.Request, u web.User) {
	s.issueWebSession(w, r, u)
}
func (s *Service) FindUserByID(id string) (web.User, bool) { return s.findWebUserByID(id) }
func (s *Service) UpdateSelf(userID, webhook, format string, notifyApproval, notifyGate bool, secret string, clearSecret bool, currentPassword, newPassword, keepSessionID string) (any, error) {
	return s.UpdateWebUserSelf(userID, webhook, format, notifyApproval, notifyGate, secret, clearSecret, currentPassword, newPassword, keepSessionID)
}

func (s *Service) RequireUnlocked(w http.ResponseWriter) bool { return s.webRequireUnlocked(w) }
func (s *Service) ListPendingApprovals() any {
	list := s.ListApprovals()
	if list == nil {
		return []ApprovalItem{}
	}
	return list
}
func (s *Service) BatchResolveApprovals(ids []string, allow bool, reason string) any {
	return s.ResolveApprovalBatch(ids, allow, reason)
}
func (s *Service) PendingApproval(id string) (any, bool) {
	item, ok := s.approvals.PendingItem(id)
	if !ok {
		return nil, false
	}
	return item, true
}
func (s *Service) ListPendingGates() any {
	list := s.ListPipelineGates()
	if list == nil {
		return []PipelineGateInfo{}
	}
	return list
}
func (s *Service) GateDetail(runID string) (any, bool) {
	for _, g := range s.ListPipelineGates() {
		if g.RunID == runID {
			return s.enrichGateDetail(g), true
		}
	}
	return nil, false
}
func (s *Service) ResolveGate(runID string, allow bool, reason string, vars map[string]string) error {
	return s.ResolvePipelineGate(runID, allow, reason, vars)
}

func (s *Service) BeginAuthnRegister(userID string) (any, error) {
	return s.beginWebAuthnRegister(userID)
}
func (s *Service) FinishAuthnRegister(userID string, response *protocol.ParsedCredentialCreationData) error {
	return s.finishWebAuthnRegister(userID, response)
}
func (s *Service) BeginAuthnLogin(username string) (any, string, error) {
	options, sessionID, err := s.beginWebAuthnLogin(username)
	if err != nil {
		return nil, "", err
	}
	return options.Response, sessionID, nil
}
func (s *Service) FinishAuthnLogin(sessionID string, response *protocol.ParsedCredentialAssertionData) (web.User, error) {
	return s.finishWebAuthnLogin(sessionID, response)
}
func (s *Service) ListPasskeys(userID string) (any, error) {
	list, err := s.listWebPasskeys(userID)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return []WebPasskeyView{}, nil
	}
	return list, nil
}
func (s *Service) DeletePasskey(userID, credID string) error {
	return s.deleteWebPasskey(userID, credID)
}

func (s *Service) PushPublicKey() string { return s.WebPushPublicKey() }
func (s *Service) TestPush(userID string) web.PushTestResult {
	return s.testWebPushOnly(userID)
}
func (s *Service) UnsubscribePush(userID, endpoint string) {
	s.ensureWebPush()
	s.webPush.Mu.Lock()
	defer s.webPush.Mu.Unlock()
	s.webPush.Unsubscribe(userID, endpoint)
	s.persistWebPush(s.webPush)
}
func (s *Service) SubscribePush(userID, endpoint, p256dh, auth string) error {
	s.ensureWebPush()
	s.webPush.Mu.Lock()
	defer s.webPush.Mu.Unlock()
	if err := s.webPush.UpsertSubscription(userID, endpoint, p256dh, auth); err != nil {
		return err
	}
	s.persistWebPush(s.webPush)
	return nil
}

func (s *Service) BuildOverviewPayload() map[string]any {
	ov := s.buildWebOverview()
	st := s.GetWebConsoleSettings()
	return map[string]any{
		"vaultLocked": ov.VaultLocked, "digest": ov.Digest,
		"pendingApprovals": ov.PendingApprovals, "pendingGates": ov.PendingGates,
		"timedOut": ov.TimedOut, "recentFailed": ov.RecentFailed,
		"recentAudit": ov.RecentAudit, "stats7d": ov.Stats7d,
		"serverTime": web.OverviewServerTime(), "requirePasskey": st.RequirePasskey,
		"webOnline": true, "locked": crypto.IsLocked(),
		"publicOrigin": st.PublicOrigin, "rpId": st.RPID,
	}
}
func (s *Service) QueryAuditPage(tool, server, source, decision, keyword string, limit, offset int) (any, int) {
	f := AuditFilter{
		Tool: tool, Server: server, Source: source, Decision: decision,
		Keyword: keyword, Limit: limit, Offset: offset,
	}
	raw, total := s.audit.QueryFilterWithTotal(f)
	rows := make([]WebAuditRow, 0, len(raw))
	for _, e := range raw {
		rows = append(rows, WebAuditRow{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: clip(e.Reason, 160), Ms: e.Ms,
			Params: clip(e.Params, 200),
		})
	}
	return rows, total
}
func (s *Service) TestNotify(userID string) error { return s.TestWebUserWebhook(userID) }
func (s *Service) ListNotifyLog(userID string) any {
	return s.ListNotifyDeliveries(userID)
}
func (s *Service) ListRuns(limit int) any {
	list := s.ListPipelineRuns("", limit)
	if list == nil {
		return []PipelineRunSummary{}
	}
	return list
}
func (s *Service) GetRun(id string) (any, error) {
	run, err := s.GetPipelineRun(id)
	if err != nil {
		return nil, err
	}
	return sanitizePipelineRunForWeb(run), nil
}

func (s *Service) webLoginLocked(username string) bool {
	_, ok := s.webLoginLockUntil(username)
	return ok
}

func (s *Service) webLoginLockUntil(username string) (time.Time, bool) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	return s.webLoginFail.LockUntil(username)
}

func (s *Service) webLoginFailBump(username string) (locked bool, left int) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	return s.webLoginFail.Bump(username, webMaxLoginFail, webLoginLockMins)
}

func (s *Service) webLoginFailClear(username string) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	s.webLoginFail.Clear(username)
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
	sess := s.webSessions.Create(web.SessionUser{ID: u.ID, Username: u.Username, IsAdmin: u.IsAdmin}, r)
	setWebSessionCookie(w, sess.ID, s.webCookieSecure(r))
	writeWebJSON(w, http.StatusOK, map[string]any{
		"token": sess.ID,
		"user":  u.View(),
	})
}
