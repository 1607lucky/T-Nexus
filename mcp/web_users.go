package mcp

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/crypto"
	"TNexus/data"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

// WebUser 远程审核用户（密码只存哈希）
type WebUser struct {
	ID           string            `yaml:"id" json:"id"`
	Username     string            `yaml:"username" json:"username"`
	DisplayName  string            `yaml:"displayName,omitempty" json:"displayName,omitempty"`
	PasswordHash string            `yaml:"passwordHash" json:"-"`
	Enabled      bool              `yaml:"enabled" json:"enabled"`
	IsAdmin      bool              `yaml:"isAdmin" json:"isAdmin"`
	// WebhookURL 待办通知地址；空表示不推
	WebhookURL string `yaml:"webhookUrl,omitempty" json:"webhookUrl,omitempty"`
	// NotifyFormat: json=通用 JSON；bot=协作机器人文本（兼容常见群机器人 Webhook）
	NotifyFormat string `yaml:"notifyFormat,omitempty" json:"notifyFormat,omitempty"`
	// WebhookSecretEnc 机器人签名密钥（SealLocal 密文）；空表示不签名
	WebhookSecretEnc string `yaml:"webhookSecretEnc,omitempty" json:"-"`
	// NotifyOnApproval / NotifyOnGate 默认 true
	NotifyOnApproval *bool `yaml:"notifyOnApproval,omitempty" json:"notifyOnApproval,omitempty"`
	NotifyOnGate     *bool `yaml:"notifyOnGate,omitempty" json:"notifyOnGate,omitempty"`
	// WebAuthnCreds 已登记通行密钥（序列化 JSON 字符串）
	WebAuthnCreds []string `yaml:"webAuthnCreds,omitempty" json:"-"`
	CreatedAt     string   `yaml:"createdAt" json:"createdAt"`
	UpdatedAt     string   `yaml:"updatedAt" json:"updatedAt"`
}

