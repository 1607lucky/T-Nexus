package crypto

import (
	"errors"
	"strings"
	"testing"
)

// 初始化失败不能只留在 stderr：状态接口要带出原因，且后续取密钥的错误要能指路
func TestInitFailureSurfacedToStatus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")

	v := globalVault
	v.mu.Lock()
	prevDEK, prevUnlocked, prevHasMaster := v.dek, v.unlocked, v.hasMaster
	prevInitErr, prevHome := v.initErr, v.configHomeFunc
	// 模拟「刚启动、初始化失败」：没有可用 DEK，也没有主密码，钥匙串目录为空
	v.dek = nil
	v.unlocked = false
	v.hasMaster = false
	v.initErr = ""
	v.configHomeFunc = func() string { return dir }
	v.mu.Unlock()
	t.Cleanup(func() {
		v.mu.Lock()
		v.dek, v.unlocked, v.hasMaster = prevDEK, prevUnlocked, prevHasMaster
		v.initErr, v.configHomeFunc = prevInitErr, prevHome
		v.mu.Unlock()
	})

	v.recordInitErr(errors.New("钥匙串被拒绝"))
	if got := GetStatus().InitError; !strings.Contains(got, "钥匙串被拒绝") {
		t.Fatalf("状态未暴露初始化错误: %q", got)
	}
	_, err := requireDEK()
	if err == nil {
		t.Fatal("没有 DEK 时应返回错误")
	}
	if !strings.Contains(err.Error(), "钥匙串被拒绝") || !strings.Contains(err.Error(), "重新初始化") {
		t.Fatalf("错误文案应带出原因与恢复入口: %v", err)
	}

	// 重新初始化成功后提示必须消失，否则界面会一直挂着旧故障
	v.recordInitErr(nil)
	if got := GetStatus().InitError; got != "" {
		t.Fatalf("成功后应清空 initError，实际 %q", got)
	}
}
