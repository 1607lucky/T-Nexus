package mcp

import (
	"strings"

	"TNexus/mcp/web"
)

type (
	NotifyDelivery = web.NotifyDelivery
	notifyLogStore = web.NotifyLogStore
)

const (
	webNotifyLogFile = web.NotifyLogFile
	webNotifyLogMax  = web.NotifyLogMax
)

func (s *Service) ensureNotifyLog() {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.webNotifyLog != nil {
		return
	}
	s.webNotifyLog = web.LoadNotifyLog()
}

func notifyURLHost(raw string) string { return web.URLHost(raw) }

func (s *Service) recordNotifyDelivery(userID, kind, target string, err error) {
	s.ensureNotifyLog()
	s.webNotifyLog.Record(userID, kind, target, err)
}

// ListNotifyDeliveries 当前用户最近投递
func (s *Service) ListNotifyDeliveries(userID string) []NotifyDelivery {
	s.ensureNotifyLog()
	return s.webNotifyLog.List(strings.TrimSpace(userID))
}
