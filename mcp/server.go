package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/ssh"
)

const serverInstructions = `你正连接到 T-Nexus（本机 AI Agent 操作枢纽）的 MCP。策略引擎 + 审批队列 + 审计；你永远拿不到凭据明文。

工作流：
1. 先 nexus_ping 确认连通；再 list_servers / list_databases，参数只用返回的 alias。
2. 看清 os / 引擎：Windows 用 PowerShell/cmd；数据库先 db_ping。
3. 服务器只读：system_info / disk_usage / port_check / service_status / tail_log / sftp_list / sftp_read。
4. 数据库只读：db_schemas / db_tables / db_describe / db_query / db_explain（默认限行）。
5. 执行：ssh_exec（默认 30s）/ ssh_exec_script / ssh_exec_multi（多机并发）；写库用 db_exec。**改动型必须填 intent**，否则 [denied]。
6. 写文件：sftp_write（可含 {{vault:id}}）或 sftp_upload；写凭据明文用 write_from_vault。
7. 技能循序披露：evaluate_skills（prompt 空=短目录；有 prompt=匹配摘要）→ get_skill(outline) → 必要时 get_skill(full)。禁止批量拉全文。沉淀用 save_skill（不可改内置名），删除用 delete_skill。
8. 装带密码的服务必须 install_with_secret 或 write_from_vault，不要 ssh_exec 自造并回显密码（无 install_app 时用 install_with_secret）。
9. 错误前缀：[denied] 策略拒；[blocked] 危险黑名单；[approval]/[cancelled] 审批；[timeout] 超时；[notfound] 别名/技能/凭据不存在。
10. 出口可能出现 [REDACTED:xxx]，这是脱敏占位，不是泄漏。`

// Status MCP 运行状态
type Status struct {
	Enabled      bool   `json:"enabled"`
	AutoStart    bool   `json:"autoStart"`
	Online       bool   `json:"online"`
	HTTPURL      string `json:"httpUrl"`
	HTTPPort     int    `json:"httpPort"`
	BindLAN      bool   `json:"bindLan"`
	LANURL       string `json:"lanUrl"`
	StdioPath    string `json:"stdioPath"`
	TokenCount   int    `json:"tokenCount"`
	ToolCount    int    `json:"toolCount"`
	ServerCount  int    `json:"serverCount"`
	PendingCount int    `json:"pendingCount"`
	StartedAt    string `json:"startedAt"`
}

// ClientSnippet 手动接入片段
type ClientSnippet struct {
	StdioJSON  string `json:"stdioJson"`
	HTTPJSON   string `json:"httpJson"`
	ClaudeJSON string `json:"claudeJson"`
	HTTPURL    string `json:"httpUrl"`
	HTTPAuth   string `json:"httpAuth"`
}

// Service T-Nexus MCP 服务
type Service struct {
	mu        sync.Mutex
	settings  Settings
	tokens    *TokenStore
	audit     *AuditLog
	approvals *ApprovalHub
	httpSrv   *http.Server
	listener  net.Listener
	mcp       *mcpsdk.Server
	online    bool
	startedAt time.Time
	emit      func(event string, data any)

	sshMu    sync.Mutex
	ownedSSH map[string]*ssh.Client

	dbMu       sync.Mutex
	ownedSQL   map[string]*sqlCacheEntry
	ownedRedis map[string]*redisCacheEntry

	knowledge *Knowledge
	vault     *Vault
	sensitive *SensitiveVault
	prov      *provenanceBuf
}

func newService() *Service {
	s := &Service{
		settings:  loadSettings(),
		tokens:    loadTokens(),
		audit:     newAuditLog(),
		approvals: newApprovalHub(),
		knowledge: newKnowledge(),
		vault:     loadVault(),
		sensitive: loadSensitiveVault(),
		prov:      newProvenance(),
	}
	if _, err := s.tokens.EnsureClient("Cursor", "cursor"); err != nil {
		fmt.Fprintf(os.Stderr, "MCP 生成默认 token 失败: %v\n", err)
	}
	s.approvals.SetTimeoutHandler(func(item ApprovalItem) {
		s.audit.Append(AuditEntry{
			Source: item.Source, Caller: "approval-timeout", Tool: item.Tool,
			Server: item.Server, Params: clip(item.ParamsJSON, 4000),
			Result: "审批超时，自动拒绝", Decision: "denied", Reason: "denied_by_timeout",
		})
	})
	s.mcp = mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "t-nexus",
		Version: appVersion(),
	}, &mcpsdk.ServerOptions{
		Instructions: serverInstructions,
	})
	s.registerTools()
	s.mcp.AddReceivingMiddleware(s.tokenScopeMiddleware())
	s.applyProxyLocked()
	return s
}

