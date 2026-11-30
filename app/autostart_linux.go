//go:build linux

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const autoStartDesktopName = "t-nexus.desktop"

func autoStartSupported() bool { return true }

func autoStartDesktopPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", autoStartDesktopName), nil
}

// desktopExec 按 Desktop Entry 规范给 Exec 加引号并转义保留字符
func desktopExec(path string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`, "%", "%%")
	return `"` + r.Replace(path) + `"`
}

func autoStartDesktop(exe string) string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=T-Nexus\n" +
		"Comment=AI Agent MCP hub\n" +
		"Exec=" + desktopExec(exe) + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

func autoStartStatus() AutoStartStatus {
	st := AutoStartStatus{Supported: autoStartSupported()}
	path, err := autoStartDesktopPath()
	if err != nil {
		st.Hint = err.Error()
		return st
	}
	st.Location = path
	exe, err := os.Executable()
	if err != nil {
		st.Hint = err.Error()
		return st
	}
	st.Target = exe
	raw, err := os.ReadFile(path)
	if err != nil {
		return st
	}
	if !strings.Contains(string(raw), desktopExec(exe)) {
		st.Hint = "现有自启项指向旧路径，重新开启一次即可刷新"
		return st
	}
	st.Enabled = true
	return st
}

func setAutoStart(enabled bool) error {
	path, err := autoStartDesktopPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("移除自启项失败: %w", err)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建 autostart 目录失败: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(autoStartDesktop(exe)), 0o644); err != nil {
		return fmt.Errorf("写入自启项失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存自启项失败: %w", err)
	}
	return nil
}

func openAutoStartSettings() {}

// Linux 一直用 autostart desktop 文件，没有需要迁移的旧实现
func migrateLegacyAutoStart() {}
