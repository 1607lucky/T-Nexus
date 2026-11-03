//go:build windows

package app

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// Local\ 前缀：同一会话内互斥，多用户同时在线的机器各跑一份互不干扰
	singleInstanceMutexName = `Local\T-Nexus.SingleInstance`
	swRestore               = 9
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

// tryLockSingleInstance 用命名互斥量抢占全局唯一锁；进程退出时系统自动释放。
func tryLockSingleInstance() (func(), bool) {
	name, err := syscall.UTF16PtrFromString(singleInstanceMutexName)
	if err != nil {
		return func() {}, true // 名称异常不该阻止应用启动
	}
	h, err := windows.CreateMutex(nil, false, name)
	if h == 0 {
		return func() {}, true
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		_ = windows.CloseHandle(h)
		return nil, false
	}
	return func() { _ = windows.CloseHandle(h) }, true
}

// activateSingleInstanceWindow 找到已有实例的主窗口并恢复/前置。
// 窗口被"关到托盘"隐藏时 FindWindow 依然能找到，SW_RESTORE 会重新显示它。
func activateSingleInstanceWindow() bool {
	title, err := syscall.UTF16PtrFromString(ProductName)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd == 0 {
		return false
	}
	procShowWindow.Call(hwnd, swRestore)
	procSetForegroundWindow.Call(hwnd)
	return true
}
