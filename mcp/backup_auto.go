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
	"TNexus/mcp/backup"
)

const (
	autoBackupPrefix      = backup.AutoBackupPrefix
	manualBackupPrefix    = backup.ManualBackupPrefix
	defaultAutoInterval   = backup.DefaultInterval
	defaultAutoBackupKeep = backup.DefaultKeep
	autoBackupTargetLocal = backup.TargetLocal
	autoBackupTargetS3    = backup.TargetS3
	autoBackupS3Timeout   = backup.S3Timeout
)

// AutoBackupFile 自动备份目录 / 对象前缀下的一份 zip
type AutoBackupFile = backup.AutoFile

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
	if !backup.Due(st.LastBackupAt, st.AutoBackupIntervalDays, time.Now()) {
		return
	}
	if _, err := s.RunAutoBackup(false); err != nil {
		data.AppLogf("[backup] 自动备份失败: %v", err)
	}
}

func normalizeAutoBackupTarget(v string) string { return backup.NormalizeTarget(v) }
func normalizeAutoBackupS3Prefix(p string) string {
	return backup.NormalizeS3Prefix(p)
}

func validateAutoBackupTarget(st Settings) error {
	return backup.ValidateTarget(backup.TargetSpec{
		Label:    st.BackupLabel,
		Target:   st.AutoBackupTarget,
		Dir:      st.AutoBackupDir,
		S3Alias:  st.AutoBackupS3Alias,
		S3Prefix: st.AutoBackupS3Prefix,
	})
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
	backup.PruneLocal(strings.TrimSpace(st.AutoBackupDir), st.AutoBackupKeep)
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
	backup.PruneLocal(dir, keep)
}

func (s *Service) pruneAutoBackupsS3(st Settings) {
	keep := st.AutoBackupKeep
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
	for _, key := range backup.KeysToPrune(backup.FilterAutoObjectKeys(keys), keep) {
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
	return backup.ListLocal(st.AutoBackupDir)
}

func (s *Service) listAutoBackupsLocal(st Settings) []AutoBackupFile {
	return backup.ListLocal(st.AutoBackupDir)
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
		if !backup.IsAutoZipName(base) {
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

// RestoreAutoBackupFromS3 从对象存储下载指定自动备份 zip 并导入恢复。
// pathSpec 支持 "alias:key" 或纯对象键（使用当前自动备份的 S3 别名）。
func (s *Service) RestoreAutoBackupFromS3(ctx context.Context, pathSpec string) (ImportBackupResult, error) {
	pathSpec = strings.TrimSpace(pathSpec)
	if pathSpec == "" {
		return ImportBackupResult{}, wrapErr("[denied]", "请指定要恢复的对象路径")
	}
	alias := ""
	key := pathSpec
	if i := strings.IndexByte(pathSpec, ':'); i > 0 {
		alias = strings.TrimSpace(pathSpec[:i])
		key = strings.TrimPrefix(strings.TrimSpace(pathSpec[i+1:]), "/")
	}
	if alias == "" {
		alias = strings.TrimSpace(s.GetSettings().AutoBackupS3Alias)
	}
	if alias == "" || key == "" {
		return ImportBackupResult{}, wrapErr("[denied]", "对象存储别名或对象键无效")
	}
	storage, secret, err := s.s3ByAliasWithSecret(alias)
	if err != nil {
		return ImportBackupResult{}, err
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
	}
	resp, err := s.s3Do(ctx, storage, secret, http.MethodGet, key, nil, nil, 0, s3EmptyHash, "")
	if err != nil {
		return ImportBackupResult{}, fmt.Errorf("下载对象存储备份失败: %w", err)
	}
	defer resp.Body.Close()

	tmp, err := os.CreateTemp("", "tnexus-s3-restore-*.zip")
	if err != nil {
		return ImportBackupResult{}, fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, io.LimitReader(resp.Body, 256<<20)); err != nil {
		_ = tmp.Close()
		return ImportBackupResult{}, fmt.Errorf("写入临时备份文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return ImportBackupResult{}, err
	}
	return s.ImportConfigBackup(tmpPath)
}

type s3ObjectInfo struct {
	Key          string
	Size         int64
	LastModified string
}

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
