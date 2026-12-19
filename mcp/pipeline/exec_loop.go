package pipeline

import (
	"context"
	"fmt"
)

// StageLoopHost 阶段串行编排回调（由 mcp.Service 实现）
type StageLoopHost interface {
	OnStageStart(si int, name string)
	OnStageEnd(si int, failed bool)
	Finish(status, errMsg string)
	RunOneStage(si int, stage Stage) (failed bool)
}

// ExecuteStages 按阶段串行执行：失败且未 ignoreFailure 则中止。
func ExecuteStages(ctx context.Context, stages []Stage, host StageLoopHost) {
	ExecuteStagesFrom(ctx, stages, 0, host)
}

// ExecuteStagesFrom 从 startStage 开始按阶段串行执行（用于失败续跑）。
func ExecuteStagesFrom(ctx context.Context, stages []Stage, startStage int, host StageLoopHost) {
	if host == nil {
		return
	}
	if startStage < 0 {
		startStage = 0
	}
	if len(stages) == 0 || startStage >= len(stages) {
		host.Finish(RunStatusSuccess, "")
		return
	}
	anyFailed := false
	firstErr := ""
	for si := startStage; si < len(stages); si++ {
		if ctx.Err() != nil {
			host.Finish(RunStatusCancelled, "已取消")
			return
		}
		stage := stages[si]
		host.OnStageStart(si, stage.Name)
		stageFailed := host.RunOneStage(si, stage)
		host.OnStageEnd(si, stageFailed)
		if stageFailed {
			if !anyFailed {
				anyFailed = true
				firstErr = fmt.Sprintf("阶段「%s」执行失败", stage.Name)
			}
			if !stage.IgnoreFailure {
				host.Finish(RunStatusFailed, firstErr)
				return
			}
		}
	}
	if anyFailed {
		host.Finish(RunStatusFailed, firstErr)
		return
	}
	host.Finish(RunStatusSuccess, "")
}
