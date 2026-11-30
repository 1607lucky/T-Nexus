package pipeline

import "time"

// GateVar 卡点可编辑变量
type GateVar struct {
	Key      string `json:"key"`
	Label    string `json:"label,omitempty"`
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// GateInfo 界面展示用的待确认卡点
type GateInfo struct {
	RunID         string    `json:"runId"`
	PipelineID    string    `json:"pipelineId"`
	PipelineName  string    `json:"pipelineName,omitempty"`
	Stage         int       `json:"stage"`
	Task          int       `json:"task"`
	StageName     string    `json:"stageName"`
	TaskName      string    `json:"taskName"`
	Message       string    `json:"message"`
	PromptVars    []GateVar `json:"promptVars,omitempty"`
	ExpiresAt     string    `json:"expiresAt"`
	RemainingSecs int       `json:"remainingSecs"`
}

// GateWait 一次运行中正在等人确认的卡点（内存）
type GateWait struct {
	RunID      string
	PipelineID string
	Stage      int
	Task       int
	StageName  string
	TaskName   string
	Message    string
	PromptVars []GateVar
	ExpiresAt  time.Time
	Ch         chan GateDecision
}

// GateDecision 人工确认结果
type GateDecision struct {
	Allow  bool
	Reason string
	Vars   map[string]string
}
