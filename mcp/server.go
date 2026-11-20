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

	"TNexus/crypto"
	"TNexus/data"
	"TNexus/version"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/ssh"
)

const serverInstructions = `你正连接到 T-Nexus（本机 AI Agent 操作枢纽）的 MCP。策略引擎 + 审批队列 + 审计；你永远拿不到凭据明文。

工作流：
1. 先 nexus_ping 确认连通；再 list_servers / list_databases，参数只用返回的 alias。
2. 看清 os / 引擎：Windows 用 PowerShell/cmd；数据库先 db_ping。
3. 服务器只读：system_info / disk_usage / port_check / service_status / tail_log / sftp_list / sftp_read。
4. 数据库只读：db_schemas / db_tables / db_describe / db_query / db_explain / db_slow_queries / db_index_advice（默认限行）。
5. 执行：ssh_exec（默认 30s）/ ssh_exec_script / ssh_exec_multi（多机并发）；写库用 db_exec。**改动型必须填 intent**，否则 [denied]。
6. 写文件：sftp_write（可含 {{vault:id}}）或 sftp_upload；写凭据明文用 write_from_vault。
7. 技能循序披露：evaluate_skills（prompt 空=短目录；有 prompt=匹配摘要）→ get_skill(outline) → 必要时 get_skill(full)。禁止批量拉全文。沉淀用 save_skill（不可改内置名），删除用 delete_skill。
8. 流水线：list_pipelines → get_pipeline（含 YAML）→ save_pipeline（结构化 stages 或 yaml，改动型需 intent，保存/删除仍须审批）→ run_pipeline（改动型需 intent，返回 run_id）→ get_pipeline_run 轮询；取消用 cancel_pipeline_run（止损，免审批）。阶段串行、阶段内任务并行。「是否允许 AI 运行」（allowAIRun）**只能由人在界面开启**：开启后 run_pipeline 免审批；save_pipeline 不接受该参数、也会忽略 yaml 里的该字段，且保存成功即关闭该授权（更新已有流水线也会关掉，AI 改过就要人重新确认），新建一律关闭；不要试图通过改 yaml 打开它，被拒绝时请让用户在界面开启。脚本/环境变量可用 {{vault:id}} 引用凭据，执行时本机解密、输出强制脱敏。**不要绕过平台直接改配置目录里的流水线文件（已加密为 pipelines.enc / pipeline_guards.enc）**：平台会比对完整性基线，被外部改过的流水线会被标记并要求人工确认，改动前后还会写审计；要改就用 save_pipeline。
9. 装带密码的服务必须 install_with_secret 或 write_from_vault，不要 ssh_exec 自造并回显密码（无 install_app 时用 install_with_secret）。
10. 错误前缀：[denied] 策略拒；[blocked] 危险黑名单；[approval]/[cancelled] 审批；[timeout] 超时；[notfound] 别名/技能/凭据不存在。
11. 出口可能出现 [REDACTED:xxx]，这是脱敏占位，不是泄漏。`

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

	// 后台任务生命周期：Stop 关闭开关，StartHTTP 负责重建。
	// 后台 goroutine 统一登记（bgCount），退出时限时等待收尾。
	lifeMu          sync.Mutex
	lifeStop        chan struct{}
	lifeOn          bool
	auditJanitorOn  bool
	backupJanitorOn bool
	bgCount         int
	bgIdle          chan struct{}
	stopMu          sync.Mutex

	sshMu    sync.Mutex
	ownedSSH map[string]*ssh.Client

	dbMu       sync.Mutex
	ownedSQL   map[string]*sqlCacheEntry
	ownedRedis map[string]*redisCacheEntry

	knowledge *Knowledge
	vault     *Vault
	sensitive *SensitiveVault
	prov      *provenanceBuf

	// 通知中心、限流与日配额
	notifications *notificationStore
	notifyMu      sync.Mutex
	notifySeen    map[string]time.Time
	limiter       *rateLimiter
	usage         *usageStore

	// 审批限时记忆：同类操作在人批准后可短期免问
	remember *approvalMemory

	// 流水线定时调度与错过补偿基准
	schedMu       sync.Mutex
	scheduler     *pipelineScheduler
	scheduleState *scheduleState

	pipelineRunMu        sync.Mutex
	pipelineRuns         map[string]*PipelineRun
	pipelineCancels      map[string]context.CancelFunc
	pipelineRunsHydrated bool // 成功从磁盘载入过（含空文件）；锁定失败时为 false，解锁后再载

	// 人工卡点：运行到 approve 任务时等人在界面确认
	pipelineGateMu sync.Mutex
	pipelineGates  map[string]*pipelineGateWait

	// 流水线文件读改写串行化，避免并发保存互相覆盖
	pipelineStoreMu sync.Mutex
	// 审批通过后的流水线快照指纹：防止审批与执行之间定义被改（TOCTOU）
	pipelineApprovalMu sync.Mutex
	approvedRuns       map[string]approvedPipelineRun

	// stdio 侧车转交过来的审批结果（桌面端审批后由侧车轮询取走）
	remoteApprovals *remoteApprovalStore

	// HTTP 会话登记：识别客户端重启后残留的旧 Mcp-Session-Id
	sessions *sessionRegistry

	// 内置 AI（OpenAI 兼容协议）运行时
	builtinAI *builtinAIRuntime

	// 远程审核 Web 控制台
	webInit      sync.Once
	webMu        sync.Mutex
	webSettings  WebConsoleSettings
	webUsers     *webUserStore
	webSessions  *webSessionStore
	webLoginFail map[string]webLoginFail
	webHTTP      *http.Server
	webListener  net.Listener
	webOnline    bool
	webAuthn     *webAuthnRuntime
	webSSE       *webSSEHub
	webNotifyLog *notifyLogStore
	webPush      *webPushStore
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

		notifications: loadNotifications(),
		notifySeen:    map[string]time.Time{},
		limiter:       newRateLimiter(),
		usage:         loadUsage(),
		remember:      newApprovalMemory(),

		scheduleState: loadScheduleState(),

		approvedRuns: map[string]approvedPipelineRun{},

		remoteApprovals: newRemoteApprovalStore(),
		sessions:        newSessionRegistry(),
	}
	// 生命周期随服务创建打开；Stop 之后由 StartHTTP 重新打开
	s.ensureLife()
	if _, err := s.tokens.EnsureClient("Cursor", "cursor"); err != nil {
		fmt.Fprintf(os.Stderr, "MCP 生成默认 token 失败: %v\n", err)
	}
	s.approvals.SetTimeoutHandler(func(item ApprovalItem) {
		s.audit.Append(AuditEntry{
			Source: item.Source, Caller: "approval-timeout", Tool: item.Tool,
			Server: item.Server, Params: clip(item.ParamsJSON, 4000),
			Result: "审批超时，自动拒绝", Decision: "denied", Reason: "denied_by_timeout",
		})
		s.rememberTimedOutApproval(item)
		// 钉住更久：超时升级到概览，系统通知保留 10 分钟
		s.notify(NotifyLevelWarn, NotifyKindApproval, "审批超时已自动拒绝",
			item.Tool+" · "+item.Server+"（已钉在概览）", item.ID, 10*time.Minute, "approval-timeout:"+item.ID)
	})
	s.approvals.SetPendingHandler(func(ctx context.Context, item ApprovalItem) {
		sid, _ := ctx.Value(ctxKeyBuiltinSession{}).(string)
		if strings.TrimSpace(sid) == "" {
			return
		}
		gen, _ := ctx.Value(ctxKeyBuiltinGen{}).(uint64)
		if sink, ok := ctx.Value(ctxKeyBuiltinApprovalSink{}).(*string); ok && sink != nil {
			*sink = item.ID
		}
		s.emitBuiltin(BuiltinAIChatEvent{
			SessionID: sid, Gen: gen, Type: "approval",
			Tool: item.Tool, ApprovalID: item.ID, Content: "等待审批",
		})
	})
	s.approvals.SetQueuedHandler(func(item ApprovalItem) {
		s.notifyWebApprovalQueued(item)
	})
	// 审计实时流：界面可按时间增量插入，不用手动刷新
	s.audit.SetOnAppend(func(e AuditEntry) {
		if s.emit != nil {
			s.emit("audit:appended", e)
		}
	})
	s.mcp = mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "t-nexus",
		Version: appVersion(),
	}, &mcpsdk.ServerOptions{
		Instructions: serverInstructions,
	})
	s.loadPipelineRuns()
	// 启动即校验一次流水线完整性，避免首次打开列表才建基线
	s.applyPipelineGuards(s.listPipelineRecords())
	s.registerTools()
	s.registerSkillResources()
	s.registerPrompts()
	s.mcp.AddReceivingMiddleware(s.tokenScopeMiddleware())
	s.applyProxyLocked()
	s.startPipelineScheduler()
	return s
}

