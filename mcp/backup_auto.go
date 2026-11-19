package mcp

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"TNexus/crypto"
	"TNexus/data"
)

const (
	autoBackupPrefix      = "t-nexus-auto-"
	manualBackupPrefix    = "t-nexus-backup-"
	defaultAutoInterval   = 7
	defaultAutoBackupKeep = 10
	autoBackupTargetLocal = "local"
	autoBackupTargetS3    = "s3"
	autoBackupS3Timeout   = 10 * time.Minute
	backupLabelMaxRunes   = 64
)

// SanitizeBackupLabel 规范化备份标识：去空白、替换不安全字符；空值报错。
func SanitizeBackupLabel(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("请填写备份标识")
	}
	var b strings.Builder
	n := 0
	for _, r := range raw {
		if n >= backupLabelMaxRunes {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			n++
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
			n++
		case r >= 0x4e00 && r <= 0x9fff: // 常用汉字，便于本机文件辨认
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

// ManualBackupFilename 手动导出默认文件名
func ManualBackupFilename(label string) string {
	return fmt.Sprintf("%s%s-%s.zip", manualBackupPrefix, label, time.Now().Format("20060102"))
}

// AutoBackupFilename 自动备份文件名
func AutoBackupFilename(label string) string {
	return fmt.Sprintf("%s%s-%s.zip", autoBackupPrefix, label, time.Now().Format("20060102-150405"))
}

// AutoBackupFile 自动备份目录 / 对象前缀下的一份 zip
type AutoBackupFile struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	ModTime  string `json:"modTime"`
	Location string `json:"location,omitempty"` // local | s3
}

// startBackupJanitor 定时检查自动备份；启动先跑一次，之后每小时看一次是否到期。
func (s *Service) startBackupJanitor() {
	s.lifeMu.Lock()
	if s.backupJanitorOn || !s.lifeOn || s.lifeStop == nil {
		s.lifeMu.Unlock()
		return
	}
	s.backupJanitorOn = true
	stop := s.lifeStop
	s.bgCount++
	s.lifeMu.Unlock()
	go func() {
		defer s.endBackground()
		s.maybeRunAutoBackup()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.maybeRunAutoBackup()
			}
		}
	}()
}

func (s *Service) maybeRunAutoBackup() {
	defer func() {
		if r := recover(); r != nil {
			data.LogPanic("backup-janitor", r)
		}
	}()
	if crypto.IsLocked() {
		return
	}
	st := s.GetSettings()
	if !st.AutoBackupEnabled {
		return
	}
	if err := validateAutoBackupTarget(st); err != nil {
		return
	}
	days := st.AutoBackupIntervalDays
	if days <= 0 {
		days = defaultAutoInterval
	}
	if st.LastBackupAt != "" {
		t, err := time.Parse(time.RFC3339, st.LastBackupAt)
		if err == nil && time.Since(t) < time.Duration(days)*24*time.Hour {
			return
		}
	}
	if _, err := s.RunAutoBackup(false); err != nil {
		data.AppLogf("[backup] 自动备份失败: %v", err)
	}
}

func normalizeAutoBackupTarget(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case autoBackupTargetS3:
		return autoBackupTargetS3
	default:
		return autoBackupTargetLocal
	}
}

