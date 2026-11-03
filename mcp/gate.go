package mcp

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"TNexus/crypto"
)

// blockedErr 永久拦截统一出口：顺带发一条通知，避免人翻审计才发现。
func (s *Service) blockedErr(tool, server, why string) error {
	if s.GetSettings().NotifyBlocked {
		s.notify(NotifyLevelWarn, NotifyKindBlocked, "危险操作已拦截", why, "",
			time.Minute, "blocked:"+tool+"|"+server+"|"+why)
	}
	return wrapErr("[blocked]", why)
}

func (s *Service) evaluateGlobalAI() (ok bool, decision, reason string) {
	st := s.GetSettings()
	mode := strings.ToLower(strings.TrimSpace(st.AIMode))
	if mode == "" {
		mode = AIModeNormal
	}
	// CI / 无头：环境变量可覆盖（如 TNEXUS_AI_MODE=emergency）
	if env := strings.ToLower(strings.TrimSpace(os.Getenv("TNEXUS_AI_MODE"))); env != "" {
		mode = env
	}
	if st.EmergencyStop || mode == AIModeEmergency {
		return false, "denied", "全局紧急停止：拒绝所有非元工具 AI 调用"
	}
	if mode == AIModeArmed {
		if st.ArmedUntil == "" {
			return true, "auto", "全局限时放行（未设到期时间）"
		}
		until, err := time.Parse(time.RFC3339, st.ArmedUntil)
		if err != nil || time.Now().After(until) {
			return false, "denied", "全局限时放行已过期"
		}
		return true, "auto", "全局限时放行至 " + until.Format("2006-01-02 15:04:05")
	}
	return true, "", ""
}

func (s *Service) approvalTimeout() time.Duration {
	sec := s.GetSettings().ApprovalTimeoutSecs
	if sec <= 0 {
		sec = 300
	}
	if sec < 30 {
		sec = 30
	}
	if sec > 3600 {
		sec = 3600
	}
	return time.Duration(sec) * time.Second
}