// New 创建 MCP 服务（不启动 HTTP）
func New() *Service {
	return newService()
}

func appVersion() string { return version.Value }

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

func (s *Service) httpMux() *http.ServeMux {
	stateful, stateless := s.newStreamableHandlers()
	handler := s.sessionAwareHandler(stateful, stateless)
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
	// stdio 侧车的审批转交端点（同样需要 MCP Token）
	s.registerApprovalRoutes(mux)
	// stdio 侧车的凭据加解密代理：桌面解锁后侧车才能读写凭据
	s.registerVaultProxyRoutes(mux)
	return mux
}

// StartHTTP 启动 Streamable HTTP。设置变更会先 Stop 再调这里，
// 因此每次都要重新打开生命周期并恢复调度/审计维护（HTTP 关闭时只跳过监听）。
func (s *Service) StartHTTP() error {
	s.ensureLife()
	s.startPipelineScheduler()
	s.startAuditJanitor()
	s.startBackupJanitor()
	s.mu.Lock()
	if !s.settings.Enabled {
		s.mu.Unlock()
		// MCP 关闭时远程审核仍可独立在线
		if err := s.startWebConsole(); err != nil {
			data.AppLogf("[web] 启动远程审核失败: %v", err)
		}
		return nil
	}
	if s.online {
		s.mu.Unlock()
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
			s.mu.Unlock()
			return err
		}
		s.settings.HTTPPort = ln.Addr().(*net.TCPAddr).Port
	}
	mux := s.httpMux()
	// 新进程/新监听周期不继承任何旧会话，客户端带来的历史 Mcp-Session-Id 一律按旧会话处理
	s.sessions.reset()
	s.httpSrv = &http.Server{Handler: mux}
	s.listener = ln
	s.online = true
	s.startedAt = time.Now()
	srv := s.httpSrv
	s.goBackground("audit-retention", func() { _, _ = s.PurgeAuditByRetention() })
	// 应用启动时补一次规则同步：配置可能是在应用关闭期间被改的（手改 yaml、多端同步）
	s.goBackground("guidance-sync", s.refreshGuidance)
	// 老版本只给 Qoder CLI 写了配置，启动时补齐 IDE 的 mcp.json
	s.goBackground("qoder-migrate", s.migrateQoderConfigs)
	s.goBackground("mcp-http", func() { _ = srv.Serve(ln) })
	_ = s.writeRuntime()
	s.mu.Unlock()
	// 远程审核与 MCP 解耦：开关独立，但随枢纽启动一起拉起
	if err := s.startWebConsole(); err != nil {
		data.AppLogf("[web] 启动远程审核失败: %v", err)
	}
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
	case strings.Contains(ua, "qoder"):
		return "Qoder"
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
	s.cancelAllPipelineRuns()
	s.closeAllDB()
	s.closeAllSSH()
}

