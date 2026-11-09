package mcp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	sshx "TNexus/connector/ssh"
	"golang.org/x/crypto/ssh"
)

func (s *Service) executePipeline(ctx context.Context, runID string, p *Pipeline, trigger string) {
	if p == nil {
		s.finishRun(runID, RunStatusFailed, "流水线为空")
		return
	}
	anyFailed := false
	firstErr := ""
	for si := range p.Stages {
		if ctx.Err() != nil {
			s.finishRun(runID, RunStatusCancelled, "已取消")
			return
		}
		stage := p.Stages[si]
		s.updateRun(runID, func(r *PipelineRun) {
			if si < len(r.Stages) {
				r.Stages[si].Status = RunStatusRunning
				r.Stages[si].StartedAt = time.Now().Format(time.RFC3339)
				for ti := range r.Stages[si].Tasks {
					r.Stages[si].Tasks[ti].StartedAt = time.Now().Format(time.RFC3339)
				}
				r.CurrentStage = stage.Name
			}
		})
		stageFailed := s.runStage(ctx, runID, si, stage, p, trigger)
		s.updateRun(runID, func(r *PipelineRun) {
			if si < len(r.Stages) {
				r.Stages[si].FinishedAt = time.Now().Format(time.RFC3339)
				if stageFailed {
					r.Stages[si].Status = RunStatusFailed
				} else {
					r.Stages[si].Status = RunStatusSuccess
				}
			}
		})
		if stageFailed {
			if !anyFailed {
				anyFailed = true
				firstErr = fmt.Sprintf("阶段「%s」执行失败", stage.Name)
			}
			// 阶段失败默认中止整次运行；声明了 ignoreFailure 的阶段只记录失败，后续阶段继续
			if !stage.IgnoreFailure {
				s.finishRun(runID, RunStatusFailed, firstErr)
				return
			}
		}
	}
	if anyFailed {
		s.finishRun(runID, RunStatusFailed, firstErr)
		return
	}
	s.finishRun(runID, RunStatusSuccess, "")
}

// runStage 执行一个阶段，返回本阶段是否失败。
// 默认并行（与历史行为一致）；声明 mode: serial 时按任务顺序依次执行，
// 适合「先备份、再替换、后重启」这类有先后依赖的步骤。
func (s *Service) runStage(ctx context.Context, runID string, si int, stage PipelineStage, p *Pipeline, trigger string) bool {
	if normalizeStageMode(stage.Mode) == StageModeSerial {
		return s.runStageSerial(ctx, runID, si, stage, p, trigger)
	}
	return s.runStageParallel(ctx, runID, si, stage, p, trigger)
}

// runStageParallel 同阶段任务并发执行；maxParallel > 0 时限制同时在跑的任务数
func (s *Service) runStageParallel(ctx context.Context, runID string, si int, stage PipelineStage, p *Pipeline, trigger string) bool {
	var sem chan struct{}
	if limit := clampStageParallel(stage.MaxParallel); limit > 0 {
		sem = make(chan struct{}, limit)
	}
	var wg sync.WaitGroup
	var failMu sync.Mutex
	stageFailed := false
	for ti := range stage.Tasks {
		task := stage.Tasks[ti]
		wg.Add(1)
		go func(ti int, t PipelineTask) {
			defer wg.Done()
			if sem != nil {
				sem <- struct{}{}
				defer func() { <-sem }()
			}
			if ctx.Err() != nil {
				return
			}
			if !s.execTask(ctx, runID, si, ti, p, t, trigger) && !t.ContinueOnFail {
				failMu.Lock()
				stageFailed = true
				failMu.Unlock()
			}
		}(ti, task)
	}
	wg.Wait()
	return stageFailed
}

