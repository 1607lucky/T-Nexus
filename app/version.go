package app

import (
	"os"
	"path/filepath"
	"strings"

	"TNexus/data"
	"TNexus/version"
)

// Version 当前应用版本（不含 v 前缀）。
// 构建脚本从 git tag / APP_VERSION 取值后经 ldflags 注入 version.Value，
// 这里只做镜像，发布时不需要手改。
var Version = version.Value

// GitHubToken 可选：构建 ldflags 注入，用于私有仓检查更新或提高 API 速率限制。
// 也可运行时设 TNEXUS_GITHUB_TOKEN，或把 token 写入配置目录 github_token。
var GitHubToken = ""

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

func resolveGitHubToken() string {
	if t := strings.TrimSpace(GitHubToken); t != "" {
		return t
	}
	if t := strings.TrimSpace(os.Getenv("TNEXUS_GITHUB_TOKEN")); t != "" {
		return t
	}
	if root, err := data.ConfigHomeDir(); err == nil {
		for _, name := range []string{"github_token", "github_pat"} {
			b, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				continue
			}
			if t := strings.TrimSpace(string(b)); t != "" {
				return t
			}
		}
	}
	return ""
}
