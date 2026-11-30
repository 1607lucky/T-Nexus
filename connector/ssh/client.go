package sshx

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Cred 连接凭据（进程内明文，勿落盘/勿回传 MCP）
type Cred struct {
	Host            string
	Port            int
	User            string
	Password        string
	KeyFile         string
	KeyPass         string
	Timeout         time.Duration
	HostKeyCallback ssh.HostKeyCallback
	// DialContext 可选；未设则直连。用于 HTTP/SOCKS 出站代理。
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
}

// ExecResult 命令结果
type ExecResult struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

// Dial 建立 SSH 客户端
func Dial(c Cred) (*ssh.Client, error) {
	if strings.TrimSpace(c.Host) == "" {
		return nil, fmt.Errorf("主机为空")
	}
	if c.Port <= 0 {
		c.Port = 22
	}
	if strings.TrimSpace(c.User) == "" {
		return nil, fmt.Errorf("用户名为空")
	}
	if c.Timeout <= 0 {
		c.Timeout = 15 * time.Second
	}
	auth, err := buildAuth(c)
	if err != nil {
		return nil, err
	}
	cb := c.HostKeyCallback
	if cb == nil {
		return nil, fmt.Errorf("未配置 Host Key 校验")
	}
	cfg := &ssh.ClientConfig{
		User:            c.User,
		Auth:            auth,
		HostKeyCallback: cb,
		Timeout:         c.Timeout,
	}
	addr := net.JoinHostPort(c.Host, fmt.Sprintf("%d", c.Port))
	dial := c.DialContext
	if dial == nil {
		d := &net.Dialer{Timeout: c.Timeout, KeepAlive: 30 * time.Second}
		dial = d.DialContext
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.Timeout)
	defer cancel()
	conn, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return ssh.NewClient(cc, chans, reqs), nil
}

func buildAuth(c Cred) ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod
	if kf := strings.TrimSpace(c.KeyFile); kf != "" {
		key, err := os.ReadFile(kf)
		if err != nil {
			return nil, fmt.Errorf("读取私钥失败: %w", err)
		}
		var signer ssh.Signer
		if strings.TrimSpace(c.KeyPass) != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(key, []byte(c.KeyPass))
		} else {
			signer, err = ssh.ParsePrivateKey(key)
		}
		if err != nil {
			return nil, fmt.Errorf("解析私钥失败: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if c.Password != "" {
		methods = append(methods, ssh.Password(c.Password))
	}
	if len(methods) == 0 {
		return nil, fmt.Errorf("未提供密码或私钥")
	}
	return methods, nil
}

// Exec 在已连接 client 上执行命令
func Exec(ctx context.Context, client *ssh.Client, command string, timeout time.Duration) (ExecResult, error) {
	if client == nil {
		return ExecResult{}, fmt.Errorf("SSH 未连接")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	session, err := client.NewSession()
	if err != nil {
		return ExecResult{}, err
	}
	defer session.Close()
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var res ExecResult
	select {
	case <-ctx.Done():
		_ = session.Close()
		return res, fmt.Errorf("[timeout] 已取消")
	case <-timer.C:
		_ = session.Close()
		return res, fmt.Errorf("[timeout] 命令执行超时")
	case err := <-done:
		res.Stdout = stdout.String()
		res.Stderr = stderr.String()
		if err == nil {
			res.ExitCode = 0
			return res, nil
		}
		if ee, ok := err.(*ssh.ExitError); ok {
			res.ExitCode = ee.ExitStatus()
			return res, nil
		}
		return res, err
	}
}

// SFTPList 列目录
func SFTPList(client *ssh.Client, path string) ([]map[string]any, error) {
	sc, err := sftp.NewClient(client)
	if err != nil {
		return nil, err
	}
	defer sc.Close()
	if strings.TrimSpace(path) == "" {
		path = "."
		if wd, err := sc.Getwd(); err == nil && wd != "" {
			path = wd
		}
	}
	entries, err := sc.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		mode := e.Mode()
		out = append(out, map[string]any{
			"name":        e.Name(),
			"isDir":       e.IsDir(),
			"size":        e.Size(),
			"mtime":       e.ModTime().Format(time.RFC3339),
			"isSymlink":   mode&os.ModeSymlink != 0,
			"permissions": mode.String(),
		})
	}
	return out, nil
}

// SFTPRead 读小文件；isBase64 表示非 utf-8
func SFTPRead(client *ssh.Client, path string, maxBytes int64) (content string, isBase64 bool, err error) {
	if maxBytes <= 0 {
		maxBytes = 256 * 1024
	}
	if maxBytes > 4*1024*1024 {
		maxBytes = 4 * 1024 * 1024
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		return "", false, err
	}
	defer sc.Close()
	f, err := sc.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return "", false, err
	}
	if int64(len(b)) > maxBytes {
		return "", false, fmt.Errorf("文件超过上限 %d 字节", maxBytes)
	}
	if utf8.Valid(b) {
		return string(b), false, nil
	}
	return base64.StdEncoding.EncodeToString(b), true, nil
}

// SFTPWrite 写小文本文件（覆盖）
func SFTPWrite(client *ssh.Client, path, content string) error {
	return SFTPWriteBytes(client, path, []byte(content))
}

