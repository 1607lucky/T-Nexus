package mcp

import (
	"bytes"
	"fmt"
	"strings"

	"TNexus/mcp/web"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

type (
	webAuthnRuntime = web.AuthnRuntime
	webAuthnUser    = web.AuthnUser
)

func decodeWebAuthnCreds(raw []string) []webauthn.Credential {
	return web.DecodeAuthnCreds(raw)
}

func encodeWebAuthnCreds(creds []webauthn.Credential) []string {
	return web.EncodeAuthnCreds(creds)
}

func (s *Service) ensureWebAuthn() (*webAuthnRuntime, error) {
	s.ensureWebConsole()
	s.webMu.Lock()
	st := s.webSettings
	rt := s.webAuthn
	s.webMu.Unlock()

	origin := strings.TrimRight(st.PublicOrigin, "/")
	rpID := strings.TrimSpace(st.RPID)
	if rt != nil && rt.Matches(origin, rpID) {
		return rt, nil
	}
	rt, err := web.NewAuthn(origin, rpID)
	if err != nil {
		return nil, err
	}
	s.webMu.Lock()
	s.webAuthn = rt
	s.webMu.Unlock()
	return rt, nil
}

func (s *Service) webAuthnUserOf(u WebUser) *webAuthnUser {
	return web.AuthnUserOf(u)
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
	options, session, err := rt.WA.BeginRegistration(wu,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationPreferred,
		}),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		return nil, err
	}
	rt.Mu.Lock()
	rt.Pending["reg:"+userID] = session
	rt.Mu.Unlock()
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
	rt.Mu.Lock()
	session := rt.Pending["reg:"+userID]
	delete(rt.Pending, "reg:"+userID)
	rt.Mu.Unlock()
	if session == nil {
		return wrapErr("[denied]", "登记会话已失效，请重试")
	}
	wu := s.webAuthnUserOf(u)
	cred, err := rt.WA.CreateCredential(wu, *session, response)
	if err != nil {
		return err
	}
	creds := append(wu.Creds, *cred)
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
		options, session, err = rt.WA.BeginDiscoverableLogin(
			webauthn.WithUserVerification(protocol.VerificationPreferred),
		)
	} else {
		u, ok := s.findWebUserByUsername(username)
		if !ok || !u.Enabled {
			return nil, "", wrapErr("[denied]", "用户名或通行密钥无效")
		}
		wu := s.webAuthnUserOf(u)
		if len(wu.Creds) == 0 {
			return nil, "", wrapErr("[denied]", "该用户尚未登记通行密钥")
		}
		options, session, err = rt.WA.BeginLogin(wu,
			webauthn.WithUserVerification(protocol.VerificationPreferred),
		)
	}
	if err != nil {
		return nil, "", err
	}
	sessionID := uuid.NewString()
	rt.Mu.Lock()
	rt.Pending["login:"+sessionID] = session
	rt.Mu.Unlock()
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
	rt.Mu.Lock()
	session := rt.Pending["login:"+sessionID]
	delete(rt.Pending, "login:"+sessionID)
	rt.Mu.Unlock()
	if session == nil {
		return WebUser{}, wrapErr("[denied]", "登录会话已失效，请重试")
	}
	// 可发现凭证：UserID 为空，凭 userHandle 定位用户
	if len(session.UserID) == 0 {
		var matched WebUser
		_, _, err := rt.WA.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
			id := string(userHandle)
			u, ok := s.findWebUserByID(id)
			if !ok || !u.Enabled {
				return nil, fmt.Errorf("user not found")
			}
			wu := s.webAuthnUserOf(u)
			found := false
			for _, c := range wu.Creds {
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
	if _, err := rt.WA.ValidateLogin(wu, *session, response); err != nil {
		return WebUser{}, wrapErr("[denied]", "通行密钥校验失败")
	}
	return u, nil
}
