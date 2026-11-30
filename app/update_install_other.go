//go:build !windows

package app

import "fmt"

func scheduleWindowsInstaller(path, ext, exePath string) error {
	return fmt.Errorf("当前系统不支持 Windows 安装程序")
}

func replaceWindowsExecutable(newPath, exePath string) error {
	return fmt.Errorf("当前系统不支持替换 Windows 程序")
}

func scheduleWindowsRestart(exePath string) error {
	return fmt.Errorf("当前系统不支持启动 Windows 程序")
}

func cleanupUpdateLeftovers() {}
