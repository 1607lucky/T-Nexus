package pipeline

import (
	"context"
	"sync"
)

// TaskExec 执行单个任务；返回是否成功
type TaskExec func(ti int, t Task) bool

// SkipRemaining 跳过本阶段剩余任务
type SkipRemaining func(from int, reason string)

// RunStage 执行一个阶段；serial 时按序，否则并行
func RunStage(ctx context.Context, stage Stage, exec TaskExec, skip SkipRemaining) (failed bool) {
	if NormalizeStageMode(stage.Mode) == StageModeSerial {
		return RunStageSerial(ctx, stage, exec, skip)
	}
	return RunStageParallel(ctx, stage, exec)
}

// RunStageParallel 同阶段任务并发；MaxParallel > 0 时限流
func RunStageParallel(ctx context.Context, stage Stage, exec TaskExec) bool {
	var sem chan struct{}
	if limit := ClampStageParallel(stage.MaxParallel); limit > 0 {
		sem = make(chan struct{}, limit)
	}
	var wg sync.WaitGroup
	var failMu sync.Mutex
	stageFailed := false
	for ti := range stage.Tasks {
		task := stage.Tasks[ti]
		wg.Add(1)
		go func(ti int, t Task) {
			defer wg.Done()
			if sem != nil {
				sem <- struct{}{}
				defer func() { <-sem }()
			}
			if ctx.Err() != nil {
				return
			}
			if !exec(ti, t) && !t.ContinueOnFail {
				failMu.Lock()
				stageFailed = true
				failMu.Unlock()
			}
		}(ti, task)
	}
	wg.Wait()
	return stageFailed
}

// RunStageSerial 按序执行；失败且未 continueOnFail 时跳过剩余
func RunStageSerial(ctx context.Context, stage Stage, exec TaskExec, skip SkipRemaining) bool {
	for ti := range stage.Tasks {
		if ctx.Err() != nil {
			return false
		}
		t := stage.Tasks[ti]
		if exec(ti, t) || t.ContinueOnFail {
			continue
		}
		if skip != nil {
			skip(ti, "前面的任务失败，本阶段剩余任务未执行")
		}
		return true
	}
	return false
}
