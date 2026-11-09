package mcp

import (
	"os"
	"time"

	"TNexus/data"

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
		if err := saveSettings(s); err != nil {
			data.AppLogf("[settings] 初始化默认设置失败: %v", err)
		}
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
	s.RateLimitPerMin = clampInt(s.RateLimitPerMin, 0, 6000)
	s.DailyCallQuota = clampInt(s.DailyCallQuota, 0, 1000000)
	s.ApprovalRememberMins = clampInt(s.ApprovalRememberMins, 0, 240)
	s.PipelineMaxConcurrent = clampInt(s.PipelineMaxConcurrent, 1, 20)
	return s
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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
	return data.WriteFileAtomic(join(root, settingsFile), b, 0600)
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
		PipelineMaxConcurrent:     3,
		NotifyBlocked:             true,
		NotifyPipelineFail:        true,
	}
}

// Settings MCP / AI 安全设置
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

	// RateLimitPerMin 单个 Token 每分钟工具调用上限；0 表示不限
	RateLimitPerMin int `yaml:"rateLimitPerMin,omitempty" json:"rateLimitPerMin"`
	// DailyCallQuota 单个 Token 每日工具调用配额；0 表示不限
	DailyCallQuota int `yaml:"dailyCallQuota,omitempty" json:"dailyCallQuota"`
	// ApprovalRememberMins 审批通过后同类操作免问的分钟数；0 表示逐次审批
	ApprovalRememberMins int `yaml:"approvalRememberMins,omitempty" json:"approvalRememberMins"`
	// PipelineMaxConcurrent 同时运行的流水线上限
	PipelineMaxConcurrent int `yaml:"pipelineMaxConcurrent,omitempty" json:"pipelineMaxConcurrent"`
	// 通知开关：危险命令命中 / 流水线失败
	NotifyBlocked      bool `yaml:"notifyBlocked" json:"notifyBlocked"`
	NotifyPipelineFail bool `yaml:"notifyPipelineFail" json:"notifyPipelineFail"`
	// BackupRemindDays 加密配置备份提醒周期（天）；0 视为 14
	BackupRemindDays int `yaml:"backupRemindDays,omitempty" json:"backupRemindDays"`
	// LastBackupAt 上次成功导出加密备份的时间
	LastBackupAt string `yaml:"lastBackupAt,omitempty" json:"lastBackupAt,omitempty"`
	// LastSeenAppVersion 上次启动确认过的应用版本（迁移自检用）
	LastSeenAppVersion string `yaml:"lastSeenAppVersion,omitempty" json:"lastSeenAppVersion,omitempty"`

	OutboundAllowlistDisabled bool          `yaml:"outboundAllowlistDisabled" json:"outboundAllowlistDisabled"`
	OutboundHosts             []string      `yaml:"outboundHosts,omitempty" json:"outboundHosts"`
	RedactionTTLDays          int           `yaml:"redactionTTLDays" json:"redactionTTLDays"`
	CustomDangerPatterns      []string      `yaml:"customDangerPatterns,omitempty" json:"customDangerPatterns"`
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
