package app

// AutoStartStatus 开机自启状态。各平台注册方式不同：
// macOS 13+ 用系统登录项（SMAppService），更老系统退回 ~/Library/LaunchAgents，
// Windows 写 HKCU Run，Linux 写 ~/.config/autostart。
type AutoStartStatus struct {
	Supported     bool   `json:"supported"`
	Enabled       bool   `json:"enabled"`
	NeedsApproval bool   `json:"needsApproval"`
	Target        string `json:"target"`
	Location      string `json:"location"`
	Hint          string `json:"hint,omitempty"`
}

// GetAutoStart 读取当前是否为这个可执行文件注册了开机自启
func (a *App) GetAutoStart() AutoStartStatus {
	return autoStartStatus()
}

// SetAutoStart 注册或取消开机自启。注册的是当前可执行文件（macOS 下是所在 .app），
// 应用被移动后需要在这里重新开启一次，把旧路径刷新掉。
func (a *App) SetAutoStart(enabled bool) error {
	return setAutoStart(enabled)
}

// OpenAutoStartSettings 打开系统的登录项设置页，供「需要允许」时引导用户
func (a *App) OpenAutoStartSettings() {
	openAutoStartSettings()
}
