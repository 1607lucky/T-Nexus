package mcp

import (
	"TNexus/mcp/proxysettings"
	"TNexus/netproxy"
)

type ProxySettings = proxysettings.Settings

func (s *Service) applyProxyLocked() {
	netproxy.Apply(s.settings.Proxy.ToRuntime())
}

// ApplyProxy 将当前设置中的代理应用到 netproxy（SSH Dial 用）
func (s *Service) ApplyProxy() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applyProxyLocked()
}
