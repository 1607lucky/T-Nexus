package proxysettings

import (
	"strings"

	"TNexus/crypto"
	"TNexus/netproxy"
)

// Settings 出站代理（密码加密落盘）
type Settings struct {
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

// ToRuntime 解密后转运行时配置
func (p Settings) ToRuntime() netproxy.Settings {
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

// PrepareForSave 规范化并加密密码（相对 prev 保留未改字段）
func (p *Settings) PrepareForSave(prev Settings) error {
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

// PublicView 对外视图（去密文）
func (p Settings) PublicView() Settings {
	p.Password = ""
	p.HasPassword = p.EncryptedPassword != ""
	p.EncryptedPassword = ""
	return p
}
