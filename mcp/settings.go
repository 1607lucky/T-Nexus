package mcp

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	AIModeNormal    = "normal"
	AIModeArmed     = "armed"
	AIModeEmergency = "emergency"
)

func loadSettings() Settings {
	s := defaultSettings()
	root, err := homeDir()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(join(root, settingsFile))
	if err != nil {
		_ = saveSettings(s)
		return s
	}
	_ = yaml.Unmarshal(b, &s)
	if s.HTTPPort <= 0 || s.HTTPPort > 65535 {
		s.HTTPPort = 18766
	}
	if s.AIMode == "" {
		s.AIMode = AIModeNormal
	}
	if s.ApprovalTimeoutSecs <= 0 {
		s.ApprovalTimeoutSecs = 300
	}
	if s.AuditRetentionDays < 0 {
		s.AuditRetentionDays = 90
	}
	if s.RedactionTTLDays <= 0 {
		s.RedactionTTLDays = 30
	}
	return s
}

func saveSettings(s Settings) error {
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(join(root, settingsFile), b, 0600)
}

func defaultSettings() Settings {
	return Settings{
		Enabled:                   false,
		AutoStart:                 false,
		HTTPPort:                  18766,
		BindLAN:                   false,
		AIMode:                    AIModeNormal,
		AuditRetentionDays:        90,
		ApprovalTimeoutSecs:       300,
		OutboundAllowlistDisabled: false,
		RedactionTTLDays:          30,
	}
}

// Settings MCP / AI 安全设置（对齐 FlashShell）
type Settings struct {
	Enabled             bool   `yaml:"enabled" json:"enabled"`
	AutoStart           bool   `yaml:"autoStart" json:"autoStart"`
	HTTPPort            int    `yaml:"httpPort" json:"httpPort"`
	BindLAN             bool   `yaml:"bindLan" json:"bindLan"`
	AIMode              string `yaml:"aiMode" json:"aiMode"`
	ArmedUntil          string `yaml:"armedUntil,omitempty" json:"armedUntil,omitempty"`
	EmergencyStop       bool   `yaml:"emergencyStop" json:"emergencyStop"`
	AuditRetentionDays  int    `yaml:"auditRetentionDays" json:"auditRetentionDays"`
	ApprovalTimeoutSecs int    `yaml:"approvalTimeoutSecs,omitempty" json:"approvalTimeoutSecs,omitempty"`

	OutboundAllowlistDisabled bool     `yaml:"outboundAllowlistDisabled" json:"outboundAllowlistDisabled"`
	OutboundHosts             []string `yaml:"outboundHosts,omitempty" json:"outboundHosts"`
	RedactionTTLDays          int      `yaml:"redactionTTLDays" json:"redactionTTLDays"`
	CustomDangerPatterns      []string `yaml:"customDangerPatterns,omitempty" json:"customDangerPatterns"`
	Proxy                     ProxySettings `yaml:"proxy,omitempty" json:"proxy"`
}

func (s Settings) ArmedUntilTime() (time.Time, bool) {
	if s.ArmedUntil == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s.ArmedUntil)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
