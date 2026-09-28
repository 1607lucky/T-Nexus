package main

import (
	"embed"
	"os"
	"runtime"

	"TNexus/app"
	"TNexus/crypto"
	"TNexus/data"
	"TNexus/mcp"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	_ = crypto.InitVault()

	if mcp.HasStdioFlag(os.Args[1:]) {
		if err := mcp.RunStdio(); err != nil {
			println("MCP stdio:", err.Error())
			os.Exit(1)
		}
		return
	}

	theme := data.LoadThemeSettings()
	// 按主题初始化窗口背景，避免标题栏/边缘与内容色差
	bg := &options.RGBA{R: 255, G: 255, B: 255, A: 255}
	macAppearance := mac.NSAppearanceNameAqua
	winTheme := windows.Light
	if theme.Mode == "dark" {
		// 对齐设计令牌 --bg（深色约 oklch(15% 0.012 240)）
		bg = &options.RGBA{R: 28, G: 30, B: 36, A: 255}
		macAppearance = mac.NSAppearanceNameDarkAqua
		winTheme = windows.Dark
	} else if theme.Mode == "system" {
		winTheme = windows.SystemDefault
	}

	application := app.NewApp()
	err := wails.Run(&options.App{
		Title:  app.ProductName,
		Width:  1100,
		Height: 760,
		Menu:   application.ApplicationMenu(),
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: bg,
		OnStartup:        application.Startup,
		OnShutdown:       application.Shutdown,
		OnBeforeClose:    application.BeforeClose,
		// Windows 无边框；macOS 用 TitleBarHidden（与前端 is-mac-hidden-titlebar 一致）
		Frameless: runtime.GOOS == "windows",
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHidden(),
			Appearance:           macAppearance,
			WebviewIsTransparent: true,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			Theme:                winTheme,
		},
		Bind: []interface{}{
			application,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
