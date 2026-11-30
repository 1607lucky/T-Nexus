package backup

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	TargetLocal     = "local"
	TargetS3        = "s3"
	DefaultInterval = 7
	DefaultKeep     = 10
	S3Timeout       = 10 * time.Minute
)

// AutoFile 自动备份目录 / 对象前缀下的一份 zip
type AutoFile struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	ModTime  string `json:"modTime"`
	Location string `json:"location,omitempty"` // local | s3
}

// NormalizeTarget local | s3
func NormalizeTarget(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case TargetS3:
		return TargetS3
	default:
		return TargetLocal
	}
}

// NormalizeS3Prefix 去掉首尾空白与前导 /；非空时保证以 / 结尾
func NormalizeS3Prefix(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return ""
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p
}

// IsAutoZipName 是否自动备份 zip 文件名
func IsAutoZipName(name string) bool {
	return strings.HasPrefix(name, AutoBackupPrefix) && strings.HasSuffix(strings.ToLower(name), ".zip")
}

// TargetSpec 校验自动备份目标所需字段（避免依赖 settings 包）
type TargetSpec struct {
	Label    string
	Target   string
	Dir      string
	S3Alias  string
	S3Prefix string
}

// ValidateTarget 校验自动备份目标配置
func ValidateTarget(spec TargetSpec) error {
	if _, err := SanitizeLabel(spec.Label); err != nil {
		return err
	}
	switch NormalizeTarget(spec.Target) {
	case TargetS3:
		if strings.TrimSpace(spec.S3Alias) == "" {
			return fmt.Errorf("请选择对象存储别名")
		}
		if NormalizeS3Prefix(spec.S3Prefix) == "" {
			return fmt.Errorf("请填写对象路径前缀")
		}
		return nil
	default:
		dir := strings.TrimSpace(spec.Dir)
		if dir == "" {
			return fmt.Errorf("请先选择自动备份目录")
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("自动备份目录不可用")
		}
		return nil
	}
}

// Due 是否到了自动备份周期
func Due(lastBackupAt string, intervalDays int, now time.Time) bool {
	days := intervalDays
	if days <= 0 {
		days = DefaultInterval
	}
	if lastBackupAt == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, lastBackupAt)
	if err != nil {
		return true
	}
	return now.Sub(t) >= time.Duration(days)*24*time.Hour
}

// PruneLocal 本机目录按新→旧保留 keep 份
func PruneLocal(dir string, keep int) {
	if keep <= 0 {
		keep = DefaultKeep
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		modTime time.Time
	}
	var list []item
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !IsAutoZipName(name) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, item{path: filepath.Join(dir, name), modTime: info.ModTime()})
	}
	if len(list) <= keep {
		return
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].modTime.After(list[j].modTime)
	})
	for _, it := range list[keep:] {
		_ = os.Remove(it.path)
	}
}

// ListLocal 列出本机自动备份（新→旧）
func ListLocal(dir string) []AutoFile {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []AutoFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !IsAutoZipName(name) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, AutoFile{
			Name:     name,
			Path:     filepath.Join(dir, name),
			Size:     info.Size(),
			ModTime:  info.ModTime().Format(time.RFC3339),
			Location: TargetLocal,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime > out[j].ModTime
	})
	return out
}

// FilterAutoObjectKeys 从对象键列表筛出自动备份 zip
func FilterAutoObjectKeys(keys []string) []string {
	var list []string
	for _, key := range keys {
		base := path.Base(key)
		if IsAutoZipName(base) {
			list = append(list, key)
		}
	}
	return list
}

// KeysToPrune 按 basename 新→旧排序后，返回应删除的多余键
func KeysToPrune(keys []string, keep int) []string {
	if keep <= 0 {
		keep = DefaultKeep
	}
	list := append([]string(nil), keys...)
	if len(list) <= keep {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		return path.Base(list[i]) > path.Base(list[j])
	})
	return list[keep:]
}
