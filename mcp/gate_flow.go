package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"TNexus/crypto"
)

// gateVerdict 策略闸门的单个判定结果。
// Done 为 false 表示「这一关没结论，交给下一关」，而不是「放行」——
// 用零值表达「继续」能避免调用方误把未决当成允许。
type gateVerdict struct {
	Done       bool
	ViaApprove bool
	Reason     string
	Err        error
}

// gateRunPipelineAllowAI 人已开启「允许 AI 运行」时，仅对 run_pipeline 短路：
// 不走服务器/库安全档位，也不进人工审批；仍要求 intent，并拦停用/篡改/脚本黑名单。
// 未开启或参数无法识别时 Done=false，交给后续常规闸门。
func (s *Service) gateRunPipelineAllowAI(params any) gateVerdict {
	a, ok := params.(RunPipelineArgs)
	if !ok {
		return gateVerdict{}
	}
	intent := ""
	if a.Intent != nil {
		intent = strings.TrimSpace(*a.Intent)
	}
	if intent == "" {
		why := "改动型操作必须填写 intent（给人审批看）"
		return gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	pipePreview := s.pipelineApprovalPreview("run_pipeline", a)
	if pipePreview == nil {
		return gateVerdict{}
	}
	if pipePreview.Blocked != "" {
		return gateVerdict{Done: true, Reason: pipePreview.Blocked, Err: wrapErr("[blocked]", pipePreview.Blocked)}
	}
	if pipePreview.Error != "" {
		msg := pipePreview.Error
		return gateVerdict{Done: true, Reason: msg, Err: wrapErr("[denied]", msg)}
	}
	if !pipePreview.Pipeline.AllowAIRun {
		return gateVerdict{}
	}
	s.rememberApprovedRun(pipePreview.Pipeline.ID, pipePreview.Fingerprint)
	return gateVerdict{
		Done:   true,
		Reason: "目的：" + intent + " · 已开启允许 AI 运行，免人工审批（不受安全档位影响）",
	}
}

// gateAdmission 前置准入：这些条件与具体服务器/命令无关，
// 属于「整台机器当前就不该被 AI 动」的判断，先于任何策略解析。
func (s *Service) gateAdmission(ctx context.Context, tool, preview, kind string) gateVerdict {
	if err := s.checkQuota(ctx); err != nil {
		return gateVerdict{Done: true, Reason: err.Error(), Err: err}
	}
	// 元工具（列服务器、读审计等）不吃策略，也不该被人为阻断
	if kind == kindMeta {
		return gateVerdict{Done: true, Reason: "元工具自动放行", ViaApprove: false}
	}
	if crypto.IsLocked() {
		why := "凭据库已锁定，请先在 T-Nexus 解锁"
		return gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	if ok, _, why := s.evaluateGlobalAI(); !ok {
		return gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	// 多机并发：顶层只拦致命/危险黑名单，各机在 handler 内独立过策略
	if tool == "ssh_exec_multi" {
		if hit, why := lethalBlocked(preview); hit {
			return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, "", why)}
		}
		if hit, why := commandBlocked(preview); hit {
			return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, "", why)}
		}
		return gateVerdict{Done: true, Reason: "分机独立过策略", ViaApprove: false}
	}
	return gateVerdict{}
}

// gateSubject 目标对象的策略解析结果。
// 只装「看哪台机器、哪档策略」，不掺黑名单与审批判定，便于分别写单测。
type gateSubject struct {
	Policy     string
	Allow      []string
	AllowSudo  bool
	ReadOnlyDB bool
	DBTool     bool
	DB         Database
	Engine     string
}

