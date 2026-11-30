//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	autoStartRegPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartRegName = "TNexus"
)

func autoStartSupported() bool { return true }

func autoStartExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return exe, nil
}

func autoStartStatus() AutoStartStatus {
	st := AutoStartStatus{Supported: autoStartSupported()}
	st.Location = `HKCU\` + autoStartRegPath
	exe, err := autoStartExe()
	if err != nil {
		st.Hint = err.Error()
		return st
	}
	st.Target = exe
	key, err := registry.OpenKey(registry.CURRENT_USER, autoStartRegPath, registry.QUERY_VALUE)
	if err != nil {
		return st
	}
	defer key.Close()
	value, _, err := key.GetStringValue(autoStartRegName)
	if err != nil {
		return st
	}
	if strings.Trim(value, `"`) != exe {
		st.Hint = "现有启动项指向旧路径，重新开启一次即可刷新"
		return st
	}
	st.Enabled = true
	return st
}

func setAutoStart(enabled bool) error {
	if !enabled {
		key, err := registry.OpenKey(registry.CURRENT_USER, autoStartRegPath, registry.SET_VALUE)
		if err != nil {
			return nil // 键不存在即等于未注册
		}
		defer key.Close()
		if err := key.DeleteValue(autoStartRegName); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("移除启动项失败: %w", err)
		}
		return nil
	}
	exe, err := autoStartExe()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, autoStartRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开启动项注册表失败: %w", err)
	}
	defer key.Close()
	// 与系统一贯写法一致：路径带引号，防止含空格的目录被截断
	if err := key.SetStringValue(autoStartRegName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("写入启动项失败: %w", err)
	}
	return nil
}

func openAutoStartSettings() {
	_ = exec.Command("cmd", "/c", "start", "", "ms-settings:startupapps").Run()
}

// Windows 的启动项一直是注册表方式，没有需要迁移的旧实现
func migrateLegacyAutoStart() {}
