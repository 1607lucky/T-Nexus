package mcp

import (
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/data"

	"gopkg.in/yaml.v3"
)

const webNotifyLogFile = "web_notify_log.yaml"
const webNotifyLogMax = 20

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

type notifyLogStore struct {
	mu     sync.Mutex
	byUser map[string][]NotifyDelivery
}

func (s *Service) ensureNotifyLog() {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.webNotifyLog != nil {
		return
	}
	st := &notifyLogStore{byUser: map[string][]NotifyDelivery{}}
	root, err := homeDir()
	if err == nil {
		b, err := os.ReadFile(join(root, webNotifyLogFile))
		if err == nil && len(b) > 0 {
			var f notifyLogFile
			if yaml.Unmarshal(b, &f) == nil && f.ByUser != nil {
				st.byUser = f.ByUser
			}
		}
	}
	s.webNotifyLog = st
}

func notifyURLHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "://"); i >= 0 {
		raw = raw[i+3:]
	}
	if i := strings.IndexAny(raw, "/?"); i >= 0 {
		raw = raw[:i]
	}
	return clip(raw, 80)
}

func (s *Service) recordNotifyDelivery(userID, kind, target string, err error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return
	}
	s.ensureNotifyLog()
	d := NotifyDelivery{
		At:      time.Now().Format(time.RFC3339),
		Kind:    kind,
		OK:      err == nil,
		URLHost: notifyURLHost(target),
	}
	if err != nil {
		d.Error = clip(err.Error(), 160)
	}
	s.webNotifyLog.mu.Lock()
	list := append([]NotifyDelivery{d}, s.webNotifyLog.byUser[userID]...)
	if len(list) > webNotifyLogMax {
		list = list[:webNotifyLogMax]
	}
	s.webNotifyLog.byUser[userID] = list
	snap := notifyLogFile{ByUser: s.webNotifyLog.byUser}
	s.webNotifyLog.mu.Unlock()
	root, herr := homeDir()
	if herr != nil {
		return
	}
	b, merr := yaml.Marshal(snap)
	if merr != nil {
		return
	}
	_ = data.WriteFileAtomic(join(root, webNotifyLogFile), b, 0600)
}

// ListNotifyDeliveries 当前用户最近投递
func (s *Service) ListNotifyDeliveries(userID string) []NotifyDelivery {
	s.ensureNotifyLog()
	s.webNotifyLog.mu.Lock()
	defer s.webNotifyLog.mu.Unlock()
	src := s.webNotifyLog.byUser[strings.TrimSpace(userID)]
	out := make([]NotifyDelivery, len(src))
	copy(out, src)
	return out
}
