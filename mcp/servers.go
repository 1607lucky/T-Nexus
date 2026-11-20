package mcp

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	sshx "TNexus/connector/ssh"
	"TNexus/crypto"
	"TNexus/data"
	"TNexus/netproxy"

	"golang.org/x/crypto/ssh"
	"gopkg.in/yaml.v3"
)

// Server 服务器登记（密码加密落盘，API/MCP 永不回传明文）
type Server struct {
	Alias            string        `yaml:"alias" json:"alias"`
	Name             string        `yaml:"name,omitempty" json:"name,omitempty"`
	Host             string        `yaml:"host,omitempty" json:"host,omitempty"`
	Port             int           `yaml:"port,omitempty" json:"port,omitempty"`
	User             string        `yaml:"user,omitempty" json:"user,omitempty"`
	OS               string        `yaml:"os,omitempty" json:"os,omitempty"`
	KeyFile          string        `yaml:"keyFile,omitempty" json:"keyFile,omitempty"`
	EncryptedPass    string        `yaml:"encryptedPassword,omitempty" json:"-"`
	EncryptedKeyPass string        `yaml:"encryptedKeyPass,omitempty" json:"-"`
	AIPolicy         string        `yaml:"aiPolicy" json:"aiPolicy"`
	AIAllowlist      []string      `yaml:"aiAllowlist,omitempty" json:"aiAllowlist,omitempty"`
	AIAllowSudo      bool          `yaml:"aiAllowSudo,omitempty" json:"aiAllowSudo,omitempty"`
	Tags             []string      `yaml:"tags,omitempty" json:"tags,omitempty"`
	Proxy            ProxySettings `yaml:"proxy,omitempty" json:"proxy"`
	// Password 仅表单入参，不落盘
	Password          string `yaml:"-" json:"password,omitempty"`
	KeyPassphrase     string `yaml:"-" json:"keyPassphrase,omitempty"`
	HasPassword       bool   `yaml:"-" json:"hasPassword"`
	HasKeyPassphrase  bool   `yaml:"-" json:"hasKeyPassphrase"`
	// PreviousAlias 编辑时改名：旧别名，空表示按 Alias 新建或覆盖
	PreviousAlias string `yaml:"-" json:"previousAlias,omitempty"`
}

type serversFileData struct {
	Servers []Server `yaml:"servers"`
}

func (s *Service) listServerRecords() []Server {
	root, err := homeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(join(root, serversFile))
	if err != nil {
		return nil
	}
	var f serversFileData
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	return f.Servers
}

func publicServer(srv Server) Server {
	out := srv
	out.EncryptedPass = ""
	out.EncryptedKeyPass = ""
	out.Password = ""
	out.KeyPassphrase = ""
	out.HasPassword = srv.EncryptedPass != ""
	out.HasKeyPassphrase = srv.EncryptedKeyPass != ""
	out.Proxy = srv.Proxy.publicView()
	return out
}

func (s *Service) SaveServer(in Server) error {
	in.Alias = strings.TrimSpace(in.Alias)
	if in.Alias == "" {
		in.Alias = strings.TrimSpace(in.Name)
	}
	if in.Alias == "" {
		return wrapErr("", "请填写服务器别名")
	}
	prevKey := strings.TrimSpace(in.PreviousAlias)
	if prevKey == "" {
		prevKey = in.Alias
	}
	in.PreviousAlias = ""
	if in.Port <= 0 {
		in.Port = 22
	}
	if in.AIPolicy == "" {
		in.AIPolicy = PolicyDisabled
	}
	in.AIPolicy = normalizePolicy(in.AIPolicy)

	list := s.listServerRecords()
	var prev *Server
	prevIdx := -1
	for i := range list {
		if list[i].Alias == prevKey {
			prev = &list[i]
			prevIdx = i
			break
		}
	}
	if prevKey != in.Alias {
		for _, srv := range list {
			if srv.Alias == in.Alias {
				return wrapErr("", "别名已被占用："+in.Alias)
			}
		}
		if prev == nil {
			return wrapErr("[notfound]", "原服务器不存在："+prevKey)
		}
	}
	if strings.TrimSpace(in.Password) != "" {
		enc, err := crypto.EncryptText(in.Password)
		if err != nil {
			return err
		}
		in.EncryptedPass = enc
	} else if prev != nil {
		in.EncryptedPass = prev.EncryptedPass
	}
	if strings.TrimSpace(in.KeyPassphrase) != "" {
		enc, err := crypto.EncryptText(in.KeyPassphrase)
		if err != nil {
			return err
		}
		in.EncryptedKeyPass = enc
	} else if prev != nil {
		in.EncryptedKeyPass = prev.EncryptedKeyPass
	}
	if prev != nil {
		if in.OS == "" {
			in.OS = prev.OS
		}
		if in.Host == "" {
			in.Host = prev.Host
		}
		if in.User == "" {
			in.User = prev.User
		}
		if in.Port <= 0 {
			in.Port = prev.Port
		}
		if len(in.Tags) == 0 && len(prev.Tags) > 0 {
			in.Tags = prev.Tags
		}
	}
	if normalizePolicy(in.AIPolicy) != PolicyAllowlist {
		in.AIAllowlist = nil
	}
	prevProxy := ProxySettings{}
	if prev != nil {
		prevProxy = prev.Proxy
	}
	if err := in.Proxy.prepareForSave(prevProxy); err != nil {
		return err
	}
	in.Password = ""
	in.KeyPassphrase = ""

	if prevIdx >= 0 {
		list[prevIdx] = in
	} else {
		list = append(list, in)
	}
	if prevKey != in.Alias {
		s.dropOwnedSSH(prevKey)
		_ = s.renameServerRefs(prevKey, in.Alias)
	}
	s.dropOwnedSSH(in.Alias)
	return s.writeServers(list)
}

