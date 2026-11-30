package backup

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"TNexus/data"
)

// ZipAddFile 把本地文件写入 zip
func ZipAddFile(zw *zip.Writer, src, nameInZip string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return ZipAddBytes(zw, nameInZip, b)
}

// ZipAddBytes 写入 zip 条目
func ZipAddBytes(zw *zip.Writer, nameInZip string, b []byte) error {
	w, err := zw.Create(filepath.ToSlash(nameInZip))
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// ReadZipFile 读取单个 zip 条目（上限 1MiB）
func ReadZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 1<<20))
}

// UnzipFile 解压到目标路径
func UnzipFile(f *zip.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}

// CopyDir 递归复制目录
func CopyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		return data.WriteFileAtomic(target, b, 0600)
	})
}

// FileExists 文件存在且非目录
func FileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// 以下为自动备份命名（与 Service 编排解耦）

const (
	AutoBackupPrefix    = "t-nexus-auto-"
	ManualBackupPrefix  = "t-nexus-backup-"
	BackupLabelMaxRunes = 64
)

// SanitizeLabel 规范化备份标识
func SanitizeLabel(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("请填写备份标识")
	}
	var b strings.Builder
	n := 0
	for _, r := range raw {
		if n >= BackupLabelMaxRunes {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			n++
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
			n++
		case r >= 0x4e00 && r <= 0x9fff:
			b.WriteRune(r)
			n++
		default:
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
				n++
			}
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" {
		return "", fmt.Errorf("备份标识无效")
	}
	return out, nil
}

// ManualFilename 手动导出默认文件名
func ManualFilename(label string) string {
	return fmt.Sprintf("%s%s-%s.zip", ManualBackupPrefix, label, time.Now().Format("20060102"))
}

// AutoFilename 自动备份文件名
func AutoFilename(label string) string {
	return fmt.Sprintf("%s%s-%s.zip", AutoBackupPrefix, label, time.Now().Format("20060102-150405"))
}
