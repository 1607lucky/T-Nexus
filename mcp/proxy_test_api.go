package mcp

import (
	"context"
	"time"

	"TNexus/netproxy"
)

// TestProxy 用当前已保存代理配置测连通
func (s *Service) TestProxy(testURL string) error {
	s.mu.Lock()
	cfg := s.settings.Proxy.toRuntime()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return netproxy.Test(ctx, cfg, testURL)
}
