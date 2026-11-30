//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"syscall"

	"TNexus/data"
)

// tryLockSingleInstance 用配置文件目录下的 flock 抢占唯一锁；进程退出时内核自动释放。
// 锁文件放在配置目录里，切换 TNEXUS_CONFIG_HOME 就能并行跑多套环境。
func tryLockSingleInstance() (func(), bool) {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return func() {}, true
	}
	f, err := os.OpenFile(filepath.Join(root, "app.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, true
}

// activateSingleInstanceWindow macOS/Linux 不做主动激活：
// 正常双击时 Finder/桌面环境本身就会复用已有实例，这里只负责挡住重复进程。
func activateSingleInstanceWindow() bool {
	return false
}
