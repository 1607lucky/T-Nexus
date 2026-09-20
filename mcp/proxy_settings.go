package mcp

import (
	"strings"

	"TNexus/crypto"
	"TNexus/netproxy"
)

// ProxySettings 出站代理（密码加密落盘）
type ProxySettings struct {
	Mode              string `yaml:"mode" json:"mode"`
	Type              string `yaml:"type" json:"type"`
	Host              string `yaml:"host,omitempty" json:"host,omitempty"`
	Port              int    `yaml:"port,omitempty" json:"port,omitempty"`
	User              string `yaml:"user,omitempty" json:"user,omitempty"`
	EncryptedPassword string `yaml:"encryptedPassword,omitempty" json:"-"`
	// Password 仅表单入参；留空表示保留原密码
	Password    string `yaml:"-" json:"password,omitempty"`
	HasPassword bool   `yaml:"-" json:"hasPassword"`
}

func (p ProxySettings) toRuntime() netproxy.Settings {
	pass, _ := crypto.DecryptText(p.EncryptedPassword)
	return netproxy.Settings{
		Mode:     p.Mode,
		Type:     p.Type,
		Host:     p.Host,
		Port:     p.Port,
		User:     p.User,
		Password: pass,
	}
}

func (p *ProxySettings) prepareForSave(prev ProxySettings) error {
	// 前端未改代理字段时保留原配置（避免 SaveMCPSettings 其它项冲掉代理）
	if strings.TrimSpace(p.Mode) == "" && strings.TrimSpace(p.Host) == "" &&
		strings.TrimSpace(p.Password) == "" && p.Port == 0 && strings.TrimSpace(p.User) == "" {
		*p = prev
		p.Password = ""
		p.HasPassword = p.EncryptedPassword != ""
		return nil
	}
	p.Mode = strings.ToLower(strings.TrimSpace(p.Mode))
	if p.Mode != netproxy.ModeManual {
		p.Mode = netproxy.ModeNone
	}
	p.Type = strings.ToLower(strings.TrimSpace(p.Type))
	if p.Type != netproxy.TypeSOCKS {
		p.Type = netproxy.TypeHTTP
	}
	p.Host = strings.TrimSpace(p.Host)
	p.User = strings.TrimSpace(p.User)
	if strings.TrimSpace(p.Password) != "" {
		enc, err := crypto.EncryptText(p.Password)
		if err != nil {
			return err
		}
		p.EncryptedPassword = enc
	} else {
		p.EncryptedPassword = prev.EncryptedPassword
	}
	if p.Mode != netproxy.ModeManual {
		p.Host = ""
		p.Port = 0
		p.User = ""
		p.EncryptedPassword = ""
	}
	p.Password = ""
	p.HasPassword = p.EncryptedPassword != ""
	return nil
}

func (p ProxySettings) publicView() ProxySettings {
	p.Password = ""
	p.HasPassword = p.EncryptedPassword != ""
	p.EncryptedPassword = ""
	return p
}

func (s *Service) applyProxyLocked() {
	netproxy.Apply(s.settings.Proxy.toRuntime())
}

// ApplyProxy 将当前设置中的代理应用到 netproxy（SSH Dial 用）
func (s *Service) ApplyProxy() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applyProxyLocked()
}
