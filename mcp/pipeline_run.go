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
	"TNexus/mcp/pipeline"
	"TNexus/mcp/storekit"

	"github.com/google/uuid"
)

const (
	pipelineTransferMaxFiles = storekit.TransferMaxFiles
	pipelineTransferMaxBytes = storekit.TransferMaxBytes
)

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
	runs, err := pipeline.LoadRunsFromDisk()
	if err != nil {
		if !errors.Is(err, crypto.ErrLocked) && !crypto.IsLocked() {
			// LoadRunsFromDisk 已打日志
		}
		return
	}
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	defer s.pipelineRunMu.Unlock()
	s.pipelineRunsHydrated = true
	for i := range runs {
		r := runs[i]
		if _, exists := s.pipelineRuns[r.ID]; exists {
			continue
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
	if err := pipeline.PersistRuns(s.pipelineRuns, pipelineRunKeep); err != nil {
		data.AppLogf("[pipeline] 写入运行记录失败: %v", err)
	}
}

// StartPipelineRun 异步启动一次运行，立即返回运行快照
func (s *Service) StartPipelineRun(ctx context.Context, p Pipeline, actor, trigger string) (PipelineRun, error) {
	return s.StartPipelineRunWithVars(ctx, p, actor, trigger, nil)
}

// StartPipelineRunWithVars 用本次运行的临时变量覆盖启动运行。
// overrides 只覆盖定义里已存在的变量，不写回流水线定义；值可能含凭据，不落运行历史。
func (s *Service) StartPipelineRunWithVars(ctx context.Context, p Pipeline, actor, trigger string, overrides map[string]string) (PipelineRun, error) {
	return s.StartPipelineRunFromStage(ctx, p, actor, trigger, overrides, 0)
}

// ResumePipelineRun 从上次失败/取消运行的第一个失败阶段续跑。
func (s *Service) ResumePipelineRun(ctx context.Context, runID, actor string) (PipelineRun, error) {
	prev, err := s.GetPipelineRun(strings.TrimSpace(runID))
	if err != nil {
		return PipelineRun{}, err
	}
	if prev.Status != RunStatusFailed && prev.Status != RunStatusCancelled {
		return PipelineRun{}, wrapErr("[denied]", "仅支持从失败或已取消的运行记录续跑")
	}
	p, err := s.PipelineByID(prev.PipelineID)
	if err != nil {
		return PipelineRun{}, err
	}
	startStage := 0
	for i, st := range prev.Stages {
		if st.Status == RunStatusFailed || st.Status == RunStatusCancelled || st.Status == RunStatusPending {
			startStage = i
			break
		}
	}
	if startStage >= len(p.Stages) {
		startStage = 0
	}
	return s.StartPipelineRunFromStage(ctx, p, actor, "resume", nil, startStage)
}

// StartPipelineRunFromStage 从指定阶段下标启动运行（早于 startStage 的阶段自动标记 skipped）。
func (s *Service) StartPipelineRunFromStage(ctx context.Context, p Pipeline, actor, trigger string, overrides map[string]string, startStage int) (PipelineRun, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	p, err := normalizePipeline(&p)
	if err != nil {
		return PipelineRun{}, err
	}
	// 运行期会改 Variables（outputVar / 卡点回写），必须与落盘定义断开
	p.Variables = pipeline.CloneVariables(p.Variables)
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
	if startStage < 0 || startStage >= len(p.Stages) {
		startStage = 0
	}
	run := pipeline.BuildRunSkeleton(p, "run-"+uuid.NewString(), actor, trigger, overridden)
	if startStage > 0 {
		now := time.Now().Format(time.RFC3339)
		for i := 0; i < startStage && i < len(run.Stages); i++ {
			run.Stages[i].Status = RunStatusSkipped
			run.Stages[i].FinishedAt = now
			for j := range run.Stages[i].Tasks {
				run.Stages[i].Tasks[j].Status = RunStatusSkipped
				run.Stages[i].Tasks[j].FinishedAt = now
				run.Stages[i].Tasks[j].Output = "续跑跳过（沿用上次已通过阶段）"
			}
		}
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
		s.executePipelineFrom(runCtx, run.ID, &p, trigger, startStage)
	}()
	return snap, nil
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

// emitPipelineRun 广播运行状态变化。
// 只发摘要：完整快照含每个任务最多 64 KiB 输出，直接塞进事件会让 WebView
// 主线程忙于执行大段 JS，状态反而延迟；需要日志时前端再调 GetPipelineRun。
func (s *Service) emitPipelineRun(run PipelineRun) {
	if s.emit == nil {
		return
	}
	s.emit("pipeline:run", summarizePipelineRun(run))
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
