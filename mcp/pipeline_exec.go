package mcp

import (
	"context"
	"strings"
	"time"

	"TNexus/mcp/pipeline"
	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"

	"golang.org/x/crypto/ssh"
)

type pipelineStageHost struct {
	s       *Service
	ctx     context.Context
	runID   string
	p       *Pipeline
	trigger string
}

func (h pipelineStageHost) OnStageStart(si int, name string) {
	h.s.updateRun(h.runID, func(r *PipelineRun) {
		if si < len(r.Stages) {
			r.Stages[si].Status = RunStatusRunning
			r.Stages[si].StartedAt = time.Now().Format(time.RFC3339)
			for ti := range r.Stages[si].Tasks {
				r.Stages[si].Tasks[ti].StartedAt = time.Now().Format(time.RFC3339)
			}
			r.CurrentStage = name
		}
	})
}

func (h pipelineStageHost) OnStageEnd(si int, failed bool) {
	h.s.updateRun(h.runID, func(r *PipelineRun) {
		if si < len(r.Stages) {
			r.Stages[si].FinishedAt = time.Now().Format(time.RFC3339)
			if failed {
				r.Stages[si].Status = RunStatusFailed
			} else {
				r.Stages[si].Status = RunStatusSuccess
			}
		}
	})
}

func (h pipelineStageHost) Finish(status, errMsg string) {
	h.s.finishRun(h.runID, status, errMsg)
}

func (h pipelineStageHost) RunOneStage(si int, stage PipelineStage) bool {
	return h.s.runStage(h.ctx, h.runID, si, stage, h.p, h.trigger)
}

func (s *Service) executePipeline(ctx context.Context, runID string, p *Pipeline, trigger string) {
	s.executePipelineFrom(ctx, runID, p, trigger, 0)
}

func (s *Service) executePipelineFrom(ctx context.Context, runID string, p *Pipeline, trigger string, startStage int) {
	if p == nil {
		s.finishRun(runID, RunStatusFailed, "流水线为空")
		return
	}
	pipeline.ExecuteStagesFrom(ctx, p.Stages, startStage, pipelineStageHost{s: s, ctx: ctx, runID: runID, p: p, trigger: trigger})
}

// runStage 执行一个阶段，返回本阶段是否失败。
func (s *Service) runStage(ctx context.Context, runID string, si int, stage PipelineStage, p *Pipeline, trigger string) bool {
	return pipeline.RunStage(ctx, stage,
		func(ti int, t PipelineTask) bool {
			return s.execTask(ctx, runID, si, ti, p, t, trigger)
		},
		func(from int, reason string) {
			s.skipRemainingTasks(runID, si, from, reason)
		},
	)
}

// skipRemainingTasks 把本阶段 from 之后的 pending 任务收敛为 skipped
func (s *Service) skipRemainingTasks(runID string, si, from int, reason string) {
	now := time.Now().Format(time.RFC3339)
	s.updateRun(runID, func(r *PipelineRun) {
		pipeline.SkipStageTasksFrom(r, si, from, reason, now)
	})
}

// execTask 执行单个任务并回写运行记录，返回是否成功。
func (s *Service) execTask(ctx context.Context, runID string, si, ti int, p *Pipeline, t PipelineTask, trigger string) bool {
	start := time.Now()
	// 任务真正开始执行就置为 running，别让界面在整个上传期间都显示 pending
	s.updateRun(runID, func(r *PipelineRun) {
		if si >= len(r.Stages) || ti >= len(r.Stages[si].Tasks) {
			return
		}
		tr := &r.Stages[si].Tasks[ti]
		tr.Status = RunStatusRunning
		tr.StartedAt = start.Format(time.RFC3339)
	})
	// 人工卡点：不走脚本执行，阻塞等人确认；可回写 PromptVars 到本次运行变量
	if normalizePipelineTaskType(t.Type) == PipelineTaskApprove {
		stageName := ""
		if p != nil && si < len(p.Stages) {
			stageName = p.Stages[si].Name
		}
		ok, why, gateVars, gerr := s.waitPipelineGate(ctx, runID, si, ti, stageName, t.Name, t.Message, t.TimeoutSecs, p, t.PromptVars)
		if ok && gerr == nil {
			pipeline.ApplyGateVars(p, gateVars)
		}
		var approveOK bool
		s.updateRun(runID, func(r *PipelineRun) {
			if si >= len(r.Stages) || ti >= len(r.Stages[si].Tasks) {
				return
			}
			approveOK = pipeline.WriteApproveTaskResult(&r.Stages[si].Tasks[ti], ok, why, gateVars, gerr, start, time.Now())
		})
		return approveOK
	}
	// 执行中增量回写输出，前端控制台可实时跟读。
	// lastOutput 记录上次推送的完整快照，用于给界面发增量而不是整段重发。
	lastOutput := ""
	emit := func(text string) {
		if strings.TrimSpace(text) == "" || ctx.Err() != nil {
			return
		}
		redacted := s.redactText(ctx, text, t.Server)
		s.updateRun(runID, func(r *PipelineRun) {
			if si >= len(r.Stages) || ti >= len(r.Stages[si].Tasks) {
				return
			}
			r.Stages[si].Tasks[ti].Output = redacted
		})
		s.emitPipelineLog(runID, si, ti, lastOutput, redacted)
		lastOutput = redacted
	}
	code, out, err := s.runPipelineTask(ctx, *p, t, trigger, emit)
	finalOut := s.redactText(ctx, out, t.Server)
	captured := ""
	if err == nil {
		captured = pipeline.CaptureOutputVar(p, t.Type, t.OutputVar, finalOut)
	}
	s.updateRun(runID, func(r *PipelineRun) {
		if si >= len(r.Stages) || ti >= len(r.Stages[si].Tasks) {
			return
		}
		pipeline.WriteCommandTaskResult(&r.Stages[si].Tasks[ti], code, finalOut, err, t.ContinueOnFail, captured, start, time.Now())
	})
	// 结束时补发尾差：HTTP/等待类任务不会调 onData，最终结果只在这里出现
	s.emitPipelineLog(runID, si, ti, lastOutput, finalOut)
	return err == nil
}

