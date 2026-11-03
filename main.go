package main

import (
	"embed"
	"os"
	"strings"

	"TNexus/app"
	"TNexus/crypto"
	"TNexus/data"
	"TNexus/mcp"
	"TNexus/version"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 顶层兜底：任何未捕获 panic 都先落到 crash.log，再按原样抛出。
	defer func() {
		if r := recover(); r != nil {
			data.LogPanic("main", r)
			panic(r)
		}
	}()

	if mcp.HasStdioFlag(os.Args[1:]) {
		// stdio 没有界面：失败写到 stderr，至少能从客户端日志定位
		if err := crypto.InitVault(); err != nil {
			println("凭据库初始化失败:", err.Error())
		}
		if err := mcp.RunStdio(); err != nil {
			println("MCP stdio:", err.Error())
			os.Exit(1)
		}
		return
	}

	// --version 供脚本/流水线核验 ldflags 注入是否生效（版本号由构建脚本从 git tag 注入）
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		println("T-Nexus v" + strings.TrimPrefix(version.Value, "v"))
		return
	}

	// 单实例：重复启动时把已有窗口激活并退出，避免定时任务双跑、MCP 端口被抢。
	// 必须早于 InitVault，否则第二个实例可能并发迁移钥匙串。
	release, ok := app.AcquireSingleInstance()
	if !ok {
		return
	}
	defer release()

	// 不因凭据库失败而退出：不用凭据的功能仍可用。但失败必须可定位：
	// 写日志 + 暴露到 GetStatus（界面提示可重试），不能只留在控制台
	if err := crypto.InitVault(); err != nil {
		data.AppLogf("[vault] 初始化失败: %v", err)
		println("凭据库初始化失败:", err.Error())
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
		// Windows 用系统原生标题栏（最小化/最大化/关闭 + 拖边缩放）；macOS 用 TitleBarHidden
		Frameless: false,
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
