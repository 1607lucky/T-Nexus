package data

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ThemeSettings 主题设置（对齐 FlashShell）
type ThemeSettings struct {
	Mode            string  `yaml:"mode" json:"mode"`
	UiAccent        string  `yaml:"uiAccent" json:"uiAccent"`
	TerminalPreset  string  `yaml:"terminalPreset" json:"terminalPreset"`
	UiFontFamily    string  `yaml:"uiFontFamily" json:"uiFontFamily"`
	UiFontSize      int     `yaml:"uiFontSize" json:"uiFontSize"`
	ShellFontFamily string  `yaml:"shellFontFamily" json:"shellFontFamily"`
	ShellFontSize   int     `yaml:"shellFontSize" json:"shellFontSize"`
	ShellLineHeight float64 `yaml:"shellLineHeight" json:"shellLineHeight"`
}

func DefaultThemeSettings() ThemeSettings {
	return ThemeSettings{
		Mode:            "light",
		UiAccent:        "blue",
		TerminalPreset:  "classic",
		UiFontFamily:    "system",
		UiFontSize:      14,
		ShellFontFamily: "consolas",
		ShellFontSize:   13,
		ShellLineHeight: 1.2,
	}
}

func themePath() (string, error) {
	root, err := ConfigHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "theme.yaml"), nil
}

// LoadThemeSettings 读取主题
func LoadThemeSettings() ThemeSettings {
	s := DefaultThemeSettings()
	path, err := themePath()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = yaml.Unmarshal(b, &s)
	NormalizeThemeSettings(&s)
	return s
}

// SaveThemeSettings 保存主题
func SaveThemeSettings(s ThemeSettings) error {
	NormalizeThemeSettings(&s)
	path, err := themePath()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0600)
}

// NormalizeThemeSettings 补全默认值
func NormalizeThemeSettings(settings *ThemeSettings) {
	if settings.Mode == "" {
		settings.Mode = "light"
	}
	if settings.UiAccent == "" {
		settings.UiAccent = "blue"
	}
	if settings.TerminalPreset == "" {
		settings.TerminalPreset = "classic"
	}
	if settings.UiFontFamily == "" {
		settings.UiFontFamily = "system"
	}
	if settings.UiFontSize <= 0 {
		settings.UiFontSize = 14
	}
	if settings.UiFontSize < 12 {
		settings.UiFontSize = 12
	}
	if settings.UiFontSize > 20 {
		settings.UiFontSize = 20
	}
	if settings.ShellFontFamily == "" {
		settings.ShellFontFamily = "consolas"
	}
	if settings.ShellFontSize <= 0 {
		settings.ShellFontSize = 13
	}
	if settings.ShellLineHeight <= 0 {
		settings.ShellLineHeight = 1.2
	}
}
