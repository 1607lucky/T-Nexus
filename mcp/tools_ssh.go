package mcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"

	sshx "TNexus/connector/ssh"
)

func (s *Service) handleSSHExec(ctx context.Context, a SshExecArgs) (any, error) {
	cmd, used, err := s.SubstituteVaultPlaceholders(a.Command)
	if err != nil {
		return nil, err
	}
	to := clampTimeout(a.TimeoutSecs, 30, 1, 600)
	res, err := s.execSSH(ctx, a.Server, cmd, to)
	if err != nil {
		return nil, err
	}
	res.Stdout = forceRedactPlains(res.Stdout, used)
	res.Stderr = forceRedactPlains(res.Stderr, used)
	return res, nil
}

func (s *Service) handleSSHExecMulti(ctx context.Context, a SshExecMultiArgs) (any, error) {
	if len(a.Servers) == 0 || len(a.Servers) > 50 {
		return nil, wrapErr("[denied]", "servers 数量须为 1..=50")
	}
	cmd, used, err := s.SubstituteVaultPlaceholders(a.Command)
	if err != nil {
		return nil, err
	}
	type one struct {
		Server string `json:"server"`
		sshx.ExecResult
		Error string `json:"error,omitempty"`
	}
	out := make([]one, len(a.Servers))
	sem := make(chan struct{}, 10)
	var wg sync.WaitGroup
	var mu sync.Mutex
	sum := map[string]int{"ok": 0, "error": 0, "denied": 0, "blocked": 0, "timeout": 0}
	for i, sv := range a.Servers {
		wg.Add(1)
		go func(i int, sv string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			item := one{Server: sv}
			if _, _, err := s.gate(ctx, "ssh_exec", sv, cmd, a); err != nil {
				item.Error = err.Error()
				dec := classifyDecision(err.Error())
				mu.Lock()
				sum[dec]++
				mu.Unlock()
				out[i] = item
				return
			}
			res, err := s.execSSH(ctx, sv, cmd, clampTimeout(a.TimeoutSecs, 30, 1, 600))
			if err != nil {
				item.Error = err.Error()
				mu.Lock()
				sum[classifyDecision(err.Error())]++
				mu.Unlock()
			} else {
				res.Stdout = forceRedactPlains(res.Stdout, used)
				res.Stderr = forceRedactPlains(res.Stderr, used)
				item.ExecResult = res
				mu.Lock()
				if res.ExitCode == 0 {
					sum["ok"]++
				} else {
					sum["error"]++
				}
				mu.Unlock()
			}
			out[i] = item
		}(i, sv)
	}
	wg.Wait()
	return map[string]any{"results": out, "summary": sum}, nil
}

func (s *Service) handleSSHExecScript(ctx context.Context, a SshExecScriptArgs) (any, error) {
	interp := "bash"
	if a.Interpreter != nil && strings.TrimSpace(*a.Interpreter) != "" {
		interp = strings.TrimSpace(*a.Interpreter)
	}
	switch interp {
	case "bash", "sh", "python3", "python":
	default:
		return nil, wrapErr("[denied]", "interpreter 仅支持 bash/sh/python3/python")
	}
	script, used, err := s.SubstituteVaultPlaceholders(a.Script)
	if err != nil {
		return nil, err
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(script))
	var cmd string
	if interp == "python" || interp == "python3" {
		cmd = fmt.Sprintf("%s -c \"import base64; exec(base64.b64decode('%s'))\"", interp, b64)
	} else {
		cmd = fmt.Sprintf("%s -lc 'echo %s | base64 -d | %s'", interp, b64, interp)
	}
	res, err := s.execSSH(ctx, a.Server, cmd, clampTimeout(a.TimeoutSecs, 60, 1, 600))
	if err != nil {
		return nil, err
	}
	res.Stdout = forceRedactPlains(res.Stdout, used)
	res.Stderr = forceRedactPlains(res.Stderr, used)
	return res, nil
}

func (s *Service) handleSystemInfo(ctx context.Context, a ServerOnly) (any, error) {
	cmd := "uname -a; hostnamectl 2>/dev/null; uptime"
	if s.aliasIsWindows(a.Server) {
		cmd = `powershell -NoProfile -Command "Get-ComputerInfo | Select-Object CsName,WindowsProductName,OsVersion,OsBuildNumber | Format-List; Get-Date; (Get-CimInstance Win32_OperatingSystem).LastBootUpTime"`
	}
	return s.execSSH(ctx, a.Server, cmd, 30*time.Second)
}