// New 创建 MCP 服务（不启动 HTTP）
func New() *Service {
	return newService()
}

func appVersion() string { return "0.1.0" }

type ctxKeySource struct{}
type ctxKeyToken struct{}

func (s *Service) tokenScopeMiddleware() mcpsdk.Middleware {
	return func(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
		return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
			if tok, ok := tokenFromCtx(ctx); ok && strings.TrimSpace(tok.ID) != "" {
				if fresh, found := s.tokens.Get(tok.ID); found {
					ctx = context.WithValue(ctx, ctxKeyToken{}, fresh)
				}
				return next(ctx, method, req)
			}
			plain := envTokenPlain()
			if plain != "" {
				if tok, ok := s.tokens.ValidFrom(plain, "127.0.0.1"); ok {
					ctx = context.WithValue(ctx, ctxKeyToken{}, tok)
					src := tok.Name
					if src == "" {
						src = "stdio"
					}
					ctx = context.WithValue(ctx, ctxKeySource{}, src)
				}
			}
			return next(ctx, method, req)
		}
	}
}

// StartHTTP 启动 Streamable HTTP
func (s *Service) StartHTTP() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.settings.Enabled {
		return nil
	}
	if s.online {
		return nil
	}
	host := "127.0.0.1"
	if s.settings.BindLAN {
		host = "0.0.0.0"
	}
	addr := fmt.Sprintf("%s:%d", host, s.settings.HTTPPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		ln, err = net.Listen("tcp", host+":0")
		if err != nil {
			return err
		}
		s.settings.HTTPPort = ln.Addr().(*net.TCPAddr).Port
	}
	handler := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		return s.mcp
	}, nil)
	mux := http.NewServeMux()
	health := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"name":"t-nexus"}`))
	})
	if s.settings.BindLAN {
		mux.Handle("/health", s.authMiddleware(health))
	} else {
		mux.Handle("/health", health)
	}
	mux.Handle("/mcp", s.authMiddleware(handler))
	s.httpSrv = &http.Server{Handler: mux}
	s.listener = ln
	s.online = true
	s.startedAt = time.Now()
	go func() {
		_, _ = s.PurgeAuditByRetention()
	}()
	go func() { _ = s.httpSrv.Serve(ln) }()
	_ = s.writeRuntime()
	return nil
}

func (s *Service) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		token := strings.TrimPrefix(auth, "Bearer ")
		token = strings.TrimSpace(token)
		if token == "" {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		tok, ok := s.tokens.ValidFrom(token, r.RemoteAddr)
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		src := tok.Name
		if src == "" {
			src = clientNameFromUA(r.UserAgent())
		}
		ctx := context.WithValue(r.Context(), ctxKeySource{}, src)
		ctx = context.WithValue(ctx, ctxKeyToken{}, tok)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func clientNameFromUA(ua string) string {
	ua = strings.ToLower(ua)
	switch {
	case strings.Contains(ua, "cursor"):
		return "Cursor"
	case strings.Contains(ua, "claude"):
		return "Claude Code"
	case strings.Contains(ua, "codex"):
		return "Codex"
	default:
		return "MCP Client"
	}
}

// CloseAllConnectionsOnLock 凭据库锁定时断开 SSH / DB 连接池
func (s *Service) CloseAllConnectionsOnLock() {
	s.closeAllDB()
	s.closeAllSSH()
}

func (s *Service) Stop() {
	s.closeAllSSH()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.httpSrv.Shutdown(ctx)
		cancel()
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	s.online = false
	_ = os.Remove(join(mustHome(), runtimeFile))
}

type runtimeInfo struct {
	Port      int    `json:"port"`
	PID       int    `json:"pid"`
	StartedAt string `json:"startedAt"`
	HTTPURL   string `json:"httpUrl"`
}

func (s *Service) writeRuntime() error {
	info := runtimeInfo{
		Port:      s.settings.HTTPPort,
		PID:       os.Getpid(),
		StartedAt: s.startedAt.Format(time.RFC3339),
		HTTPURL:   s.httpURL(),
	}
	b, _ := json.MarshalIndent(info, "", "  ")
	return os.WriteFile(join(mustHome(), runtimeFile), b, 0600)
}

func (s *Service) httpURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/mcp", s.settings.HTTPPort)
}

func (s *Service) lanURL() string {
	ip := firstLANIP()
	if ip == "" {
		return ""
	}
	return fmt.Sprintf("http://%s:%d/mcp", ip, s.settings.HTTPPort)
}

func firstLANIP() string {
	ifs, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifs {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

func (s *Service) GetStatus() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	exe, _ := os.Executable()
	return Status{
		Enabled:      s.settings.Enabled,
		AutoStart:    s.settings.AutoStart,
		Online:       s.online,
		HTTPURL:      s.httpURL(),
		HTTPPort:     s.settings.HTTPPort,
		BindLAN:      s.settings.BindLAN,
		LANURL:       s.lanURL(),
		StdioPath:    exe,
		TokenCount:   len(s.tokens.List()),
		ToolCount:    30,
		ServerCount:  len(s.listServerRecords()),
		PendingCount: len(s.approvals.List()),
		StartedAt:    s.startedAt.Format("2006-01-02 15:04:05"),
	}
}

func (s *Service) SetEmitter(fn func(event string, data any)) {
	s.emit = fn
	s.approvals.SetEmitter(fn)
}

func (s *Service) UpdateSettings(in Settings) error {
	s.mu.Lock()
	prev := s.settings
	if err := in.Proxy.prepareForSave(prev.Proxy); err != nil {
		s.mu.Unlock()
		return err
	}
	needRestart := s.settings.HTTPPort != in.HTTPPort || s.settings.BindLAN != in.BindLAN || s.settings.Enabled != in.Enabled
	s.settings = in
	_ = saveSettings(in)
	s.applyProxyLocked()
	s.mu.Unlock()
	if needRestart {
		s.Stop()
		if in.Enabled {
			return s.StartHTTP()
		}
	}
	return nil
}

func (s *Service) GetSettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.settings
	out.Proxy = out.Proxy.publicView()
	return out
}

// ReloadConfigFromDisk 导入备份后重载设置并断开连接池
func (s *Service) ReloadConfigFromDisk() {
	s.mu.Lock()
	s.settings = loadSettings()
	s.applyProxyLocked()
	s.mu.Unlock()
	s.CloseAllConnectionsOnLock()
	s.tokens = loadTokens()
	s.vault = loadVault()
	s.sensitive = loadSensitiveVault()
	s.knowledge = newKnowledge()
}

func (s *Service) Snippets() ClientSnippet {
	exe, _ := os.Executable()
	placeholder := "<在接入时复制的 Token>"
	stdio := map[string]any{
		"mcpServers": map[string]any{
			"t-nexus": map[string]any{
				"command": exe,
				"args":    []string{"--mcp-stdio"},
				"env": map[string]string{
					"TNEXUS_TOKEN":    placeholder,
					"TNEXUS_RPC_PORT": fmt.Sprintf("%d", s.settings.HTTPPort),
				},
			},
		},
	}
	httpCfg := map[string]any{
		"mcpServers": map[string]any{
			"t-nexus": map[string]any{
				"url": s.httpURL(),
				"headers": map[string]string{
					"Authorization": "Bearer " + placeholder,
				},
			},
		},
	}
	// Claude Code：~/.claude.json 的 mcpServers 段（stdio）
	claude := map[string]any{
		"mcpServers": map[string]any{
			"t-nexus": map[string]any{
				"command": exe,
				"args":    []string{"--mcp-stdio"},
				"env": map[string]string{
					"TNEXUS_TOKEN": placeholder,
				},
			},
		},
	}
	sb, _ := json.MarshalIndent(stdio, "", "  ")
	hb, _ := json.MarshalIndent(httpCfg, "", "  ")
	cb, _ := json.MarshalIndent(claude, "", "  ")
	return ClientSnippet{
		StdioJSON:  string(sb),
		HTTPJSON:   string(hb),
		ClaudeJSON: string(cb),
		HTTPURL:    s.httpURL(),
		HTTPAuth:   "Authorization: Bearer " + placeholder,
	}
}

func (s *Service) ListTokens() []Token                         { return s.tokens.List() }
func (s *Service) IssueToken(opts IssueOpts) (IssuedToken, error) { return s.tokens.Issue(opts) }
func (s *Service) GenerateToken(name, client string) (IssuedToken, error) {
	return s.IssueToken(IssueOpts{Name: name, Client: client})
}
func (s *Service) UpdateToken(opts UpdateTokenOpts) (Token, error) { return s.tokens.Update(opts) }
func (s *Service) RevokeToken(id string) error {
	_, err := s.tokens.Revoke(id)
	return err
}
func (s *Service) GetToken(id string) (Token, bool) { return s.tokens.Get(id) }
func (s *Service) ListApprovals() []ApprovalItem    { return s.approvals.List() }
func (s *Service) ResolveApproval(id string, allow bool, reason string) error {
	return s.approvals.Resolve(id, allow, reason)
}

// ApprovalContext 审批弹窗上下文：该服务器/库最近审计
func (s *Service) ApprovalContext(server string, limit int) []AuditEntry {
	if limit <= 0 {
		limit = 8
	}
	if limit > 50 {
		limit = 50
	}
	rows := s.audit.Query(200)
	out := make([]AuditEntry, 0, limit)
	for i := len(rows) - 1; i >= 0 && len(out) < limit; i-- {
		e := rows[i]
		if server != "" && !strings.EqualFold(e.Server, server) {
			continue
		}
		out = append(out, e)
	}
	return out
}
func (s *Service) QueryAudit(limit int) []AuditEntry { return s.audit.Query(limit) }

func (s *Service) QueryAuditFilter(f AuditFilter) []AuditEntry { return s.audit.QueryFilter(f) }

func (s *Service) ExportAuditJSONL(path string, f AuditFilter) error {
	return s.audit.ExportJSONL(path, f)
}

func (s *Service) ExportAuditCSV(path string, f AuditFilter) error {
	return s.audit.ExportCSV(path, f)
}

// AuditStorage 审计文件占用
func (s *Service) AuditStorage() AuditStorage {
	if s.audit == nil {
		return AuditStorage{}
	}
	return s.audit.Storage()
}

// PurgeAuditByRetention 按设置中的保留天数清理过期审计（0=永久）
func (s *Service) PurgeAuditByRetention() (int, error) {
	days := s.GetSettings().AuditRetentionDays
	if days < 0 {
		days = 90
	}
	return s.audit.PurgeOlderThan(days)
}

func (s *Service) ListSkillsPublic() []map[string]any {
	if s.knowledge == nil {
		return []map[string]any{}
	}
	return s.knowledge.ListSkills()
}

func (s *Service) GetSkillBody(name string) (string, error) {
	if s.knowledge == nil {
		return "", fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.GetSkill(name)
}

func (s *Service) SaveUserSkill(name, body string) error {
	if s.knowledge == nil {
		return fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.SaveUserSkill(name, body)
}

func (s *Service) DeleteUserSkill(name string) error {
	if s.knowledge == nil {
		return fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.DeleteUserSkill(name)
}

func (s *Service) SetUserSkillEnabled(name string, enabled bool) error {
	if s.knowledge == nil {
		return fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.SetUserSkillEnabled(name, enabled)
}

func (s *Service) ImportSkillsFromPath(path string, overwrite bool) (SkillImportResult, error) {
	if s.knowledge == nil {
		return SkillImportResult{}, fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.ImportSkillsFromPath(path, overwrite)
}

func (s *Service) ExportUserSkillsZip(destPath string, names []string) error {
	if s.knowledge == nil {
		return fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.ExportUserSkillsZip(destPath, names)
}

func (s *Service) ExportSkillMarkdown(destPath, name string) error {
	if s.knowledge == nil {
		return fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.ExportSkillMarkdown(destPath, name)
}
