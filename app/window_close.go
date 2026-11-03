package app

import (
	"context"
	"sync"

	"TNexus/data"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	quitMu             sync.Mutex
	allowQuit          bool
	appTerminateIntent bool
)

func markAppTerminateIntent() {
	quitMu.Lock()
	appTerminateIntent = true
	quitMu.Unlock()
}

func takeAppTerminateIntent() bool {
	quitMu.Lock()
	defer quitMu.Unlock()
	v := appTerminateIntent
	appTerminateIntent = false
	return v
}

// BeforeClose 窗口关闭或应用退出请求时触发。
// - 程序坞「退出」：mac 钩子先打标，再走确认
// - 红绿灯 X：按设置最小化或确认退出
func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	quitMu.Lock()
	allow := allowQuit
	quitMu.Unlock()
	if allow {
		return false
	}

	if takeAppTerminateIntent() {
		a.requestMenuQuit()
		return true
	}

	if a.closeAction() == data.CloseActionQuit {
		a.requestMenuQuit()
		return true
	}
	if a.ctx != nil {
		wailsRuntime.WindowMinimise(a.ctx)
	}
	return true
}

func (a *App) closeAction() string {
	s := data.LoadAppSettings()
	return s.CloseAction
}

func (a *App) GetAppSettings() data.AppSettings {
	return data.LoadAppSettings()
}

func (a *App) SaveAppSettings(in data.AppSettings) error {
	// 外观页只改关闭行为，保留防睡眠等其它字段
	cur := data.LoadAppSettings()
	data.NormalizeAppSettings(&in)
	cur.CloseAction = in.CloseAction
	return data.SaveAppSettings(cur)
}

func (a *App) ConfirmQuit() {
	quitMu.Lock()
	allowQuit = true
	quitMu.Unlock()
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}

func markAllowQuit() {
	quitMu.Lock()
	allowQuit = true
	quitMu.Unlock()
}
