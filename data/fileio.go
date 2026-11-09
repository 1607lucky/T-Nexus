package data

import (
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileAtomic 原子写：先写同目录临时文件，fsync 后 rename 覆盖目标。
//
// 配置、凭据库元数据这类「单文件即全部状态」的数据必须走这里：
// 直接 os.WriteFile 在崩溃/断电/两个 goroutine 并发写时会留下半截文件，
// 下次启动解析失败等于整份配置丢失（凭据库表现为无法解锁）。
//
// perm 只作用于最终文件；rename 不会改变已有 inode 的 mode，所以显式 chmod。
func WriteFileAtomic(path string, b []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建目录失败 %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	// 任何一步失败都要把临时文件清掉，避免配置目录里堆积半截文件
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return fmt.Errorf("设置文件权限失败: %w", err)
	}
	if _, err := tmp.Write(b); err != nil {
		cleanup()
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	// fsync：rename 只保证目录项原子，不保证内容已落盘
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("刷盘失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("替换文件失败: %w", err)
	}
	return nil
}
