package pipeline

// 流水线任务类型
const (
	TaskShell      = "shell"
	TaskSSH        = "ssh"
	TaskUpload     = "upload"
	TaskDownload   = "download"
	TaskWait       = "wait"
	TaskHTTP       = "http"
	TaskS3Upload   = "s3_upload"
	TaskS3Download = "s3_download"
	TaskApprove    = "approve"
	TaskDB         = "db"
)

// 阶段执行模式
const (
	StageModeParallel = "parallel"
	StageModeSerial   = "serial"
)

// MaxStageParallel 单阶段并发任务数上限
const MaxStageParallel = 8

// Pipeline 流水线：阶段串行、阶段内任务并行
type Pipeline struct {
	ID            string            `yaml:"id" json:"id"`
	Name          string            `yaml:"name" json:"name"`
	Description   string            `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled       bool              `yaml:"enabled" json:"enabled"`
	AllowAIRun    bool              `yaml:"allowAIRun" json:"allowAIRun"`
	Variables     map[string]string `yaml:"variables,omitempty" json:"variables,omitempty"`
	VariableNotes map[string]string `yaml:"variableNotes,omitempty" json:"variableNotes,omitempty"`
	Stages        []Stage           `yaml:"stages" json:"stages"`
	Schedule      *Schedule         `yaml:"schedule,omitempty" json:"schedule,omitempty"`
	CreatedAt     string            `yaml:"createdAt,omitempty" json:"createdAt,omitempty"`
	UpdatedAt     string            `yaml:"updatedAt,omitempty" json:"updatedAt,omitempty"`
	Tampered      bool              `yaml:"-" json:"tampered,omitempty"`
}

// Stage 阶段；阶段之间按顺序执行
type Stage struct {
	Name          string `yaml:"name" json:"name"`
	Tasks         []Task `yaml:"tasks" json:"tasks"`
	Mode          string `yaml:"mode,omitempty" json:"mode,omitempty"`
	MaxParallel   int    `yaml:"maxParallel,omitempty" json:"maxParallel,omitempty"`
	IgnoreFailure bool   `yaml:"ignoreFailure,omitempty" json:"ignoreFailure,omitempty"`
}

// Task 任务；同一阶段内的任务默认可并行
type Task struct {
	Name           string            `yaml:"name" json:"name"`
	Type           string            `yaml:"type" json:"type"`
	Server         string            `yaml:"server,omitempty" json:"server,omitempty"`
	Database       string            `yaml:"database,omitempty" json:"database,omitempty"`
	Script         string            `yaml:"script,omitempty" json:"script,omitempty"`
	WorkDir        string            `yaml:"workdir,omitempty" json:"workdir,omitempty"`
	TimeoutSecs    int               `yaml:"timeoutSecs,omitempty" json:"timeoutSecs,omitempty"`
	Retry          int               `yaml:"retry,omitempty" json:"retry,omitempty"`
	ContinueOnFail bool              `yaml:"continueOnFail,omitempty" json:"continueOnFail,omitempty"`
	LocalPath      string            `yaml:"localPath,omitempty" json:"localPath,omitempty"`
	RemotePath     string            `yaml:"remotePath,omitempty" json:"remotePath,omitempty"`
	S3             string            `yaml:"s3,omitempty" json:"s3,omitempty"`
	WaitSecs       int               `yaml:"waitSecs,omitempty" json:"waitSecs,omitempty"`
	Message        string            `yaml:"message,omitempty" json:"message,omitempty"`
	PromptVars     []string          `yaml:"promptVars,omitempty" json:"promptVars,omitempty"`
	OutputVar      string            `yaml:"outputVar,omitempty" json:"outputVar,omitempty"`
	URL            string            `yaml:"url,omitempty" json:"url,omitempty"`
	Method         string            `yaml:"method,omitempty" json:"method,omitempty"`
	ExpectStatus   int               `yaml:"expectStatus,omitempty" json:"expectStatus,omitempty"`
	IntervalSecs   int               `yaml:"intervalSecs,omitempty" json:"intervalSecs,omitempty"`
	Env            map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	EnvNotes       map[string]string `yaml:"envNotes,omitempty" json:"envNotes,omitempty"`
}

// Schedule 定时调度（仅人可设）
type Schedule struct {
	Enabled           bool   `yaml:"enabled" json:"enabled"`
	Cron              string `yaml:"cron,omitempty" json:"cron"`
	Timezone          string `yaml:"timezone,omitempty" json:"timezone"`
	CatchUp           string `yaml:"catchUp,omitempty" json:"catchUp,omitempty"`
	CatchUpWindowMins int    `yaml:"catchUpWindowMins,omitempty" json:"catchUpWindowMins,omitempty"`
}