func (s *Service) DeleteServer(alias string) error {
	alias = strings.TrimSpace(alias)
	list := s.listServerRecords()
	out := make([]Server, 0, len(list))
	for _, srv := range list {
		if srv.Alias == alias {
			continue
		}
		out = append(out, srv)
	}
	s.dropOwnedSSH(alias)
	return s.writeServers(out)
}

func (s *Service) writeServers(list []Server) error {
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(serversFileData{Servers: list})
	if err != nil {
		return err
	}
	if err := data.WriteFileAtomic(join(root, serversFile), b, 0600); err != nil {
		return err
	}
	return nil
}

func (s *Service) ListServerAliases() []string {
	var out []string
	for _, srv := range s.listServerRecords() {
		out = append(out, srv.Alias)
	}
	return out
}

// ListServerRecordsPublic 供 UI 列出（无密文）
func (s *Service) ListServerRecordsPublic() []Server {
	list := s.listServerRecords()
	out := make([]Server, 0, len(list))
	for _, srv := range list {
		out = append(out, publicServer(srv))
	}
	return out
}

func (s *Service) serverByAlias(alias string) (Server, error) {
	alias = strings.TrimSpace(alias)
	for _, srv := range s.listServerRecords() {
		if srv.Alias == alias || srv.Name == alias {
			return srv, nil
		}
	}
	return Server{}, wrapErr("[notfound]", fmt.Sprintf("服务器别名不存在: %s", alias))
}

func (srv Server) toCred() (sshx.Cred, error) {
	pass, err := crypto.DecryptText(srv.EncryptedPass)
	if err != nil {
		return sshx.Cred{}, fmt.Errorf("解密密码失败: %w", err)
	}
	keyPass, err := crypto.DecryptText(srv.EncryptedKeyPass)
	if err != nil {
		return sshx.Cred{}, fmt.Errorf("解密私钥口令失败: %w", err)
	}
	port := srv.Port
	if port <= 0 {
		port = 22
	}
	return sshx.Cred{
		Host:            srv.Host,
		Port:            port,
		User:            srv.User,
		Password:        pass,
		KeyFile:         srv.KeyFile,
		KeyPass:         keyPass,
		HostKeyCallback: data.GlobalHostKeyManager().Callback(),
	}, nil
}

func (srv Server) proxyDialContext() func(context.Context, string, string) (net.Conn, error) {
	rt := srv.Proxy.toRuntime()
	if strings.ToLower(strings.TrimSpace(rt.Mode)) != netproxy.ModeManual {
		return nil
	}
	if strings.TrimSpace(rt.Host) == "" || rt.Port <= 0 {
		return nil
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		return netproxy.DialWith(ctx, rt, network, address)
	}
}

