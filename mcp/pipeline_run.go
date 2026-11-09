package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"TNexus/crypto"
	"TNexus/data"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// 运行状态
const (
	RunStatusPending   = "pending"
	RunStatusRunning   = "running"
	RunStatusWaiting   = "waiting" // 人工卡点：等人在界面点继续/拒绝
	RunStatusSuccess   = "success"
	RunStatusFailed    = "failed"
	RunStatusCancelled = "cancelled"
	RunStatusSkipped   = "skipped"
)

const (
	pipelineRunsFile    = "pipeline_runs.yaml" // 旧明文
	pipelineRunsEncFile = "pipeline_runs.enc"
	pipelineRunKeep     = 30
	pipelineOutLimit    = 64 * 1024
	// 文件任务单次上限：防止误选整个仓库/根目录把生产盘塞满
	pipelineTransferMaxFiles = 2000
	pipelineTransferMaxBytes = 512 << 20
)

// PipelineTaskRun 单个任务的运行结果
type PipelineTaskRun struct {
	Name       string `yaml:"name" json:"name"`
	Type       string `yaml:"type" json:"type"`
	Server     string `yaml:"server,omitempty" json:"server,omitempty"`
	Status     string `yaml:"status" json:"status"`
	ExitCode   int    `yaml:"exitCode" json:"exitCode"`
	Attempts   int    `yaml:"attempts" json:"attempts"`
	Output     string `yaml:"output,omitempty" json:"output,omitempty"`
	Error      string `yaml:"error,omitempty" json:"error,omitempty"`
	StartedAt  string `yaml:"startedAt,omitempty" json:"startedAt,omitempty"`
	FinishedAt string `yaml:"finishedAt,omitempty" json:"finishedAt,omitempty"`
	DurationMs int64  `yaml:"durationMs" json:"durationMs"`
}

// PipelineStageRun 阶段运行结果
type PipelineStageRun struct {
	Name       string            `yaml:"name" json:"name"`
	Status     string            `yaml:"status" json:"status"`
	Tasks      []PipelineTaskRun `yaml:"tasks" json:"tasks"`
	StartedAt  string            `yaml:"startedAt,omitempty" json:"startedAt,omitempty"`
	FinishedAt string            `yaml:"finishedAt,omitempty" json:"finishedAt,omitempty"`
}

// PipelineRun 一次流水线运行
type PipelineRun struct {
	ID           string `yaml:"id" json:"id"`
	PipelineID   string `yaml:"pipelineId" json:"pipelineId"`
	PipelineName string `yaml:"pipelineName" json:"pipelineName"`
	Status       string `yaml:"status" json:"status"`
	Trigger      string `yaml:"trigger" json:"trigger"`
	Actor        string `yaml:"actor,omitempty" json:"actor,omitempty"`
	// OverriddenVars 本次运行被临时覆盖的环境变量名。
	// 只记录键名：值可能含凭据，不写入运行历史。
	OverriddenVars []string           `yaml:"overriddenVars,omitempty" json:"overriddenVars,omitempty"`
	StartedAt      string             `yaml:"startedAt,omitempty" json:"startedAt,omitempty"`
	FinishedAt     string             `yaml:"finishedAt,omitempty" json:"finishedAt,omitempty"`
	Error          string             `yaml:"error,omitempty" json:"error,omitempty"`
	CurrentStage   string             `yaml:"currentStage,omitempty" json:"currentStage,omitempty"`
	Stages         []PipelineStageRun `yaml:"stages" json:"stages"`
}

// PipelineRunSummary 运行列表摘要（不含日志）
type PipelineRunSummary struct {
	ID           string `json:"id"`
	PipelineID   string `json:"pipelineId"`
	PipelineName string `json:"pipelineName"`
	Status       string `json:"status"`
	Trigger      string `json:"trigger"`
	Actor        string `json:"actor,omitempty"`
	// OverriddenVars 该次运行临时覆盖的变量名（不含值）
	OverriddenVars []string `json:"overriddenVars,omitempty"`
	StartedAt      string   `json:"startedAt,omitempty"`
	FinishedAt     string   `json:"finishedAt,omitempty"`
	CurrentStage   string   `json:"currentStage,omitempty"`
	Error          string   `json:"error,omitempty"`
}

type pipelineRunsFileData struct {
	Runs []PipelineRun `yaml:"runs"`
}

