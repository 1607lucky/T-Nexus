//go:build darwin

package app

/*
#cgo LDFLAGS: -framework Foundation -framework ServiceManagement
#include <stdlib.h>
int tnexusAutoStartStatus(void);
int tnexusAutoStartAvailable(void);
int tnexusAutoStartSet(int enabled, char *errBuf, int errLen);
void tnexusOpenLoginItemsSettings(void);
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// macOS 13+ 走 SMAppService：系统把它列进「系统设置 → 通用 → 登录项与扩展」，
// 首次注册会弹「登录项已添加」通知，状态也能实时读回来。
// 更老的系统才退回 LaunchAgent plist（写文件不会触发任何系统授权）。
const (
	legacyAutoStartLabel         = "com.t-nexus.autostart"
	legacyAutoStartPlistFileName = legacyAutoStartLabel + ".plist"
	autoStartBundleFragment      = ".app/Contents/MacOS/"

	smStatusNotRegistered = 0
	smStatusEnabled       = 1
	smStatusNeedsApproval = 2
	smStatusNotFound      = 3
)

func autoStartSupported() bool { return true }

var plistEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

func xmlEscape(s string) string { return plistEscaper.Replace(s) }

func smAutoStartAvailable() bool { return C.tnexusAutoStartAvailable() == 1 }

func autoStartStatus() AutoStartStatus {
	if !smAutoStartAvailable() {
		return legacyAutoStartStatus()
	}
	st := AutoStartStatus{
		Supported: true,
		Location:  "系统设置 · 通用 · 登录项与扩展",
		Target:    autoStartBundleTarget(),
	}
	applySMStatus(&st, int(C.tnexusAutoStartStatus()))
	return st
}

// applySMStatus 把 SMAppService 状态码翻译成界面状态，单独抽出来便于单测
func applySMStatus(st *AutoStartStatus, code int) {
	switch code {
	case smStatusEnabled:
		st.Enabled = true
		st.Hint = ""
	case smStatusNeedsApproval:
		st.NeedsApproval = true
		st.Hint = "已提交给系统，需在「系统设置 → 通用 → 登录项与扩展」中允许后才会生效"
	default:
		// 未注册，或系统还没登记过这个 bundle：都按「未开启」展示即可
		st.Hint = ""
	}
}

func setAutoStart(enabled bool) error {
	if !smAutoStartAvailable() {
		return setLegacyAutoStart(enabled)
	}
	flag := C.int(0)
	if enabled {
		flag = 1
	}
	var buf [512]C.char
	switch rc := C.tnexusAutoStartSet(flag, &buf[0], C.int(len(buf))); rc {
	case 0:
		return nil
	case 1:
		msg := strings.TrimSpace(C.GoString(&buf[0]))
		if msg == "" {
			msg = "系统拒绝了登录项注册"
		}
		return fmt.Errorf("%s", msg)
	default:
		return setLegacyAutoStart(enabled)
	}
}

func openAutoStartSettings() {
	if smAutoStartAvailable() {
		C.tnexusOpenLoginItemsSettings()
		return
	}
	_ = exec.Command("open", "x-apple.systempreferences:com.apple.Users-Groups-Settings.extension").Run()
}

// migrateLegacyAutoStart 把旧的 LaunchAgent 注册平滑迁移到 SMAppService：
// 旧 plist 存在且系统还没登记过，就按用户原来的选择注册一次再删掉 plist，
// 避免下次登录时两套机制各拉一次。
func migrateLegacyAutoStart() {
	if !smAutoStartAvailable() {
		return
	}
	path, err := legacyAutoStartPlistPath()
	if err != nil {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	if int(C.tnexusAutoStartStatus()) == smStatusNotRegistered {
		var buf [512]C.char
		_, _ = C.tnexusAutoStartSet(1, &buf[0], C.int(len(buf)))
	}
	_ = os.Remove(path)
}

// ---------------------------------------------------------------------------
// 旧版 LaunchAgent 兜底（macOS 12 及以下）
// ---------------------------------------------------------------------------

func legacyAutoStartPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", legacyAutoStartPlistFileName), nil
}

// appBundlePath 从 .app/Contents/MacOS/xxx 反推回 .app 目录；开发构建直接跑二进制时返回空。
func appBundlePath(exe string) string {
	i := strings.LastIndex(exe, autoStartBundleFragment)
	if i <= 0 {
		return ""
	}
	return exe[:i+len(".app")]
}

// autoStartProgram 返回登录时执行的命令与展示给界面的目标路径。
// 在 .app 里运行时交给 open 走 LaunchServices，Dock 图标、激活策略都正常。
func autoStartProgram() ([]string, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	if resolved, e := filepath.EvalSymlinks(exe); e == nil {
		exe = resolved
	}
	if bundle := appBundlePath(exe); bundle != "" {
		return []string{"/usr/bin/open", "-a", bundle}, bundle, nil
	}
	return []string{exe}, exe, nil
}

func autoStartBundleTarget() string {
	_, target, err := autoStartProgram()
	if err != nil {
		return ""
	}
	return target
}

func autoStartPlist(command []string) string {
	var args strings.Builder
	for _, c := range command {
		args.WriteString("        <string>")
		args.WriteString(xmlEscape(c))
		args.WriteString("</string>\n")
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
%s    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>LimitLoadToSessionType</key>
    <string>Aqua</string>
    <key>ProcessType</key>
    <string>Interactive</string>
</dict>
</plist>
`, legacyAutoStartLabel, args.String())
}

func legacyAutoStartStatus() AutoStartStatus {
	st := AutoStartStatus{Supported: true}
	path, err := legacyAutoStartPlistPath()
	if err != nil {
		st.Hint = err.Error()
		return st
	}
	st.Location = path
	command, target, err := autoStartProgram()
	if err != nil {
		st.Hint = err.Error()
		return st
	}
	st.Target = target
	raw, err := os.ReadFile(path)
	if err != nil {
		return st
	}
	// 注册项存在但指向旧的 .app（应用被移动/改名）：不算已启用
	if len(command) > 0 && !strings.Contains(string(raw), target) {
		st.Hint = "现有登录项指向旧路径，重新开启一次即可刷新"
		return st
	}
	st.Enabled = true
	return st
}

func setLegacyAutoStart(enabled bool) error {
	path, err := legacyAutoStartPlistPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("移除登录项失败: %w", err)
		}
		return nil
	}
	command, _, err := autoStartProgram()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建 LaunchAgents 目录失败: %w", err)
	}
	// 先写临时文件再 rename，避免 launchd 读到写了一半的 plist
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(autoStartPlist(command)), 0o644); err != nil {
		return fmt.Errorf("写入登录项失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存登录项失败: %w", err)
	}
	return nil
}
