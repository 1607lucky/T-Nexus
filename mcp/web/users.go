package web

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"TNexus/crypto"
	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

// UserStore 远程审核用户表
type UserStore struct {
	Mu    sync.Mutex
	Users []User
}

type usersYAML struct {
	Users []User `yaml:"users"`
}

// LoadUserStore 读盘
func LoadUserStore() *UserStore {
	st := &UserStore{Users: []User{}}
	root, err := storekit.HomeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(storekit.Join(root, UsersFile))
	if err != nil || len(b) == 0 {
		return st
	}
	var f usersYAML
	if err := yaml.Unmarshal(b, &f); err != nil {
		return st
	}
	st.Users = f.Users
	return st
}

// SaveLocked 写盘（调用方持锁）
func (st *UserStore) SaveLocked() error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(usersYAML{Users: st.Users})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, UsersFile), b, 0600)
}

// View 给界面的用户视图
func (u User) View() UserView {
	return UserViewOf(u)
}

// WebhookSecretPlain 解密签名密钥
func (u User) WebhookSecretPlain() (string, error) {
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

// SealWebhookSecret 加密签名密钥
func SealWebhookSecret(plain string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	return crypto.SealLocal(plain)
}

// NotifyApprovalEnabled 是否推审批
func (u User) NotifyApprovalEnabled() bool {
	if !u.Enabled {
		return false
	}
	if u.NotifyOnApproval == nil {
		return true
	}
	return *u.NotifyOnApproval
}

// NotifyGateEnabled 是否推卡点
func (u User) NotifyGateEnabled() bool {
	if !u.Enabled {
		return false
	}
	if u.NotifyOnGate == nil {
		return true
	}
	return *u.NotifyOnGate
}

// WantsApprovalNotify 有地址且开启审批通知
func (u User) WantsApprovalNotify() bool {
	return strings.TrimSpace(u.WebhookURL) != "" && u.NotifyApprovalEnabled()
}

// WantsGateNotify 有地址且开启卡点通知
func (u User) WantsGateNotify() bool {
	return strings.TrimSpace(u.WebhookURL) != "" && u.NotifyGateEnabled()
}
