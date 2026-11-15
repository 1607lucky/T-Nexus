package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// webAuthnRuntime 包装库与 pending session
type webAuthnRuntime struct {
	mu      sync.Mutex
	wa      *webauthn.WebAuthn
	rpID    string
	origin  string
	pending map[string]*webauthn.SessionData // key: sessionId（登记/登录）
}

type webAuthnUser struct {
	user  WebUser
	creds []webauthn.Credential
}

func (u *webAuthnUser) WebAuthnID() []byte {
	return []byte(u.user.ID)
}

func (u *webAuthnUser) WebAuthnName() string {
	return u.user.Username
}

func (u *webAuthnUser) WebAuthnDisplayName() string {
	if u.user.DisplayName != "" {
		return u.user.DisplayName
	}
	return u.user.Username
}

func (u *webAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.creds
}

func decodeWebAuthnCreds(raw []string) []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(raw))
	for _, s := range raw {
		var c webauthn.Credential
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			continue
		}
		if json.Unmarshal(b, &c) != nil {
			continue
		}
		out = append(out, c)
	}
	return out
}

func encodeWebAuthnCreds(creds []webauthn.Credential) []string {
	out := make([]string, 0, len(creds))
	for _, c := range creds {
		b, err := json.Marshal(c)
		if err != nil {
			continue
		}
		out = append(out, base64.StdEncoding.EncodeToString(b))
	}
	return out
}

func (s *Service) ensureWebAuthn() (*webAuthnRuntime, error) {
	s.ensureWebConsole()
	s.webMu.Lock()
	st := s.webSettings
	rt := s.webAuthn
	s.webMu.Unlock()

	origin := strings.TrimRight(st.PublicOrigin, "/")
	if origin == "" {
		return nil, fmt.Errorf("请先在设置中填写对外访问地址（用于通行密钥）")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("对外访问地址无效")
	}
	rpID := strings.TrimSpace(st.RPID)
	if rpID == "" {
		rpID = u.Hostname()
	}
	if rt != nil && rt.rpID == rpID && rt.origin == origin && rt.wa != nil {
		return rt, nil
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "T-Nexus",
		RPID:          rpID,
		RPOrigins:     []string{origin},
	})
	if err != nil {
		return nil, err
	}
	rt = &webAuthnRuntime{wa: wa, rpID: rpID, origin: origin, pending: map[string]*webauthn.SessionData{}}
	s.webMu.Lock()
	s.webAuthn = rt
	s.webMu.Unlock()
	return rt, nil
}

func (s *Service) webAuthnUserOf(u WebUser) *webAuthnUser {
	return &webAuthnUser{user: u, creds: decodeWebAuthnCreds(u.WebAuthnCreds)}
}

func (s *Service) beginWebAuthnRegister(userID string) (*protocol.CredentialCreation, error) {
	rt, err := s.ensureWebAuthn()
	if err != nil {
		return nil, err
	}
	u, ok := s.findWebUserByID(userID)
	if !ok || !u.Enabled {
		return nil, wrapErr("[denied]", "用户不可用")
	}
	wu := s.webAuthnUserOf(u)
	// 要求可发现凭证，登录时无需先填用户名（ResidentKey 须在 AuthenticatorSelection 之后应用）
	options, session, err := rt.wa.BeginRegistration(wu,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationPreferred,
		}),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return nil, err
	}
	rt.mu.Lock()
	rt.pending["reg:"+userID] = session
	rt.mu.Unlock()
	return options, nil
}

func (s *Service) finishWebAuthnRegister(userID string, response *protocol.ParsedCredentialCreationData) error {
	rt, err := s.ensureWebAuthn()
	if err != nil {
		return err
	}
	u, ok := s.findWebUserByID(userID)
	if !ok {
		return wrapErr("[notfound]", "用户不存在")
	}
	rt.mu.Lock()
	session := rt.pending["reg:"+userID]
	delete(rt.pending, "reg:"+userID)
	rt.mu.Unlock()
	if session == nil {
		return wrapErr("[denied]", "登记会话已失效，请重试")
	}
	wu := s.webAuthnUserOf(u)
	cred, err := rt.wa.CreateCredential(wu, *session, response)
	if err != nil {
		return err
	}
	creds := append(wu.creds, *cred)
	return s.updateWebUserCreds(userID, encodeWebAuthnCreds(creds))
}

// beginWebAuthnLogin 发起通行密钥登录。username 可空：空则走可发现凭证（免用户名）。
// 返回 sessionID 供 finish 使用。
func (s *Service) beginWebAuthnLogin(username string) (*protocol.CredentialAssertion, string, error) {
	rt, err := s.ensureWebAuthn()
	if err != nil {
		return nil, "", err
	}
	username = strings.TrimSpace(username)
	var (
		options *protocol.CredentialAssertion
		session *webauthn.SessionData
	)
	if username == "" {
		options, session, err = rt.wa.BeginDiscoverableLogin(
			webauthn.WithUserVerification(protocol.VerificationPreferred),
		)
	} else {
		u, ok := s.findWebUserByUsername(username)
		if !ok || !u.Enabled {
			return nil, "", wrapErr("[denied]", "用户名或通行密钥无效")
		}
		wu := s.webAuthnUserOf(u)
		if len(wu.creds) == 0 {
			return nil, "", wrapErr("[denied]", "该用户尚未登记通行密钥")
		}
		options, session, err = rt.wa.BeginLogin(wu,
			webauthn.WithUserVerification(protocol.VerificationPreferred),
		)
	}
	if err != nil {
		return nil, "", err
	}
	sessionID := uuid.NewString()
	rt.mu.Lock()
	rt.pending["login:"+sessionID] = session
	rt.mu.Unlock()
	return options, sessionID, nil
}

func (s *Service) finishWebAuthnLogin(sessionID string, response *protocol.ParsedCredentialAssertionData) (WebUser, error) {
	rt, err := s.ensureWebAuthn()
	if err != nil {
		return WebUser{}, err
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return WebUser{}, wrapErr("[denied]", "缺少登录会话")
	}
	rt.mu.Lock()
	session := rt.pending["login:"+sessionID]
	delete(rt.pending, "login:"+sessionID)
	rt.mu.Unlock()
	if session == nil {
		return WebUser{}, wrapErr("[denied]", "登录会话已失效，请重试")
	}
	// 可发现凭证：UserID 为空，凭 userHandle 定位用户
	if len(session.UserID) == 0 {
		var matched WebUser
		_, _, err := rt.wa.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
			id := string(userHandle)
			u, ok := s.findWebUserByID(id)
			if !ok || !u.Enabled {
				return nil, fmt.Errorf("user not found")
			}
			wu := s.webAuthnUserOf(u)
			found := false
			for _, c := range wu.creds {
				if bytes.Equal(c.ID, rawID) {
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("credential not found")
			}
			matched = u
			return wu, nil
		}, *session, response)
		if err != nil {
			return WebUser{}, wrapErr("[denied]", "通行密钥校验失败")
		}
		if matched.ID == "" {
			return WebUser{}, wrapErr("[denied]", "通行密钥校验失败")
		}
		return matched, nil
	}
	u, ok := s.findWebUserByID(string(session.UserID))
	if !ok || !u.Enabled {
		return WebUser{}, wrapErr("[denied]", "用户不可用")
	}
	wu := s.webAuthnUserOf(u)
	if _, err := rt.wa.ValidateLogin(wu, *session, response); err != nil {
		return WebUser{}, wrapErr("[denied]", "通行密钥校验失败")
	}
	return u, nil
}