// runStageSerial 按定义顺序逐个执行；遇到失败且该任务未声明 continueOnFail 时，
// 本阶段剩余任务直接标为 skipped，不再启动。
func (s *Service) runStageSerial(ctx context.Context, runID string, si int, stage PipelineStage, p *Pipeline, trigger string) bool {
	for ti := range stage.Tasks {
		if ctx.Err() != nil {
			return false
		}
		t := stage.Tasks[ti]
		if s.execTask(ctx, runID, si, ti, p, t, trigger) || t.ContinueOnFail {
			continue
		}
		s.skipRemainingTasks(runID, si, ti, "前面的任务失败，本阶段剩余任务未执行")
		return true
	}
	return false
}

// skipRemainingTasks 把本阶段 from 之后的 pending 任务收敛为 skipped
func (s *Service) skipRemainingTasks(runID string, si, from int, reason string) {
	now := time.Now().Format(time.RFC3339)
	s.updateRun(runID, func(r *PipelineRun) {
		if si >= len(r.Stages) {
			return
		}
		for ti := from + 1; ti < len(r.Stages[si].Tasks); ti++ {
			tr := &r.Stages[si].Tasks[ti]
			if tr.Status != RunStatusPending {
				continue
			}
			tr.Status = RunStatusSkipped
			tr.Error = reason
			tr.FinishedAt = now
		}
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
			applyGateVars(p, gateVars)
		}
		s.updateRun(runID, func(r *PipelineRun) {
			if si >= len(r.Stages) || ti >= len(r.Stages[si].Tasks) {
				return
			}
			tr := &r.Stages[si].Tasks[ti]
			tr.DurationMs = time.Since(start).Milliseconds()
			tr.FinishedAt = time.Now().Format(time.RFC3339)
			if gerr != nil {
				tr.Status = RunStatusFailed
				tr.Error = gerr.Error()
				tr.ExitCode = 1
				return
			}
			if !ok {
				tr.Status = RunStatusFailed
				tr.Error = why
				tr.ExitCode = 1
				tr.Output = why
				return
			}
			tr.Status = RunStatusSuccess
			tr.ExitCode = 0
			tr.Output = "人工已确认继续"
			if strings.TrimSpace(why) != "" {
				tr.Output += "：" + strings.TrimSpace(why)
			}
			if len(gateVars) > 0 {
				parts := make([]string, 0, len(gateVars))
				for k, v := range gateVars {
					parts = append(parts, k+"="+v)
				}
				tr.Output += "；变量 " + strings.Join(parts, ", ")
			}
		})
		return ok && gerr == nil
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
		ov := strings.TrimSpace(t.OutputVar)
		if ov != "" && isCommandTask(normalizePipelineTaskType(t.Type)) {
			if line := lastNonEmptyOutputLine(finalOut); line != "" {
				if p.Variables == nil {
					p.Variables = map[string]string{}
				}
				p.Variables[ov] = line
				captured = ov + "=" + line
			}
		}
	}
	s.updateRun(runID, func(r *PipelineRun) {
		if si >= len(r.Stages) || ti >= len(r.Stages[si].Tasks) {
			return
		}
		tr := &r.Stages[si].Tasks[ti]
		tr.Output = finalOut
		tr.ExitCode = code
		tr.DurationMs = time.Since(start).Milliseconds()
		tr.FinishedAt = time.Now().Format(time.RFC3339)
		if err != nil {
			tr.Status = RunStatusFailed
			tr.Error = err.Error()
			if t.ContinueOnFail {
				tr.Error += "（已忽略失败，继续后续阶段）"
			}
		} else {
			tr.Status = RunStatusSuccess
			if captured != "" {
				tr.Output = strings.TrimSpace(tr.Output + "\n[已写入变量 " + captured + "]")
			}
		}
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
	var lastOut string
	var lastErr error
	var lastCode int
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
		// 关键：保存时校验的是未展开的原文，${VAR} 可以把危险命令藏起来（如 script="${CMD}"）。
		// 执行前必须对展开后的脚本文本再跑一遍致命/危险黑名单。
		if hit, why := lethalBlocked(script); hit {
			return 0, "", wrapErr("[blocked]", "变量展开后"+why)
		}
		if hit, why := commandBlocked(script); hit {
			return 0, "", wrapErr("[blocked]", "变量展开后"+why)
		}
	}
	// 上传/下载展开后也要过一遍敏感路径，避免 ${VAR} 绕过保存时的检查
	if t.Type == PipelineTaskUpload || t.Type == PipelineTaskDownload {
		if pathBlocked(remotePath) {
			return 0, "", wrapErr("[blocked]", "变量展开后命中敏感路径: "+remotePath)
		}
	}
	if t.Type == PipelineTaskS3Download && pathBlocked(localPath) {
		return 0, "", wrapErr("[blocked]", "变量展开后本机路径命中敏感路径: "+localPath)
	}
	guardOut := func(text string) string {
		if len(plains) == 0 {
			return text
		}
		return forceRedactPlains(text, plains)
	}
	// 错误文本也可能带上远端回显，统一再脱敏一次
	guardErr := func(err error) error {
		if err == nil || len(plains) == 0 {
			return err
		}
		msg := forceRedactPlains(err.Error(), plains)
		if msg == err.Error() {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	// 增量输出同样不能带明文
	sink := onData
	if onData != nil && len(plains) > 0 {
		sink = func(text string) { onData(guardOut(text)) }
	}
	env := make(map[string]string, len(p.Variables)+len(t.Env))
	for k, v := range p.Variables {
		env[k] = v
	}
	for k, v := range t.Env {
		env[k] = v
	}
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
	if interval <= 0 {
		interval = 3 * time.Second
	}
	for i := 1; i <= attempts; i++ {
		if ctx.Err() != nil {
			return lastCode, guardOut(lastOut), fmt.Errorf("[cancelled] 已取消")
		}
		var code int
		var out string
		var err error
		switch t.Type {
		case PipelineTaskSSH:
			code, out, err = s.runRemoteTask(ctx, t.Server, script, workdir, env, timeout, trigger)
		case PipelineTaskUpload:
			code, out, err = s.runUploadTask(ctx, t.Server, localPath, remotePath, timeout, trigger, sink)
		case PipelineTaskDownload:
			code, out, err = s.runDownloadTask(ctx, t.Server, localPath, remotePath, timeout, trigger, sink)
		case PipelineTaskWait:
			code, out, err = runWaitTask(ctx, t.WaitSecs)
		case PipelineTaskHTTP:
			code, out, err = runHTTPCheck(ctx, t.Method, targetURL, t.ExpectStatus, timeout)
		case PipelineTaskS3Upload:
			code, out, err = s.runS3UploadTask(ctx, t.S3, localPath, remotePath, timeout, sink)
		case PipelineTaskS3Download:
			code, out, err = s.runS3DownloadTask(ctx, t.S3, localPath, remotePath, timeout, sink)
		default:
			code, out, err = runLocalTask(ctx, script, workdir, env, timeout, sink)
		}
		lastCode, lastOut, lastErr = code, out, err
		if err == nil {
			return code, guardOut(out), nil
		}
		if ctx.Err() != nil {
			return code, guardOut(out), fmt.Errorf("[cancelled] 已取消")
		}
		if i < attempts {
			select {
			case <-ctx.Done():
				return code, guardOut(out), fmt.Errorf("[cancelled] 已取消")
			case <-time.After(interval):
			}
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("退出码 %d", lastCode)
	}
	return lastCode, guardOut(lastOut), guardErr(lastErr)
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
	for _, one := range used {
		found := false
		for _, exist := range *plains {
			if exist == one {
				found = true
				break
			}
		}
		if !found {
			*plains = append(*plains, one)
		}
	}
	return out, nil
}

func runLocalTask(ctx context.Context, script, workdir string, env map[string]string, timeout time.Duration, onData func(string)) (int, string, error) {
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(tctx, "cmd", "/C", script)
	} else {
		cmd = exec.CommandContext(tctx, "/bin/bash", "-lc", script)
	}
	if workdir != "" {
		cmd.Dir = workdir
	}
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var buf bytes.Buffer
	w := &progressWriter{
		buf:    &buf,
		limit:  pipelineOutLimit,
		onData: onData,
	}
	cmd.Stdout = w
	cmd.Stderr = w
	err := cmd.Run()
	// 收尾时刷一次，避免节流窗口内最后几行丢失
	w.flush()
	out := buf.String()
	if tctx.Err() == context.DeadlineExceeded {
		return 124, out, fmt.Errorf("[timeout] 任务超时（%s）", timeout)
	}
	if ctx.Err() != nil {
		return 130, out, fmt.Errorf("[cancelled] 已取消")
	}
	if err == nil {
		return 0, out, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), out, fmt.Errorf("本机命令失败，退出码 %d", ee.ExitCode())
	}
	return 1, out, err
}

// isCommandTask 判断任务类型是否是执行脚本（需要跑命令黑名单）
func isCommandTask(t string) bool {
	return t == PipelineTaskShell || t == PipelineTaskSSH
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
	switch normalizePolicy(srv.AIPolicy) {
	case PolicyDisabled:
		return wrapErr("[denied]", "服务器 "+alias+" 的 AI 策略为 disabled，流水线拒绝执行")
	case PolicyReadonly:
		// 只读策略下不允许流水线绕道写入/执行；读取类任务请用只读工具
		return wrapErr("[denied]", "服务器 "+alias+" 的 AI 策略为 readonly，禁止流水线执行远程命令")
	}
	return nil
}

func (s *Service) runUploadTask(ctx context.Context, alias, localPath, remotePath string, timeout time.Duration, trigger string, onData func(string)) (int, string, error) {
	if err := s.checkPipelineServer(ctx, alias, trigger); err != nil {
		return 0, "", err
	}
	if pathBlocked(remotePath) {
		return 0, "", wrapErr("[blocked]", "敏感路径禁止写入: "+remotePath)
	}
	local := expandHomePath(localPath)
	st, err := os.Stat(local)
	if err != nil {
		return 0, "", fmt.Errorf("本机路径不存在: %w", err)
	}
	say := func(text string) string {
		if onData != nil {
			onData(text)
		}
		return text
	}
	if st.IsDir() {
		// 目录先统计一遍，超过上限直接拒绝，避免把整个代码仓库误传上生产
		files, total, cerr := countLocalFiles(local)
		if cerr != nil {
			return 0, "", cerr
		}
		if files > pipelineTransferMaxFiles {
			return 0, "", wrapErr("[denied]", fmt.Sprintf("目录内文件数 %d 超过上限 %d，请先打包再上传", files, pipelineTransferMaxFiles))
		}
		if total > pipelineTransferMaxBytes {
			return 0, "", wrapErr("[denied]", fmt.Sprintf("目录总大小 %s 超过上限 %s，请先打包再上传", humanBytes(total), humanBytes(pipelineTransferMaxBytes)))
		}
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var files int
	var bytes int64
	lastReport := time.Now()
	report := func(done int, sent int64) {
		if onData == nil || time.Since(lastReport) < time.Second {
			return
		}
		lastReport = time.Now()
		onData(fmt.Sprintf("正在上传：已完成 %d 个文件，%s\n", done, humanBytes(sent)))
	}
	err = s.withSSHRetryCtx(tctx, alias, func(cli *ssh.Client) error {
		n, b, uerr := sshx.SFTPUploadPath(tctx, cli, local, remotePath, report)
		files, bytes = n, b
		return uerr
	})
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return 124, "", fmt.Errorf("[timeout] 上传超时（%s）", timeout)
		}
		if ctx.Err() != nil {
			return 130, "", fmt.Errorf("[cancelled] 已取消")
		}
		return 1, "", fmt.Errorf("上传失败: %w", err)
	}
	out := say(fmt.Sprintf("已上传 %d 个文件，共 %s\n本机：%s\n远端：%s\n", files, humanBytes(bytes), local, remotePath))
	return 0, out, nil
}

func (s *Service) runDownloadTask(ctx context.Context, alias, localPath, remotePath string, timeout time.Duration, trigger string, onData func(string)) (int, string, error) {
	if err := s.checkPipelineServer(ctx, alias, trigger); err != nil {
		return 0, "", err
	}
	if pathBlocked(remotePath) {
		return 0, "", wrapErr("[blocked]", "敏感路径禁止读取: "+remotePath)
	}
	local := expandHomePath(localPath)
	// 本机目标也不允许直接覆盖系统文件/凭据文件
	if pathBlocked(local) {
		return 0, "", wrapErr("[blocked]", "本机目标命中敏感路径: "+local)
	}
	if isDangerousLocalTarget(local) {
		return 0, "", wrapErr("[denied]", "本机目标不能是根目录或用户主目录: "+local)
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var files int
	var bytes int64
	lastReport := time.Now()
	report := func(done int, got int64) {
		if onData == nil || time.Since(lastReport) < time.Second {
			return
		}
		lastReport = time.Now()
		onData(fmt.Sprintf("正在下载：已完成 %d 个文件，%s\n", done, humanBytes(got)))
	}
	err := s.withSSHRetryCtx(tctx, alias, func(cli *ssh.Client) error {
		n, b, derr := sshx.SFTPDownloadPath(tctx, cli, remotePath, local, report)
		files, bytes = n, b
		return derr
	})
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return 124, "", fmt.Errorf("[timeout] 下载超时（%s）", timeout)
		}
		if ctx.Err() != nil {
			return 130, "", fmt.Errorf("[cancelled] 已取消")
		}
		return 1, "", fmt.Errorf("下载失败: %w", err)
	}
	out := fmt.Sprintf("已下载 %d 个文件，共 %s\n远端：%s\n本机：%s\n", files, humanBytes(bytes), remotePath, local)
	if onData != nil {
		onData(out)
	}
	return 0, out, nil
}

