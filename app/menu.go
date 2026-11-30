package app

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ApplicationMenu 应用菜单。退出项走确认后真正退出，不走「关闭按钮 → 最小化」。
func (a *App) ApplicationMenu() *menu.Menu {
	m := menu.NewMenu()
	if runtime.GOOS == "darwin" {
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
	file := m.AddSubmenu("文件")
	file.AddText("退出", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		a.requestMenuQuit()
	})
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