// gate 策略闸门（ mcp/server.go#gate）
func (s *Service) gate(ctx context.Context, tool, server, preview string, params any) (viaApproval bool, reason string, err error) {
	if err := s.checkQuota(ctx); err != nil {
		return false, err.Error(), err
	}
	kind := toolKinds[tool]
	if kind == "" {
		kind = kindMutating
	}
	if kind == kindMeta {
		return false, "元工具自动放行", nil
	}

	if crypto.IsLocked() {
		why := "凭据库已锁定，请先在 T-Nexus 解锁"
		return false, why, wrapErr("[denied]", why)
	}

	if ok, _, why := s.evaluateGlobalAI(); !ok {
		return false, why, wrapErr("[denied]", why)
	}

	// 多机并发：顶层只拦致命/危险黑名单，各机在 handler 内独立过策略
	if tool == "ssh_exec_multi" {
		if hit, why := lethalBlocked(preview); hit {
			return false, why, s.blockedErr(tool, "", why)
		}
		if hit, why := commandBlocked(preview); hit {
			return false, why, s.blockedErr(tool, "", why)
		}
		return false, "分机独立过策略", nil
	}

	policy := PolicyTrusted
	var allow []string
	allowSudo := false
	readOnlyDB := false
	dbTool := isDBTool(tool)
	if server != "" {
		if dbTool {
			if tok, ok := s.activeToken(ctx); ok && !tok.SeesDatabase(server) {
				why := "该 Token 不可见数据库 " + server
				return false, why, wrapErr("[denied]", why)
			}
			dbrec, err := s.databaseByAlias(server)
			if err != nil {
				return false, err.Error(), err
			}
			policy = normalizePolicy(dbrec.AIPolicy)
			if policy == PolicyDisabled {
				why := "该数据库当前 AI 策略为 disabled"
				return false, why, wrapErr("[denied]", why)
			}
			allow = dbrec.AIAllowlist
			readOnlyDB = dbrec.ReadOnly || !dbHasWritePermission(dbrec.AIPermissions)
		} else {
			if tok, ok := s.activeToken(ctx); ok && !tok.SeesServer(server) {
				why := "该 Token 不可见服务器 " + server
				return false, why, wrapErr("[denied]", why)
			}
			srv, err := s.serverByAlias(server)
			if err != nil {
				return false, err.Error(), err
			}
			policy = normalizePolicy(srv.AIPolicy)
			if policy == PolicyDisabled {
				why := "该服务器当前 AI 策略为 disabled"
				return false, why, wrapErr("[denied]", why)
			}
			allow = srv.AIAllowlist
			allowSudo = srv.AIAllowSudo
		}
	}

	armedBypass := false
	st := s.GetSettings()
	if !st.EmergencyStop && strings.ToLower(st.AIMode) == AIModeArmed {
		if t, ok := st.ArmedUntilTime(); ok && time.Now().Before(t) {
			armedBypass = true
		} else if st.ArmedUntil == "" {
			armedBypass = true
		}
	}

	if dbTool {
		rec, _ := s.databaseByAlias(server)
		eng := normalizeEngine(rec.Engine)
		if eng == "redis" {
			if hit, why := lethalRedisBlocked(preview); hit {
				return false, why, s.blockedErr(tool, server, why)
			}
		} else {
			if hit, why := lethalSQLBlocked(preview); hit {
				return false, why, s.blockedErr(tool, server, why)
			}
			if err := rejectMultiStatement(preview); err != nil && (tool == "db_query" || tool == "db_explain" || tool == "db_exec") {
				return false, err.Error(), err
			}
		}
		if readOnlyDB && kind == kindMutating {
			why := "该数据库未授予写权限，禁止 db_exec"
			return false, why, wrapErr("[denied]", why)
		}
		if err := checkDBOpPermission(rec, tool, preview); err != nil {
			return false, err.Error(), err
		}
		if tool == "db_query" || tool == "db_explain" {
			if preview != "" {
				if eng == "redis" {
					if !isReadonlyRedis(preview) {
						why := "db_query/db_explain 仅允许 Redis 只读命令，写操作请用 db_exec"
						return false, why, wrapErr("[denied]", why)
					}
				} else if !isReadonlySQL(preview) {
					why := "db_query/db_explain 仅允许只读 SQL，写操作请用 db_exec"
					return false, why, wrapErr("[denied]", why)
				}
			}
		}
		if tool == "db_exec" {
			if preview != "" {
				if eng == "redis" {
					if isReadonlyRedis(preview) && !isMutatingRedis(preview) {
						why := "只读 Redis 命令请使用 db_query"
						return false, why, wrapErr("[denied]", why)
					}
				} else if isReadonlySQL(preview) && !isMutatingSQL(preview) {
					why := "只读 SQL 请使用 db_query / db_explain"
					return false, why, wrapErr("[denied]", why)
				}
			}
		}
	} else {
		if !isPipelineTool(tool) {
			if hit, why := lethalBlocked(preview); hit {
				return false, why, s.blockedErr(tool, server, why)
			}
			if hit, why := commandBlocked(preview); hit {
				return false, why, s.blockedErr(tool, server, why)
			}
			if pathBlocked(preview) {
				why := "命中敏感路径黑名单: " + strings.TrimSpace(preview)
				return false, why, s.blockedErr(tool, server, why)
			}
		}
	}

	needApprove := false
	approveWhy := ""
	intent := intentFromParams(params)
	if intent != "" {
		approveWhy = "目的：" + intent
	}
	// 产品硬规则：修改/插入/删除等改动型工具，不论档位与 armed，一律人工审批；且必须填 intent
	if kind == kindMutating {
		if intent == "" {
			why := "改动型操作必须填写 intent（给人审批看）"
			return false, why, wrapErr("[denied]", why)
		}
		needApprove = true
		approveWhy = joinWhy(approveWhy, "改动型操作必须人工审批")
	}

	if dbTool {
		rec, _ := s.databaseByAlias(server)
		eng := normalizeEngine(rec.Engine)
		if eng == "redis" {
			if redisKeysTooBroad(preview) {
				needApprove = true
				approveWhy = joinWhy(approveWhy, "KEYS 模式过宽（如 *），强制人工审批")
			}
			if tool == "db_exec" {
				needApprove = true
				approveWhy = joinWhy(approveWhy, "Redis 写命令需按策略审批")
			}
		} else if tool == "db_exec" && mutatingSQLMissingWhere(preview) {
			needApprove = true
			approveWhy = joinWhy(approveWhy, "UPDATE/DELETE 无 WHERE，强制人工审批")
		}
	} else {
		if !isPipelineTool(tool) {
			if hit, why := severeNeedsApproval(preview); hit {
				needApprove = true
				approveWhy = joinWhy(approveWhy, why)
			}
			if kind == kindMutating && containsSudo(preview) {
				if !allowSudo {
					why := "该服务器未开启 AI sudo（含 sudo 强制审批）"
					return false, why, wrapErr("[denied]", why)
				}
				needApprove = true
				approveWhy = joinWhy(approveWhy, "含 sudo，强制人工审批")
			}
			if ok, why, _ := s.checkOutbound(preview); !ok {
				needApprove = true
				approveWhy = joinWhy(approveWhy, why)
			}
			if hit, why := s.prov.CheckCommand(preview); hit {
				needApprove = true
				approveWhy = joinWhy(approveWhy, why)
			}
		}
	}

	if !armedBypass {
		pd := policyDecide(policy, kind, preview, allow)
		if !pd.Allow && !pd.NeedsApprove {
			return false, pd.Reason, wrapErr(pd.Prefix, pd.Reason)
		}
		if pd.NeedsApprove {
			needApprove = true
			approveWhy = joinWhy(approveWhy, pd.Reason)
		}
		if pd.Allow && !needApprove {
			return false, pd.Reason, nil
		}
	} else if !needApprove {
		return false, "全局限时放行", nil
	}

	// 审批前先算好流水线预览：变量展开后命中永久黑名单的，直接拒，不给审批绕过机会
	pipePreview := s.pipelineApprovalPreview(tool, params)
	if pipePreview != nil {
		if pipePreview.Blocked != "" {
			return false, pipePreview.Blocked, wrapErr("[blocked]", pipePreview.Blocked)
		}
		if pipePreview.Error != "" {
			msg := pipePreview.Error
			return false, msg, wrapErr("[denied]", msg)
		}
	}

	isDanger := false
	if dbTool {
		rec, _ := s.databaseByAlias(server)
		if normalizeEngine(rec.Engine) == "redis" {
			isDanger = tool == "db_exec" || redisKeysTooBroad(preview)
		} else {
			isDanger = mutatingSQLMissingWhere(preview) || tool == "db_exec"
		}
	} else {
		isDanger = containsSudo(preview)
		if hit, _ := severeNeedsApproval(preview); hit {
			isDanger = true
		}
		if isPipelineTool(tool) {
			// 流水线不再一律按普通风险展示：展开后有 sudo/删库/改服务等动作就标高危
			isDanger = pipePreview.Risky()
		}
	}
	s.approvals.SetTimeout(s.approvalTimeout())
	// 限时审批记忆：非高危且非流水线的相同操作在有效期内免问。
	// 命中也照常写审计（decision=auto，reason 标注记忆命中），既减少弹窗又不丢痕迹。
	rememberMins := s.GetSettings().ApprovalRememberMins
	rememberable := rememberMins > 0 && !isDanger && !isPipelineTool(tool)
	memKey := memoryKey(tool, server, preview)
	if needApprove && rememberable {
		if s.remember.hit(memKey) {
			return false, "限时审批记忆命中（" + approveWhy + "）", nil
		}
		approveWhy = joinWhy(approveWhy, fmt.Sprintf("批准后 %d 分钟内同类操作免问", rememberMins))
	}
	// 审批积压提醒：人不在界面时也要知道 AI 正卡在审批上。同一队列 2 分钟只提醒一次。
	if pending := len(s.approvals.List()); pending > 0 {
		title := "AI 正在等待审批"
		if pending >= 3 {
			title = fmt.Sprintf("审批积压 %d 条", pending)
		}
		s.notify(NotifyLevelWarn, NotifyKindApproval, title, tool+" · "+server, "", 2*time.Minute, "approval-queue")
	}
	ok, rejectReason, aerr := s.approvals.Request(ctx, tool, server, preview, sanitizeAuditParams(params), sourceFromCtx(ctx), approveWhy, isDanger, pipePreview)
	if aerr != nil {
		msg := aerr.Error()
		if strings.Contains(msg, "超时") {
			return false, "denied_by_timeout", wrapErr("[denied]", "审批超时，已自动拒绝")
		}
		if strings.Contains(msg, "取消") {
			return false, approveWhy, wrapErr("[cancelled]", strings.TrimPrefix(msg, "[approval] "))
		}
		return false, approveWhy, aerr
	}
	if !ok {
		why := "用户拒绝了该操作"
		if rejectReason != "" {
			why = why + ": " + rejectReason
		}
		return false, why, wrapErr("[denied]", why)
	}
	if rememberable {
		s.remember.remember(memKey, time.Duration(rememberMins)*time.Minute)
	}
	// 运行审批通过后记下当时的定义指纹，执行前再比对，防止审批期间被改写
	if tool == "run_pipeline" && pipePreview != nil {
		s.rememberApprovedRun(pipePreview.Pipeline.ID, pipePreview.Fingerprint)
	}
	return true, approveWhy + " → 人工已批准", nil
}