// resolveGateSubject 解析目标对象：Token 可见性 → 记录是否存在 → AI 策略档位。
// 解析出的记录顺带缓存，避免后续步骤为同一台库反复查表。
func (s *Service) resolveGateSubject(ctx context.Context, tool, server string) (gateSubject, gateVerdict) {
	sub := gateSubject{Policy: PolicyTrusted, DBTool: isDBTool(tool)}
	if server == "" {
		return sub, gateVerdict{}
	}
	if sub.DBTool {
		if tok, ok := s.activeToken(ctx); ok && !tok.SeesDatabase(server) {
			why := "该 Token 不可见数据库 " + server
			return sub, gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
		}
		dbrec, err := s.databaseByAlias(server)
		if err != nil {
			return sub, gateVerdict{Done: true, Reason: err.Error(), Err: err}
		}
		sub.DB = dbrec
		sub.Engine = normalizeEngine(dbrec.Engine)
		sub.Policy = normalizePolicy(dbrec.AIPolicy)
		sub.Allow = dbrec.AIAllowlist
		sub.ReadOnlyDB = dbrec.ReadOnly || !dbHasWritePermission(dbrec.AIPermissions)
		if sub.Policy == PolicyDisabled {
			why := "该数据库当前 AI 策略为 disabled"
			return sub, gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
		}
		return sub, gateVerdict{}
	}
	if tok, ok := s.activeToken(ctx); ok && !tok.SeesServer(server) {
		why := "该 Token 不可见服务器 " + server
		return sub, gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	srv, err := s.serverByAlias(server)
	if err != nil {
		return sub, gateVerdict{Done: true, Reason: err.Error(), Err: err}
	}
	sub.Policy = normalizePolicy(srv.AIPolicy)
	sub.Allow = srv.AIAllowlist
	sub.AllowSudo = srv.AIAllowSudo
	if sub.Policy == PolicyDisabled {
		why := "该服务器当前 AI 策略为 disabled"
		return sub, gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	return sub, gateVerdict{}
}

// armedBypassActive 全局限时放行是否生效（紧急停止下永不生效）
func (s *Service) armedBypassActive() bool {
	st := s.GetSettings()
	if st.EmergencyStop || strings.ToLower(st.AIMode) != AIModeArmed {
		return false
	}
	if t, ok := st.ArmedUntilTime(); ok {
		return time.Now().Before(t)
	}
	return st.ArmedUntil == ""
}

// gateHardBlocks 永久黑名单与能力边界：命中直接拒，不给审批绕过机会。
func (s *Service) gateHardBlocks(sub gateSubject, tool, server, preview, kind string) gateVerdict {
	deny := func(why string) gateVerdict {
		return gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	if sub.DBTool {
		rec := sub.DB
		eng := sub.Engine
		if eng == "redis" {
			if hit, why := lethalRedisBlocked(preview); hit {
				return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, server, why)}
			}
		} else {
			if hit, why := lethalSQLBlocked(preview); hit {
				return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, server, why)}
			}
			if err := rejectMultiStatement(preview); err != nil && (tool == "db_query" || tool == "db_explain" || tool == "db_exec") {
				return gateVerdict{Done: true, Reason: err.Error(), Err: err}
			}
		}
		if sub.ReadOnlyDB && kind == kindMutating {
			return deny("该数据库未授予写权限，禁止 db_exec")
		}
		if err := checkDBOpPermission(rec, tool, preview); err != nil {
			return gateVerdict{Done: true, Reason: err.Error(), Err: err}
		}
		if (tool == "db_query" || tool == "db_explain") && preview != "" {
			if eng == "redis" {
				if !isReadonlyRedis(preview) {
					return deny("db_query/db_explain 仅允许 Redis 只读命令，写操作请用 db_exec")
				}
			} else if !isReadonlySQL(preview) {
				return deny("db_query/db_explain 仅允许只读 SQL，写操作请用 db_exec")
			}
		}
		if tool == "db_exec" && preview != "" {
			if eng == "redis" {
				if isReadonlyRedis(preview) && !isMutatingRedis(preview) {
					return deny("只读 Redis 命令请使用 db_query")
				}
			} else if isReadonlySQL(preview) && !isMutatingSQL(preview) {
				return deny("只读 SQL 请使用 db_query / db_explain")
			}
		}
		return gateVerdict{}
	}
	if isPipelineTool(tool) {
		return gateVerdict{}
	}
	if hit, why := lethalBlocked(preview); hit {
		return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, server, why)}
	}
	if hit, why := commandBlocked(preview); hit {
		return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, server, why)}
	}
	if pathBlocked(preview) {
		why := "命中敏感路径黑名单: " + strings.TrimSpace(preview)
		return gateVerdict{Done: true, Reason: why, Err: s.blockedErr(tool, server, why)}
	}
	return gateVerdict{}
}

// approvalNeeds 累积「为什么需要人工审批」
type approvalNeeds struct {
	Need bool
	Why  string
}

