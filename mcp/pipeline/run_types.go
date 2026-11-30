package pipeline

// 运行状态
const (
	RunStatusPending   = "pending"
	RunStatusRunning   = "running"
	RunStatusWaiting   = "waiting"
	RunStatusSuccess   = "success"
	RunStatusFailed    = "failed"
	RunStatusCancelled = "cancelled"
	RunStatusSkipped   = "skipped"
)

const (
	RunsFile    = "pipeline_runs.yaml"
	RunsEncFile = "pipeline_runs.enc"
	RunKeep     = 30
	OutLimit    = 64 * 1024
)

// TaskRun 单个任务的运行结果
type TaskRun struct {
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

// StageRun 阶段运行结果
type StageRun struct {
	Name       string    `yaml:"name" json:"name"`
	Status     string    `yaml:"status" json:"status"`
	Tasks      []TaskRun `yaml:"tasks" json:"tasks"`
	StartedAt  string    `yaml:"startedAt,omitempty" json:"startedAt,omitempty"`
	FinishedAt string    `yaml:"finishedAt,omitempty" json:"finishedAt,omitempty"`
}

// Run 一次流水线运行
type Run struct {
	ID             string     `yaml:"id" json:"id"`
	PipelineID     string     `yaml:"pipelineId" json:"pipelineId"`
	PipelineName   string     `yaml:"pipelineName" json:"pipelineName"`
	Status         string     `yaml:"status" json:"status"`
	Trigger        string     `yaml:"trigger" json:"trigger"`
	Actor          string     `yaml:"actor,omitempty" json:"actor,omitempty"`
	OverriddenVars []string   `yaml:"overriddenVars,omitempty" json:"overriddenVars,omitempty"`
	StartedAt      string     `yaml:"startedAt,omitempty" json:"startedAt,omitempty"`
	FinishedAt     string     `yaml:"finishedAt,omitempty" json:"finishedAt,omitempty"`
	Error          string     `yaml:"error,omitempty" json:"error,omitempty"`
	CurrentStage   string     `yaml:"currentStage,omitempty" json:"currentStage,omitempty"`
	Stages         []StageRun `yaml:"stages" json:"stages"`
}

// RunSummary 运行列表摘要（不含日志）
type RunSummary struct {
	ID             string   `json:"id"`
	PipelineID     string   `json:"pipelineId"`
	PipelineName   string   `json:"pipelineName"`
	Status         string   `json:"status"`
	Trigger        string   `json:"trigger"`
	Actor          string   `json:"actor,omitempty"`
	OverriddenVars []string `json:"overriddenVars,omitempty"`
	StartedAt      string   `json:"startedAt,omitempty"`
	FinishedAt     string   `json:"finishedAt,omitempty"`
	CurrentStage   string   `json:"currentStage,omitempty"`
	Error          string   `json:"error,omitempty"`
}