// PublishWebVaultStatus 向远程审核 SSE 推送本机锁定状态（解锁/锁定后即时同步）
func (s *Service) PublishWebVaultStatus() {
	if s == nil {
		return
	}
	s.ensureWebConsole()
	locked := crypto.IsLocked()
	if s.webSSE == nil {
		s.webSSE = newWebSSEHub()
	}
	s.webSSE.Publish("vault:status", map[string]any{
		"locked":      locked,
		"vaultLocked": locked,
		"unlocked":    !locked,
	})
}

// Stop 停止 HTTP 与全部后台任务。可重复调用，之后可用 StartHTTP 重新启动，
// 所以生命周期开关是「关闭-重建」而不是一次性的。
func (s *Service) Stop() {
	s.stopMu.Lock()
	defer s.stopMu.Unlock()

	// 1. 先关生命周期开关：维护循环收到信号退出，新后台任务一律拒绝
	s.stopLife()
	// 2. 停调度器与运行中的流水线
	s.stopPipelineScheduler()
	s.cancelAllPipelineRuns()
	// 3. 先关 HTTP（Serve goroutine 随之退出），再统一等待后台任务收尾
	s.mu.Lock()
	srv, ln := s.httpSrv, s.listener
	s.httpSrv, s.listener = nil, nil
	s.online = false
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
	s.stopWebConsole()
	// 4. 限时等待，避免慢任务把退出流程无限拖住
	if !s.waitBackground(3 * time.Second) {
		data.AppLogf("[mcp] 后台任务未在 3 秒内全部退出，继续关闭")
	}
	s.closeAllSSH()
	_ = os.Remove(join(mustHome(), runtimeFile))
}

// ensureLife 打开（或重新打开）服务生命周期。设置变更会先 Stop 再 StartHTTP，
// 不能像一次性开关那样停了就再也不开。
func (s *Service) ensureLife() {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	if s.lifeOn {
		return
	}
	s.lifeStop = make(chan struct{})
	s.lifeOn = true
}

// stopLife 关闭生命周期开关：运行中的维护循环退出，也不再接受新的后台任务。
func (s *Service) stopLife() {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	if s.lifeOn && s.lifeStop != nil {
		close(s.lifeStop)
	}
	s.lifeOn = false
	s.auditJanitorOn = false
	s.backupJanitorOn = false
}

// beginBackground 登记一个后台任务；生命周期已关闭时返回 false。
// 用计数而不是 WaitGroup：Stop 超时返回后 StartHTTP 会重新拉起后台任务，
// WaitGroup 在「等待超时后又复用」的场景下不安全。
func (s *Service) beginBackground() bool {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	if !s.lifeOn {
		return false
	}
	s.bgCount++
	return true
}

