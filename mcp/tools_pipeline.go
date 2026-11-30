package mcp

import (
	"context"
	"strings"
)

// PipelineTaskInput MCP 入参：单个任务
type PipelineTaskInput struct {
	Name           string `json:"name" jsonschema:"任务名（阶段内唯一，便于看日志）。"`
	Type           string `json:"type,omitempty" jsonschema:"任务类型：shell 表示本机脚本（默认）；ssh 表示远程脚本；upload 表示上传文件/目录到服务器；download 表示从服务器下载文件/目录；wait 表示等待；http 表示 HTTP 健康检查；s3_upload 表示上传到已配置的 S3；s3_download 表示从 S3 下载；approve 表示人工卡点（运行到此暂停，等人在界面确认后继续）。"`
	Server         string `json:"server,omitempty" jsonschema:"type 为 ssh/upload/download 时必填：list_servers 返回的 alias。"`
	S3             string `json:"s3,omitempty" jsonschema:"type 为 s3_upload/s3_download 时必填：S3 配置别名（可在界面「S3 存储」里查看）。"`
	Script         string `json:"script,omitempty" jsonschema:"type 为 shell/ssh 时必填：要执行的脚本（多行 OK，按 bash -lc 执行）。可用 ${VAR} 引用流水线变量。"`
	WorkDir        string `json:"workdir,omitempty" jsonschema:"可选工作目录；ssh 任务会在远端先 cd 过去。"`
	TimeoutSecs    int    `json:"timeoutSecs,omitempty" jsonschema:"单次尝试超时秒数，默认 300，范围 5～3600。"`
	Retry          int    `json:"retry,omitempty" jsonschema:"失败重试次数 0～5，默认 0。"`
	ContinueOnFail bool   `json:"continueOnFail,omitempty" jsonschema:"失败后是否继续后续阶段（默认 false，中断整条流水线）。"`
	// 文件任务（upload/download）与等待、HTTP 检查的专用字段
	LocalPath    string            `json:"localPath,omitempty" jsonschema:"upload/s3_upload 时是本机源路径；download/s3_download 时是本机目标路径。文件或目录均可，支持 ~ 和 ${VAR}。"`
	RemotePath   string            `json:"remotePath,omitempty" jsonschema:"upload/download 时是服务器目标/源路径；s3_upload 时是对象键：留空或以 / 结尾表示目录前缀并保留文件名，否则就是最终对象键（可用于改名）；s3_download 时是对象键，以 / 结尾表示按前缀批量下载。目录会递归处理。"`
	WaitSecs     int               `json:"waitSecs,omitempty" jsonschema:"type 为 wait 时必填：等待秒数，1～3600。"`
	Message      string            `json:"message,omitempty" jsonschema:"type 为 approve 时的卡点说明，展示给人确认；默认「请人工确认后继续」。"`
	PromptVars   []string          `json:"promptVars,omitempty" jsonschema:"type 为 approve 时可选：卡点界面可编辑并写回本次运行的变量名列表，如 [\"APP_VERSION\"]。"`
	OutputVar    string            `json:"outputVar,omitempty" jsonschema:"type 为 shell/ssh 时可选：成功后把标准输出最后一行写入该运行变量名。"`
	URL          string            `json:"url,omitempty" jsonschema:"type 为 http 时必填：检查地址，必须以 http:// 或 https:// 开头。"`
	Method       string            `json:"method,omitempty" jsonschema:"http 检查的请求方法：GET（默认）或 HEAD。"`
	ExpectStatus int               `json:"expectStatus,omitempty" jsonschema:"http 检查的期望状态码，默认 200。"`
	IntervalSecs int               `json:"intervalSecs,omitempty" jsonschema:"失败重试间隔秒数，默认 3。"`
	Env          map[string]string `json:"env,omitempty" jsonschema:"该任务额外环境变量，会与流水线变量合并。"`
	EnvNotes     map[string]string `json:"envNotes,omitempty" jsonschema:"可选：任务环境变量的备注（键与 env 相同），只用于界面说明，不参与执行。"`
}

// PipelineStageInput MCP 入参：单个阶段；默认为阶段内任务并行
type PipelineStageInput struct {
	Name          string              `json:"name" jsonschema:"阶段名。"`
	Tasks         []PipelineTaskInput `json:"tasks" jsonschema:"阶段内任务；默认并行执行。"`
	Mode          *string             `json:"mode,omitempty" jsonschema:"可选：parallel（默认，阶段内任务并发）或 serial（按列表顺序逐个执行）。"`
	MaxParallel   *int                `json:"maxParallel,omitempty" jsonschema:"可选：并行模式下同时执行的任务数上限（1-8）；留空或 0 表示不限制。"`
	IgnoreFailure *bool               `json:"ignoreFailure,omitempty" jsonschema:"可选：本阶段失败后是否继续后续阶段；默认 false，开启后整次运行最终仍会标为失败。"`
}

type ListPipelinesArgs struct{}

