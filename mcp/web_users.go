package mcp

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ListWebUsers 用户列表
func (s *Service) ListWebUsers() []WebUserView {
	s.ensureWebConsole()
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	out := make([]WebUserView, 0, len(s.webUsers.Users))
	for _, u := range s.webUsers.Users {
		out = append(out, u.View())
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
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	for _, u := range s.webUsers.Users {
		if strings.EqualFold(u.Username, username) {
			return WebUserView{}, wrapErr("[denied]", "用户名已存在")
		}
	}
	u := WebUser{
		ID: uuid.NewString(), Username: username, DisplayName: displayName,
		PasswordHash: string(hash), Enabled: true, IsAdmin: isAdmin,
		CreatedAt: now, UpdatedAt: now,
	}
	s.webUsers.Users = append(s.webUsers.Users, u)
	if err := s.webUsers.SaveLocked(); err != nil {
		return WebUserView{}, err
	}
	return u.View(), nil
}

// UpdateWebUser 更新用户（空密码表示不改密码）
func (s *Service) UpdateWebUser(id, displayName, password, webhookURL string, enabled, isAdmin bool, notifyApproval, notifyGate bool) (WebUserView, error) {
	s.ensureWebConsole()
	id = strings.TrimSpace(id)
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	idx := -1
	for i := range s.webUsers.Users {
		if s.webUsers.Users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return WebUserView{}, wrapErr("[notfound]", "用户不存在")
	}
	u := s.webUsers.Users[idx]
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
	s.webUsers.Users[idx] = u
	if err := s.webUsers.SaveLocked(); err != nil {
		return WebUserView{}, err
	}
	return u.View(), nil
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
	s.webUsers.Mu.Lock()
	idx := -1
	for i := range s.webUsers.Users {
		if s.webUsers.Users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.webUsers.Mu.Unlock()
		return WebUserSelfUpdate{}, wrapErr("[notfound]", "用户不存在")
	}
	u := s.webUsers.Users[idx]
	if !u.Enabled {
		s.webUsers.Mu.Unlock()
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
			s.webUsers.Mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "签名密钥保存失败")
		}
		u.WebhookSecretEnc = enc
	}
	passwordChanged := false
	if pw := strings.TrimSpace(newPassword); pw != "" {
		if strings.TrimSpace(currentPassword) == "" {
			s.webUsers.Mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "修改密码需填写当前密码")
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)) != nil {
			s.webUsers.Mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "当前密码不正确")
		}
		if len(pw) < 8 {
			s.webUsers.Mu.Unlock()
			return WebUserSelfUpdate{}, wrapErr("[denied]", "新密码至少 8 位")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			s.webUsers.Mu.Unlock()
			return WebUserSelfUpdate{}, err
		}
		u.PasswordHash = string(hash)
		passwordChanged = true
	}
	u.UpdatedAt = time.Now().Format(time.RFC3339)
	s.webUsers.Users[idx] = u
	if err := s.webUsers.SaveLocked(); err != nil {
		s.webUsers.Mu.Unlock()
		return WebUserSelfUpdate{}, err
	}
	view := u.View()
	s.webUsers.Mu.Unlock()
	revoked := 0
	if passwordChanged {
		revoked = s.webSessions.RevokeOthers(id, keepSessionID)
	}
	return WebUserSelfUpdate{User: view, PasswordChanged: passwordChanged, SessionsRevoked: revoked}, nil
}

// DeleteWebUser 删除用户
func (s *Service) DeleteWebUser(id string) error {
	s.ensureWebConsole()
	id = strings.TrimSpace(id)
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	next := make([]WebUser, 0, len(s.webUsers.Users))
	found := false
	for _, u := range s.webUsers.Users {
		if u.ID == id {
			found = true
			continue
		}
		next = append(next, u)
	}
	if !found {
		return wrapErr("[notfound]", "用户不存在")
	}
	s.webUsers.Users = next
	if err := s.webUsers.SaveLocked(); err != nil {
		return err
	}
	s.webSessions.RevokeUser(id)
	return nil
}

func (s *Service) findWebUserByUsername(username string) (WebUser, bool) {
	s.ensureWebConsole()
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	for _, u := range s.webUsers.Users {
		if strings.EqualFold(u.Username, username) {
			return u, true
		}
	}
	return WebUser{}, false
}

func (s *Service) findWebUserByID(id string) (WebUser, bool) {
	s.ensureWebConsole()
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	for _, u := range s.webUsers.Users {
		if u.ID == id {
			return u, true
		}
	}
	return WebUser{}, false
}

func (s *Service) updateWebUserCreds(id string, creds []string) error {
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	for i := range s.webUsers.Users {
		if s.webUsers.Users[i].ID == id {
			s.webUsers.Users[i].WebAuthnCreds = creds
			s.webUsers.Users[i].UpdatedAt = time.Now().Format(time.RFC3339)
			return s.webUsers.SaveLocked()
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
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	out := make([]WebUser, 0)
	gate := webNotifyIsGate(kind)
	for _, u := range s.webUsers.Users {
		if gate {
			if u.WantsGateNotify() {
				out = append(out, u)
			}
			continue
		}
		if u.WantsApprovalNotify() {
			out = append(out, u)
		}
	}
	return out
}

// listPushNotifyUsers 浏览器推送受众：不依赖通知地址，只看账号开关与事件类型。
func (s *Service) listPushNotifyUsers(kind string) []WebUser {
	s.ensureWebConsole()
	s.webUsers.Mu.Lock()
	defer s.webUsers.Mu.Unlock()
	out := make([]WebUser, 0)
	gate := webNotifyIsGate(kind)
	for _, u := range s.webUsers.Users {
		if gate {
			if u.NotifyGateEnabled() {
				out = append(out, u)
			}
			continue
		}
		if u.NotifyApprovalEnabled() {
			out = append(out, u)
		}
	}
	return out
}
