package data

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// CloseActionMinimize 点击关闭时最小化窗口（默认）
	CloseActionMinimize = "minimize"
	// CloseActionQuit 点击关闭时退出（需确认）
	CloseActionQuit = "quit"
)

// AppSettings 应用级偏好（关闭行为等）
type AppSettings struct {
	// CloseAction: minimize | quit，默认 minimize
	CloseAction string `yaml:"closeAction" json:"closeAction"`
	// PreventSleep 防止系统空闲睡眠（流水线长时间运行/定时触发时用）
	PreventSleep bool `yaml:"preventSleep" json:"preventSleep"`
}

// DefaultAppSettings 默认设置
func DefaultAppSettings() AppSettings {
	return AppSettings{CloseAction: CloseActionMinimize, PreventSleep: false}
}

func appSettingsPath() (string, error) {
	root, err := ConfigHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "app.yaml"), nil
}

// LoadAppSettings 读取应用设置
func LoadAppSettings() AppSettings {
	s := DefaultAppSettings()
	path, err := appSettingsPath()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = yaml.Unmarshal(b, &s)
	NormalizeAppSettings(&s)
	return s
}

// SaveAppSettings 保存应用设置
func SaveAppSettings(s AppSettings) error {
	NormalizeAppSettings(&s)
	path, err := appSettingsPath()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b, 0600)
}

// NormalizeAppSettings 规范化关闭行为
func NormalizeAppSettings(s *AppSettings) {
	if s == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(s.CloseAction)) {
	case CloseActionQuit, "exit", "close":
		s.CloseAction = CloseActionQuit
	default:
		s.CloseAction = CloseActionMinimize
	}
}