type GetPipelineArgs struct {
	ID string `json:"pipeline_id" jsonschema:"流水线 id（list_pipelines 返回）。"`
}

type SavePipelineArgs struct {
	ID            *string              `json:"pipeline_id,omitempty" jsonschema:"可选：更新已有流水线时传；留空则新建。"`
	Name          string               `json:"name,omitempty" jsonschema:"流水线名称（YAML 模式可留空）。"`
	Description   *string              `json:"description,omitempty" jsonschema:"可选说明。"`
	Enabled       *bool                `json:"enabled,omitempty" jsonschema:"是否启用，默认 true。"`
	Variables     map[string]string    `json:"variables,omitempty" jsonschema:"流水线变量，脚本里用 ${KEY} 引用；值里也可用 {{vault:id}} 引用凭据库。"`
	VariableNotes map[string]string    `json:"variableNotes,omitempty" jsonschema:"可选：流水线变量备注（键与 variables 相同），只用于界面说明，不参与执行。"`
	Stages        []PipelineStageInput `json:"stages,omitempty" jsonschema:"阶段列表（顺序执行）；与 yaml 二选一。"`
	YAML          *string              `json:"yaml,omitempty" jsonschema:"可选：直接提交 YAML（name/description/variables/stages）。优先于 stages。"`
	Intent        *string              `json:"intent,omitempty" jsonschema:"必填：一句话说明本次改动目的。只用于审批展示。"`
}

type DeletePipelineArgs struct {
	ID     string  `json:"pipeline_id" jsonschema:"要删除的流水线 id。"`
	Intent *string `json:"intent,omitempty" jsonschema:"必填：一句话说明为何删除。只用于审批展示。"`
}

type RunPipelineArgs struct {
	ID     string  `json:"pipeline_id" jsonschema:"要运行的流水线 id。"`
	Intent *string `json:"intent,omitempty" jsonschema:"必填：一句话说明本次运行目的。只用于审批展示。"`
}

type GetPipelineRunArgs struct {
	RunID       string `json:"run_id" jsonschema:"运行 id（run_pipeline 返回）。"`
	IncludeLogs *bool  `json:"include_logs,omitempty" jsonschema:"是否返回各任务输出，默认 true；只要状态可传 false。"`
}

type ListPipelineRunsArgs struct {
	PipelineID *string `json:"pipeline_id,omitempty" jsonschema:"可选：只看某条流水线。"`
	Limit      *int    `json:"limit,omitempty" jsonschema:"返回条数，默认 20，上限 100。"`
}

type CancelPipelineRunArgs struct {
	RunID  string  `json:"run_id" jsonschema:"要取消的运行 id。"`
	Intent *string `json:"intent,omitempty" jsonschema:"可选：一句话说明为何取消。取消是止损操作，不需要审批。"`
}

type PreflightPipelineArgs struct {
	ID   string `json:"pipeline_id" jsonschema:"要检查的流水线 id。"`
	Deep *bool  `json:"deep,omitempty" jsonschema:"是否额外拨测 SSH 端口与 S3 Bucket，默认 false（会多花最多 5 秒）。"`
}

func pipelinePreview(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "pipeline:new"
	}
	return "pipeline:" + id
}

