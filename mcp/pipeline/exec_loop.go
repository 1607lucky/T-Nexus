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
	if host == nil {
		return
	}
	if len(stages) == 0 {
		host.Finish(RunStatusSuccess, "")
		return
	}
	anyFailed := false
	firstErr := ""
	for si := range stages {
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
