package mcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	sshx "TNexus/connector/ssh"
	"golang.org/x/crypto/ssh"
)

func (s *Service) withSSHRetry(alias string, fn func(*ssh.Client) error) error {
	cli, err := s.acquireSSH(alias)
	if err != nil {
		return err
	}
	err = fn(cli)
	if err != nil && isConnErr(err) {
		s.dropOwnedSSH(alias)
		cli, err2 := s.acquireSSH(alias)
		if err2 != nil {
			return err2
		}
		return fn(cli)
	}
	return err
}

func (s *Service) handleSftpList(_ context.Context, a SftpListArgs) (any, error) {
	path := ""
	if a.Path != nil {
		path = strings.TrimSpace(*a.Path)
	}
	var entries []map[string]any
	err := s.withSSHRetry(a.Server, func(cli *ssh.Client) error {
		var e error
		entries, e = sshx.SFTPList(cli, path)
		return e
	})
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []map[string]any{}
	}
	return map[string]any{"entries": entries}, nil
}

func (s *Service) handleSftpRead(_ context.Context, a SftpReadArgs) (any, error) {
	if pathBlocked(a.Path) {
		return nil, wrapErr("[blocked]", "敏感路径禁止读取: "+a.Path)
	}
	max := int64(262144)
	if a.MaxBytes != nil && *a.MaxBytes > 0 {
		max = *a.MaxBytes
	}
	var content string
	var isB64 bool
	err := s.withSSHRetry(a.Server, func(cli *ssh.Client) error {
		var e error
		content, isB64, e = sshx.SFTPRead(cli, a.Path, max)
		return e
	})
	if err != nil {
		return nil, err
	}
	enc := "utf-8"
	if isB64 {
		enc = "base64"
	} else {
		content = s.redactText(context.Background(), content, a.Server)
	}
	return map[string]any{"path": a.Path, "encoding": enc, "content": content}, nil
}

func (s *Service) handleSftpWrite(_ context.Context, a SftpWriteArgs) (any, error) {
	if pathBlocked(a.Path) {
		return nil, wrapErr("[blocked]", "敏感路径禁止写入: "+a.Path)
	}
	var data []byte
	var used []string
	switch {
	case a.Content != nil && *a.Content != "":
		resolved, plains, err := s.SubstituteVaultPlaceholders(*a.Content)
		if err != nil {
			return nil, err
		}
		used = plains
		data = []byte(resolved)
	case a.ContentBase64 != nil && *a.ContentBase64 != "":
		b, err := base64.StdEncoding.DecodeString(*a.ContentBase64)
		if err != nil {
			return nil, fmt.Errorf("content_base64 无效: %w", err)
		}
		data = b
	default:
		return nil, wrapErr("[denied]", "content / content_base64 必须提供其一")
	}
	if int64(len(data)) > 16*1024*1024 {
		return nil, wrapErr("[denied]", "单次写入超过 16 MiB，请改用 sftp_upload")
	}
	err := s.withSSHRetry(a.Server, func(cli *ssh.Client) error {
		return sshx.SFTPWriteBytes(cli, a.Path, data)
	})
	if err != nil {
		return nil, err
	}
	_ = used
	return map[string]any{"ok": true, "path": a.Path, "bytes": len(data)}, nil
}

func (s *Service) handleSftpUpload(ctx context.Context, a SftpUploadArgs) (any, error) {
	if pathBlocked(a.RemotePath) {
		return nil, wrapErr("[blocked]", "敏感路径禁止写入: "+a.RemotePath)
	}
	st, err := os.Stat(a.LocalPath)
	if err != nil {
		return nil, fmt.Errorf("本地文件不存在: %w", err)
	}
	if st.IsDir() {
		return nil, wrapErr("[denied]", "sftp_upload 仅支持单个文件，目录请先打包")
	}
	reportProgress(ctx, fmt.Sprintf("上传中：%s → %s（%.1f MiB）", a.LocalPath, a.RemotePath, float64(st.Size())/(1<<20)))
	err = s.withSSHRetry(a.Server, func(cli *ssh.Client) error {
		return sshx.SFTPUpload(cli, a.LocalPath, a.RemotePath)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":          true,
		"local_path":  a.LocalPath,
		"remote_path": a.RemotePath,
		"bytes":       st.Size(),
	}, nil
}