func (s *Service) ensurePipelineRunMaps() {
	s.pipelineRunMu.Lock()
	defer s.pipelineRunMu.Unlock()
	if s.pipelineRuns == nil {
		s.pipelineRuns = map[string]*PipelineRun{}
	}
	if s.pipelineCancels == nil {
		s.pipelineCancels = map[string]context.CancelFunc{}
	}
}

// loadPipelineRuns 从磁盘载入历史运行。凭据库锁定时读加密文件会失败，须在解锁后再调。
func (s *Service) loadPipelineRuns() {
	migrateSecureFileIfNeeded(pipelineRunsEncFile, pipelineRunsFile)
	b, err := readSecureFile(pipelineRunsEncFile, pipelineRunsFile)
	if err != nil {
		if !errors.Is(err, crypto.ErrLocked) && !crypto.IsLocked() {
			data.AppLogf("[pipeline] 读取运行记录失败: %v", err)
		}
		return
	}
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	defer s.pipelineRunMu.Unlock()
	s.pipelineRunsHydrated = true
	if len(b) == 0 {
		return
	}
	var f pipelineRunsFileData
	if yaml.Unmarshal(b, &f) != nil {
		data.AppLogf("[pipeline] 解析运行记录失败")
		return
	}
	for i := range f.Runs {
		r := f.Runs[i]
		if r.ID == "" {
			continue
		}
		if _, exists := s.pipelineRuns[r.ID]; exists {
			continue
		}
		if r.Status == RunStatusRunning || r.Status == RunStatusPending || r.Status == RunStatusWaiting {
			r.Status = RunStatusCancelled
			r.Error = "应用重启，运行已中断"
		}
		cp := r
		s.pipelineRuns[r.ID] = &cp
	}
}

// ReloadPipelineRunsAfterUnlock 解锁后把加密运行历史载回内存（启动时锁定会读不到）
func (s *Service) ReloadPipelineRunsAfterUnlock() {
	if s == nil || crypto.IsLocked() {
		return
	}
	s.pipelineRunMu.Lock()
	done := s.pipelineRunsHydrated
	s.pipelineRunMu.Unlock()
	if done {
		return
	}
	s.loadPipelineRuns()
}

// hydratePipelineRunsIfNeeded 列表/详情前惰性补载（防解锁钩子遗漏）
func (s *Service) hydratePipelineRunsIfNeeded() {
	if s == nil || crypto.IsLocked() {
		return
	}
	s.pipelineRunMu.Lock()
	done := s.pipelineRunsHydrated
	s.pipelineRunMu.Unlock()
	if done {
		return
	}
	s.loadPipelineRuns()
}

func (s *Service) persistPipelineRunsLocked() {
	list := make([]PipelineRun, 0, len(s.pipelineRuns))
	for _, r := range s.pipelineRuns {
		list = append(list, *r)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].StartedAt > list[j].StartedAt })
	if len(list) > pipelineRunKeep {
		for _, r := range list[pipelineRunKeep:] {
			delete(s.pipelineRuns, r.ID)
		}
		list = list[:pipelineRunKeep]
	}
	if len(list) == 0 {
		return
	}
	b, err := yaml.Marshal(pipelineRunsFileData{Runs: list})
	if err != nil {
		return
	}
	if err := writeSecureFile(pipelineRunsEncFile, pipelineRunsFile, b); err != nil {
		data.AppLogf("[pipeline] 写入运行记录失败: %v", err)
	}
}

func cloneRun(r *PipelineRun) PipelineRun {
	out := *r
	out.Stages = make([]PipelineStageRun, len(r.Stages))
	for i, st := range r.Stages {
		out.Stages[i] = st
		out.Stages[i].Tasks = make([]PipelineTaskRun, len(st.Tasks))
		copy(out.Stages[i].Tasks, st.Tasks)
	}
	return out
}

