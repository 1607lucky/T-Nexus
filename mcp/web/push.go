package web

import (
	"net/url"
	"os"
	"strings"
	"sync"

	"TNexus/mcp/storekit"

	webpush "github.com/SherClockHolmes/webpush-go"
	"gopkg.in/yaml.v3"
)

// PushFile 浏览器推送订阅与 VAPID 密钥
const PushFile = "web_push.yaml"

// PushSubscription 一条浏览器订阅
type PushSubscription struct {
	Endpoint string `yaml:"endpoint" json:"endpoint"`
	P256dh   string `yaml:"p256dh" json:"p256dh"`
	Auth     string `yaml:"auth" json:"auth"`
	UserID   string `yaml:"userId" json:"userId"`
	Updated  string `yaml:"updated" json:"updated"`
}

// PushStore 推送密钥与订阅表
type PushStore struct {
	Mu         sync.Mutex         `yaml:"-" json:"-"`
	Subs       []PushSubscription `yaml:"subs"`
	PublicKey  string             `yaml:"publicKey"`
	PrivateKey string             `yaml:"privateKey"`
}

// PushTestResult 测试推送结果
type PushTestResult struct {
	Pushed bool   `json:"pushed"`
	Error  string `json:"error,omitempty"`
	Hint   string `json:"hint,omitempty"`
}

// LoadPushStore 从磁盘读取；缺失密钥时生成新 VAPID
func LoadPushStore() *PushStore {
	st := &PushStore{}
	root, err := storekit.HomeDir()
	if err == nil {
		b, err := os.ReadFile(storekit.Join(root, PushFile))
		if err == nil && len(b) > 0 {
			_ = yaml.Unmarshal(b, st)
		}
	}
	if strings.TrimSpace(st.PublicKey) == "" || strings.TrimSpace(st.PrivateKey) == "" {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		if err == nil {
			st.PublicKey = pub
			st.PrivateKey = priv
		}
	}
	return st
}

// Save 写盘（调用方持锁）
func (st *PushStore) Save() error {
	if st == nil {
		return nil
	}
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(st)
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, PushFile), b, 0600)
}

// SubscriberEmail VAPID JWT sub：库会再包一层 mailto:，此处只能传裸邮箱。
func SubscriberEmail(originURL string) string {
	originURL = strings.TrimSpace(originURL)
	if originURL == "" {
		return "webpush@tnexus.local"
	}
	if u, err := url.Parse(originURL); err == nil {
		host := strings.TrimSpace(u.Hostname())
		if host != "" && host != "localhost" && host != "127.0.0.1" {
			return "webpush@" + host
		}
	}
	return "webpush@tnexus.local"
}
