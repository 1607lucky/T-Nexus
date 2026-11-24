package mcp

import (
	"net/http"
	"strings"

	"TNexus/mcp/web"
)

type (
	webSession      = web.Session
	WebSessionView  = web.SessionView
	webSessionStore = web.SessionStore
)

func newWebSessionStore() *webSessionStore { return web.NewSessionStore() }

func deviceLabelFromUA(ua string) string  { return web.DeviceLabelFromUA(ua) }
func sessionFingerprint(id string) string { return web.SessionFingerprint(id) }
func clientIP(r *http.Request) string     { return web.ClientIP(r) }

func (s *Service) webSessionFromRequest(r *http.Request) (*webSession, bool) {
	s.ensureWebConsole()
	c, err := r.Cookie(webSessionCookie)
	if err != nil || c == nil || strings.TrimSpace(c.Value) == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if tok == "" {
			return nil, false
		}
		return s.webSessions.Get(tok)
	}
	return s.webSessions.Get(c.Value)
}

func setWebSessionCookie(w http.ResponseWriter, token string, secure bool) {
	web.SetSessionCookie(w, webSessionCookie, token, webSessionTTL, secure)
}

func clearWebSessionCookie(w http.ResponseWriter) {
	web.ClearSessionCookie(w, webSessionCookie)
}

// ListWebUserSessions 桌面：列出某用户全部在线会话
func (s *Service) ListWebUserSessions(userID string) []WebSessionView {
	s.ensureWebConsole()
	return s.webSessions.ListUser(strings.TrimSpace(userID), "")
}

// RevokeWebUserSessions 桌面：踢掉某用户全部会话
func (s *Service) RevokeWebUserSessions(userID string) {
	s.ensureWebConsole()
	s.webSessions.RevokeUser(strings.TrimSpace(userID))
}
