package web

import "strings"

// User 远程审核用户（密码只存哈希）
type User struct {
	ID               string   `yaml:"id" json:"id"`
	Username         string   `yaml:"username" json:"username"`
	DisplayName      string   `yaml:"displayName,omitempty" json:"displayName,omitempty"`
	PasswordHash     string   `yaml:"passwordHash" json:"-"`
	Enabled          bool     `yaml:"enabled" json:"enabled"`
	IsAdmin          bool     `yaml:"isAdmin" json:"isAdmin"`
	WebhookURL       string   `yaml:"webhookUrl,omitempty" json:"webhookUrl,omitempty"`
	NotifyFormat     string   `yaml:"notifyFormat,omitempty" json:"notifyFormat,omitempty"`
	WebhookSecretEnc string   `yaml:"webhookSecretEnc,omitempty" json:"-"`
	NotifyOnApproval *bool    `yaml:"notifyOnApproval,omitempty" json:"notifyOnApproval,omitempty"`
	NotifyOnGate     *bool    `yaml:"notifyOnGate,omitempty" json:"notifyOnGate,omitempty"`
	WebAuthnCreds    []string `yaml:"webAuthnCreds,omitempty" json:"-"`
	CreatedAt        string   `yaml:"createdAt" json:"createdAt"`
	UpdatedAt        string   `yaml:"updatedAt" json:"updatedAt"`
}

// UserView 给界面的用户（无哈希）
type UserView struct {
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

// UserViewOf 从完整用户生成视图
func UserViewOf(u User) UserView {
	notifyA := true
	if u.NotifyOnApproval != nil {
		notifyA = *u.NotifyOnApproval
	}
	notifyG := true
	if u.NotifyOnGate != nil {
		notifyG = *u.NotifyOnGate
	}
	fmtName := strings.TrimSpace(u.NotifyFormat)
	if fmtName != "bot" {
		fmtName = "json"
	}
	return UserView{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
		Enabled: u.Enabled, IsAdmin: u.IsAdmin, WebhookURL: u.WebhookURL,
		NotifyFormat: fmtName, HasWebhookSecret: strings.TrimSpace(u.WebhookSecretEnc) != "",
		NotifyOnApproval: notifyA, NotifyOnGate: notifyG,
		HasWebAuthn: len(u.WebAuthnCreds) > 0, PasskeyCount: len(u.WebAuthnCreds),
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}
