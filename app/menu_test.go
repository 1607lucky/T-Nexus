package app

import "testing"

func TestApplicationMenuForOS(t *testing.T) {
	a := &App{}

	if m := a.applicationMenuForOS("windows"); m != nil {
		t.Fatalf("windows 不应挂载原生顶部菜单栏（会渲染白色 Win32 菜单条），实际返回: %+v", m)
	}
	if m := a.applicationMenuForOS("linux"); m != nil {
		t.Fatalf("linux 不应挂载原生顶部菜单栏，实际返回: %+v", m)
	}

	macMenu := a.applicationMenuForOS("darwin")
	if macMenu == nil || len(macMenu.Items) == 0 {
		t.Fatalf("darwin 应保留系统菜单栏，实际返回: %+v", macMenu)
	}
	if macMenu.Items[0].Label != ProductName {
		t.Fatalf("darwin 首项菜单应为 %q，实际为 %q", ProductName, macMenu.Items[0].Label)
	}
}