// SFTPWriteBytes 写字节（覆盖；必要时创建父目录）
func SFTPWriteBytes(client *ssh.Client, path string, data []byte) error {
	sc, err := sftp.NewClient(client)
	if err != nil {
		return err
	}
	defer sc.Close()
	p := normalizeRemotePath(path)
	if err := ensureRemoteDir(sc, p); err != nil {
		return err
	}
	f, err := sc.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

// normalizeRemotePath 统一成远端风格（正斜杠），Windows 本机也不会拼出反斜杠目录
func normalizeRemotePath(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

// remoteDir 返回远端路径的父目录；没有父目录（相对名）时返回空串
func remoteDir(p string) string {
	p = normalizeRemotePath(p)
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return ""
}

// ensureRemoteDir 确保远端父目录存在。
// 创建失败必须报错：以前这里吞掉错误，后续 Create 会以另一种难懂的错误失败，
// 排查时很难联想到是目录权限问题。
func ensureRemoteDir(sc *sftp.Client, p string) error {
	dir := remoteDir(p)
	if dir == "" {
		return nil
	}
	if err := sc.MkdirAll(dir); err != nil {
		return fmt.Errorf("创建远端目录 %s 失败: %w", dir, err)
	}
	return nil
}

// SFTPUpload 本机文件上传到远端
func SFTPUpload(client *ssh.Client, localPath, remotePath string) error {
	in, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer in.Close()
	sc, err := sftp.NewClient(client)
	if err != nil {
		return err
	}
	defer sc.Close()
	p := normalizeRemotePath(remotePath)
	if err := ensureRemoteDir(sc, p); err != nil {
		return err
	}
	out, err := sc.Create(p)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// SFTPUploadPath 上传文件或目录到远端。
// remotePath 是目标路径：本机为文件时写到该路径；本机为目录时在远端建同名目录并递归上传。
// progress 可为 nil，用于上传过程中回报已完成文件数与字节数；ctx 取消时在文件之间尽快退出。
// 返回上传的文件数与总字节数，便于流水线输出统计。
func SFTPUploadPath(ctx context.Context, client *ssh.Client, localPath, remotePath string, progress func(files int, bytes int64)) (files int, bytes int64, err error) {
	st, err := os.Stat(localPath)
	if err != nil {
		return 0, 0, err
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		return 0, 0, err
	}
	defer sc.Close()
	remote := normalizeRemotePath(remotePath)
	if !st.IsDir() {
		n, err := uploadOne(sc, localPath, remote)
		return 1, n, err
	}
	root := strings.TrimSuffix(remote, "/")
	if err := sc.MkdirAll(root); err != nil {
		return 0, 0, err
	}
	err = filepath.WalkDir(localPath, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		rel, relErr := filepath.Rel(localPath, path)
		if relErr != nil {
			return relErr
		}
		// 目标路径统一用正斜杠，Windows 本机上传也不会拼出反斜杠目录
		next := root + "/" + filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			return sc.MkdirAll(next)
		}
		if !d.Type().IsRegular() {
			// 符号链接等直接跳过，避免把链接目标意外传出去
			return nil
		}
		n, uerr := uploadOne(sc, path, next)
		if uerr != nil {
			return uerr
		}
		files++
		bytes += n
		if progress != nil && files%20 == 0 {
			progress(files, bytes)
		}
		return nil
	})
	return files, bytes, err
}

func uploadOne(sc *sftp.Client, localPath, remotePath string) (int64, error) {
	in, err := os.Open(localPath)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	if err := ensureRemoteDir(sc, remotePath); err != nil {
		return 0, err
	}
	out, err := sc.Create(normalizeRemotePath(remotePath))
	if err != nil {
		return 0, err
	}
	defer out.Close()
	return io.Copy(out, in)
}

// SFTPDownloadPath 下载远端文件或目录到本机。
// localPath 是本机目标路径：远端为文件时写到该路径；远端为目录时在本机建同名目录并递归下载。
// progress 可为 nil，用于下载过程中回报已完成文件数与字节数；ctx 取消时在文件之间尽快退出。
func SFTPDownloadPath(ctx context.Context, client *ssh.Client, remotePath, localPath string, progress func(files int, bytes int64)) (files int, bytes int64, err error) {
	sc, err := sftp.NewClient(client)
	if err != nil {
		return 0, 0, err
	}
	defer sc.Close()
	src := normalizeRemotePath(remotePath)
	st, err := sc.Stat(src)
	if err != nil {
		return 0, 0, err
	}
	if !st.IsDir() {
		n, err := downloadOne(sc, src, localPath)
		return 1, n, err
	}
	root := filepath.Clean(localPath)
	walker := sc.Walk(src)
	for walker.Step() {
		if walkErr := walker.Err(); walkErr != nil {
			return files, bytes, walkErr
		}
		if cerr := ctx.Err(); cerr != nil {
			return files, bytes, cerr
		}
		rel, relErr := filepath.Rel(src, walker.Path())
		if relErr != nil {
			return files, bytes, relErr
		}
		target := filepath.Join(root, rel)
		if walker.Stat().IsDir() {
			if mkErr := os.MkdirAll(target, 0o755); mkErr != nil {
				return files, bytes, mkErr
			}
			continue
		}
		if !walker.Stat().Mode().IsRegular() {
			continue
		}
		n, dErr := downloadOne(sc, walker.Path(), target)
		if dErr != nil {
			return files, bytes, dErr
		}
		files++
		bytes += n
		if progress != nil && files%20 == 0 {
			progress(files, bytes)
		}
	}
	return files, bytes, nil
}

func downloadOne(sc *sftp.Client, remotePath, localPath string) (int64, error) {
	in, err := sc.Open(remotePath)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	if dir := filepath.Dir(localPath); dir != "" {
		if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
			return 0, mkErr
		}
	}
	out, err := os.Create(localPath)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	return io.Copy(out, in)
}
