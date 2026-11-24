package storekit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TransferMaxFiles / TransferMaxBytes 流水线与 S3 目录传输共用上限。
const (
	TransferMaxFiles = 2000
	TransferMaxBytes = 512 << 20
)

// ExpandHome 展开路径开头的 ~。
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "~") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}

// HumanBytes 可读字节数。
func HumanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	v := float64(n)
	idx := -1
	for v >= 1024 && idx < len(units)-1 {
		v /= 1024
		idx++
	}
	return fmt.Sprintf("%.1f %s", v, units[idx])
}

// DangerousLocalTarget 下载目标不允许是根目录/主目录本身。
func DangerousLocalTarget(p string) bool {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." || clean == "/" {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(home) == clean {
		return true
	}
	return false
}

// ListLocalFiles 收集目录下普通文件与总大小。
func ListLocalFiles(root string) ([]string, int64, error) {
	var files []string
	var total int64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		files = append(files, path)
		total += info.Size()
		return nil
	})
	return files, total, err
}

// CountLocalFiles 统计目录内文件数与总字节。
func CountLocalFiles(root string) (int, int64, error) {
	files, total, err := ListLocalFiles(root)
	return len(files), total, err
}