// runWaitTask 等待固定秒数，期间响应取消
func runWaitTask(ctx context.Context, secs int) (int, string, error) {
	if secs <= 0 {
		return 0, "", nil
	}
	timer := time.NewTimer(time.Duration(secs) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 130, "", fmt.Errorf("[cancelled] 已取消")
	case <-timer.C:
		return 0, fmt.Sprintf("已等待 %d 秒\n", secs), nil
	}
}

// runHTTPCheck 探测 HTTP 地址，状态码与期望一致才算成功
func runHTTPCheck(ctx context.Context, method, targetURL string, expect int, timeout time.Duration) (int, string, error) {
	if method == "" {
		method = "GET"
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(tctx, method, targetURL, nil)
	if err != nil {
		return 1, "", fmt.Errorf("检查地址无效: %w", err)
	}
	start := time.Now()
	resp, err := pipelineHTTPClient.Do(req)
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return 124, "", fmt.Errorf("[timeout] 检查超时（%s）", timeout)
		}
		if ctx.Err() != nil {
			return 130, "", fmt.Errorf("[cancelled] 已取消")
		}
		return 1, "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	// 只需要状态码，正文丢弃，避免大响应占内存
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	out := fmt.Sprintf("%s %s\n状态码：%d（期望 %d）\n耗时：%d ms\n", method, targetURL, resp.StatusCode, expect, time.Since(start).Milliseconds())
	if resp.StatusCode != expect {
		return 1, out, fmt.Errorf("状态码 %d 与期望 %d 不一致", resp.StatusCode, expect)
	}
	return 0, out, nil
}