// WebUserView 给界面的用户（无哈希）
type WebUserView struct {
	ID               string `json:"id"`
	Username         string `json:"username"`
	DisplayName      string `json:"displayName,omitempty"`
	Enabled          bool   `json:"enabled"`
	IsAdmin          bool   `json:"isAdmin"`
	WebhookURL       string `json:"webhookUrl,omitempty"`
	NotifyFormat     string `json:"notifyFormat,omitempty"`
	HasWebhookSecret bool   `json:"hasWebhookSecret"`
	NotifyOnApproval bool   `json:"notifyOnApproval"`
	NotifyOnGate     bool   `json:"notifyOnGate"`
	HasWebAuthn      bool   `json:"hasWebAuthn"`
	PasskeyCount     int    `json:"passkeyCount"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
}

type webUserStore struct {
	mu    sync.Mutex
	users []WebUser
}

type webUsersYAML struct {
	Users []WebUser `yaml:"users"`
}

func loadWebUsers() *webUserStore {
	st := &webUserStore{users: []WebUser{}}
	root, err := homeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(join(root, webUsersFile))
	if err != nil || len(b) == 0 {
		return st
	}
	var f webUsersYAML
	if err := yaml.Unmarshal(b, &f); err != nil {
		return st
	}
	st.users = f.Users
	return st
}

func (st *webUserStore) saveLocked() error {
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(webUsersYAML{Users: st.users})
	if err != nil {
		return err
	}
	return data.WriteFileAtomic(join(root, webUsersFile), b, 0600)
}

func (u WebUser) view() WebUserView {
	notifyA := true
	if u.NotifyOnApproval != nil {
		notifyA = *u.NotifyOnApproval
	}
	notifyG := true
	if u.NotifyOnGate != nil {
		notifyG = *u.NotifyOnGate
	}
	fmt := strings.TrimSpace(u.NotifyFormat)
	if fmt != "bot" {
		fmt = "json"
	}
	return WebUserView{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
		Enabled: u.Enabled, IsAdmin: u.IsAdmin, WebhookURL: u.WebhookURL,
		NotifyFormat: fmt, HasWebhookSecret: strings.TrimSpace(u.WebhookSecretEnc) != "",
		NotifyOnApproval: notifyA, NotifyOnGate: notifyG,
		HasWebAuthn: len(u.WebAuthnCreds) > 0, PasskeyCount: len(u.WebAuthnCreds),
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

// webhookSecretPlain 解密签名密钥；未配置返回空串。
// 已配置但本机锁定/解密失败时返回错误，避免静默漏签导致对端报「sign match fail」。
func (u WebUser) webhookSecretPlain() (string, error) {
	enc := strings.TrimSpace(u.WebhookSecretEnc)
	if enc == "" {
		return "", nil
	}
	if crypto.IsLocked() {
		return "", fmt.Errorf("本机已锁定，无法使用已保存的签名密钥，请先在桌面解锁")
	}
	plain, err := crypto.RevealLocal(enc)
	if err != nil {
		return "", fmt.Errorf("签名密钥无法解密，请在通知设置中重新填写")
	}
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", fmt.Errorf("签名密钥为空，请重新填写")
	}
	return plain, nil
}

func sealWebhookSecret(plain string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	return crypto.SealLocal(plain)
}

func normalizeNotifyFormat(v string) string {
	if strings.TrimSpace(v) == "bot" {
		return "bot"
	}
	return "json"
}

func (u WebUser) notifyApprovalEnabled() bool {
	if !u.Enabled {
		return false
	}
	if u.NotifyOnApproval == nil {
		return true
	}
	return *u.NotifyOnApproval
}

func (u WebUser) notifyGateEnabled() bool {
	if !u.Enabled {
		return false
	}
	if u.NotifyOnGate == nil {
		return true
	}
	return *u.NotifyOnGate
}

func (u WebUser) wantsApprovalNotify() bool {
	return strings.TrimSpace(u.WebhookURL) != "" && u.notifyApprovalEnabled()
}

func (u WebUser) wantsGateNotify() bool {
	return strings.TrimSpace(u.WebhookURL) != "" && u.notifyGateEnabled()
}

// ListWebUsers 用户列表
func (s *Service) ListWebUsers() []WebUserView {
	s.ensureWebConsole()
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	out := make([]WebUserView, 0, len(s.webUsers.users))
	for _, u := range s.webUsers.users {
		out = append(out, u.view())
	}
	return out
}

// CreateWebUser 新建远程审核用户
func (s *Service) CreateWebUser(username, password, displayName string, isAdmin bool) (WebUserView, error) {
	s.ensureWebConsole()
	username = strings.TrimSpace(username)
	password = strings.TrimSpace(password)
	displayName = strings.TrimSpace(displayName)
	if username == "" || password == "" {
		return WebUserView{}, wrapErr("[denied]", "用户名与密码不能为空")
	}
	if len(password) < 8 {
		return WebUserView{}, wrapErr("[denied]", "密码至少 8 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return WebUserView{}, err
	}
	now := time.Now().Format(time.RFC3339)
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	for _, u := range s.webUsers.users {
		if strings.EqualFold(u.Username, username) {
			return WebUserView{}, wrapErr("[denied]", "用户名已存在")
		}
	}
	u := WebUser{
		ID: uuid.NewString(), Username: username, DisplayName: displayName,
		PasswordHash: string(hash), Enabled: true, IsAdmin: isAdmin,
		CreatedAt: now, UpdatedAt: now,
	}
	s.webUsers.users = append(s.webUsers.users, u)
	if err := s.webUsers.saveLocked(); err != nil {
		return WebUserView{}, err
	}
	return u.view(), nil
}

// UpdateWebUser 更新用户（空密码表示不改密码）
func (s *Service) UpdateWebUser(id, displayName, password, webhookURL string, enabled, isAdmin bool, notifyApproval, notifyGate bool) (WebUserView, error) {
	s.ensureWebConsole()
	id = strings.TrimSpace(id)
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	idx := -1
	for i := range s.webUsers.users {
		if s.webUsers.users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return WebUserView{}, wrapErr("[notfound]", "用户不存在")
	}
	u := s.webUsers.users[idx]
	u.DisplayName = strings.TrimSpace(displayName)
	u.WebhookURL = strings.TrimSpace(webhookURL)
	u.Enabled = enabled
	u.IsAdmin = isAdmin
	na, ng := notifyApproval, notifyGate
	u.NotifyOnApproval = &na
	u.NotifyOnGate = &ng
	if pw := strings.TrimSpace(password); pw != "" {
		if len(pw) < 8 {
			return WebUserView{}, wrapErr("[denied]", "密码至少 8 位")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			return WebUserView{}, err
		}
		u.PasswordHash = string(hash)
	}
	u.UpdatedAt = time.Now().Format(time.RFC3339)
	s.webUsers.users[idx] = u
	if err := s.webUsers.saveLocked(); err != nil {
		return WebUserView{}, err
	}
	return u.view(), nil
}

// WebUserSelfUpdate 用户自助更新结果
type WebUserSelfUpdate struct {
	User            WebUserView `json:"user"`
	PasswordChanged bool        `json:"passwordChanged"`
	SessionsRevoked int         `json:"sessionsRevoked,omitempty"`
}

// UpdateWebUserSelf 用户在 Web 端改自己的通知与密码（不能改角色/启用态）
// keepSessionID 改密时保留的当前会话；空则踢掉该用户全部会话。
// webhookSecret 非空则更新签名密钥；clearWebhookSecret 为 true 则清除（优先于更新）。
func (s *Service) UpdateWebUserSelf(id, webhookURL, notifyFormat string, notifyApproval, notifyGate bool, webhookSecret string, clearWebhookSecret bool, currentPassword, newPassword, keepSessionID string) (WebUserSelfUpdate, error) {
	s.ensureWebConsole()
	id = strings.TrimSpace(id)
	s.webUsers.mu.Lock()
	idx := -1
	for i := range s.webUsers.users {
		if s.webUsers.users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.webUsers.mu.Unlock()
		return WebUserSelfUpdate{}, wrapErr("[notfound]", "用户不存在")
	}
	u := s.webUsers.users[idx]
	if !u.Enabled {
		s.webUsers.mu.Unlock()
		return WebUserSelfUpdate{}, wrapErr("[denied]", "账号已停用")
	}
	u.WebhookURL = strings.TrimSpace(webhookURL)
	u.NotifyFormat = normalizeNotifyFormat(notifyFormat)
	na, ng := notifyApproval, notifyGate
	u.NotifyOnApproval = &na
	u.NotifyOnGate = &ng
	if clearWebhookSecret {
		u.WebhookSecretEnc = ""
	} else if strings.TrimSpace(webhookSecret) != "" {
		enc, err := sealWebhookSecret(webhookSecret)
		if err != nil {
			s.webUsers.mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "签名密钥保存失败")
		}
		u.WebhookSecretEnc = enc
	}
	passwordChanged := false
	if pw := strings.TrimSpace(newPassword); pw != "" {
		if strings.TrimSpace(currentPassword) == "" {
			s.webUsers.mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "修改密码需填写当前密码")
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)) != nil {
			s.webUsers.mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "当前密码不正确")
		}
		if len(pw) < 8 {
			s.webUsers.mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "新密码至少 8 位")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			s.webUsers.mu.Unlock()
			return WebUserSelfUpdate{}, err
		}
		u.PasswordHash = string(hash)
		passwordChanged = true
	}
	u.UpdatedAt = time.Now().Format(time.RFC3339)
	s.webUsers.users[idx] = u
	if err := s.webUsers.saveLocked(); err != nil {
		s.webUsers.mu.Unlock()
		return WebUserSelfUpdate{}, err
	}
	view := u.view()
	s.webUsers.mu.Unlock()
	revoked := 0
	if passwordChanged {
		revoked = s.webSessions.revokeOthers(id, keepSessionID)
	}
	return WebUserSelfUpdate{User: view, PasswordChanged: passwordChanged, SessionsRevoked: revoked}, nil
}

// DeleteWebUser 删除用户
func (s *Service) DeleteWebUser(id string) error {
	s.ensureWebConsole()
	id = strings.TrimSpace(id)
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	next := make([]WebUser, 0, len(s.webUsers.users))
	found := false
	for _, u := range s.webUsers.users {
		if u.ID == id {
			found = true
			continue
		}
		next = append(next, u)
	}
	if !found {
		return wrapErr("[notfound]", "用户不存在")
	}
	s.webUsers.users = next
	if err := s.webUsers.saveLocked(); err != nil {
		return err
	}
	s.webSessions.revokeUser(id)
	return nil
}

func (s *Service) findWebUserByUsername(username string) (WebUser, bool) {
	s.ensureWebConsole()
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	for _, u := range s.webUsers.users {
		if strings.EqualFold(u.Username, username) {
			return u, true
		}
	}
	return WebUser{}, false
}

func (s *Service) findWebUserByID(id string) (WebUser, bool) {
	s.ensureWebConsole()
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	for _, u := range s.webUsers.users {
		if u.ID == id {
			return u, true
		}
	}
	return WebUser{}, false
}

func (s *Service) updateWebUserCreds(id string, creds []string) error {
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	for i := range s.webUsers.users {
		if s.webUsers.users[i].ID == id {
			s.webUsers.users[i].WebAuthnCreds = creds
			s.webUsers.users[i].UpdatedAt = time.Now().Format(time.RFC3339)
			return s.webUsers.saveLocked()
		}
	}
	return wrapErr("[notfound]", "用户不存在")
}

func webNotifyIsGate(kind string) bool {
	k := strings.TrimSpace(kind)
	return k == "gate" || k == "pipeline_gate"
}

func (s *Service) listWebhookUsers(kind string) []WebUser {
	s.ensureWebConsole()
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	out := make([]WebUser, 0)
	gate := webNotifyIsGate(kind)
	for _, u := range s.webUsers.users {
		if gate {
			if u.wantsGateNotify() {
				out = append(out, u)
			}
			continue
		}
		if u.wantsApprovalNotify() {
			out = append(out, u)
		}
	}
	return out
}

// listPushNotifyUsers 浏览器推送受众：不依赖通知地址，只看账号开关与事件类型。
func (s *Service) listPushNotifyUsers(kind string) []WebUser {
	s.ensureWebConsole()
	s.webUsers.mu.Lock()
	defer s.webUsers.mu.Unlock()
	out := make([]WebUser, 0)
	gate := webNotifyIsGate(kind)
	for _, u := range s.webUsers.users {
		if gate {
			if u.notifyGateEnabled() {
				out = append(out, u)
			}
			continue
		}
		if u.notifyApprovalEnabled() {
			out = append(out, u)
		}
	}
	return out
}
