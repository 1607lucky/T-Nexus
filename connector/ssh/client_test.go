package sshx

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// 这里用一个「进程内 SSH 服务端」跑真实握手与 SFTP 会话，
// 而不是把函数拆到无法验证的桩上：
// 连接、exec 退出码、远端建目录、文件往返这几条都是线上真会走到的路径。

const testPassword = "test-pass"

type testServer struct {
	ln net.Listener
}

func startTestServer(t *testing.T) *testServer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成主机密钥失败: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("构造 signer 失败: %v", err)
	}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if string(pass) == testPassword {
				return nil, nil
			}
			return nil, fmt.Errorf("password rejected")
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	s := &testServer{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go s.serve(cfg)
	return s
}

func (s *testServer) cred(t *testing.T) Cred {
	t.Helper()
	host, portStr, err := net.SplitHostPort(s.ln.Addr().String())
	if err != nil {
		t.Fatalf("解析监听地址失败: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("解析端口失败: %v", err)
	}
	return Cred{
		Host:            host,
		Port:            port,
		User:            "tester",
		Password:        testPassword,
		Timeout:         3 * time.Second,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}
}

func (s *testServer) serve(cfg *ssh.ServerConfig) {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go serveConn(conn, cfg)
	}
}

func serveConn(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	sconn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer sconn.Close()
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "仅支持 session")
			continue
		}
		ch, chReqs, err := newCh.Accept()
		if err != nil {
			continue
		}
		go serveSession(ch, chReqs)
	}
}

func serveSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	for req := range reqs {
		switch req.Type {
		case "exec":
			var payload struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
				_ = req.Reply(false, nil)
				return
			}
			_ = req.Reply(true, nil)
			out, status := runFakeCommand(payload.Command)
			if out != "" {
				_, _ = ch.Write([]byte(out))
			}
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(status)}))
			return
		case "subsystem":
			var payload struct{ Name string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil || payload.Name != "sftp" {
				_ = req.Reply(false, nil)
				continue
			}
			_ = req.Reply(true, nil)
			srv, err := sftp.NewServer(ch)
			if err != nil {
				return
			}
			_ = srv.Serve()
			_ = srv.Close()
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

// runFakeCommand 只实现测试需要的三种：echo / false / sleep
func runFakeCommand(cmd string) (string, int) {
	switch {
	case strings.HasPrefix(cmd, "echo "):
		return strings.TrimPrefix(cmd, "echo ") + "\n", 0
	case cmd == "false":
		return "", 1
	case cmd == "sleep":
		time.Sleep(300 * time.Millisecond)
		return "", 0
	default:
		return "", 127
	}
}

func TestNormalizeRemotePath(t *testing.T) {
	cases := []struct{ in, want string }{
		{`C:\Users\a\app.conf`, "C:/Users/a/app.conf"},
		{"/var/log/app.log", "/var/log/app.log"},
		{"a/b", "a/b"},
		{"", ""},
	}
	for _, c := range cases {
		if got := normalizeRemotePath(c.in); got != c.want {
			t.Fatalf("normalizeRemotePath(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestRemoteDir(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/var/log/app.log", "/var/log"},
		{"/app.log", ""},      // 根目录下的文件不需要创建父目录
		{"relative.conf", ""}, // 相对路径不猜父目录
		{`D:\data\x.txt`, "D:/data"},
	}
	for _, c := range cases {
		if got := remoteDir(c.in); got != c.want {
			t.Fatalf("remoteDir(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestDialValidation(t *testing.T) {
	cb := ssh.InsecureIgnoreHostKey()
	cases := []struct {
		name string
		cred Cred
		want string
	}{
		{"主机为空", Cred{User: "u", Password: "p", HostKeyCallback: cb}, "主机为空"},
		{"用户名为空", Cred{Host: "127.0.0.1", Password: "p", HostKeyCallback: cb}, "用户名为空"},
		{"无认证方式", Cred{Host: "127.0.0.1", User: "u", HostKeyCallback: cb}, "未提供密码或私钥"},
		{"缺主机指纹校验", Cred{Host: "127.0.0.1", User: "u", Password: "p"}, "未配置 Host Key 校验"},
		{"私钥不存在", Cred{Host: "127.0.0.1", User: "u", KeyFile: "/nonexistent/id_rsa", HostKeyCallback: cb}, "读取私钥失败"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Dial(c.cred)
			if err == nil {
				t.Fatal("期望返回错误")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("错误信息应包含 %q，实际 %q", c.want, err.Error())
			}
		})
	}
}

func TestExecNilClient(t *testing.T) {
	if _, err := Exec(context.Background(), nil, "echo hi", time.Second); err == nil {
		t.Fatal("client 为 nil 时应报错，不能静默成功")
	}
}

func TestDialAndExec(t *testing.T) {
	s := startTestServer(t)
	client, err := Dial(s.cred(t))
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer client.Close()

	res, err := Exec(context.Background(), client, "echo hello", 2*time.Second)
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if res.ExitCode != 0 || res.Stdout != "hello\n" {
		t.Fatalf("输出不符: %+v", res)
	}

	// 非零退出码不算错误，但必须如实带回 ExitCode
	res, err = Exec(context.Background(), client, "false", 2*time.Second)
	if err != nil {
		t.Fatalf("退出码非零时不应返回 error: %v", err)
	}
	if res.ExitCode != 1 {
		t.Fatalf("ExitCode = %d，期望 1", res.ExitCode)
	}
}

func TestExecTimeout(t *testing.T) {
	s := startTestServer(t)
	client, err := Dial(s.cred(t))
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer client.Close()

	start := time.Now()
	_, err = Exec(context.Background(), client, "sleep", 20*time.Millisecond)
	if err == nil {
		t.Fatal("超时应返回错误")
	}
	if !strings.Contains(err.Error(), "[timeout]") {
		t.Fatalf("超时错误应带 [timeout] 前缀，实际 %q", err.Error())
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("超时未生效，耗时 %v", elapsed)
	}
}

func TestSFTPRoundTrip(t *testing.T) {
	s := startTestServer(t)
	client, err := Dial(s.cred(t))
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer client.Close()

	dir := t.TempDir()
	// 父目录不预先创建：验证 ensureRemoteDir 会顺手建目录
	remoteFile := filepath.ToSlash(filepath.Join(dir, "nested", "deeper", "app.conf"))

	if err := SFTPWrite(client, remoteFile, "listen 80\n"); err != nil {
		t.Fatalf("写远端文件失败: %v", err)
	}
	content, isBase64, err := SFTPRead(client, remoteFile, 4096)
	if err != nil {
		t.Fatalf("读远端文件失败: %v", err)
	}
	if isBase64 || content != "listen 80\n" {
		t.Fatalf("内容不符: base64=%v content=%q", isBase64, content)
	}

	entries, err := SFTPList(client, filepath.ToSlash(filepath.Join(dir, "nested", "deeper")))
	if err != nil {
		t.Fatalf("列举目录失败: %v", err)
	}
	if len(entries) != 1 || entries[0]["name"] != "app.conf" {
		t.Fatalf("目录内容不符: %+v", entries)
	}

	// 上传本地文件
	local := filepath.Join(dir, "upload.txt")
	if err := os.WriteFile(local, []byte("uploaded-body"), 0o600); err != nil {
		t.Fatalf("准备本机文件失败: %v", err)
	}
	remoteUp := filepath.ToSlash(filepath.Join(dir, "remote", "upload.txt"))
	if err := SFTPUpload(client, local, remoteUp); err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	got, _, err := SFTPRead(client, remoteUp, 4096)
	if err != nil {
		t.Fatalf("读取上传结果失败: %v", err)
	}
	if got != "uploaded-body" {
		t.Fatalf("上传内容不符: %q", got)
	}

	// 目录递归下载：远端目录 → 本机新目录
	remoteDirPath := filepath.ToSlash(filepath.Join(dir, "remote"))
	dest := filepath.Join(dir, "downloaded")
	files, bytes, err := SFTPDownloadPath(context.Background(), client, remoteDirPath, dest, nil)
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	if files != 1 || bytes != int64(len("uploaded-body")) {
		t.Fatalf("下载统计不符: files=%d bytes=%d", files, bytes)
	}
	b, err := os.ReadFile(filepath.Join(dest, "upload.txt"))
	if err != nil {
		t.Fatalf("读取下载文件失败: %v", err)
	}
	if string(b) != "uploaded-body" {
		t.Fatalf("下载内容不符: %q", string(b))
	}
}

// 取消令牌后递归上传应在文件之间尽快退出，而不是把整个目录传完
func TestSFTPUploadPathCancel(t *testing.T) {
	s := startTestServer(t)
	client, err := Dial(s.cred(t))
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer client.Close()

	src := t.TempDir()
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(src, fmt.Sprintf("f%d.txt", i)), []byte("x"), 0o600); err != nil {
			t.Fatalf("准备文件失败: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = SFTPUploadPath(ctx, client, src, filepath.ToSlash(filepath.Join(t.TempDir(), "dst")), nil)
	if err == nil {
		t.Fatal("已取消的上下文应返回错误")
	}
}