// withSSHRetryCtx 与 withSSHRetry 一致，但连接与操作都受 context 超时约束
func (s *Service) withSSHRetryCtx(ctx context.Context, alias string, fn func(*ssh.Client) error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	cli, err := s.acquireSSH(alias)
	if err != nil {
		return err
	}
	err = fn(cli)
	if err != nil && isConnErr(err) && ctx.Err() == nil {
		s.dropOwnedSSH(alias)
		cli, err2 := s.acquireSSH(alias)
		if err2 != nil {
			return err2
		}
		return fn(cli)
	}
	return err
}

func (s *Service) runRemoteTask(ctx context.Context, alias, script, workdir string, env map[string]string, timeout time.Duration, trigger string) (int, string, error) {
	if err := s.checkPipelineServer(ctx, alias, trigger); err != nil {
		return 0, "", err
	}
	cmd := script
	if workdir != "" {
		cmd = "cd " + shellQuote(workdir) + " && " + script
	}
	if len(env) > 0 {
		var pre []string
		for k, v := range env {
			pre = append(pre, fmt.Sprintf("%s=%s", k, shellQuote(v)))
		}
		cmd = "export " + strings.Join(pre, " ") + "; " + cmd
	}
	cli, err := s.acquireSSH(alias)
	if err != nil {
		return 0, "", err
	}
	res, err := sshx.Exec(ctx, cli, cmd, timeout)
	if err != nil && isConnErr(err) {
		s.dropOwnedSSH(alias)
		cli, err2 := s.acquireSSH(alias)
		if err2 != nil {
			return 0, "", err2
		}
		res, err = sshx.Exec(ctx, cli, cmd, timeout)
	}
	out := s.redactText(context.Background(), res.Stdout+res.Stderr, alias)
	if err != nil {
		if strings.Contains(err.Error(), "[timeout]") {
			return 124, out, fmt.Errorf("[timeout] 任务超时（%s）", timeout)
		}
		return res.ExitCode, out, err
	}
	if res.ExitCode != 0 {
		return res.ExitCode, out, fmt.Errorf("远程命令失败，退出码 %d", res.ExitCode)
	}
	return 0, out, nil
}

