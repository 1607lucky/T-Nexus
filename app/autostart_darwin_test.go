//go:build darwin

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppBundlePath(t *testing.T) {
	cases := []struct{ exe, want string }{
		{"/Applications/T-Nexus.app/Contents/MacOS/T-Nexus", "/Applications/T-Nexus.app"},
		{"/Users/me/build/bin/T-Nexus.app/Contents/MacOS/T-Nexus", "/Users/me/build/bin/T-Nexus.app"},
		{"/Users/me/data/my code/T-Nexus.app/Contents/MacOS/T-Nexus", "/Users/me/data/my code/T-Nexus.app"},
		{"/Users/me/go/bin/t-nexus", ""},
		{"T-Nexus", ""},
	}
	for _, c := range cases {
		if got := appBundlePath(c.exe); got != c.want {
			t.Errorf("appBundlePath(%q) = %q, 期望 %q", c.exe, got, c.want)
		}
	}
}

func TestAutoStartPlistContent(t *testing.T) {
	raw := autoStartPlist([]string{"/usr/bin/open", "-a", "/Applications/A & B.app"})
	for _, want := range []string{
		"<string>" + legacyAutoStartLabel + "</string>",
		"<string>/usr/bin/open</string>",
		"<string>/Applications/A &amp; B.app</string>",
		"<key>RunAtLoad</key>",
		"<string>Aqua</string>",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("plist 缺少 %q:\n%s", want, raw)
		}
	}
	if strings.Contains(raw, "KeepAlive") {
		t.Error("不应当写入 KeepAlive：定时调度由应用自己的调度器负责")
	}
}

func TestSetLegacyAutoStartRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	if err := setLegacyAutoStart(false); err != nil {
		t.Fatalf("先关闭自启失败: %v", err)
	}
	if st := legacyAutoStartStatus(); st.Enabled {
		t.Fatal("未注册时不应报告已启用")
	}

	if err := setLegacyAutoStart(true); err != nil {
		t.Fatalf("开启自启失败: %v", err)
	}
	path := filepath.Join(dir, "Library", "LaunchAgents", legacyAutoStartPlistFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取登录项失败: %v", err)
	}
	if !strings.Contains(string(raw), "<key>RunAtLoad</key>") {
		t.Errorf("登录项缺少 RunAtLoad:\n%s", raw)
	}

	st := legacyAutoStartStatus()
	if !st.Enabled {
		t.Fatalf("写入后应报告已启用，实际: %+v", st)
	}
	if st.Location != path {
		t.Errorf("Location = %q, 期望 %q", st.Location, path)
	}
	if st.Target == "" {
		t.Error("Target 不应为空，界面要靠它说明注册的是哪个可执行文件")
	}

	if err := setLegacyAutoStart(false); err != nil {
		t.Fatalf("关闭自启失败: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("关闭后登录项仍然存在: %v", err)
	}
	if legacyAutoStartStatus().Enabled {
		t.Error("关闭后不应报告已启用")
	}
}

func TestAutoStartStalePathIsNotEnabled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	path := filepath.Join(dir, "Library", "LaunchAgents", legacyAutoStartPlistFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := autoStartPlist([]string{"/usr/bin/open", "-a", "/Applications/Old.app"})
	if err := os.WriteFile(path, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	st := legacyAutoStartStatus()
	if st.Enabled {
		t.Error("指向旧路径的登录项不应算已启用")
	}
	if !strings.Contains(st.Hint, "旧路径") {
		t.Errorf("应提示重新开启刷新路径，实际 Hint=%q", st.Hint)
	}
}

func TestApplySMStatus(t *testing.T) {
	base := AutoStartStatus{Supported: true}

	enabled := base
	applySMStatus(&enabled, smStatusEnabled)
	if !enabled.Enabled || enabled.NeedsApproval || enabled.Hint != "" {
		t.Errorf("启用状态映射错误: %+v", enabled)
	}

	pending := base
	applySMStatus(&pending, smStatusNeedsApproval)
	if pending.Enabled || !pending.NeedsApproval {
		t.Errorf("待授权状态应显式标记 NeedsApproval: %+v", pending)
	}
	if !strings.Contains(pending.Hint, "允许") {
		t.Errorf("待授权应提示用户去系统设置允许，实际 Hint=%q", pending.Hint)
	}

	missing := base
	applySMStatus(&missing, smStatusNotFound)
	if missing.Enabled || missing.NeedsApproval {
		t.Errorf("找不到应用时不应报告已启用: %+v", missing)
	}

	notRegistered := base
	applySMStatus(&notRegistered, smStatusNotRegistered)
	if notRegistered.Enabled || notRegistered.NeedsApproval || notRegistered.Hint != "" {
		t.Errorf("未注册状态映射错误: %+v", notRegistered)
	}
}
