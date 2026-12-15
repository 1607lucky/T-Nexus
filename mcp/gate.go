package mcp

import (
	"context"
	"os"
	"strings"
	"time"
)

// blockedErr 永久拦截统一出口：顺带发一条通知，避免人翻审计才发现。
func (s *Service) blockedErr(tool, server, why string) error {
	if s.GetSettings().NotifyBlocked {
		s.notify(NotifyLevelWarn, NotifyKindBlocked, "危险操作已拦截", why, "",
			time.Minute, "blocked:"+tool+"|"+server+"|"+why)
	}
	return wrapErr("[blocked]", why)
}

// gate 策略闸门（ mcp/server.go#gate）
func (s *Service) gate(ctx context.Context, tool, server, preview string, params any) (viaApproval bool, reason string, err error) {
	kind := toolKinds[tool]
	if kind == "" {
		kind = kindMutating
	}

	// 1) 前置准入：配额、令牌、凭据库锁、全局模式、多机工具的顶层黑名单
	if v := s.gateAdmission(ctx, tool, preview, kind); v.Done {
		return v.ViaApprove, v.Reason, v.Err
	}

	// 1.5) 人已开启「允许 AI 运行」：仅 run_pipeline 在档位/审批之前放行（save/delete 仍走后面）
	if tool == "run_pipeline" {
		if v := s.gateRunPipelineAllowAI(params); v.Done {
			return v.ViaApprove, v.Reason, v.Err
		}
	}

	// 2) 目标对象策略：Token 可见性、记录存在性、AI 档位
	sub, v := s.resolveGateSubject(ctx, tool, server)
	if v.Done {
		return v.ViaApprove, v.Reason, v.Err
	}

	// 3) 永久黑名单与能力边界：命中即拒，不给审批绕过机会
	if v := s.gateHardBlocks(sub, tool, server, preview, kind); v.Done {
		return v.ViaApprove, v.Reason, v.Err
	}

	// 4) 审批动因汇总
	needs, v := s.collectApprovalNeeds(sub, tool, preview, kind, params)
	if v.Done {
		return v.ViaApprove, v.Reason, v.Err
	}

	// 5) 档位判定：全局限时放行期间跳过策略，但改动型仍需审批
	if !s.armedBypassActive() {
		pd := policyDecide(sub.Policy, kind, preview, sub.Allow)
		if !pd.Allow && !pd.NeedsApprove {
			return false, pd.Reason, wrapErr(pd.Prefix, pd.Reason)
		}
		if pd.NeedsApprove {
			needs.Need = true
			needs.Why = joinWhy(needs.Why, pd.Reason)
		}
		if pd.Allow && !needs.Need {
			return false, pd.Reason, nil
		}
	} else if !needs.Need {
		return false, "全局限时放行", nil
	}

	// 审批前预校验资源导入参数：格式错误、越权覆盖或冲突直接拒，不污染审批队列
	if err := s.validateImportArgs(ctx, tool, params); err != nil {
		return false, err.Error(), err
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

	// 6) 人工审批
	isDanger := assessRisk(sub, tool, preview, pipePreview)
	if v := s.requestApproval(ctx, tool, server, preview, params, needs, isDanger, pipePreview); v.Done {
		return v.ViaApprove, v.Reason, v.Err
	}
	return false, needs.Why, nil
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