// runPipelineTask 执行单个任务（含重试），返回退出码与合并输出；
// onData 为执行中的增量输出回调，可为 nil。
// 脚本 / 工作目录 / 环境变量 / 上传下载路径 / HTTP 地址都支持 {{vault:id}}（执行时本机解密），
// 用到的明文会在所有输出出口被强制替换为 [REDACTED:vault]。
func (s *Service) runPipelineTask(ctx context.Context, p Pipeline, t PipelineTask, trigger string, onData func(string)) (int, string, error) {
	attempts := t.Retry + 1
	script := expandPipelineVars(t.Script, p.Variables, t.Env)
	workdir := expandPipelineVars(t.WorkDir, p.Variables, t.Env)
	localPath := expandPipelineVars(t.LocalPath, p.Variables, t.Env)
	remotePath := expandPipelineVars(t.RemotePath, p.Variables, t.Env)
	targetURL := expandPipelineVars(t.URL, p.Variables, t.Env)
	// 凭据占位符最后展开：变量值里也可以写 {{vault:id}}
	var plains []string
	for _, field := range []*string{&script, &workdir, &localPath, &remotePath, &targetURL} {
		resolved, rerr := s.resolvePipelineVault(*field, &plains)
		if rerr != nil {
			return 0, "", rerr
		}
		*field = resolved
	}
	if isCommandTask(t.Type) {
		if err := pipeline.CheckExpandedCommand(script); err != nil {
			return 0, "", err
		}
	}
	if err := pipeline.CheckExpandedPaths(t.Type, localPath, remotePath); err != nil {
		return 0, "", err
	}
	guardOut := func(text string) string {
		if len(plains) == 0 {
			return text
		}
		return pipeline.ForceRedactPlains(text, plains)
	}
	guardErr := func(err error) error {
		return pipeline.GuardErr(err, plains)
	}
	// 增量输出同样不能带明文
	sink := onData
	if onData != nil && len(plains) > 0 {
		sink = func(text string) { onData(guardOut(text)) }
	}
	env := pipeline.MergeTaskEnv(p.Variables, t.Env)
	// 环境变量值里的凭据占位符也本机解密，值不会出现在命令行里
	for k, v := range env {
		resolved, verr := s.resolvePipelineVault(v, &plains)
		if verr != nil {
			return 0, "", verr
		}
		env[k] = resolved
	}
	timeout := time.Duration(t.TimeoutSecs) * time.Second
	interval := time.Duration(t.IntervalSecs) * time.Second
	code, out, err := pipeline.RetryAttempts(ctx, attempts, interval, "[cancelled] 已取消", func(int) (int, string, error) {
		switch t.Type {
		case PipelineTaskSSH:
			return s.runRemoteTask(ctx, t.Server, script, workdir, env, timeout, trigger)
		case PipelineTaskUpload:
			return s.runUploadTask(ctx, t.Server, localPath, remotePath, timeout, trigger, sink)
		case PipelineTaskDownload:
			return s.runDownloadTask(ctx, t.Server, localPath, remotePath, timeout, trigger, sink)
		case PipelineTaskWait:
			return runWaitTask(ctx, t.WaitSecs)
		case PipelineTaskHTTP:
			return runHTTPCheck(ctx, t.Method, targetURL, t.ExpectStatus, timeout)
		case PipelineTaskS3Upload:
			return s.runS3UploadTask(ctx, t.S3, localPath, remotePath, timeout, sink)
		case PipelineTaskS3Download:
			return s.runS3DownloadTask(ctx, t.S3, localPath, remotePath, timeout, sink)
		case PipelineTaskDB:
			return s.runDBTask(ctx, t.Database, script, timeout)
		default:
			return runLocalTask(ctx, script, workdir, env, timeout, sink)
		}
	})
	if err == nil {
		return code, guardOut(out), nil
	}
	return code, guardOut(out), guardErr(err)
}

