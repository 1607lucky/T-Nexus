package mcp

import (
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// 通知等级与类别：界面铃铛按等级着色，按 kind 归类。
const (
	NotifyLevelInfo  = "info"
	NotifyLevelWarn  = "warn"
	NotifyLevelError = "error"

	NotifyKindApproval = "approval"
	NotifyKindBlocked  = "blocked"
	NotifyKindPipeline = "pipeline"
	NotifyKindRate     = "rate"
)

// notificationKeep 通知保留条数：只保留最近的，防止文件无限增长。
const notificationKeep = 200

// Notification 一条应用内通知（审批积压 / 危险命中 / 流水线失败 / 限流）
type Notification struct {
	ID    string `yaml:"id" json:"id"`
	Time  string `yaml:"time" json:"time"`
	Level string `yaml:"level" json:"level"`
	Kind  string `yaml:"kind" json:"kind"`
	Title string `yaml:"title" json:"title"`
	Body  string `yaml:"body,omitempty" json:"body,omitempty"`
	// Ref 关联对象：审批 id / 运行 id，便于界面跳转
	Ref  string `yaml:"ref,omitempty" json:"ref,omitempty"`
	Read bool   `yaml:"read" json:"read"`
}

type notificationFile struct {
	Items []Notification `yaml:"items"`
}

type notificationStore struct {
	mu    sync.Mutex
	items []Notification
}

func loadNotifications() *notificationStore {
	st := &notificationStore{}
	path, err := homeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(join(path, notificationsFile))
	if err != nil {
		return st
	}
	var f notificationFile
	if yaml.Unmarshal(b, &f) == nil {
		st.items = f.Items
	}
	return st
}

func (st *notificationStore) saveLocked() error {
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(notificationFile{Items: st.items})
	if err != nil {
		return err
	}
	return writeFileAtomic(join(root, notificationsFile), b, 0600)
}

// Add 追加一条通知（最新的在前）并落盘。id/time 在这里补全，
// 并把补齐后的副本返回，便于调用方推送带 id 的事件。
func (st *notificationStore) Add(n Notification) Notification {
	st.mu.Lock()
	defer st.mu.Unlock()
	if n.ID == "" {
		n.ID = "ntf_" + uuid.NewString()[:10]
	}
	if n.Time == "" {
		n.Time = time.Now().Format(time.RFC3339)
	}
	if n.Level == "" {
		n.Level = NotifyLevelInfo
	}
	st.items = append([]Notification{n}, st.items...)
	if len(st.items) > notificationKeep {
		st.items = st.items[:notificationKeep]
	}
	_ = st.saveLocked()
	return n
}

func (st *notificationStore) List(limit int) []Notification {
	st.mu.Lock()
	defer st.mu.Unlock()
	if limit <= 0 || limit > notificationKeep {
		limit = 50
	}
	n := len(st.items)
	if n > limit {
		n = limit
	}
	out := make([]Notification, n)
	copy(out, st.items[:n])
	return out
}

func (st *notificationStore) UnreadCount() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	c := 0
	for _, it := range st.items {
		if !it.Read {
			c++
		}
	}
	return c
}

// MarkRead 标记已读；ids 为空表示全部已读。
func (st *notificationStore) MarkRead(ids []string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			want[id] = true
		}
	}
	for i := range st.items {
		if len(want) == 0 || want[st.items[i].ID] {
			st.items[i].Read = true
		}
	}
	return st.saveLocked()
}

func (st *notificationStore) Clear() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.items = nil
	return st.saveLocked()
}

// notify 发布一条通知：落盘 + 推送 Wails 事件。同一 key 在 throttle 内只发一次。
func (s *Service) notify(level, kind, title, body, ref string, throttle time.Duration, throttleKey string) {
	if throttle > 0 && throttleKey != "" {
		s.notifyMu.Lock()
		if s.notifySeen == nil {
			s.notifySeen = map[string]time.Time{}
		}
		now := time.Now()
		if last, ok := s.notifySeen[throttleKey]; ok && now.Sub(last) < throttle {
			s.notifyMu.Unlock()
			return
		}
		s.notifySeen[throttleKey] = now
		s.notifyMu.Unlock()
	}
	n := Notification{Level: level, Kind: kind, Title: title, Body: clip(body, 800), Ref: ref}
	n = s.notifications.Add(n)
	if s.emit != nil {
		s.emit("notify:new", n)
	}
}

// ListNotifications 供界面拉取通知列表
func (s *Service) ListNotifications(limit int) []Notification {
	return s.notifications.List(limit)
}

// UnreadNotificationCount 未读通知数（铃铛角标）
func (s *Service) UnreadNotificationCount() int {
	return s.notifications.UnreadCount()
}

// MarkNotificationsRead 标记已读（空 ids = 全部）
func (s *Service) MarkNotificationsRead(ids []string) error {
	return s.notifications.MarkRead(ids)
}

// ClearNotifications 清空通知
func (s *Service) ClearNotifications() error {
	return s.notifications.Clear()
}
