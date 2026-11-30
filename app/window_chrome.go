package app

import (
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	defaultWindowWidth  = 1100
	defaultWindowHeight = 760
)

// ToggleWindowMaximised 顶栏空白双击：在最大化与还原之间切换（对齐 macOS 标题栏双击）。
func (a *App) ToggleWindowMaximised() {
	if a.ctx == nil {
		return
	}
	a.winRestoreMu.Lock()
	defer a.winRestoreMu.Unlock()
	if time.Since(a.lastWinToggleAt) < 220*time.Millisecond {
		return
	}
	a.lastWinToggleAt = time.Now()
	if wailsRuntime.WindowIsFullscreen(a.ctx) {
		wailsRuntime.WindowUnfullscreen(a.ctx)
	}
	if a.windowIsEffectivelyMaximised() {
		a.restoreNormalWindowLocked()
		return
	}
	a.rememberNormalWindowBoundsLocked()
	wailsRuntime.WindowMaximise(a.ctx)
	a.chromeMaximised = true
}

func (a *App) rememberNormalWindowBoundsLocked() {
	if a.windowIsEffectivelyMaximised() {
		return
	}
	w, h := wailsRuntime.WindowGetSize(a.ctx)
	x, y := wailsRuntime.WindowGetPosition(a.ctx)
	if w < 200 || h < 200 {
		return
	}
	a.winRestoreX, a.winRestoreY = x, y
	a.winRestoreW, a.winRestoreH = w, h
	a.winRestoreSaved = true
}

func (a *App) restoreNormalWindowLocked() {
	a.chromeMaximised = false
	_ = nativeRestoreMaximisedWindow()
	wailsRuntime.WindowUnmaximise(a.ctx)
	screenW, screenH := 0, 0
	if screens, err := wailsRuntime.ScreenGetAll(a.ctx); err == nil {
		for _, screen := range screens {
			if !screen.IsCurrent {
				continue
			}
			screenW, screenH = screenLogicalSize(screen)
			break
		}
	}
	x, y, w, h := chooseRestoreBounds(a.winRestoreSaved, a.winRestoreX, a.winRestoreY, a.winRestoreW, a.winRestoreH, screenW, screenH)
	wailsRuntime.WindowSetSize(a.ctx, w, h)
	wailsRuntime.WindowSetPosition(a.ctx, x, y)
}

func (a *App) windowIsEffectivelyMaximised() bool {
	nativeKnown, nativeMax := nativeWindowMaximisedState()
	return shouldTreatAsMaximised(nativeKnown, nativeMax, false, a.chromeMaximised)
}

func shouldTreatAsMaximised(nativeKnown, nativeMax, wailsMax, ourMax bool) bool {
	if nativeKnown {
		return nativeMax
	}
	return wailsMax || ourMax
}

func chooseRestoreBounds(saved bool, x, y, w, h, screenW, screenH int) (int, int, int, int) {
	if saved && w >= 200 && h >= 200 {
		return x, y, w, h
	}
	rw, rh := defaultWindowWidth, defaultWindowHeight
	rx, ry := 0, 0
	if screenW > rw && screenH > rh {
		rx = (screenW - rw) / 2
		ry = (screenH - rh) / 2
	}
	return rx, ry, rw, rh
}

func screenLogicalSize(screen wailsRuntime.Screen) (int, int) {
	w, h := screen.Size.Width, screen.Size.Height
	if w <= 0 || h <= 0 {
		w, h = screen.Width, screen.Height
	}
	return w, h
}
