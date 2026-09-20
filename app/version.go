package app

import "strings"

// Version 当前应用版本（不含 v 前缀）。可通过构建 ldflags 注入：
//
//	-ldflags "-X TNexus/app.Version=0.1.0"
//
// 默认与 wails.json info.productVersion 保持一致。
var Version = "0.1.0"

// GetAppVersion 返回展示用版本号（带 v 前缀）
func (a *App) GetAppVersion() string {
	return formatVersionDisplay(Version)
}

func formatVersionDisplay(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "v0.0.0"
	}
	if strings.HasPrefix(strings.ToLower(v), "v") {
		return "v" + strings.TrimPrefix(strings.ToLower(v), "v")
	}
	return "v" + v
}