func (s *Service) handleDiskUsage(ctx context.Context, a DiskUsageArgs) (any, error) {
	if s.aliasIsWindows(a.Server) {
		cmd := `powershell -NoProfile -Command "Get-PSDrive -PSProvider FileSystem | Select-Object Name,Used,Free,@{N='Total';E={$_.Used+$_.Free}} | Format-Table -AutoSize"`
		return s.execSSH(ctx, a.Server, cmd, 30*time.Second)
	}
	cmd := "df -hT"
	if a.Path != nil && strings.TrimSpace(*a.Path) != "" {
		p := strings.TrimSpace(*a.Path)
		if !safePathChars(p) {
			return nil, wrapErr("[denied]", "path 含非法字符")
		}
		cmd = "df -hT -- " + shellQuote(p)
	}
	return s.execSSH(ctx, a.Server, cmd, 30*time.Second)
}

func (s *Service) handlePortCheck(ctx context.Context, a PortCheckArgs) (any, error) {
	if a.Port < 1 || a.Port > 65535 {
		return nil, wrapErr("[denied]", "端口须为 1..=65535")
	}
	if s.aliasIsWindows(a.Server) {
		cmd := fmt.Sprintf(`powershell -NoProfile -Command "Get-NetTCPConnection -State Listen -LocalPort %d -ErrorAction SilentlyContinue | Format-Table -AutoSize"`, a.Port)
		return s.execSSH(ctx, a.Server, cmd, 20*time.Second)
	}
	cmd := fmt.Sprintf("ss -tlnH sport = :%d || netstat -tln 2>/dev/null | grep ':%d '", a.Port, a.Port)
	return s.execSSH(ctx, a.Server, cmd, 20*time.Second)
}

func (s *Service) handleServiceStatus(ctx context.Context, a ServiceStatusArgs) (any, error) {
	if !safeServiceName(a.Service) {
		return nil, wrapErr("[denied]", "service 名非法")
	}
	if s.aliasIsWindows(a.Server) {
		cmd := fmt.Sprintf(`powershell -NoProfile -Command "Get-Service -Name %s -ErrorAction SilentlyContinue | Format-List *"`, shellQuote(a.Service))
		return s.execSSH(ctx, a.Server, cmd, 20*time.Second)
	}
	cmd := fmt.Sprintf("systemctl status %s --no-pager --lines=20", a.Service)
	return s.execSSH(ctx, a.Server, cmd, 20*time.Second)
}

func (s *Service) handleTailLog(ctx context.Context, a TailLogArgs) (any, error) {
	if !safePathChars(a.Path) {
		return nil, wrapErr("[denied]", "path 含非法字符")
	}
	if pathBlocked(a.Path) {
		return nil, wrapErr("[blocked]", "敏感路径禁止读取: "+a.Path)
	}
	n := int64(200)
	if a.Lines != nil && *a.Lines > 0 {
		n = *a.Lines
	}
	if n > 5000 {
		n = 5000
	}
	if s.aliasIsWindows(a.Server) {
		cmd := fmt.Sprintf(`powershell -NoProfile -Command "Get-Content -Path %s -Tail %d"`, shellQuote(a.Path), n)
		return s.execSSH(ctx, a.Server, cmd, 30*time.Second)
	}
	cmd := fmt.Sprintf("tail -n %d -- %s", n, shellQuote(a.Path))
	return s.execSSH(ctx, a.Server, cmd, 30*time.Second)
}

func (s *Service) aliasIsWindows(alias string) bool {
	srv, err := s.serverByAlias(alias)
	if err != nil {
		return false
	}
	osName := strings.ToLower(strings.TrimSpace(srv.OS))
	return strings.Contains(osName, "windows") || strings.Contains(osName, "win32") || osName == "win"
}

func clampTimeout(v *int64, def, min, max int64) time.Duration {
	n := def
	if v != nil && *v > 0 {
		n = *v
	}
	if n < min {
		n = min
	}
	if n > max {
		n = max
	}
	return time.Duration(n) * time.Second
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}