func (s *Service) endBackground() {
	s.lifeMu.Lock()
	s.bgCount--
	// 最后一个任务退出时唤醒等待方；bgIdle 只在有等待方时创建
	if s.bgCount == 0 && s.bgIdle != nil {
		close(s.bgIdle)
		s.bgIdle = nil
	}
	s.lifeMu.Unlock()
}

// goBackground 启动受生命周期管理的后台任务，panic 只记日志，不影响其他任务。
func (s *Service) goBackground(name string, fn func()) bool {
	if !s.beginBackground() {
		return false
	}
	go func() {
		defer s.endBackground()
		defer func() {
			if r := recover(); r != nil {
				data.LogPanic(name, r)
			}
		}()
		fn()
	}()
	return true
}

// waitBackground 等待已登记的后台任务全部退出；超时返回 false。
func (s *Service) waitBackground(timeout time.Duration) bool {
	s.lifeMu.Lock()
	if s.bgCount == 0 {
		s.lifeMu.Unlock()
		return true
	}
	if s.bgIdle == nil {
		s.bgIdle = make(chan struct{})
	}
	idle := s.bgIdle
	s.lifeMu.Unlock()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-idle:
		return true
	case <-timer.C:
		return false
	}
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
	return data.WriteFileAtomic(join(mustHome(), runtimeFile), b, 0600)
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
		ToolCount:    40,
		ServerCount:  len(s.listServerRecords()),
		PendingCount: len(s.approvals.List()),
		StartedAt:    s.startedAt.Format("2006-01-02 15:04:05"),
	}
}

func (s *Service) SetEmitter(fn func(event string, data any)) {
	if s.webSSE == nil {
		s.webSSE = newWebSSEHub()
	}
	wrapped := func(event string, data any) {
		if fn != nil {
			fn(event, data)
		}
		s.webSSE.Publish(event, data)
	}
	s.emit = wrapped
	s.approvals.SetEmitter(wrapped)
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
	saveErr := saveSettings(in)
	s.applyProxyLocked()
	s.mu.Unlock()
	if needRestart {
		s.Stop()
		// 即使 HTTP 被关掉，也要恢复定时调度与审计维护等后台循环
		if err := s.StartHTTP(); err != nil {
			return err
		}
	}
	if saveErr != nil {
		data.AppLogf("[settings] 保存设置失败: %v", saveErr)
		return fmt.Errorf("设置已生效，但写入磁盘失败（重启后会丢失）: %w", saveErr)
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
	s.notifications = loadNotifications()
	s.reloadWebConfigFromDisk()
	s.reloadBuiltinAISessionsFromDisk()
	s.reloadPipelineStateAfterImport()
}

// reloadPipelineStateAfterImport 丢掉内存里的运行/卡点/审批快照，按需从新磁盘文件重载。
func (s *Service) reloadPipelineStateAfterImport() {
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	for id, cancel := range s.pipelineCancels {
		if cancel != nil {
			cancel()
		}
		delete(s.pipelineCancels, id)
	}
	s.pipelineRuns = map[string]*PipelineRun{}
	s.pipelineRunsHydrated = false
	s.pipelineRunMu.Unlock()

	s.pipelineGateMu.Lock()
	s.pipelineGates = map[string]*pipelineGateWait{}
	s.pipelineGateMu.Unlock()

	s.pipelineApprovalMu.Lock()
	s.approvedRuns = map[string]approvedPipelineRun{}
	s.pipelineApprovalMu.Unlock()

	if !crypto.IsLocked() {
		s.loadPipelineRuns()
	}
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

func (s *Service) ListTokens() []Token                            { return s.tokens.List() }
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

// startAuditJanitor 定时维护审计：启动先跑一次，之后每 6 小时轮转 + 清理一次。
// 单次处理量很小（单文件上限 8MB），不会阻塞主流程；随 Stop 退出，可重复启动。
func (s *Service) startAuditJanitor() {
	s.lifeMu.Lock()
	if s.auditJanitorOn || !s.lifeOn || s.lifeStop == nil {
		s.lifeMu.Unlock()
		return
	}
	s.auditJanitorOn = true
	stop := s.lifeStop
	s.bgCount++
	s.lifeMu.Unlock()
	go func() {
		defer s.endBackground()
		s.maintainAudit()
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.maintainAudit()
			}
		}
	}()
}

// maintainAudit 执行一次审计轮转与清理；panic 只记录，不能让维护循环退出。
func (s *Service) maintainAudit() {
	defer func() {
		if r := recover(); r != nil {
			data.LogPanic("audit-janitor", r)
		}
	}()
	days := s.GetSettings().AuditRetentionDays
	if days < 0 {
		days = 90
	}
	if s.audit != nil {
		s.audit.Maintain(days)
	}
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
