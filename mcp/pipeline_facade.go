package mcp

import "TNexus/mcp/pipeline"

// 对外仍用历史名称，避免 app / Wails / 测试大面积改名。
type (
	PipelineFieldDiff       = pipeline.PipelineFieldDiff
	PipelineMark            = pipeline.PipelineMark
	PipelineApprovalPreview = pipeline.PipelineApprovalPreview
	Pipeline                = pipeline.Pipeline
	PipelineStage           = pipeline.Stage
	PipelineTask            = pipeline.Task
	PipelineSchedule        = pipeline.Schedule
	CronExpr                = pipeline.CronExpr
	SchedulePreview         = pipeline.SchedulePreview
	PipelineTaskRun         = pipeline.TaskRun
	PipelineStageRun        = pipeline.StageRun
	PipelineRun             = pipeline.Run
	PipelineRunSummary      = pipeline.RunSummary
	PipelineGateVar         = pipeline.GateVar
	PipelineGateInfo        = pipeline.GateInfo
	pipelineGateWait        = pipeline.GateWait
	gateDecision            = pipeline.GateDecision
	pipelineGuardEntry      = pipeline.GuardEntry
	pipelineGuardsData      = pipeline.GuardsData
	scheduleState           = pipeline.ScheduleState
	scheduleMark            = pipeline.ScheduleMark
	PreflightIssue          = pipeline.PreflightIssue
	PipelinePreflight       = pipeline.Preflight
	progressWriter          = pipeline.ProgressWriter
	PipelineLogEvent        = pipeline.LogEvent
)

const (
	PipelineTaskShell      = pipeline.TaskShell
	PipelineTaskSSH        = pipeline.TaskSSH
	PipelineTaskUpload     = pipeline.TaskUpload
	PipelineTaskDownload   = pipeline.TaskDownload
	PipelineTaskWait       = pipeline.TaskWait
	PipelineTaskHTTP       = pipeline.TaskHTTP
	PipelineTaskS3Upload   = pipeline.TaskS3Upload
	PipelineTaskS3Download = pipeline.TaskS3Download
	PipelineTaskApprove    = pipeline.TaskApprove
	PipelineTaskDB         = pipeline.TaskDB

	StageModeParallel = pipeline.StageModeParallel
	StageModeSerial   = pipeline.StageModeSerial

	RunStatusPending   = pipeline.RunStatusPending
	RunStatusRunning   = pipeline.RunStatusRunning
	RunStatusWaiting   = pipeline.RunStatusWaiting
	RunStatusSuccess   = pipeline.RunStatusSuccess
	RunStatusFailed    = pipeline.RunStatusFailed
	RunStatusCancelled = pipeline.RunStatusCancelled
	RunStatusSkipped   = pipeline.RunStatusSkipped
)

const maxStageParallel = pipeline.MaxStageParallel

const (
	pipelineRunsFile          = pipeline.RunsFile
	pipelineRunsEncFile       = pipeline.RunsEncFile
	pipelineRunKeep           = pipeline.RunKeep
	pipelineOutLimit          = pipeline.OutLimit
	pipelineGuardsFile        = pipeline.GuardsFile
	pipelineGuardsEncFile     = pipeline.GuardsEncFile
	pipelineScheduleStateFile = pipeline.ScheduleStateFile
)

func parseCron(expr string) (CronExpr, error) { return pipeline.ParseCron(expr) }
func pipelineFingerprint(p Pipeline) string   { return pipeline.Fingerprint(p) }
func readPipelineGuards() (pipelineGuardsData, bool) {
	return pipeline.ReadGuards()
}
func writePipelineGuards(data pipelineGuardsData) error {
	return pipeline.WriteGuards(data)
}

// PreviewPipelineSchedule 校验 cron 并列出接下来 count 次触发时刻。
func PreviewPipelineSchedule(cron, timezone string, count int) SchedulePreview {
	return pipeline.PreviewSchedule(cron, timezone, count)
}

func loadScheduleState() *scheduleState { return pipeline.LoadScheduleState() }
func isCommandTask(t string) bool       { return pipeline.IsCommandTask(t) }

const (
	PipelinePreviewCreate = pipeline.PipelinePreviewCreate
	PipelinePreviewUpdate = pipeline.PipelinePreviewUpdate
	PipelinePreviewDelete = pipeline.PipelinePreviewDelete
	PipelinePreviewRun    = pipeline.PipelinePreviewRun
	PipelineMarkAdded     = pipeline.PipelineMarkAdded
	PipelineMarkRemoved   = pipeline.PipelineMarkRemoved
	PipelineMarkModified  = pipeline.PipelineMarkModified
)

func pipelineScriptRisks(stages []PipelineStage, variables map[string]string) ([]string, string) {
	return pipeline.ScriptRisks(stages, variables)
}
func usesVaultPlaceholder(t PipelineTask) bool { return pipeline.UsesVaultPlaceholder(t) }
func withAuditScriptPlaceholder(p Pipeline) Pipeline {
	return pipeline.WithAuditScriptPlaceholder(p)
}
func diffPipelines(cur, next Pipeline) (marks, oldMarks []PipelineMark, changes []string) {
	return pipeline.DiffPipelines(cur, next)
}
func diffVariables(cur, next map[string]string) []string { return pipeline.DiffVariables(cur, next) }
func clipValue(v string) string                          { return pipeline.ClipValue(v) }

func cloneRun(r *PipelineRun) PipelineRun { return pipeline.CloneRun(r) }
func runSummary(r *PipelineRun) PipelineRunSummary {
	if r == nil {
		return PipelineRunSummary{}
	}
	return pipeline.SummarizeRun(*r)
}
func summarizePipelineRun(run PipelineRun) PipelineRunSummary { return pipeline.SummarizeRun(run) }
func markUnfinishedSkipped(r *PipelineRun, reason string)     { pipeline.MarkUnfinishedSkipped(r, reason) }
func pipelineLogDelta(prev, cur string) (string, bool)        { return pipeline.LogDelta(prev, cur) }
func runStateKey(r PipelineRun) string                        { return pipeline.StateKey(r) }

func invalidVaultPlaceholder(text string) bool { return pipeline.InvalidVaultPlaceholder(text) }
func applyRunOverrides(p *Pipeline, overrides map[string]string) ([]string, error) {
	return pipeline.ApplyRunOverrides(p, overrides)
}
