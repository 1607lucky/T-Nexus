package web

import (
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const (
	NotifyLogFile = "web_notify_log.yaml"
	NotifyLogMax  = 20
)

// NotifyDelivery 通知投递记录（不含密钥与正文全文）
type NotifyDelivery struct {
	At      string `yaml:"at" json:"at"`
	Kind    string `yaml:"kind" json:"kind"`
	OK      bool   `yaml:"ok" json:"ok"`
	Error   string `yaml:"error,omitempty" json:"error,omitempty"`
	URLHost string `yaml:"urlHost,omitempty" json:"urlHost,omitempty"`
}

type notifyLogFile struct {
	ByUser map[string][]NotifyDelivery `yaml:"byUser"`
}

// NotifyLogStore 投递日志
type NotifyLogStore struct {
	Mu     sync.Mutex
	ByUser map[string][]NotifyDelivery
}

// LoadNotifyLog 读盘
func LoadNotifyLog() *NotifyLogStore {
	st := &NotifyLogStore{ByUser: map[string][]NotifyDelivery{}}
	root, err := storekit.HomeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(storekit.Join(root, NotifyLogFile))
	if err != nil || len(b) == 0 {
		return st
	}
	var f notifyLogFile
	if yaml.Unmarshal(b, &f) == nil && f.ByUser != nil {
		st.ByUser = f.ByUser
	}
	return st
}

// URLHost 只取主机名
func URLHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "://"); i >= 0 {
		raw = raw[i+3:]
	}
	if i := strings.IndexAny(raw, "/?"); i >= 0 {
		raw = raw[:i]
	}
	return storekit.Clip(raw, 80)
}

// Record 记一条并落盘
func (st *NotifyLogStore) Record(userID, kind, target string, err error) {
	userID = strings.TrimSpace(userID)
	if userID == "" || st == nil {
		return
	}
	d := NotifyDelivery{
		At:      time.Now().Format(time.RFC3339),
		Kind:    kind,
		OK:      err == nil,
		URLHost: URLHost(target),
	}
	if err != nil {
		d.Error = storekit.Clip(err.Error(), 160)
	}
	st.Mu.Lock()
	list := append([]NotifyDelivery{d}, st.ByUser[userID]...)
	if len(list) > NotifyLogMax {
		list = list[:NotifyLogMax]
	}
	st.ByUser[userID] = list
	snap := notifyLogFile{ByUser: st.ByUser}
	st.Mu.Unlock()
	root, herr := storekit.HomeDir()
	if herr != nil {
		return
	}
	b, merr := yaml.Marshal(snap)
	if merr != nil {
		return
	}
	_ = storekit.WriteFileAtomic(storekit.Join(root, NotifyLogFile), b, 0600)
}

// List 某用户最近投递
func (st *NotifyLogStore) List(userID string) []NotifyDelivery {
	if st == nil {
		return nil
	}
	st.Mu.Lock()
	defer st.Mu.Unlock()
	src := st.ByUser[strings.TrimSpace(userID)]
	out := make([]NotifyDelivery, len(src))
	copy(out, src)
	return out
}