// progressWriter 边写缓冲边按节流间隔回调当前累计输出，供控制台实时展示
type progressWriter struct {
	mu     sync.Mutex
	buf    *bytes.Buffer
	limit  int
	onData func(string)
	last   time.Time
}

// Write 写入缓冲；超过上限后丢弃新内容，每 400ms 回调一次累计文本
func (w *progressWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	remain := w.limit - w.buf.Len()
	if remain <= 0 {
		return len(p), nil
	}
	if len(p) > remain {
		_, _ = w.buf.Write(p[:remain])
		_, _ = w.buf.WriteString("\n…（输出已截断）\n")
	} else {
		_, _ = w.buf.Write(p)
	}
	if w.onData != nil && time.Since(w.last) >= 400*time.Millisecond {
		w.last = time.Now()
		w.onData(w.buf.String())
	}
	return len(p), nil
}

// flush 强制回调一次，用于任务结束前的收尾
func (w *progressWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.onData != nil && w.buf.Len() > 0 {
		w.onData(w.buf.String())
	}
}

// pipelineHTTPClient 健康检查用的客户端：跟随重定向、整体限时
var pipelineHTTPClient = &http.Client{Timeout: 60 * time.Second}

// expandHomePath 展开路径开头的 ~，本机路径填写更顺手
func expandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "~") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}

// countLocalFiles 统计目录内普通文件数与总字节，上传前做限额判断
// listLocalFiles 收集目录下全部普通文件与总大小；上传需要文件清单才能并发
func listLocalFiles(root string) ([]string, int64, error) {
	var files []string
	var total int64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		files = append(files, path)
		total += info.Size()
		return nil
	})
	return files, total, err
}

func countLocalFiles(root string) (int, int64, error) {
	files, total, err := listLocalFiles(root)
	return len(files), total, err
}

// humanBytes 把字节数格式化成可读单位
func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	v := float64(n)
	idx := -1
	for v >= 1024 && idx < len(units)-1 {
		v /= 1024
		idx++
	}
	return fmt.Sprintf("%.1f %s", v, units[idx])
}

// isDangerousLocalTarget 下载目标不允许是根目录/主目录本身，避免整目录铺开
func isDangerousLocalTarget(p string) bool {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." || clean == "/" {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(home) == clean {
		return true
	}
	return false
}
