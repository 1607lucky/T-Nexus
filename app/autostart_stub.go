//go:build !darwin && !windows && !linux

package app

import "fmt"

func autoStartSupported() bool { return false }

func autoStartStatus() AutoStartStatus {
	return AutoStartStatus{Supported: false, Hint: "当前系统暂不支持开机自启"}
}

func setAutoStart(enabled bool) error {
	return fmt.Errorf("当前系统暂不支持开机自启")
}

func openAutoStartSettings() {}

func migrateLegacyAutoStart() {}