// normalizeAutoBackupS3Prefix 去掉首尾空白与前导 /，空值保持空；非空时保证以 / 结尾以便按目录上传。
func normalizeAutoBackupS3Prefix(p string) string {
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

func validateAutoBackupTarget(st Settings) error {
	if _, err := SanitizeBackupLabel(st.BackupLabel); err != nil {
		return err
	}
	switch normalizeAutoBackupTarget(st.AutoBackupTarget) {
	case autoBackupTargetS3:
		if strings.TrimSpace(st.AutoBackupS3Alias) == "" {
			return fmt.Errorf("请选择对象存储别名")
		}
		if normalizeAutoBackupS3Prefix(st.AutoBackupS3Prefix) == "" {
			return fmt.Errorf("请填写对象路径前缀")
		}
		return nil
	default:
		dir := strings.TrimSpace(st.AutoBackupDir)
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

// RunAutoBackup 按配置目标写入一份加密配置 zip（本机目录或对象存储）。
func (s *Service) RunAutoBackup(force bool) (string, error) {
	if crypto.IsLocked() {
		return "", fmt.Errorf("凭据库已锁定，请先解锁")
	}
	st := s.GetSettings()
	if !force && !st.AutoBackupEnabled {
		return "", fmt.Errorf("尚未启用自动备份")
	}
	if err := validateAutoBackupTarget(st); err != nil {
		return "", err
	}
	label, err := SanitizeBackupLabel(st.BackupLabel)
	if err != nil {
		return "", err
	}
	name := AutoBackupFilename(label)
	target := normalizeAutoBackupTarget(st.AutoBackupTarget)
	if target == autoBackupTargetS3 {
		out, err := s.runAutoBackupToS3(st, name)
		if err != nil {
			return "", err
		}
		s.MarkConfigBackupDone()
		s.pruneAutoBackupsS3(st)
		return out, nil
	}
	dest := filepath.Join(strings.TrimSpace(st.AutoBackupDir), name)
	out, err := s.ExportConfigBackup(dest, st.AutoBackupIncludeAudit)
	if err != nil {
		return "", err
	}
	s.MarkConfigBackupDone()
	s.pruneAutoBackupsLocal(strings.TrimSpace(st.AutoBackupDir), st.AutoBackupKeep)
	return out, nil
}

func (s *Service) runAutoBackupToS3(st Settings, name string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "t-nexus-backup-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	tmpPath := filepath.Join(tmpDir, name)
	if _, err := s.ExportConfigBackup(tmpPath, st.AutoBackupIncludeAudit); err != nil {
		return "", err
	}
	prefix := normalizeAutoBackupS3Prefix(st.AutoBackupS3Prefix)
	alias := strings.TrimSpace(st.AutoBackupS3Alias)
	code, out, err := s.runS3UploadTask(context.Background(), alias, tmpPath, prefix, autoBackupS3Timeout, nil)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("上传对象存储失败（code=%d）: %s", code, strings.TrimSpace(out))
	}
	key := s3UploadFileKey(prefix, tmpPath)
	return fmt.Sprintf("%s:%s", alias, key), nil
}

func (s *Service) pruneAutoBackupsLocal(dir string, keep int) {
	if keep <= 0 {
		keep = defaultAutoBackupKeep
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
		if !strings.HasPrefix(name, autoBackupPrefix) || !strings.HasSuffix(strings.ToLower(name), ".zip") {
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

func (s *Service) pruneAutoBackupsS3(st Settings) {
	keep := st.AutoBackupKeep
	if keep <= 0 {
		keep = defaultAutoBackupKeep
	}
	alias := strings.TrimSpace(st.AutoBackupS3Alias)
	prefix := normalizeAutoBackupS3Prefix(st.AutoBackupS3Prefix)
	storage, secret, err := s.s3ByAliasWithSecret(alias)
	if err != nil {
		data.AppLogf("[backup] 裁剪对象备份失败: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	keys, err := s.s3ListKeys(ctx, storage, secret, prefix, 0)
	if err != nil {
		data.AppLogf("[backup] 列出对象备份失败: %v", err)
		return
	}
	var list []string
	for _, key := range keys {
		base := path.Base(key)
		if !strings.HasPrefix(base, autoBackupPrefix) || !strings.HasSuffix(strings.ToLower(base), ".zip") {
			continue
		}
		list = append(list, key)
	}
	if len(list) <= keep {
		return
	}
	sort.Slice(list, func(i, j int) bool {
		return path.Base(list[i]) > path.Base(list[j])
	})
	for _, key := range list[keep:] {
		if err := s.s3DeleteObject(ctx, storage, secret, key); err != nil {
			data.AppLogf("[backup] 删除旧对象备份失败 %s: %v", key, err)
		}
	}
}

func (s *Service) s3DeleteObject(ctx context.Context, st S3Storage, secret, key string) error {
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	if key == "" {
		return fmt.Errorf("对象键为空")
	}
	resp, err := s.s3Do(ctx, st, secret, http.MethodDelete, key, nil, nil, 0, s3EmptyHash, "")
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return nil
}

// ListAutoBackups 列出当前目标下的自动备份（新→旧）
func (s *Service) ListAutoBackups() []AutoBackupFile {
	st := s.GetSettings()
	if normalizeAutoBackupTarget(st.AutoBackupTarget) == autoBackupTargetS3 {
		return s.listAutoBackupsS3(st)
	}
	return s.listAutoBackupsLocal(st)
}

func (s *Service) listAutoBackupsLocal(st Settings) []AutoBackupFile {
	dir := strings.TrimSpace(st.AutoBackupDir)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []AutoBackupFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, autoBackupPrefix) || !strings.HasSuffix(strings.ToLower(name), ".zip") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, AutoBackupFile{
			Name:     name,
			Path:     filepath.Join(dir, name),
			Size:     info.Size(),
			ModTime:  info.ModTime().Format(time.RFC3339),
			Location: autoBackupTargetLocal,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime > out[j].ModTime
	})
	return out
}

func (s *Service) listAutoBackupsS3(st Settings) []AutoBackupFile {
	alias := strings.TrimSpace(st.AutoBackupS3Alias)
	prefix := normalizeAutoBackupS3Prefix(st.AutoBackupS3Prefix)
	if alias == "" || prefix == "" {
		return nil
	}
	storage, secret, err := s.s3ByAliasWithSecret(alias)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	items, err := s.s3ListObjects(ctx, storage, secret, prefix, 0)
	if err != nil {
		data.AppLogf("[backup] 列出对象备份失败: %v", err)
		return nil
	}
	var out []AutoBackupFile
	for _, it := range items {
		base := path.Base(it.Key)
		if !strings.HasPrefix(base, autoBackupPrefix) || !strings.HasSuffix(strings.ToLower(base), ".zip") {
			continue
		}
		mod := it.LastModified
		if mod == "" {
			mod = base
		}
		out = append(out, AutoBackupFile{
			Name:     base,
			Path:     alias + ":" + it.Key,
			Size:     it.Size,
			ModTime:  mod,
			Location: autoBackupTargetS3,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name > out[j].Name
	})
	return out
}

type s3ObjectInfo struct {
	Key          string
	Size         int64
	LastModified string
}

// s3ListObjects 列出对象（含大小与修改时间）；limit<=0 表示不限
func (s *Service) s3ListObjects(ctx context.Context, st S3Storage, secret, prefix string, limit int) ([]s3ObjectInfo, error) {
	out := make([]s3ObjectInfo, 0)
	token := ""
	for {
		q := url.Values{}
		q.Set("list-type", "2")
		q.Set("max-keys", "1000")
		if prefix != "" {
			q.Set("prefix", prefix)
		}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := s.s3Do(ctx, st, secret, http.MethodGet, "", q, nil, 0, s3EmptyHash, "")
		if err != nil {
			return nil, err
		}
		var parsed s3ListResult
		derr := xml.NewDecoder(resp.Body).Decode(&parsed)
		_ = resp.Body.Close()
		if derr != nil {
			return nil, fmt.Errorf("解析 S3 列表响应失败: %w", derr)
		}
		for _, item := range parsed.Contents {
			out = append(out, s3ObjectInfo{
				Key:          item.Key,
				Size:         item.Size,
				LastModified: item.LastModified,
			})
			if limit > 0 && len(out) >= limit {
				return out, nil
			}
		}
		if !parsed.IsTruncated || parsed.NextContinuationToken == "" {
			return out, nil
		}
		token = parsed.NextContinuationToken
	}
}
