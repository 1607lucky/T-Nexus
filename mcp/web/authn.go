package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/go-webauthn/webauthn/webauthn"
)

// AuthnRuntime 包装 WebAuthn 库与 pending session
type AuthnRuntime struct {
	Mu      sync.Mutex
	WA      *webauthn.WebAuthn
	RPID    string
	Origin  string
	Pending map[string]*webauthn.SessionData // key: sessionId（登记/登录）
}

// AuthnUser 适配 go-webauthn 的 User 接口
type AuthnUser struct {
	User  User
	Creds []webauthn.Credential
}

// WebAuthnID 用户 ID
func (u *AuthnUser) WebAuthnID() []byte {
	return []byte(u.User.ID)
}

// WebAuthnName 登录名
func (u *AuthnUser) WebAuthnName() string {
	return u.User.Username
}

// WebAuthnDisplayName 显示名
func (u *AuthnUser) WebAuthnDisplayName() string {
	if u.User.DisplayName != "" {
		return u.User.DisplayName
	}
	return u.User.Username
}

// WebAuthnCredentials 已登记凭证
func (u *AuthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.Creds
}

// DecodeAuthnCreds 从落盘字符串解码凭证
func DecodeAuthnCreds(raw []string) []webauthn.Credential {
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

// EncodeAuthnCreds 凭证编码为落盘字符串
func EncodeAuthnCreds(creds []webauthn.Credential) []string {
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

// AuthnUserOf 从用户构造适配器
func AuthnUserOf(u User) *AuthnUser {
	return &AuthnUser{User: u, Creds: DecodeAuthnCreds(u.WebAuthnCreds)}
}

// NewAuthn 按对外地址与 RPID 创建运行时；origin/rpID 变化时需重建。
func NewAuthn(origin, rpID string) (*AuthnRuntime, error) {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return nil, fmt.Errorf("请先在设置中填写对外访问地址（用于通行密钥）")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("对外访问地址无效")
	}
	rpID = strings.TrimSpace(rpID)
	if rpID == "" {
		rpID = u.Hostname()
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "T-Nexus",
		RPID:          rpID,
		RPOrigins:     []string{origin},
	})
	if err != nil {
		return nil, err
	}
	return &AuthnRuntime{
		WA:      wa,
		RPID:    rpID,
		Origin:  origin,
		Pending: map[string]*webauthn.SessionData{},
	}, nil
}

// Matches 当前运行时是否仍匹配设置
func (rt *AuthnRuntime) Matches(origin, rpID string) bool {
	if rt == nil || rt.WA == nil {
		return false
	}
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	rpID = strings.TrimSpace(rpID)
	if rpID == "" {
		if u, err := url.Parse(origin); err == nil {
			rpID = u.Hostname()
		}
	}
	return rt.RPID == rpID && rt.Origin == origin
}
