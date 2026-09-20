package app

import (
	"context"
	"sync"

	"TNexus/data"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	quitMu    sync.Mutex
	allowQuit bool
)

// BeforeClose 点击窗口关闭（及系统退出请求）时触发。
// minimize：缩小到程序坞，不退出；quit：弹确认，确认后再退出。
func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	quitMu.Lock()
	allow := allowQuit
	quitMu.Unlock()
	if allow {
		return false
	}
	if a.closeAction() == data.CloseActionQuit {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "app:confirm-quit")
		}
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

// GetAppSettings 应用偏好
func (a *App) GetAppSettings() data.AppSettings {
	return data.LoadAppSettings()
}

// SaveAppSettings 保存应用偏好
func (a *App) SaveAppSettings(in data.AppSettings) error {
	data.NormalizeAppSettings(&in)
	return data.SaveAppSettings(in)
}

// ConfirmQuit 用户确认退出后调用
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
