package app

import (
	"strings"

	"TNexus/version"
)

// Version 当前应用版本（不含 v 前缀）。
// 构建脚本从 git tag / APP_VERSION 取值后经 ldflags 注入 version.Value，
// 这里只做镜像，发布时不需要手改。
var Version = version.Value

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
