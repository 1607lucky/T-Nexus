package mcp

import (
	"context"
	"strings"
	"time"

	"TNexus/crypto"
	"TNexus/mcp/database"
	"TNexus/mcp/gate"
)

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
	if v := gate.MetaAllow(kind); v != nil {
		return *v
	}
	if v := gate.VaultLockedDeny(crypto.IsLocked()); v != nil {
		return *v
	}
	if ok, _, why := s.evaluateGlobalAI(); !ok {
		return gateVerdict{Done: true, Reason: why, Err: wrapErr("[denied]", why)}
	}
	if v := gate.MultiSSHTopLevel(tool, preview); v != nil {
		if gate.IsBlockedVerdict(*v) {
			return gateVerdict{Done: true, Reason: v.Reason, Err: s.blockedErr(tool, "", v.Reason)}
		}
		return *v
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

// gateHardBlocks 永久黑名单与能力边界：命中直接拒，不给审批绕过机会。
func (s *Service) gateHardBlocks(sub gateSubject, tool, server, preview, kind string) gateVerdict {
	if sub.DBTool {
		h := database.EvaluateHardBlocks(sub.DB, sub.Engine, tool, preview, kind, sub.ReadOnlyDB)
		if database.IsBlocked(h) {
			return gateVerdict{Done: true, Reason: h.Reason, Err: s.blockedErr(tool, server, h.Reason)}
		}
		return gateVerdict{Done: h.Done, Reason: h.Reason, Err: h.Err}
	}
	if isPipelineTool(tool) || gate.IsImportTool(tool) {
		return gateVerdict{}
	}
	v := gate.EvaluateHostHardBlocks(preview)
	if gate.IsBlockedVerdict(v) {
		return gateVerdict{Done: true, Reason: v.Reason, Err: s.blockedErr(tool, server, v.Reason)}
	}
	return v
}

// collectApprovalNeeds 汇总审批动因：产品硬规则、数据库风险动作、命令风险与出站检测。
func (s *Service) collectApprovalNeeds(sub gateSubject, tool, preview, kind string, params any) (approvalNeeds, gateVerdict) {
	needs := approvalNeeds{}
	intent := intentFromParams(params)
	if intent != "" {
		needs.Why = "目的：" + intent
	}
	if v := gate.ApplyMutatingIntent(&needs, kind, intent); v != nil {
		return needs, *v
	}
	if sub.DBTool {
		gate.ApplyDBApprovalHints(&needs, sub.Engine, tool, preview)
		return needs, gateVerdict{}
	}
	if isPipelineTool(tool) || gate.IsImportTool(tool) {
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

// requestApproval 走人工审批：限时记忆、积压提醒、超时与取消的错误映射。
func (s *Service) requestApproval(ctx context.Context, tool, server, preview string, params any, needs approvalNeeds, isDanger bool, pipePreview *PipelineApprovalPreview) gateVerdict {
	s.approvals.SetTimeout(s.approvalTimeout())
	approveWhy := needs.Why
	rememberMins := s.GetSettings().ApprovalRememberMins
	rememberable := gate.Rememberable(rememberMins, isDanger, tool)
	memKey := memoryKey(tool, server, preview)
	if needs.Need && rememberable {
		if s.remember.Hit(memKey) {
			return gate.MemoryHitVerdict(approveWhy)
		}
		approveWhy = gate.WithRememberNote(approveWhy, rememberMins)
	}
	if pending := len(s.approvals.List()); pending > 0 {
		s.notify(NotifyLevelWarn, NotifyKindApproval, gate.PendingNotifyTitle(pending), tool+" · "+server, "", 2*time.Minute, "approval-queue")
	}
	ok, rejectReason, aerr := s.approvals.Request(ctx, tool, server, preview, sanitizeAuditParams(params), sourceFromCtx(ctx), approveWhy, isDanger, pipePreview)
	if aerr != nil {
		return gate.MapApprovalError(approveWhy, aerr)
	}
	if !ok {
		return gate.RejectVerdict(rejectReason)
	}
	if rememberable {
		s.remember.Remember(memKey, time.Duration(rememberMins)*time.Minute)
	}
	if tool == "run_pipeline" && pipePreview != nil {
		s.rememberApprovedRun(pipePreview.Pipeline.ID, pipePreview.Fingerprint)
	}
	return gate.ApprovedVerdict(approveWhy)
}
