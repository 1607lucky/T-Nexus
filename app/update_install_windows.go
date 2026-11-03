//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const windowsCreateNoWindow = 0x08000000 // CREATE_NO_WINDOW

// scheduleWindowsInstaller 起一个隐藏的后台脚本：等应用退出 → 静默安装 → 重新拉起。
// 安装器需要管理员权限时，UAC 会在应用退出后弹出，避免互相抢文件。
func scheduleWindowsInstaller(path, ext, exePath string) error {
	var run string
	if strings.EqualFold(ext, ".msi") {
		run = fmt.Sprintf(`start "" /wait msiexec /i "%s" /passive /norestart`, path)
	} else {
		// Wails 的 NSIS 安装包支持 /S 静默安装
		run = fmt.Sprintf(`start "" /wait "%s" /S`, path)
	}
	// ping 当延时用：timeout 命令在没有控制台时不可靠
	script := fmt.Sprintf(`ping -n 3 127.0.0.1 >nul & %s & start "" "%s"`, run, exePath)
	cmd := exec.Command("cmd", "/c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windowsCreateNoWindow}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// replaceWindowsExecutable 绿色包就地升级：运行中的 exe 允许改名，改名后把新文件写到原路径。
func replaceWindowsExecutable(newPath, exePath string) error {
	if filepath.Clean(newPath) == filepath.Clean(exePath) {
		return nil
	}
	oldPath := exePath + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		return fmt.Errorf("没有写入安装目录的权限，请用管理员身份运行或手动覆盖: %w", err)
	}
	if err := copyFile(newPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		return fmt.Errorf("写入新版本失败（已回滚）: %w", err)
	}
	return nil
}

// scheduleWindowsRestart 等应用退出后再启动新版本，避免抢 MCP 端口。
func scheduleWindowsRestart(exePath string) error {
	script := fmt.Sprintf(`ping -n 3 127.0.0.1 >nul & start "" "%s"`, exePath)
	cmd := exec.Command("cmd", "/c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windowsCreateNoWindow}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// cleanupUpdateLeftovers 清理上一轮就地升级留下的 .old 文件；
// 有待确认的更新时保留，作为启动失败的回滚备份。
func cleanupUpdateLeftovers() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if st := readUpdateState(); st.Pending {
		return
	}
	_ = os.Remove(exe + ".old")
}
