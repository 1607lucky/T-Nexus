package app

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ApplicationMenu 应用菜单。
// 仅 macOS 挂载原生系统菜单栏（位于屏幕顶部，且提供 EditMenu / Cmd+Q 退出确认）；
// Windows / Linux 不挂原生顶部菜单栏（Win32 原生菜单栏在窗口内强制呈浅色白条），
// 退出快捷键（Ctrl+Q）与退出入口由前端全局监听、命令面板及设置页提供。
func (a *App) ApplicationMenu() *menu.Menu {
	return a.applicationMenuForOS(runtime.GOOS)
}

func (a *App) applicationMenuForOS(goos string) *menu.Menu {
	if goos != "darwin" {
		return nil
	}
	m := menu.NewMenu()
	appMenu := m.AddSubmenu(ProductName)
	appMenu.AddText("关于 "+ProductName, nil, func(_ *menu.CallbackData) {
		a.showAbout()
	})
	appMenu.AddSeparator()
	appMenu.AddText("退出 "+ProductName, keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		a.requestMenuQuit()
	})
	m.Append(menu.EditMenu())
	m.Append(menu.WindowMenu())
	return m
}

// requestMenuQuit 菜单/快捷键/程序坞退出：只通知前端弹确认（前置窗口由前端做，避免 Cocoa 线程崩溃）
func (a *App) requestMenuQuit() {
	if a.ctx == nil {
		return
	}
	wailsRuntime.EventsEmit(a.ctx, "app:confirm-quit")
}

func (a *App) showAbout() {
	if a.ctx == nil {
		return
	}
	ver := a.GetAppVersion()
	_, _ = wailsRuntime.MessageDialog(a.ctx, wailsRuntime.MessageDialogOptions{
		Type:    wailsRuntime.InfoDialog,
		Title:   "关于 " + ProductName,
		Message: ProductName + "\n" + ver,
	})
}
