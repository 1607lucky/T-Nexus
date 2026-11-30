package web

import (
	"net"
	"os"
	"strings"
	"time"

	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const (
	ConsoleFile   = "web_console.yaml"
	UsersFile     = "web_users.yaml"
	DefaultPort   = 18767
	SessionCookie = "tnexus_web_session"
	SessionTTL    = 12 * time.Hour
	MaxLoginFail  = 8
	LoginLockMins = 15
)

// ConsoleSettings 远程审核 Web 控制台
type ConsoleSettings struct {
	Enabled        bool   `yaml:"enabled" json:"enabled"`
	HTTPPort       int    `yaml:"httpPort" json:"httpPort"`
	BindLAN        bool   `yaml:"bindLan" json:"bindLan"`
	BindHost       string `yaml:"bindHost,omitempty" json:"bindHost,omitempty"`
	PublicOrigin   string `yaml:"publicOrigin,omitempty" json:"publicOrigin,omitempty"`
	RPID           string `yaml:"rpId,omitempty" json:"rpId,omitempty"`
	RequirePasskey bool   `yaml:"requirePasskey,omitempty" json:"requirePasskey"`
}

type consoleFileData struct {
	ConsoleSettings `yaml:",inline"`
}

// DefaultConsoleSettings 默认关闭
func DefaultConsoleSettings() ConsoleSettings {
	return ConsoleSettings{
		Enabled:  false,
		HTTPPort: DefaultPort,
		BindLAN:  false,
	}
}

// NormalizeBindHost 校验并规范化监听 IP；空表示按 BindLAN 默认。
func NormalizeBindHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.EqualFold(raw, "localhost") {
		return "127.0.0.1", nil
	}
	if net.ParseIP(raw) == nil {
		return "", storekit.WrapErr("[denied]", "监听地址须为有效 IP")
	}
	return raw, nil
}

// ResolveListenHost 实际 net.Listen 使用的主机
func ResolveListenHost(st ConsoleSettings) string {
	if h := strings.TrimSpace(st.BindHost); h != "" {
		return h
	}
	if st.BindLAN {
		return "0.0.0.0"
	}
	return "127.0.0.1"
}

// DisplayListenHost 状态栏/本机入口展示用
func DisplayListenHost(st ConsoleSettings) string {
	h := ResolveListenHost(st)
	if h == "0.0.0.0" || h == "::" {
		return "127.0.0.1"
	}
	return h
}

// LoadConsoleSettings 读盘
func LoadConsoleSettings() ConsoleSettings {
	out := DefaultConsoleSettings()
	root, err := storekit.HomeDir()
	if err != nil {
		return out
	}
	b, err := os.ReadFile(storekit.Join(root, ConsoleFile))
	if err != nil || len(b) == 0 {
		return out
	}
	var f consoleFileData
	if err := yaml.Unmarshal(b, &f); err != nil {
		return out
	}
	out = f.ConsoleSettings
	if out.HTTPPort <= 0 || out.HTTPPort > 65535 {
		out.HTTPPort = DefaultPort
	}
	if h, err := NormalizeBindHost(out.BindHost); err == nil {
		out.BindHost = h
	} else {
		out.BindHost = ""
	}
	return out
}

// SaveConsoleSettings 写盘
func SaveConsoleSettings(st ConsoleSettings) error {
	if st.HTTPPort <= 0 || st.HTTPPort > 65535 {
		st.HTTPPort = DefaultPort
	}
	h, err := NormalizeBindHost(st.BindHost)
	if err != nil {
		return err
	}
	st.BindHost = h
	st.PublicOrigin = strings.TrimRight(strings.TrimSpace(st.PublicOrigin), "/")
	st.RPID = strings.TrimSpace(st.RPID)
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(consoleFileData{ConsoleSettings: st})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, ConsoleFile), b, 0600)
}
