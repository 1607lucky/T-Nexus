package pipeline

import (
	"strings"
	"time"
)

// CloneRun 深拷贝运行快照（阶段与任务切片独立）
func CloneRun(r *Run) Run {
	out := *r
	out.Stages = make([]StageRun, len(r.Stages))
	for i, st := range r.Stages {
		out.Stages[i] = st
		out.Stages[i].Tasks = make([]TaskRun, len(st.Tasks))
		copy(out.Stages[i].Tasks, st.Tasks)
	}
	return out
}

// SummarizeRun 运行列表/事件用的摘要（不含日志）
func SummarizeRun(r Run) RunSummary {
	return RunSummary{
		ID:             r.ID,
		PipelineID:     r.PipelineID,
		PipelineName:   r.PipelineName,
		Status:         r.Status,
		Trigger:        r.Trigger,
		Actor:          r.Actor,
		OverriddenVars: r.OverriddenVars,
		StartedAt:      r.StartedAt,
		FinishedAt:     r.FinishedAt,
		CurrentStage:   r.CurrentStage,
		Error:          r.Error,
	}
}

// MarkUnfinishedSkipped 把仍处于 pending/running 的阶段与任务收敛为 skipped。
// 运行结束（失败/取消）时调用，避免界面把永远不会执行的任务当成「正在执行」。
func MarkUnfinishedSkipped(r *Run, reason string) {
	if r == nil {
		return
	}
	note := strings.TrimSpace(reason)
	if note == "" {
		note = "运行已结束，任务未执行"
	}
	now := time.Now().Format(time.RFC3339)
	for i := range r.Stages {
		st := &r.Stages[i]
		for j := range st.Tasks {
			tr := &st.Tasks[j]
			if tr.Status != RunStatusPending && tr.Status != RunStatusRunning {
				continue
			}
			tr.Status = RunStatusSkipped
			if tr.Error == "" {
				tr.Error = note
			}
			if tr.FinishedAt == "" {
				tr.FinishedAt = now
			}
		}
		if st.Status == RunStatusPending || st.Status == RunStatusRunning {
			st.Status = RunStatusSkipped
			if st.FinishedAt == "" {
				st.FinishedAt = now
			}
		}
	}
}

// LogEvent 任务输出的增量推送。Text 默认是新增的尾部片段；
// Replace=true 表示内容被整体替换（如上传进度行），前端应直接覆盖。
type LogEvent struct {
	RunID   string `json:"runId"`
	Stage   int    `json:"stage"`
	Task    int    `json:"task"`
	Text    string `json:"text"`
	Replace bool   `json:"replace,omitempty"`
}

// LogDelta 计算从 prev 到 cur 的增量：
// 若是前缀扩展（正常追加日志）只发新增部分，否则视为整段替换。
func LogDelta(prev, cur string) (string, bool) {
	if cur == "" || cur == prev {
		return "", false
	}
	if strings.HasPrefix(cur, prev) {
		return cur[len(prev):], false
	}
	return cur, true
}

// StateKey 影响界面状态展示的字段指纹：输出内容不计入
func StateKey(r Run) string {
	var b strings.Builder
	b.WriteString(r.Status)
	b.WriteByte('|')
	b.WriteString(r.CurrentStage)
	b.WriteByte('|')
	b.WriteString(r.Error)
	b.WriteByte('|')
	b.WriteString(r.FinishedAt)
	for i := range r.Stages {
		b.WriteByte('|')
		b.WriteString(r.Stages[i].Status)
		for j := range r.Stages[i].Tasks {
			b.WriteByte(',')
			b.WriteString(r.Stages[i].Tasks[j].Status)
		}
	}
	return b.String()
}

// SkipStageTasksFrom 把某阶段 from 之后仍 pending 的任务标为 skipped
func SkipStageTasksFrom(r *Run, si, from int, reason, finishedAt string) {
	if r == nil || si < 0 || si >= len(r.Stages) {
		return
	}
	for ti := from + 1; ti < len(r.Stages[si].Tasks); ti++ {
		tr := &r.Stages[si].Tasks[ti]
		if tr.Status != RunStatusPending {
			continue
		}
		tr.Status = RunStatusSkipped
		tr.Error = reason
		tr.FinishedAt = finishedAt
	}
}

// FormatApproveOutput 人工卡点成功后的输出文案
func FormatApproveOutput(why string, gateVars map[string]string) string {
	out := "人工已确认继续"
	if strings.TrimSpace(why) != "" {
		out += "：" + strings.TrimSpace(why)
	}
	if len(gateVars) > 0 {
		parts := make([]string, 0, len(gateVars))
		for k, v := range gateVars {
			parts = append(parts, k+"="+v)
		}
		out += "；变量 " + strings.Join(parts, ", ")
	}
	return out
}

// CaptureOutputVar 命令任务成功后把末行写入变量；返回 "key=value" 或空
func CaptureOutputVar(p *Pipeline, taskType, outputVar, finalOut string) string {
	if p == nil {
		return ""
	}
	ov := strings.TrimSpace(outputVar)
	if ov == "" || !IsCommandTask(NormalizeTaskType(taskType)) {
		return ""
	}
	line := LastNonEmptyOutputLine(finalOut)
	if line == "" {
		return ""
	}
	if p.Variables == nil {
		p.Variables = map[string]string{}
	}
	p.Variables[ov] = line
	return ov + "=" + line
}
