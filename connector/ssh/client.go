package sshx

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"os"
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
	p := strings.ReplaceAll(path, "\\", "/")
	if i := strings.LastIndex(p, "/"); i > 0 {
		_ = sc.MkdirAll(p[:i])
	}
	f, err := sc.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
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
	p := strings.ReplaceAll(remotePath, "\\", "/")
	if i := strings.LastIndex(p, "/"); i > 0 {
		_ = sc.MkdirAll(p[:i])
	}
	out, err := sc.Create(p)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