func runSummary(r *PipelineRun) PipelineRunSummary {
	return PipelineRunSummary{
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

// StartPipelineRun 异步启动一次运行，立即返回运行快照
func (s *Service) StartPipelineRun(ctx context.Context, p Pipeline, actor, trigger string) (PipelineRun, error) {
	return s.StartPipelineRunWithVars(ctx, p, actor, trigger, nil)
}

// StartPipelineRunWithVars 用本次运行的临时变量覆盖启动运行。
// overrides 只覆盖定义里已存在的变量，不写回流水线定义；值可能含凭据，不落运行历史。
func (s *Service) StartPipelineRunWithVars(ctx context.Context, p Pipeline, actor, trigger string, overrides map[string]string) (PipelineRun, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	p, err := normalizePipeline(&p)
	if err != nil {
		return PipelineRun{}, err
	}
	// 运行期会改 Variables（outputVar / 卡点回写），必须与落盘定义断开
	if p.Variables != nil {
		vars := make(map[string]string, len(p.Variables))
		for k, v := range p.Variables {
			vars[k] = v
		}
		p.Variables = vars
	}
	overridden, err := applyRunOverrides(&p, overrides)
	if err != nil {
		return PipelineRun{}, err
	}
	if !p.Enabled {
		return PipelineRun{}, wrapErr("[denied]", "流水线已停用，请先启用")
	}
	// 运行前静态预检：服务器/S3/本机路径/凭据占位符有问题就直接拒绝，
	// 避免启动后跑到一半才失败，留下「半执行」的运行记录
	if pf := s.preflightPipeline(ctx, p, false); !pf.OK {
		return PipelineRun{}, wrapErr("[denied]", preflightBlockReason(pf))
	}
	// AI 运行必须由人显式开启；默认只允许人在界面里点「运行」
	if trigger == "mcp" && !p.AllowAIRun {
		return PipelineRun{}, wrapErr("[denied]", "该流水线未开启「允许 AI 运行」，请人在界面运行或先在流水线配置里开启")
	}
	run := &PipelineRun{
		ID:             "run-" + uuid.NewString(),
		PipelineID:     p.ID,
		PipelineName:   p.Name,
		Status:         RunStatusRunning,
		Trigger:        trigger,
		Actor:          actor,
		OverriddenVars: overridden,
		StartedAt:      time.Now().Format(time.RFC3339),
		Stages:         make([]PipelineStageRun, 0, len(p.Stages)),
	}
	for _, st := range p.Stages {
		sr := PipelineStageRun{Name: st.Name, Status: RunStatusPending, Tasks: make([]PipelineTaskRun, 0, len(st.Tasks))}
		for _, t := range st.Tasks {
			sr.Tasks = append(sr.Tasks, PipelineTaskRun{
				Name:   t.Name,
				Type:   t.Type,
				Server: t.Server,
				Status: RunStatusPending,
			})
		}
		run.Stages = append(run.Stages, sr)
	}
	s.ensurePipelineRunMaps()
	// 保留调用方 Token 等上下文值，同时让运行脱离单次 MCP 调用生命周期
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.pipelineRunMu.Lock()
	// 同一条流水线不允许并发堆叠：不管人是点运行、AI 还是定时触发，
	// 重复执行破坏性任务的代价远高于等待
	for _, r := range s.pipelineRuns {
		if r.PipelineID == p.ID && (r.Status == RunStatusRunning || r.Status == RunStatusPending || r.Status == RunStatusWaiting) {
			s.pipelineRunMu.Unlock()
			cancel()
			return PipelineRun{}, wrapErr("[denied]", "该流水线已有运行中的实例，请等结束或先 cancel_pipeline_run")
		}
	}
	// 全局并发上限：防止多条流水线同时打满本机与远端
	if maxConc := s.GetSettings().PipelineMaxConcurrent; maxConc > 0 {
		active := 0
		for _, r := range s.pipelineRuns {
			if r.Status == RunStatusRunning || r.Status == RunStatusPending || r.Status == RunStatusWaiting {
				active++
			}
		}
		if active >= maxConc {
			s.pipelineRunMu.Unlock()
			cancel()
			return PipelineRun{}, wrapErr("[denied]", fmt.Sprintf("同时运行的流水线已达上限 %d，请等结束或先 cancel_pipeline_run", maxConc))
		}
	}
	s.pipelineRuns[run.ID] = run
	s.pipelineCancels[run.ID] = cancel
	// 服务正在停止时不再接受新运行，避免留下永远 pending 的记录
	if !s.beginBackground() {
		delete(s.pipelineRuns, run.ID)
		delete(s.pipelineCancels, run.ID)
		s.persistPipelineRunsLocked()
		s.pipelineRunMu.Unlock()
		cancel()
		return PipelineRun{}, wrapErr("[cancelled]", "服务正在停止，已取消本次运行")
	}
	snap := cloneRun(run)
	s.persistPipelineRunsLocked()
	s.pipelineRunMu.Unlock()
	s.emitPipelineRun(snap)
	go func() {
		defer s.endBackground()
		defer func() {
			if r := recover(); r != nil {
				data.LogPanic("pipeline:"+run.ID, r)
				s.finishRun(run.ID, RunStatusFailed, "流水线执行异常，已记录崩溃日志")
			}
		}()
		s.executePipeline(runCtx, run.ID, &p, trigger)
	}()
	return snap, nil
}

// applyRunOverrides 把本次运行的临时值叠加到流水线变量上，返回被覆盖的变量名（排序后）。
// 只允许覆盖已定义的变量：拼错的名字等于静默不生效，宁可报错。
func applyRunOverrides(p *Pipeline, overrides map[string]string) ([]string, error) {
	if len(overrides) == 0 {
		return nil, nil
	}
	if len(p.Variables) == 0 {
		return nil, wrapErr("[denied]", "该流水线没有环境变量，无法传入运行参数")
	}
	keys := make([]string, 0, len(overrides))
	for k, v := range overrides {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if _, ok := p.Variables[key]; !ok {
			return nil, wrapErr("[denied]", "本次运行的变量 "+key+" 未在流水线中定义")
		}
		if invalidVaultPlaceholder(v) {
			return nil, wrapErr("[denied]", "变量 "+key+" 含非法凭据占位符，格式应为 {{vault:id}} 或 {{vault:id.field}}")
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, nil
	}
	sort.Strings(keys)
	// 深拷贝，避免临时值污染调用方持有的流水线定义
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

// updateRun 修改运行快照并广播
func (s *Service) updateRun(runID string, fn func(*PipelineRun)) {
	s.pipelineRunMu.Lock()
	r := s.pipelineRuns[runID]
	if r == nil {
		s.pipelineRunMu.Unlock()
		return
	}
	before := runStateKey(*r)
	fn(r)
	after := runStateKey(*r)
	snap := cloneRun(r)
	// 只有状态变化才落盘：上传进度这类纯输出增量每秒会来好几次，
	// 每次都重写整份运行历史既费磁盘又拖慢上传；异常退出丢几行进度无影响
	if before != after {
		s.persistPipelineRunsLocked()
	}
	s.pipelineRunMu.Unlock()
	// 输出增量（每 400ms/任务）不改变状态时不广播：
	// 事件只承载摘要，避免主线程被大段 JSON 的 evaluateJavaScript 淹没
	if before != after {
		s.emitPipelineRun(snap)
	}
}

func (s *Service) finishRun(runID, status, errMsg string) {
	s.pipelineRunMu.Lock()
	r := s.pipelineRuns[runID]
	if r == nil {
		s.pipelineRunMu.Unlock()
		return
	}
	r.Status = status
	r.Error = errMsg
	r.CurrentStage = ""
	r.FinishedAt = time.Now().Format(time.RFC3339)
	// 失败/取消后没轮到的阶段与任务必须收敛成 skipped，
	// 否则会一直停在 pending，界面会持续显示「正在执行」
	markUnfinishedSkipped(r, errMsg)
	if cancel := s.pipelineCancels[runID]; cancel != nil {
		cancel()
		delete(s.pipelineCancels, runID)
	}
	snap := cloneRun(r)
	s.persistPipelineRunsLocked()
	s.pipelineRunMu.Unlock()
	s.emitPipelineRun(snap)
	if status == RunStatusFailed || status == RunStatusCancelled {
		s.notifyPipelineFailure(snap)
	}
}

// notifyPipelineFailure 流水线失败/取消时发通知（同一运行只发一次）。
func (s *Service) notifyPipelineFailure(run PipelineRun) {
	if !s.GetSettings().NotifyPipelineFail {
		return
	}
	level := NotifyLevelError
	title := "流水线失败：" + run.PipelineName
	if run.Status == RunStatusCancelled {
		level = NotifyLevelWarn
		title = "流水线已取消：" + run.PipelineName
	}
	s.notify(level, NotifyKindPipeline, title, run.Error, run.ID, 0, "")
}

// markUnfinishedSkipped 把仍处于 pending/running 的阶段与任务收敛为 skipped。
// 运行结束（失败/取消）时调用，避免界面把永远不会执行的任务当成「正在执行」。
func markUnfinishedSkipped(r *PipelineRun, reason string) {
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

// emitPipelineRun 广播运行状态变化。
// 只发摘要：完整快照含每个任务最多 64 KiB 输出，直接塞进事件会让 WebView
// 主线程忙于执行大段 JS，状态反而延迟；需要日志时前端再调 GetPipelineRun。
func (s *Service) emitPipelineRun(run PipelineRun) {
	if s.emit == nil {
		return
	}
	s.emit("pipeline:run", summarizePipelineRun(run))
}

// PipelineLogEvent 任务输出的增量推送。Text 默认是新增的尾部片段；
// Replace=true 表示内容被整体替换（如上传进度行），前端应直接覆盖。
type PipelineLogEvent struct {
	RunID   string `json:"runId"`
	Stage   int    `json:"stage"`
	Task    int    `json:"task"`
	Text    string `json:"text"`
	Replace bool   `json:"replace,omitempty"`
}

// pipelineLogDelta 计算从 prev 到 cur 的增量：
// 若是前缀扩展（正常追加日志）只发新增部分，否则视为整段替换。
func pipelineLogDelta(prev, cur string) (string, bool) {
	if cur == "" || cur == prev {
		return "", false
	}
	if strings.HasPrefix(cur, prev) {
		return cur[len(prev):], false
	}
	return cur, true
}

// emitPipelineLog 把任务输出增量推给界面，避免靠 800ms 轮询才看得到日志。
func (s *Service) emitPipelineLog(runID string, stage, task int, prev, cur string) {
	if s.emit == nil {
		return
	}
	delta, replace := pipelineLogDelta(prev, cur)
	if delta == "" {
		return
	}
	s.emit("pipeline:log", PipelineLogEvent{RunID: runID, Stage: stage, Task: task, Text: delta, Replace: replace})
}

func summarizePipelineRun(run PipelineRun) PipelineRunSummary {
	return PipelineRunSummary{
		ID:             run.ID,
		PipelineID:     run.PipelineID,
		PipelineName:   run.PipelineName,
		Status:         run.Status,
		Trigger:        run.Trigger,
		Actor:          run.Actor,
		OverriddenVars: run.OverriddenVars,
		StartedAt:      run.StartedAt,
		FinishedAt:     run.FinishedAt,
		CurrentStage:   run.CurrentStage,
		Error:          run.Error,
	}
}

// runStateKey 影响界面状态展示的字段指纹：输出内容不计入
func runStateKey(r PipelineRun) string {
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

// GetPipelineRun 取一次运行的完整快照（含日志）
func (s *Service) GetPipelineRun(runID string) (PipelineRun, error) {
	runID = strings.TrimSpace(runID)
	s.hydratePipelineRunsIfNeeded()
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	defer s.pipelineRunMu.Unlock()
	r := s.pipelineRuns[runID]
	if r == nil {
		return PipelineRun{}, wrapErr("[notfound]", "运行记录不存在: "+runID)
	}
	return cloneRun(r), nil
}

// ListPipelineRuns 列出运行摘要；pipelineID 为空则全部
func (s *Service) ListPipelineRuns(pipelineID string, limit int) []PipelineRunSummary {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	s.hydratePipelineRunsIfNeeded()
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	defer s.pipelineRunMu.Unlock()
	rows := make([]PipelineRunSummary, 0, len(s.pipelineRuns))
	for _, r := range s.pipelineRuns {
		if pipelineID != "" && r.PipelineID != pipelineID {
			continue
		}
		rows = append(rows, runSummary(r))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].StartedAt > rows[j].StartedAt })
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

// cancelAllPipelineRuns 停机/锁定凭据库时中止所有在跑的流水线
func (s *Service) cancelAllPipelineRuns() {
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.pipelineCancels))
	for _, cancel := range s.pipelineCancels {
		cancels = append(cancels, cancel)
	}
	s.pipelineCancels = map[string]context.CancelFunc{}
	s.pipelineRunMu.Unlock()
	for _, cancel := range cancels {
		if cancel != nil {
			cancel()
		}
	}
}

// CancelPipelineRun 取消一次运行
func (s *Service) CancelPipelineRun(runID string) error {
	runID = strings.TrimSpace(runID)
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	r := s.pipelineRuns[runID]
	cancel := s.pipelineCancels[runID]
	s.pipelineRunMu.Unlock()
	if r == nil {
		return wrapErr("[notfound]", "运行记录不存在: "+runID)
	}
	if r.Status != RunStatusRunning && r.Status != RunStatusPending && r.Status != RunStatusWaiting {
		return wrapErr("[denied]", "该运行已结束，无需取消")
	}
	// 卡点等待中：先拒绝卡点，再取消上下文，避免 goroutine 挂死
	_ = s.ResolvePipelineGate(runID, false, "运行已取消", nil)
	if cancel != nil {
		cancel()
	}
	return nil
}