// resolvePipelineVault 展开 {{vault:id}} 并累积用到的明文（用于输出强制脱敏）
func (s *Service) resolvePipelineVault(text string, plains *[]string) (string, error) {
	if !strings.Contains(text, "{{vault:") {
		return text, nil
	}
	out, used, err := s.SubstituteVaultPlaceholders(text)
	if err != nil {
		return "", err
	}
	pipeline.AppendUniquePlains(plains, used)
	return out, nil
}

func runLocalTask(ctx context.Context, script, workdir string, env map[string]string, timeout time.Duration, onData func(string)) (int, string, error) {
	return pipeline.RunLocalTask(ctx, script, workdir, env, timeout, pipelineOutLimit, onData)
}

// checkPipelineServer 校验目标服务器存在、Token 可见性与 AI 策略。
// 流水线的远程任务（命令/上传/下载）都走同一套策略，避免上传绕开只读限制。
func (s *Service) checkPipelineServer(ctx context.Context, alias, trigger string) error {
	srv, err := s.serverByAlias(alias)
	if err != nil {
		return err
	}
	if trigger != "mcp" {
		return nil
	}
	if tok, ok := s.activeToken(ctx); ok && !tok.SeesServer(alias) {
		return wrapErr("[denied]", "该 Token 不可见服务器 "+alias)
	}
	if why := policy.PipelineRemoteDenied(srv.AIPolicy, alias); why != "" {
		return wrapErr("[denied]", why)
	}
	return nil
}

// --- pipeline.RemoteHost ---

func (s *Service) CheckPipelineServer(ctx context.Context, alias, trigger string) error {
	return s.checkPipelineServer(ctx, alias, trigger)
}
func (s *Service) PathBlocked(p string) bool          { return pathBlocked(p) }
func (s *Service) DangerousLocalTarget(p string) bool { return isDangerousLocalTarget(p) }
func (s *Service) WithSSHRetry(ctx context.Context, alias string, fn func(*ssh.Client) error) error {
	return s.withSSHRetryCtx(ctx, alias, fn)
}
func (s *Service) RedactOutput(ctx context.Context, text, alias string) string {
	return s.redactText(ctx, text, alias)
}

func (s *Service) runUploadTask(ctx context.Context, alias, localPath, remotePath string, timeout time.Duration, trigger string, onData func(string)) (int, string, error) {
	return pipeline.RunUploadTask(ctx, s, alias, localPath, remotePath, timeout, trigger, onData)
}

func (s *Service) runDownloadTask(ctx context.Context, alias, localPath, remotePath string, timeout time.Duration, trigger string, onData func(string)) (int, string, error) {
	return pipeline.RunDownloadTask(ctx, s, alias, localPath, remotePath, timeout, trigger, onData)
}

func runWaitTask(ctx context.Context, secs int) (int, string, error) {
	return pipeline.RunWaitTask(ctx, secs)
}

func runHTTPCheck(ctx context.Context, method, targetURL string, expect int, timeout time.Duration) (int, string, error) {
	return pipeline.RunHTTPCheck(ctx, method, targetURL, expect, timeout)
}

func (s *Service) withSSHRetryCtx(ctx context.Context, alias string, fn func(*ssh.Client) error) error {
	s.ensureSSHPool()
	return s.sshPool.WithRetry(ctx, alias, fn)
}

func (s *Service) runRemoteTask(ctx context.Context, alias, script, workdir string, env map[string]string, timeout time.Duration, trigger string) (int, string, error) {
	return pipeline.RunRemoteTask(ctx, s, alias, script, workdir, env, timeout, trigger)
}

func expandHomePath(p string) string                      { return storekit.ExpandHome(p) }
func listLocalFiles(root string) ([]string, int64, error) { return storekit.ListLocalFiles(root) }
func countLocalFiles(root string) (int, int64, error)     { return storekit.CountLocalFiles(root) }
func humanBytes(n int64) string                           { return storekit.HumanBytes(n) }
func isDangerousLocalTarget(p string) bool                { return storekit.DangerousLocalTarget(p) }
