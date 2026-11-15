package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

type webSession struct {
	ID         string
	UserID     string
	Username   string
	IsAdmin    bool
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
	UserAgent  string
	RemoteIP   string
}

// WebSessionView 给界面看的会话摘要（无 token 全文，仅短指纹）
type WebSessionView struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
	Device      string `json:"device,omitempty"`
	CreatedAt   string `json:"createdAt"`
	LastSeenAt  string `json:"lastSeenAt"`
	ExpiresAt   string `json:"expiresAt"`
	UserAgent   string `json:"userAgent,omitempty"`
	RemoteIP    string `json:"remoteIp,omitempty"`
	Current     bool   `json:"current"`
}

func deviceLabelFromUA(ua string) string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return "未知设备"
	}
	osName := "其它系统"
	switch {
	case strings.Contains(ua, "iPhone"):
		osName = "iPhone"
	case strings.Contains(ua, "iPad"):
		osName = "iPad"
	case strings.Contains(ua, "Android"):
		osName = "Android"
	case strings.Contains(ua, "Mac OS"):
		osName = "Mac"
	case strings.Contains(ua, "Windows"):
		osName = "Windows"
	case strings.Contains(ua, "Linux"):
		osName = "Linux"
	}
	browser := "浏览器"
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Chrome/") && !strings.Contains(ua, "Edg/"):
		browser = "Chrome"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Safari/") && !strings.Contains(ua, "Chrome/"):
		browser = "Safari"
	}
	return osName + " · " + browser
}

type webSessionStore struct {
	mu   sync.Mutex
	byID map[string]*webSession
}

func newWebSessionStore() *webSessionStore {
	return &webSessionStore{byID: map[string]*webSession{}}
}

func newSessionToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sessionFingerprint(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:4] + "…" + id[len(id)-4:]
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		return host[:i]
	}
	return host
}

func (st *webSessionStore) create(u WebUser, r *http.Request) *webSession {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	ua := ""
	ip := ""
	if r != nil {
		ua = clip(r.UserAgent(), 180)
		ip = clientIP(r)
	}
	s := &webSession{
		ID: newSessionToken(), UserID: u.ID, Username: u.Username, IsAdmin: u.IsAdmin,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(webSessionTTL),
		UserAgent: ua, RemoteIP: ip,
	}
	st.byID[s.ID] = s
	return s
}

func (st *webSessionStore) get(id string) (*webSession, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.byID[id]
	if !ok {
		return nil, false
	}
	if time.Now().After(s.ExpiresAt) {
		delete(st.byID, id)
		return nil, false
	}
	// 滑动续期
	now := time.Now()
	s.ExpiresAt = now.Add(webSessionTTL)
	s.LastSeenAt = now
	return s, true
}

func (st *webSessionStore) revoke(id string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.byID, id)
}

// owned 不续期：确认会话属于某用户且未过期
func (st *webSessionStore) owned(id, userID string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.byID[id]
	if !ok || s.UserID != userID {
		return false
	}
	if time.Now().After(s.ExpiresAt) {
		delete(st.byID, id)
		return false
	}
	return true
}

func (st *webSessionStore) revokeUser(userID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for id, s := range st.byID {
		if s.UserID == userID {
			delete(st.byID, id)
		}
	}
}

func (st *webSessionStore) revokeOthers(userID, keepID string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	n := 0
	for id, s := range st.byID {
		if s.UserID == userID && id != keepID {
			delete(st.byID, id)
			n++
		}
	}
	return n
}

func (st *webSessionStore) listUser(userID, currentID string) []WebSessionView {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	out := make([]WebSessionView, 0)
	for id, s := range st.byID {
		if s.UserID != userID {
			continue
		}
		if now.After(s.ExpiresAt) {
			delete(st.byID, id)
			continue
		}
		out = append(out, WebSessionView{
			ID: id, Fingerprint: sessionFingerprint(id),
			Device: deviceLabelFromUA(s.UserAgent),
			CreatedAt: s.CreatedAt.Format(time.RFC3339),
			LastSeenAt: s.LastSeenAt.Format(time.RFC3339),
			ExpiresAt: s.ExpiresAt.Format(time.RFC3339),
			UserAgent: s.UserAgent, RemoteIP: s.RemoteIP,
			Current: id == currentID,
		})
	}
	// 当前会话靠前
	for i := range out {
		if out[i].Current && i > 0 {
			out[0], out[i] = out[i], out[0]
			break
		}
	}
	return out
}

func (s *Service) webSessionFromRequest(r *http.Request) (*webSession, bool) {
	s.ensureWebConsole()
	c, err := r.Cookie(webSessionCookie)
	if err != nil || c == nil || strings.TrimSpace(c.Value) == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if tok == "" {
			return nil, false
		}
		return s.webSessions.get(tok)
	}
	return s.webSessions.get(c.Value)
}

func setWebSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     webSessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   int(webSessionTTL.Seconds()),
	})
}

func clearWebSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: webSessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})
}

// ListWebUserSessions 桌面：列出某用户全部在线会话
func (s *Service) ListWebUserSessions(userID string) []WebSessionView {
	s.ensureWebConsole()
	return s.webSessions.listUser(strings.TrimSpace(userID), "")
}

// RevokeWebUserSessions 桌面：踢掉某用户全部会话
func (s *Service) RevokeWebUserSessions(userID string) {
	s.ensureWebConsole()
	s.webSessions.revokeUser(strings.TrimSpace(userID))
}
