package mcp

import (
	"time"

	"TNexus/mcp/notify"
)

type (
	Notification      = notify.Notification
	notificationStore = notify.Store
)

const (
	NotifyLevelInfo  = notify.LevelInfo
	NotifyLevelWarn  = notify.LevelWarn
	NotifyLevelError = notify.LevelError

	NotifyKindApproval = notify.KindApproval
	NotifyKindBlocked  = notify.KindBlocked
	NotifyKindPipeline = notify.KindPipeline
	NotifyKindRate     = notify.KindRate
)

func loadNotifications() *notificationStore { return notify.Load() }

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

func (s *Service) ListNotifications(limit int) []Notification {
	return s.notifications.List(limit)
}

func (s *Service) UnreadNotificationCount() int {
	return s.notifications.UnreadCount()
}

func (s *Service) MarkNotificationsRead(ids []string) error {
	return s.notifications.MarkRead(ids)
}

func (s *Service) ClearNotifications() error {
	return s.notifications.Clear()
}
