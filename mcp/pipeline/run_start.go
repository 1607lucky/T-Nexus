package pipeline

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"TNexus/mcp/storekit"
)

var vaultPlaceholderRe = regexp.MustCompile(`\{\{vault:([A-Za-z0-9_-]+)(?:\.([A-Za-z0-9_]+))?\}\}`)

// InvalidVaultPlaceholder 形如 {{vault:...}} 但 id/field 不符合规范时返回 true
func InvalidVaultPlaceholder(text string) bool {
	if !strings.Contains(text, "{{vault:") {
		return false
	}
	return strings.Contains(vaultPlaceholderRe.ReplaceAllString(text, ""), "{{vault:")
}

// ApplyRunOverrides 把本次运行的临时值叠加到流水线变量上，返回被覆盖的变量名（排序后）。
// 只允许覆盖已定义的变量：拼错的名字等于静默不生效，宁可报错。
func ApplyRunOverrides(p *Pipeline, overrides map[string]string) ([]string, error) {
	if len(overrides) == 0 {
		return nil, nil
	}
	if len(p.Variables) == 0 {
		return nil, storekit.WrapErr("[denied]", "该流水线没有环境变量，无法传入运行参数")
	}
	keys := make([]string, 0, len(overrides))
	for k, v := range overrides {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if _, ok := p.Variables[key]; !ok {
			return nil, storekit.WrapErr("[denied]", "本次运行的变量 "+key+" 未在流水线中定义")
		}
		if InvalidVaultPlaceholder(v) {
			return nil, storekit.WrapErr("[denied]", "变量 "+key+" 含非法凭据占位符，格式应为 {{vault:id}} 或 {{vault:id.field}}")
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, nil
	}
	sort.Strings(keys)
	vars := make(map[string]string, len(p.Variables))
	for k, v := range p.Variables {
		vars[k] = v
	}
	for _, key := range keys {
		vars[key] = strings.TrimSpace(overrides[key])
	}
	p.Variables = vars
	return keys, nil
}

// BuildRunSkeleton 按流水线定义生成运行中骨架（状态 running，阶段/任务 pending）
func BuildRunSkeleton(p Pipeline, runID, actor, trigger string, overridden []string) *Run {
	run := &Run{
		ID:             runID,
		PipelineID:     p.ID,
		PipelineName:   p.Name,
		Status:         RunStatusRunning,
		Trigger:        trigger,
		Actor:          actor,
		OverriddenVars: overridden,
		StartedAt:      time.Now().Format(time.RFC3339),
		Stages:         make([]StageRun, 0, len(p.Stages)),
	}
	for _, st := range p.Stages {
		sr := StageRun{Name: st.Name, Status: RunStatusPending, Tasks: make([]TaskRun, 0, len(st.Tasks))}
		for _, t := range st.Tasks {
			sr.Tasks = append(sr.Tasks, TaskRun{
				Name:   t.Name,
				Type:   t.Type,
				Server: t.Server,
				Status: RunStatusPending,
			})
		}
		run.Stages = append(run.Stages, sr)
	}
	return run
}

// CloneVariables 深拷贝变量表，避免运行期改动污染定义
func CloneVariables(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