// isPipelineTool 流水线管理/运行工具：预览不做主机命令黑名单匹配
func isPipelineTool(tool string) bool {
	switch tool {
	case "list_pipelines", "get_pipeline", "save_pipeline", "delete_pipeline",
		"run_pipeline", "get_pipeline_run", "list_pipeline_runs", "cancel_pipeline_run", "preflight_pipeline":
		return true
	default:
		return false
	}
}

func isDBTool(tool string) bool {
	switch tool {
	case "db_ping", "db_schemas", "db_tables", "db_describe", "db_query", "db_explain", "db_slow_queries", "db_index_advice", "db_exec":
		return true
	default:
		return false
	}
}

func classifyDecision(msg string) string {
	switch {
	case strings.Contains(msg, "[blocked]"):
		return "blocked"
	case strings.Contains(msg, "[cancelled]"):
		return "cancelled"
	case strings.Contains(msg, "[timeout]"):
		return "timeout"
	case strings.Contains(msg, "[denied]"), strings.Contains(msg, "[approval]"), strings.Contains(msg, "[notfound]"):
		return "denied"
	default:
		return "error"
	}
}

func (s *Service) record(ctx context.Context, tool, server string, params any, result, decision, reason string, start time.Time, err error) {
	if err != nil && decision == "" {
		decision = classifyDecision(err.Error())
	}
	// 结果再过一轮脱敏，防止审计落盘含明文
	redacted := s.redactText(ctx, result, server)
	sensIDs := sensIDsFromCtx(ctx)
	switch tool {
	case "sftp_read", "tail_log", "ssh_exec", "ssh_exec_script":
		s.prov.Append(redacted)
	}
	entry := s.audit.Append(AuditEntry{
		Source:       sourceFromCtx(ctx),
		Tool:         tool,
		Server:       server,
		Params:       clip(sanitizeAuditParams(params), 4000),
		Result:       clip(redacted, 4000),
		Decision:     decision,
		Reason:       reason,
		Ms:           time.Since(start).Milliseconds(),
		SensitiveIDs: sensIDs,
	})
	if s.sensitive != nil && len(sensIDs) > 0 {
		s.sensitive.LinkAudit(sensIDs, entry.ID, server)
	}
}

func sourceFromCtx(ctx context.Context) string {
	if ctx == nil {
		return "MCP"
	}
	if v, ok := ctx.Value(ctxKeySource{}).(string); ok && v != "" {
		return v
	}
	return "MCP"
}

func tokenFromCtx(ctx context.Context) (Token, bool) {
	if ctx == nil {
		return Token{}, false
	}
	t, ok := ctx.Value(ctxKeyToken{}).(Token)
	return t, ok
}

func (s *Service) activeToken(ctx context.Context) (Token, bool) {
	tok, ok := tokenFromCtx(ctx)
	if !ok {
		return Token{}, false
	}
	if strings.TrimSpace(tok.ID) == "" || s.tokens == nil {
		return tok, ok
	}
	if fresh, found := s.tokens.Get(tok.ID); found {
		return fresh, true
	}
	return tok, ok
}

func envTokenPlain() string {
	if v := strings.TrimSpace(os.Getenv("TNEXUS_TOKEN")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("T_NEXUS_TOKEN"))
}

func joinWhy(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return b
	}
	if b == "" || strings.Contains(a, b) {
		return a
	}
	return a + "；" + b
}
