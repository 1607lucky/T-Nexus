package mcp

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"TNexus/crypto"
)

// setupVaultPair 建一对「桌面端 + 侧车」：共用配置目录，侧车注入桌面凭据代理。
// masterPassword 为空表示桌面端用系统钥匙串（无主密码）模式。
func setupVaultPair(t *testing.T, masterPassword string) (desktop *Service, sidecar *Service, closeAll func()) {
	t.Helper()
	// 测试里把 Argon2 降到最低，否则每次设置主密码要十几秒
	crypto.SetKDFCostForTest(8, 1)
	t.Cleanup(func() { crypto.SetKDFCostForTest(19*1024, 2) })
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetRemoteCipher(nil)
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("初始化凭据库失败: %v", err)
	}
	if masterPassword != "" {
		if err := crypto.SetMasterPassword(masterPassword, masterPassword); err != nil {
			t.Fatalf("设置主密码失败: %v", err)
		}
		crypto.Lock()
		if !crypto.IsLocked() {
			t.Fatal("桌面应处于锁定态")
		}
	}
	desktop = New()
	srv := httptest.NewServer(desktop.httpMux())
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("解析测试地址失败: %v", err)
	}
	issued, err := desktop.IssueToken(IssueOpts{Name: "qoder-sidecar", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	t.Setenv("TNEXUS_RPC_PORT", u.Port())
	t.Setenv("TNEXUS_TOKEN", issued.Plaintext)

	sidecar = New()
	sidecar.approvals.SetForwarder(newDesktopApprovalForwarder())
	crypto.SetRemoteCipher(&desktopCipher{})
	closeAll = func() {
		crypto.SetRemoteCipher(nil)
		sidecar.Stop()
		srv.Close()
		desktop.Stop()
		restore := t.TempDir()
		crypto.SetConfigHomeFunc(func() string { return restore })
		_ = crypto.InitVault()
	}
	return desktop, sidecar, closeAll
}

// 桌面解锁后，侧车必须认为凭据库是解锁的（用户报的 bug：解锁了仍被拒）
func TestSidecarSeesDesktopUnlock(t *testing.T) {
	desktop, sidecar, done := setupVaultPair(t, "master-pass")
	defer done()
	_ = desktop
	_ = sidecar

	crypto.SetRemoteCipher(nil)
	// 先确认桌面确实锁定：此时侧车视角也应是锁定
	crypto.SetRemoteCipher(&desktopCipher{})
	if !crypto.IsLocked() {
		t.Fatal("桌面锁定时侧车应视为锁定")
	}

	// 桌面解锁（等价于用户在面板输入主密码）
	if err := crypto.Unlock("master-pass"); err != nil {
		t.Fatalf("桌面解锁失败: %v", err)
	}
	// 缓存 800ms，等它过期以反映最新状态
	time.Sleep(remoteUnlockCache + 100*time.Millisecond)
	if crypto.IsLocked() {
		t.Fatal("桌面解锁后侧车不应再报锁定")
	}
	// gate 也应放行（不该再返回「凭据库已锁定」）
	if _, _, err := sidecar.gate(context.Background(), "list_servers", "", "list_servers", nil); err != nil {
		if strings.Contains(err.Error(), "锁定") {
			t.Fatalf("解锁后仍被锁定拦截: %v", err)
		}
	}
}

// 桌面重新上锁后，侧车必须立刻恢复拒绝
func TestSidecarLockedAgainAfterDesktopLock(t *testing.T) {
	_, sidecar, done := setupVaultPair(t, "master-pass")
	defer done()

	if err := crypto.Unlock("master-pass"); err != nil {
		t.Fatalf("桌面解锁失败: %v", err)
	}
	time.Sleep(remoteUnlockCache + 100*time.Millisecond)
	if crypto.IsLocked() {
		t.Fatal("解锁后不应锁定")
	}

	crypto.Lock()
	time.Sleep(remoteUnlockCache + 100*time.Millisecond)
	if !crypto.IsLocked() {
		t.Fatal("桌面上锁后侧车应恢复锁定")
	}
	_, _, err := sidecar.gate(context.Background(), "list_pipelines", "", "list_pipelines", nil)
	if err == nil || !strings.Contains(err.Error(), "[denied]") {
		t.Fatalf("锁定后应拒绝并带 [denied]: %v", err)
	}
}

// 侧车通过桌面代理加解密：明文不落到侧车磁盘，桌面锁定时代理直接失败
func TestSidecarCipherProxiedToDesktop(t *testing.T) {
	_, _, done := setupVaultPair(t, "master-pass")
	defer done()

	// 锁定态下加密/解密都应报锁定
	if _, err := crypto.EncryptText("secret-1"); err == nil {
		t.Fatal("锁定态加密应失败")
	}
	if err := crypto.Unlock("master-pass"); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
	cipherText, err := crypto.EncryptText("secret-1")
	if err != nil {
		t.Fatalf("解锁后加密失败: %v", err)
	}
	if cipherText == "" || cipherText == "secret-1" {
		t.Fatalf("应返回密文: %q", cipherText)
	}
	plain, err := crypto.DecryptText(cipherText)
	if err != nil {
		t.Fatalf("解锁后解密失败: %v", err)
	}
	if plain != "secret-1" {
		t.Fatalf("解密结果不对: %q", plain)
	}
	// 不属于本机配置的密文不能解密（防止成为通用解密预言机）
	if _, err := crypto.DecryptText("bm90LWEtcmVhbC1jaXBoZXI="); err == nil {
		t.Fatal("未知密文应解密失败")
	}
}

// 桌面未启动时，侧车按锁定处理，不能因为连不上就放开
func TestSidecarLockedWhenDesktopUnreachable(t *testing.T) {
	crypto.SetKDFCostForTest(8, 1)
	t.Cleanup(func() { crypto.SetKDFCostForTest(19*1024, 2) })
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetRemoteCipher(nil)
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("初始化凭据库失败: %v", err)
	}
	if err := crypto.SetMasterPassword("pw", "pw"); err != nil {
		t.Fatalf("设置主密码失败: %v", err)
	}
	crypto.Lock()

	t.Setenv("TNEXUS_TOKEN", "dummy")
	t.Setenv("TNEXUS_RPC_PORT", "1") // 必然没人监听
	crypto.SetRemoteCipher(&desktopCipher{})
	defer func() {
		crypto.SetRemoteCipher(nil)
		restore := t.TempDir()
		crypto.SetConfigHomeFunc(func() string { return restore })
		_ = crypto.InitVault()
	}()

	if !crypto.IsLocked() {
		t.Fatal("桌面不可达时必须按锁定处理")
	}
	sidecar := New()
	defer sidecar.Stop()
	_, _, err := sidecar.gate(context.Background(), "ssh_exec", "anyhost", "ls", nil)
	if err == nil {
		t.Fatal("桌面不可达时 ssh_exec 应被拒绝")
	}
	if !strings.Contains(err.Error(), "凭据库已锁定") {
		t.Fatalf("应提示凭据库锁定: %v", err)
	}
}