// TestServerConnection UI 测连
func (s *Service) TestServerConnection(alias string) (map[string]any, error) {
	cli, err := s.acquireSSH(alias)
	if err != nil {
		if hk := data.ParseHostKeyUnknownError(err); hk != nil {
			return map[string]any{
				"ok":          false,
				"needsTrust":  true,
				"host":        hk.Host,
				"port":        hk.Port,
				"fingerprint": hk.Fingerprint,
				"error":       hk.Error(),
			}, nil
		}
		return nil, err
	}
	defer s.releaseSSH(alias, false)
	res, err := sshx.Exec(context.Background(), cli, "uname -s 2>/dev/null || ver", 10*time.Second)
	if err != nil {
		return nil, err
	}
	osName := firstLine(res.Stdout)
	if osName != "" {
		_ = s.updateServerOS(alias, osName)
	}
	return map[string]any{"ok": true, "os": osName, "stdout": res.Stdout, "stderr": res.Stderr}, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// humanizeSSHAuthError 将常见鉴权失败转成可读中文（避免前端误当成「已取消信任」）
func humanizeSSHAuthError(err error) error {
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

func (s *Service) renameServerRefs(oldAlias, newAlias string) error {
	if s.vault != nil {
		_ = s.vault.RenameServerAlias(oldAlias, newAlias)
	}
	if s.tokens != nil {
		_ = s.tokens.RenameServerAlias(oldAlias, newAlias)
	}
	return nil
}

func (s *Service) updateServerOS(alias, osName string) error {
	list := s.listServerRecords()
	for i := range list {
		if list[i].Alias == alias {
			list[i].OS = osName
			return s.writeServers(list)
		}
	}
	return nil
}

// --- SSH 连接池（MCP 持有）---

func (s *Service) ensureSSHMaps() {
	s.sshMu.Lock()
	defer s.sshMu.Unlock()
	if s.ownedSSH == nil {
		s.ownedSSH = make(map[string]*ssh.Client)
	}
}

func (s *Service) acquireSSH(alias string) (*ssh.Client, error) {
	s.ensureSSHMaps()
	alias = strings.TrimSpace(alias)
	s.sshMu.Lock()
	if c := s.ownedSSH[alias]; c != nil {
		s.sshMu.Unlock()
		return c, nil
	}
	s.sshMu.Unlock()

	srv, err := s.serverByAlias(alias)
	if err != nil {
		return nil, err
	}
	cred, err := srv.toCred()
	if err != nil {
		return nil, err
	}
	cred.DialContext = srv.proxyDialContext()
	cli, err := sshx.Dial(cred)
	if err != nil {
		return nil, fmt.Errorf("连接失败: %w", humanizeSSHAuthError(err))
	}
	s.sshMu.Lock()
	if old := s.ownedSSH[alias]; old != nil && old != cli {
		_ = old.Close()
	}
	s.ownedSSH[alias] = cli
	s.sshMu.Unlock()
	// 底层 TCP/SSH 断开后自动从缓存剔除，下次再拨号
	go func(name string, client *ssh.Client) {
		_ = client.Wait()
		s.sshMu.Lock()
		if s.ownedSSH[name] == client {
			delete(s.ownedSSH, name)
		}
		s.sshMu.Unlock()
	}(alias, cli)
	return cli, nil
}

func (s *Service) releaseSSH(alias string, close bool) {
	if !close {
		return
	}
	s.dropOwnedSSH(alias)
}

func (s *Service) dropOwnedSSH(alias string) {
	s.sshMu.Lock()
	defer s.sshMu.Unlock()
	if s.ownedSSH == nil {
		return
	}
	if c := s.ownedSSH[alias]; c != nil {
		_ = c.Close()
		delete(s.ownedSSH, alias)
	}
}

func (s *Service) closeAllSSH() {
	s.sshMu.Lock()
	defer s.sshMu.Unlock()
	for k, c := range s.ownedSSH {
		if c != nil {
			_ = c.Close()
		}
		delete(s.ownedSSH, k)
	}
}

func (s *Service) execSSH(ctx context.Context, alias, command string, timeout time.Duration) (sshx.ExecResult, error) {
	cli, err := s.acquireSSH(alias)
	if err != nil {
		return sshx.ExecResult{}, err
	}
	res, err := sshx.Exec(ctx, cli, command, timeout)
	if err != nil && isConnErr(err) {
		s.dropOwnedSSH(alias)
		cli, err2 := s.acquireSSH(alias)
		if err2 != nil {
			return sshx.ExecResult{}, err2
		}
		res, err = sshx.Exec(ctx, cli, command, timeout)
	}
	if err != nil {
		return res, err
	}
	res.Stdout = s.redactText(ctx, res.Stdout, alias)
	res.Stderr = s.redactText(ctx, res.Stderr, alias)
	return res, nil
}

func isConnErr(err error) bool {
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
