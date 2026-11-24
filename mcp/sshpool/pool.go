package sshpool

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// Pool 按 alias 缓存 *ssh.Client
type Pool struct {
	mu      sync.Mutex
	clients map[string]*ssh.Client
	// Dial 建立新连接；成功后由池托管并监听 Wait 自动剔除
	Dial func(alias string) (*ssh.Client, error)
}

// New 新建空池
func New(dial func(alias string) (*ssh.Client, error)) *Pool {
	return &Pool{clients: map[string]*ssh.Client{}, Dial: dial}
}

// Acquire 取缓存或拨号
func (p *Pool) Acquire(alias string) (*ssh.Client, error) {
	if p == nil || p.Dial == nil {
		return nil, fmt.Errorf("SSH 连接池未就绪")
	}
	alias = strings.TrimSpace(alias)
	p.mu.Lock()
	if c := p.clients[alias]; c != nil {
		p.mu.Unlock()
		return c, nil
	}
	p.mu.Unlock()

	cli, err := p.Dial(alias)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	if old := p.clients[alias]; old != nil && old != cli {
		_ = old.Close()
	}
	if p.clients == nil {
		p.clients = map[string]*ssh.Client{}
	}
	p.clients[alias] = cli
	p.mu.Unlock()
	go func(name string, client *ssh.Client) {
		_ = client.Wait()
		p.mu.Lock()
		if p.clients[name] == client {
			delete(p.clients, name)
		}
		p.mu.Unlock()
	}(alias, cli)
	return cli, nil
}

// Drop 关闭并剔除
func (p *Pool) Drop(alias string) {
	if p == nil {
		return
	}
	alias = strings.TrimSpace(alias)
	p.mu.Lock()
	defer p.mu.Unlock()
	if c := p.clients[alias]; c != nil {
		_ = c.Close()
		delete(p.clients, alias)
	}
}

// CloseAll 关闭全部
func (p *Pool) CloseAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, c := range p.clients {
		if c != nil {
			_ = c.Close()
		}
		delete(p.clients, k)
	}
}

// WithRetry 取连接执行；遇连接层错误则丢弃并重拨一次。ctx 取消时不重试。
func (p *Pool) WithRetry(ctx context.Context, alias string, fn func(*ssh.Client) error) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	cli, err := p.Acquire(alias)
	if err != nil {
		return err
	}
	err = fn(cli)
	if err != nil && IsConnErr(err) && (ctx == nil || ctx.Err() == nil) {
		p.Drop(alias)
		cli, err2 := p.Acquire(alias)
		if err2 != nil {
			return err2
		}
		return fn(cli)
	}
	return err
}

// IsConnErr 是否像连接层错误（可重拨）
func IsConnErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, n := range []string{"connection reset", "broken pipe", "use of closed", "connection refused", "i/o timeout", "ssh:"} {
		if strings.Contains(msg, n) {
			return true
		}
	}
	return false
}

// HumanizeAuthError 常见鉴权失败转可读中文
func HumanizeAuthError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "unable to authenticate"),
		strings.Contains(low, "no supported methods remain"),
		strings.Contains(low, "permission denied"),
		strings.Contains(low, "auth fail"),
		strings.Contains(low, "authentication failed"):
		return fmt.Errorf("密码或密钥不正确")
	case strings.Contains(low, "解析私钥"), strings.Contains(low, "passphrase"):
		return fmt.Errorf("私钥或口令不正确")
	case strings.Contains(low, "读取私钥"):
		return fmt.Errorf("无法读取私钥文件")
	case strings.Contains(low, "未提供密码或私钥"):
		return fmt.Errorf("未提供密码或私钥")
	default:
		return err
	}
}