// collectApprovalNeeds 汇总审批动因：产品硬规则、数据库风险动作、命令风险与出站检测。
func (s *Service) collectApprovalNeeds(sub gateSubject, tool, preview, kind string, params any) (approvalNeeds, gateVerdict) {
	needs := approvalNeeds{}
	intent := intentFromParams(params)
	if intent != "" {
		needs.Why = "目的：" + intent
	}
	// 产品硬规则：修改/插入/删除等改动型工具，不论档位与 armed，一律人工审批；且必须填 intent
	if kind == kindMutating {
		if intent == "" {
			why := "改动型操作必须填写 intent（给人审批看）"
			return needs, gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
		}
		needs.Need = true
		needs.Why = joinWhy(needs.Why, "改动型操作必须人工审批")
	}

	if sub.DBTool {
		if sub.Engine == "redis" {
			if redisKeysTooBroad(preview) {
				needs.Need = true
				needs.Why = joinWhy(needs.Why, "KEYS 模式过宽（如 *），强制人工审批")
			}
			if tool == "db_exec" {
				needs.Need = true
				needs.Why = joinWhy(needs.Why, "Redis 写命令需按策略审批")
			}
		} else if tool == "db_exec" && mutatingSQLMissingWhere(preview) {
			needs.Need = true
			needs.Why = joinWhy(needs.Why, "UPDATE/DELETE 无 WHERE，强制人工审批")
		}
		return needs, gateVerdict{}
	}
	if isPipelineTool(tool) {
		return needs, gateVerdict{}
	}
	if hit, why := severeNeedsApproval(preview); hit {
		needs.Need = true
		needs.Why = joinWhy(needs.Why, why)
	}
	if kind == kindMutating && containsSudo(preview) {
		if !sub.AllowSudo {
			why := "该服务器未开启 AI sudo（含 sudo 强制审批）"
			return needs, gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
		}
		needs.Need = true
		needs.Why = joinWhy(needs.Why, "含 sudo，强制人工审批")
	}
	if ok, why, _ := s.checkOutbound(preview); !ok {
		needs.Need = true
		needs.Why = joinWhy(needs.Why, why)
	}
	if hit, why := s.prov.CheckCommand(preview); hit {
		needs.Need = true
		needs.Why = joinWhy(needs.Why, why)
	}
	return needs, gateVerdict{}
}

// assessRisk 是否高危：决定审批记忆能否命中，以及界面上的告警等级。
func assessRisk(sub gateSubject, tool, preview string, pipePreview *PipelineApprovalPreview) bool {
	if sub.DBTool {
		if sub.Engine == "redis" {
			return tool == "db_exec" || redisKeysTooBroad(preview)
		}
		return mutatingSQLMissingWhere(preview) || tool == "db_exec"
	}
	isDanger := containsSudo(preview)
	if hit, _ := severeNeedsApproval(preview); hit {
		isDanger = true
	}
	if isPipelineTool(tool) {
		// 流水线不再一律按普通风险展示：展开后有 sudo/删库/改服务等动作就标高危
		isDanger = pipePreview.Risky()
	}
	return isDanger
}

// requestApproval 走人工审批：限时记忆、积压提醒、超时与取消的错误映射。
func (s *Service) requestApproval(ctx context.Context, tool, server, preview string, params any, needs approvalNeeds, isDanger bool, pipePreview *PipelineApprovalPreview) gateVerdict {
	s.approvals.SetTimeout(s.approvalTimeout())
	approveWhy := needs.Why
	// 限时审批记忆：非高危且非流水线的相同操作在有效期内免问。
	// 命中也照常写审计（decision=auto，reason 标注记忆命中），既减少弹窗又不丢痕迹。
	rememberMins := s.GetSettings().ApprovalRememberMins
	rememberable := rememberMins > 0 && !isDanger && !isPipelineTool(tool)
	memKey := memoryKey(tool, server, preview)
	if needs.Need && rememberable {
		if s.remember.hit(memKey) {
			return gateVerdict{Done: true, Reason: "限时审批记忆命中（" + approveWhy + "）"}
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
			return gateVerdict{Done: true, Reason: "denied_by_timeout", Err: wrapErr("[denied]", "审批超时，已自动拒绝")}
		}
		if strings.Contains(msg, "取消") {
			return gateVerdict{Done: true, Reason: approveWhy, Err: wrapErr("[cancelled]", strings.TrimPrefix(msg, "[approval] "))}
		}
		return gateVerdict{Done: true, Reason: approveWhy, Err: aerr}
	}
	if !ok {
		why := "用户拒绝了该操作"
		if rejectReason != "" {
			why = why + ": " + rejectReason
		}
		return gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	if rememberable {
		s.remember.remember(memKey, time.Duration(rememberMins)*time.Minute)
	}
	// 运行审批通过后记下当时的定义指纹，执行前再比对，防止审批期间被改写
	if tool == "run_pipeline" && pipePreview != nil {
		s.rememberApprovedRun(pipePreview.Pipeline.ID, pipePreview.Fingerprint)
	}
	return gateVerdict{Done: true, ViaApprove: true, Reason: approveWhy + " → 人工已批准"}
}
