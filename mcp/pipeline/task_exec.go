package pipeline

import (
	"strings"
	"time"

	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
)

// MergeTaskEnv 合并流水线变量与任务环境（任务优先）
func MergeTaskEnv(pipelineVars, taskEnv map[string]string) map[string]string {
	env := make(map[string]string, len(pipelineVars)+len(taskEnv))
	for k, v := range pipelineVars {
		env[k] = v
	}
	for k, v := range taskEnv {
		env[k] = v
	}
	return env
}

// AppendUniquePlains 把 used 中尚未出现的明文追加到 plains
func AppendUniquePlains(plains *[]string, used []string) {
	if plains == nil {
		return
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
}

// CheckExpandedCommand 变量展开后的命令黑名单
func CheckExpandedCommand(script string) error {
	if hit, why := policy.LethalBlocked(script); hit {
		return storekit.WrapErr("[blocked]", "变量展开后"+why)
	}
	if hit, why := policy.CommandBlocked(script); hit {
		return storekit.WrapErr("[blocked]", "变量展开后"+why)
	}
	return nil
}

// CheckExpandedPaths 上传/下载/S3 下载展开后的敏感路径
func CheckExpandedPaths(taskType, localPath, remotePath string) error {
	switch taskType {
	case TaskUpload, TaskDownload:
		if policy.PathBlocked(remotePath) {
			return storekit.WrapErr("[blocked]", "变量展开后命中敏感路径: "+remotePath)
		}
	case TaskS3Download:
		if policy.PathBlocked(localPath) {
			return storekit.WrapErr("[blocked]", "变量展开后本机路径命中敏感路径: "+localPath)
		}
	}
	return nil
}

// ForceRedactPlains 用凭据明文强制脱敏
func ForceRedactPlains(text string, plains []string) string {
	out := text
	for _, p := range plains {
		if p == "" {
			continue
		}
		out = strings.ReplaceAll(out, p, "[REDACTED:vault]")
	}
	return out
}

// GuardErr 错误文案脱敏；无变化则返回原 error
func GuardErr(err error, plains []string) error {
	if err == nil || len(plains) == 0 {
		return err
	}
	msg := ForceRedactPlains(err.Error(), plains)
	if msg == err.Error() {
		return err
	}
	return storekit.WrapErr("", msg) // WrapErr with empty prefix → just msg; better use fmt
}

// ApplyGateVars 把卡点回写变量合并进流水线运行变量
func ApplyGateVars(p *Pipeline, vars map[string]string) {
	if p == nil || len(vars) == 0 {
		return
	}
	if p.Variables == nil {
		p.Variables = map[string]string{}
	}
	for k, v := range vars {
		p.Variables[k] = v
	}
}

// WriteApproveTaskResult 回写人工卡点任务结果；返回是否成功
func WriteApproveTaskResult(tr *TaskRun, ok bool, why string, gateVars map[string]string, gerr error, start, now time.Time) bool {
	if tr == nil {
		return false
	}
	tr.DurationMs = now.Sub(start).Milliseconds()
	tr.FinishedAt = now.Format(time.RFC3339)
	if gerr != nil {
		tr.Status = RunStatusFailed
		tr.Error = gerr.Error()
		tr.ExitCode = 1
		return false
	}
	if !ok {
		tr.Status = RunStatusFailed
		tr.Error = why
		tr.ExitCode = 1
		tr.Output = why
		return false
	}
	tr.Status = RunStatusSuccess
	tr.ExitCode = 0
	tr.Output = FormatApproveOutput(why, gateVars)
	return true
}

// WriteCommandTaskResult 回写普通任务结果
func WriteCommandTaskResult(tr *TaskRun, code int, out string, err error, continueOnFail bool, captured string, start, now time.Time) {
	if tr == nil {
		return
	}
	tr.Output = out
	tr.ExitCode = code
	tr.DurationMs = now.Sub(start).Milliseconds()
	tr.FinishedAt = now.Format(time.RFC3339)
	if err != nil {
		tr.Status = RunStatusFailed
		tr.Error = err.Error()
		if continueOnFail {
			tr.Error += "（已忽略失败，继续后续阶段）"
		}
		return
	}
	tr.Status = RunStatusSuccess
	if captured != "" {
		tr.Output = strings.TrimSpace(tr.Output + "\n[已写入变量 " + captured + "]")
	}
}