func (s *Service) registerPipelineTools() {
	addTool(s, "list_pipelines",
		"列出全部流水线（阶段/任务结构 + 启用状态，不含运行日志）。返回 JSON 数组。",
		nil, nil, func(ctx context.Context, _ ListPipelinesArgs) (any, error) {
			return s.ListPipelines(), nil
		})

	addTool(s, "get_pipeline",
		"读取一条流水线的完整定义，同时返回可供编辑/回写的 YAML。",
		nil, func(a GetPipelineArgs) string { return pipelinePreview(a.ID) },
		func(ctx context.Context, a GetPipelineArgs) (any, error) {
			p, err := s.PipelineByID(a.ID)
			if err != nil {
				return nil, err
			}
			text, err := s.PipelineYAML(a.ID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"pipeline": p, "yaml": text}, nil
		})

	addTool(s, "save_pipeline",
		"新建或更新流水线。可用 stages 结构化提交，也可直接提交 yaml。任务类型支持 shell（本机脚本）、ssh（远程脚本）、upload（上传文件/目录到服务器）、download（从服务器下载文件/目录）、wait（等待）、http（HTTP 健康检查）、s3_upload（上传到已配置的 S3）、s3_download（从 S3 下载）、approve（人工卡点：运行到此暂停，等人在界面确认后继续，建议单独放在一个 serial 阶段）。阶段可用 mode 选择阶段内任务并行（默认）或 serial 顺序执行，用 maxParallel 限制并行数（1-8），用 ignoreFailure 让本阶段失败后继续后续阶段（整次运行仍会标为失败）。保存前会校验脚本命中致命/危险黑名单。「是否允许 AI 运行」（allowAIRun）只能由人在界面开启：本工具既不接受该参数，也会丢弃 yaml 里的该字段；保存成功即关闭该授权——更新已有流水线也会把它关掉（AI 改过就需要人工重新确认），新建一律为关闭。",
		nil, func(a SavePipelineArgs) string {
			if a.ID != nil {
				if p, err := s.PipelineByID(*a.ID); err == nil {
					return "流水线「" + p.Name + "」(" + p.ID + ")"
				}
				return pipelinePreview(*a.ID)
			}
			name := strings.TrimSpace(a.Name)
			if name == "" {
				return pipelinePreview("")
			}
			return "新建流水线「" + name + "」"
		}, func(ctx context.Context, a SavePipelineArgs) (any, error) {
			return s.savePipelineFromMCP(a)
		})

	addTool(s, "delete_pipeline",
		"删除一条流水线（不影响历史运行记录）。",
		nil, func(a DeletePipelineArgs) string { return pipelinePreview(a.ID) },
		func(ctx context.Context, a DeletePipelineArgs) (any, error) {
			if err := s.DeletePipeline(a.ID); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "id": strings.TrimSpace(a.ID)}, nil
		})

	addTool(s, "run_pipeline",
		"异步运行流水线：阶段串行、阶段内任务并行。立即返回 run_id，用 get_pipeline_run 轮询状态与日志。人已开启「允许 AI 运行」时免审批；未开启则拒绝。保存/删除流水线仍须审批。",
		nil, func(a RunPipelineArgs) string {
			if p, err := s.PipelineByID(a.ID); err == nil {
				return "运行流水线「" + p.Name + "」(" + p.ID + ")"
			}
			return pipelinePreview(a.ID)
		},
		func(ctx context.Context, a RunPipelineArgs) (any, error) {
			p, err := s.PipelineByID(a.ID)
			if err != nil {
				return nil, err
			}
			// 定义在平台外被改过：先让人在界面确认，再看是否开了 AI 运行
			if p.Tampered {
				return nil, pipelineTamperError(p)
			}
			// 审批时看到的定义必须就是即将执行的定义，否则视为审批失效
			if approved, ok := s.consumeApprovedRun(p.ID); ok && approved != pipelineFingerprint(p) {
				return nil, wrapErr("[denied]", "流水线在审批后被修改，请重新发起运行")
			}
			return s.StartPipelineRun(ctx, p, sourceFromCtx(ctx), "mcp")
		})

	addTool(s, "get_pipeline_run",
		"读取一次运行的阶段/任务状态与输出（输出默认每任务截断 64 KiB）。",
		nil, func(a GetPipelineRunArgs) string { return "run:" + strings.TrimSpace(a.RunID) },
		func(ctx context.Context, a GetPipelineRunArgs) (any, error) {
			run, err := s.GetPipelineRun(a.RunID)
			if err != nil {
				return nil, err
			}
			if a.IncludeLogs != nil && !*a.IncludeLogs {
				for si := range run.Stages {
					for ti := range run.Stages[si].Tasks {
						run.Stages[si].Tasks[ti].Output = ""
					}
				}
			}
			return run, nil
		})

	addTool(s, "list_pipeline_runs",
		"列出最近运行记录（摘要，不含日志）。返回 JSON 数组，按开始时间倒序。",
		nil, nil, func(ctx context.Context, a ListPipelineRunsArgs) (any, error) {
			id := ""
			if a.PipelineID != nil {
				id = strings.TrimSpace(*a.PipelineID)
			}
			limit := 20
			if a.Limit != nil && *a.Limit > 0 {
				limit = *a.Limit
			}
			return s.ListPipelineRuns(id, limit), nil
		})

	addTool(s, "cancel_pipeline_run",
		"取消正在运行的流水线（尽力停止当前任务）。止损操作，无需审批。",
		nil, func(a CancelPipelineRunArgs) string { return "run:" + strings.TrimSpace(a.RunID) },
		func(ctx context.Context, a CancelPipelineRunArgs) (any, error) {
			if err := s.CancelPipelineRun(a.RunID); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "run_id": strings.TrimSpace(a.RunID)}, nil
		})

	addTool(s, "preflight_pipeline",
		"运行前检查：服务器/S3/本机路径/凭据占位符是否可用。deep=true 时额外拨测 SSH 端口与 S3 Bucket。返回问题列表，ok=false 表示有阻断项、运行会被拒绝。只读工具。",
		nil, func(a PreflightPipelineArgs) string { return pipelinePreview(a.ID) },
		func(ctx context.Context, a PreflightPipelineArgs) (any, error) {
			deep := false
			if a.Deep != nil {
				deep = *a.Deep
			}
			return s.PreflightPipeline(ctx, a.ID, deep)
		})
}

func (s *Service) savePipelineFromMCP(a SavePipelineArgs) (any, error) {
	p, err := s.pipelineFromSaveArgs(a)
	if err != nil {
		return nil, err
	}
	return s.SavePipeline(p)
}
