package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	sshx "TNexus/connector/ssh"
	"TNexus/data"
	"TNexus/mcp/servers"
	"TNexus/mcp/sshpool"

	"golang.org/x/crypto/ssh"
)

type Server = servers.Record

type serversFileData struct {
	Servers []Server `yaml:"servers"`
}

func (s *Service) listServerRecords() []Server { return servers.LoadAll() }

func (s *Service) writeServers(list []Server) error { return servers.WriteAll(list) }

func publicServer(srv Server) Server { return servers.Public(srv) }

func (s *Service) SaveServer(in Server) error {
	plan, err := servers.PrepareSave(in, s.listServerRecords())
	if err != nil {
		return err
	}
	if plan.Renamed {
		s.dropOwnedSSH(plan.PrevKey)
		_ = s.renameServerRefs(plan.PrevKey, plan.Record.Alias)
	}
	s.dropOwnedSSH(plan.Record.Alias)
	return s.writeServers(plan.List)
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
		return nil, humanizeSSHAuthError(err)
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

func humanizeSSHAuthError(err error) error { return sshpool.HumanizeAuthError(err) }

func (s *Service) renameServerRefs(oldAlias, newAlias string) error {
	if s.vault != nil {
		_ = s.vault.RenameServerAlias(oldAlias, newAlias)
	}
	if s.tokens != nil {
		_ = s.tokens.RenameServerAlias(oldAlias, newAlias)
	}
	// 同步更新引用该服务器作为跳板机的其它服务器
	srvs := s.listServerRecords()
	srvChanged := false
	for i := range srvs {
		if srvs[i].JumpHost == oldAlias {
			srvs[i].JumpHost = newAlias
			srvChanged = true
		}
	}
	if srvChanged {
		_ = s.writeServers(srvs)
	}
	// 同步更新引用该服务器作为 SSH 隧道的数据库
	dbs := s.listDatabaseRecords()
	dbChanged := false
	for i := range dbs {
		if dbs[i].SSHTunnel == oldAlias {
			dbs[i].SSHTunnel = newAlias
			dbChanged = true
			s.dropOwnedDB(dbs[i].Alias)
		}
	}
	if dbChanged {
		_ = s.writeDatabases(dbs)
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
	return wrapErr("[notfound]", "服务器不存在: "+alias)
}

func (s *Service) ensureSSHPool() {
	if s.sshPool != nil {
		return
	}
	s.sshPool = sshpool.New(s.dialSSH)
}

func (s *Service) dialSSH(alias string) (*ssh.Client, error) {
	return s.dialSSHChain(alias, map[string]bool{})
}

func (s *Service) dialSSHChain(alias string, visited map[string]bool) (*ssh.Client, error) {
	alias = strings.TrimSpace(alias)
	if visited[alias] {
		return nil, wrapErr("[denied]", "跳板机配置存在循环引用: "+alias)
	}
	if len(visited) >= 5 {
		return nil, wrapErr("[denied]", "跳板机跳数过多（最多支持 5 跳）")
	}
	visited[alias] = true

	srv, err := s.serverByAlias(alias)
	if err != nil {
		return nil, err
	}
	cred, err := srv.ToCred()
	if err != nil {
		return nil, err
	}
	if jump := strings.TrimSpace(srv.JumpHost); jump != "" {
		jumpCli, err := s.dialSSHChain(jump, visited)
		if err != nil {
			return nil, fmt.Errorf("连接跳板机 %s 失败: %w", jump, err)
		}
		return sshx.DialViaJump(jumpCli, cred)
	}
	cred.DialContext = srv.ProxyDialContext()
	return sshx.Dial(cred)
}

func (s *Service) acquireSSH(alias string) (*ssh.Client, error) {
	s.ensureSSHPool()
	return s.sshPool.Acquire(alias)
}

func (s *Service) releaseSSH(alias string, closeConn bool) {
	if closeConn && s.sshPool != nil {
		s.sshPool.Drop(alias)
	}
}

func (s *Service) dropOwnedSSH(alias string) {
	s.releaseSSH(alias, true)
}

func (s *Service) closeAllSSH() {
	if s.sshPool != nil {
		s.sshPool.CloseAll()
	}
}

func (s *Service) execSSH(ctx context.Context, alias, command string, timeout time.Duration) (sshx.ExecResult, error) {
	cli, err := s.acquireSSH(alias)
	if err != nil {
		return sshx.ExecResult{}, err
	}
	defer s.releaseSSH(alias, false)
	return sshx.Exec(ctx, cli, command, timeout)
}

func isConnErr(err error) bool { return sshpool.IsConnErr(err) }
