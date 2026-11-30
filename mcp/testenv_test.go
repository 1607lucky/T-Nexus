package mcp

import (
	"os"
	"testing"
	"time"
)

// isolatedConfigHome 把配置目录切到独立临时目录，并在测试结束后带重试清理。
//
// 流水线的运行状态、审计与日志由后台 goroutine 异步落盘，
// 直接挂 t.TempDir() 会偶发 "directory not empty"：测试函数返回时
// 后台仍有一次写入，cleanup 与它抢同一个目录。
// 这里改用自己创建的目录 + 有限次重试，避免把竞态暴露成测试失败。
func isolatedConfigHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "tnexus-cfg-")
	if err != nil {
		t.Fatalf("建临时配置目录失败: %v", err)
	}
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Cleanup(func() {
		for i := 0; i < 100; i++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return dir
}
