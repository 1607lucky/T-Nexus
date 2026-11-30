package mcp

import (
	"context"
	"strings"
	"time"

	"TNexus/netproxy"
)

// TestProxyConfig 按传入配置测连通（用于加服务器表单；可不先落盘）
func (s *Service) TestProxyConfig(p ProxySettings, testURL string) error {
	cfg := netproxy.Normalize(netproxy.Settings{
		Mode:     p.Mode,
		Type:     p.Type,
		Host:     p.Host,
		Port:     p.Port,
		User:     p.User,
		Password: p.Password,
	})
	if cfg.Mode != netproxy.ModeManual {
		return nil
	}
	if strings.TrimSpace(p.Password) == "" && p.EncryptedPassword != "" {
		cfg = netproxy.Normalize(p.ToRuntime())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return netproxy.Test(ctx, cfg, testURL)
}
