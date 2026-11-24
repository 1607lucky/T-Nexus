package mcp

import (
	"TNexus/crypto"
	"TNexus/mcp/web"
)

type (
	webSSEHub   = web.SSEHub
	webSSEEvent = web.SSEEvent
)

func newWebSSEHub() *webSSEHub { return web.NewSSEHub() }

func (s *Service) EnsureConsole() { s.ensureWebConsole() }
func (s *Service) SubscribeSSE() (uint64, <-chan web.SSEEvent) {
	s.ensureWebConsole()
	return s.webSSE.Subscribe()
}
func (s *Service) UnsubscribeSSE(id uint64) {
	s.ensureWebConsole()
	s.webSSE.Unsubscribe(id)
}
func (s *Service) VaultLocked() bool { return crypto.IsLocked() }
