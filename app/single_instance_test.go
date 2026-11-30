package app

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestSingleInstanceDisabledByEnv(t *testing.T) {
	t.Setenv("TNEXUS_ALLOW_MULTI", "1")
	if !singleInstanceDisabled() {
		t.Fatal("TNEXUS_ALLOW_MULTI=1 时应关闭单实例保护")
	}
	t.Setenv("TNEXUS_ALLOW_MULTI", "")
	if singleInstanceDisabled() {
		t.Fatal("未设置环境变量时应启用单实例保护")
	}
}

// TestSingleInstanceExclusive 跨进程验证：子进程持锁期间父进程必须拿不到锁。
func TestSingleInstanceExclusive(t *testing.T) {
	if os.Getenv("TNEXUS_LOCK_CHILD") == "1" {
		release, ok := tryLockSingleInstance()
		if !ok {
			os.Exit(3)
		}
		_ = release
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}

	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	// 先确认环境里没有别的实例占着锁
	release, ok := tryLockSingleInstance()
	if !ok {
		t.Skip("配置目录已被其他实例占用")
	}
	release()

	cmd := exec.Command(os.Args[0], "-test.run=^TestSingleInstanceExclusive$")
	cmd.Env = append(os.Environ(), "TNEXUS_LOCK_CHILD=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动子进程失败: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("子进程持锁期间父进程仍拿到了锁")
		}
		rel, locked := tryLockSingleInstance()
		if !locked {
			return
		}
		rel()
		time.Sleep(50 * time.Millisecond)
	}
}
