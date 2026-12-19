package sshx

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"

	"golang.org/x/crypto/ssh"
)

// jumpOwnedConn 包装经跳板机建立的连接；连接关闭时一并关闭所属的跳板机 SSH 客户端，
// 避免目标客户端从连接池剔除时泄漏跳板机连接。
type jumpOwnedConn struct {
	net.Conn
	jump *ssh.Client
	once sync.Once
}

func (c *jumpOwnedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		if c.jump != nil {
			_ = c.jump.Close()
		}
	})
	return err
}

// DialViaJump 通过已建立的跳板机 SSH 客户端拨号目标主机。
// 无论成功与否，目标连接关闭（或拨号失败）时都会关闭 jump，调用方无需再手动关闭 jump。
func DialViaJump(jump *ssh.Client, c Cred) (*ssh.Client, error) {
	if jump == nil {
		return nil, fmt.Errorf("跳板机连接为空")
	}
	var owned *jumpOwnedConn
	c.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		raw, err := jump.Dial(network, address)
		if err != nil {
			return nil, err
		}
		owned = &jumpOwnedConn{Conn: raw, jump: jump}
		return owned, nil
	}
	cli, err := Dial(c)
	if err != nil {
		if owned != nil {
			_ = owned.Close()
		} else {
			_ = jump.Close()
		}
		return nil, err
	}
	return cli, nil
}

// LocalForward 本机回环端口到远端 TCP 地址的 SSH 隧道转发器（127.0.0.1:ephemeral -> remoteAddr）。
type LocalForward struct {
	ln     net.Listener
	sshCli *ssh.Client
	remote string
	once   sync.Once
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
}

// StartLocalForward 在 127.0.0.1 随机端口上开启 TCP 转发到远端地址。
// Close 时会关闭监听、已建立的转发连接以及所属 sshCli。
func StartLocalForward(sshCli *ssh.Client, remoteAddr string) (*LocalForward, error) {
	if sshCli == nil {
		return nil, fmt.Errorf("SSH 客户端为空")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = sshCli.Close()
		return nil, fmt.Errorf("监听本地隧道端口失败: %w", err)
	}
	f := &LocalForward{
		ln:     ln,
		sshCli: sshCli,
		remote: remoteAddr,
		conns:  map[net.Conn]struct{}{},
	}
	go f.serve()
	return f, nil
}

// Addr 返回本地监听地址（形如 127.0.0.1:54321）。
func (f *LocalForward) Addr() string {
	if f == nil || f.ln == nil {
		return ""
	}
	return f.ln.Addr().String()
}

// Close 关闭隧道监听、活动连接及底层 SSH 客户端。
func (f *LocalForward) Close() {
	if f == nil {
		return
	}
	f.once.Do(func() {
		if f.ln != nil {
			_ = f.ln.Close()
		}
		f.mu.Lock()
		for c := range f.conns {
			_ = c.Close()
		}
		f.conns = nil
		f.mu.Unlock()
		if f.sshCli != nil {
			_ = f.sshCli.Close()
		}
	})
}

func (f *LocalForward) track(c net.Conn) {
	f.mu.Lock()
	if f.conns != nil {
		f.conns[c] = struct{}{}
	}
	f.mu.Unlock()
}

func (f *LocalForward) untrack(c net.Conn) {
	f.mu.Lock()
	delete(f.conns, c)
	f.mu.Unlock()
}

func (f *LocalForward) serve() {
	for {
		localConn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.pipe(localConn)
	}
}

func (f *LocalForward) pipe(localConn net.Conn) {
	f.track(localConn)
	defer func() {
		f.untrack(localConn)
		_ = localConn.Close()
	}()
	remoteConn, err := f.sshCli.Dial("tcp", f.remote)
	if err != nil {
		return
	}
	f.track(remoteConn)
	defer func() {
		f.untrack(remoteConn)
		_ = remoteConn.Close()
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(remoteConn, localConn)
		_ = remoteConn.Close()
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(localConn, remoteConn)
		_ = localConn.Close()
	}()
	wg.Wait()
}
