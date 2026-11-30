package web

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"
)

// Session 登录会话（内存）
type Session struct {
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

// SessionView 给界面看的会话摘要
type SessionView struct {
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

// SessionUser 建会话所需最小用户信息
type SessionUser struct {
	ID       string
	Username string
	IsAdmin  bool
}

// DeviceLabelFromUA 从 UA 推设备标签
func DeviceLabelFromUA(ua string) string {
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

// SessionStore 会话表
type SessionStore struct {
	mu   sync.Mutex
	byID map[string]*Session
}

// NewSessionStore 新建
func NewSessionStore() *SessionStore {
	return &SessionStore{byID: map[string]*Session{}}
}

func newSessionToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// SessionFingerprint 短指纹
func SessionFingerprint(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:4] + "…" + id[len(id)-4:]
}

// ClientIP 取客户端 IP
func ClientIP(r *http.Request) string {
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

// Create 建会话
func (st *SessionStore) Create(u SessionUser, r *http.Request) *Session {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	ua := ""
	ip := ""
	if r != nil {
		ua = storekit.Clip(r.UserAgent(), 180)
		ip = ClientIP(r)
	}
	s := &Session{
		ID: newSessionToken(), UserID: u.ID, Username: u.Username, IsAdmin: u.IsAdmin,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SessionTTL),
		UserAgent: ua, RemoteIP: ip,
	}
	st.byID[s.ID] = s
	return s
}

// Get 取会话并滑动续期
func (st *SessionStore) Get(id string) (*Session, bool) {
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
	now := time.Now()
	s.ExpiresAt = now.Add(SessionTTL)
	s.LastSeenAt = now
	return s, true
}

// Revoke 吊销
func (st *SessionStore) Revoke(id string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.byID, id)
}

// Owned 确认归属且未过期（不续期）
func (st *SessionStore) Owned(id, userID string) bool {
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

// RevokeUser 踢掉某用户全部会话
func (st *SessionStore) RevokeUser(userID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for id, s := range st.byID {
		if s.UserID == userID {
			delete(st.byID, id)
		}
	}
}

// RevokeOthers 踢掉除 keepID 外的会话
func (st *SessionStore) RevokeOthers(userID, keepID string) int {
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

// ListUser 列出会话视图
func (st *SessionStore) ListUser(userID, currentID string) []SessionView {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	out := make([]SessionView, 0)
	for id, s := range st.byID {
		if s.UserID != userID {
			continue
		}
		if now.After(s.ExpiresAt) {
			delete(st.byID, id)
			continue
		}
		out = append(out, SessionView{
			ID: id, Fingerprint: SessionFingerprint(id),
			Device:     DeviceLabelFromUA(s.UserAgent),
			CreatedAt:  s.CreatedAt.Format(time.RFC3339),
			LastSeenAt: s.LastSeenAt.Format(time.RFC3339),
			ExpiresAt:  s.ExpiresAt.Format(time.RFC3339),
			UserAgent:  s.UserAgent, RemoteIP: s.RemoteIP,
			Current: id == currentID,
		})
	}
	for i := range out {
		if out[i].Current && i > 0 {
			out[0], out[i] = out[i], out[0]
			break
		}
	}
	return out
}
