package pipeline

import "strings"

// PreflightIssue 一条预检问题；Level=error 时禁止启动运行。
type PreflightIssue struct {
	Level    string `json:"level"`
	Stage    int    `json:"stage"`
	Task     int    `json:"task"`
	TaskName string `json:"taskName"`
	Message  string `json:"message"`
}

// Preflight 运行前检查结果。
type Preflight struct {
	PipelineID   string           `json:"pipelineId"`
	PipelineName string           `json:"pipelineName"`
	OK           bool             `json:"ok"`
	Deep         bool             `json:"deep"`
	Issues       []PreflightIssue `json:"issues"`
	CheckedAt    string           `json:"checkedAt"`
}

// BlockReason 把预检错误压成一行，供启动失败时返回给调用方。
func BlockReason(pf Preflight) string {
	var msgs []string
	errCount := 0
	for _, is := range pf.Issues {
		if is.Level != "error" {
			continue
		}
		errCount++
		if len(msgs) >= 3 {
			continue
		}
		where := is.TaskName
		if where == "" {
			where = "流水线"
		}
		msgs = append(msgs, where+"："+is.Message)
	}
	if len(msgs) == 0 {
		return "运行前检查未通过"
	}
	more := ""
	if errCount > len(msgs) {
		more = "（更多问题见「运行前检查」）"
	}
	return "运行前检查未通过：" + strings.Join(msgs, "；") + more
}
