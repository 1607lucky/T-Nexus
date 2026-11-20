package mcp

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"TNexus/data"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

const (
	pipelinesFile    = "pipelines.yaml" // 旧明文，迁移后删除
	pipelinesEncFile = "pipelines.enc"
)

// 流水线任务类型：本机脚本 / 远程 SSH / 上传 / 下载 / 等待 / HTTP 检查 / S3 上传下载
const (
	PipelineTaskShell      = "shell"
	PipelineTaskSSH        = "ssh"
	PipelineTaskUpload     = "upload"
	PipelineTaskDownload   = "download"
	PipelineTaskWait       = "wait"
	PipelineTaskHTTP       = "http"
	PipelineTaskS3Upload   = "s3_upload"
	PipelineTaskS3Download = "s3_download"
	PipelineTaskApprove    = "approve"
)

var (
	pipelineVarKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pipelineVarUseRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// Pipeline 流水线：阶段串行、阶段内任务并行
type Pipeline struct {
	ID          string `yaml:"id" json:"id"`
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled     bool   `yaml:"enabled" json:"enabled"`
	// AllowAIRun 是否允许 MCP（AI）直接运行；默认关闭，只允许人在界面里开启。
	// 开启后 run_pipeline 仍需 intent，但跳过人工审批与安全档位；save_pipeline / delete_pipeline 仍审批。
	// 流水线一旦被 AI 通过 save_pipeline 改过，落盘时会被强制关闭，需要人重新开启。
	AllowAIRun bool              `yaml:"allowAIRun" json:"allowAIRun"`
	Variables  map[string]string `yaml:"variables,omitempty" json:"variables,omitempty"`
	// VariableNotes 变量备注：只用于界面说明用途，不参与变量展开，也不影响执行
	VariableNotes map[string]string `yaml:"variableNotes,omitempty" json:"variableNotes,omitempty"`
	Stages        []PipelineStage   `yaml:"stages" json:"stages"`
	// Schedule 定时调度：只能由人在界面配置，MCP 保存不接受该字段
	Schedule  *PipelineSchedule `yaml:"schedule,omitempty" json:"schedule,omitempty"`
	CreatedAt string            `yaml:"createdAt,omitempty" json:"createdAt,omitempty"`
	UpdatedAt string            `yaml:"updatedAt,omitempty" json:"updatedAt,omitempty"`
	// Tampered 定义与平台最后保存的内容不一致（被 AI/人直接改文件），需要人在界面确认
	Tampered bool `yaml:"-" json:"tampered,omitempty"`
}

// PipelineStage 阶段；阶段之间按顺序执行
//
// Mode 为空时保持历史行为：阶段内任务全部并发。声明 serial 后按任务顺序逐个执行，
// 适合「先备份、再替换、后重启」这类有先后依赖的步骤。
// IgnoreFailure 让本阶段失败只记账，继续跑后续阶段，但整次运行最终仍标为失败。
type PipelineStage struct {
	Name          string         `yaml:"name" json:"name"`
	Tasks         []PipelineTask `yaml:"tasks" json:"tasks"`
	Mode          string         `yaml:"mode,omitempty" json:"mode,omitempty"`
	MaxParallel   int            `yaml:"maxParallel,omitempty" json:"maxParallel,omitempty"`
	IgnoreFailure bool           `yaml:"ignoreFailure,omitempty" json:"ignoreFailure,omitempty"`
}

// 阶段执行模式
const (
	StageModeParallel = "parallel"
	StageModeSerial   = "serial"
)

// maxStageParallel 单阶段并发任务数上限：再高只会把本机与远端同时打满
const maxStageParallel = 8

// normalizeStageMode 归一化阶段执行模式；空值与未知值都回落到并行（历史默认）
func normalizeStageMode(m string) string {
	if strings.ToLower(strings.TrimSpace(m)) == StageModeSerial {
		return StageModeSerial
	}
	return StageModeParallel
}

// clampStageParallel 夹取单阶段并发上限；0 表示不额外限制（沿用全部并行）
func clampStageParallel(n int) int {
	if n <= 0 {
		return 0
	}
	if n > maxStageParallel {
		return maxStageParallel
	}
	return n
}

// PipelineTask 任务；同一阶段内的任务并行执行
type PipelineTask struct {
	Name           string `yaml:"name" json:"name"`
	Type           string `yaml:"type" json:"type"`
	Server         string `yaml:"server,omitempty" json:"server,omitempty"`
	Script         string `yaml:"script,omitempty" json:"script,omitempty"`
	WorkDir        string `yaml:"workdir,omitempty" json:"workdir,omitempty"`
	TimeoutSecs    int    `yaml:"timeoutSecs,omitempty" json:"timeoutSecs,omitempty"`
	Retry          int    `yaml:"retry,omitempty" json:"retry,omitempty"`
	ContinueOnFail bool   `yaml:"continueOnFail,omitempty" json:"continueOnFail,omitempty"`
	// LocalPath 上传时的本机源路径；下载时的本机目标路径。支持文件或目录。
	LocalPath string `yaml:"localPath,omitempty" json:"localPath,omitempty"`
	// RemotePath 上传时的远端目标路径；下载时的远端源路径。支持文件或目录。
	RemotePath string `yaml:"remotePath,omitempty" json:"remotePath,omitempty"`
	// S3 S3 任务（s3_upload / s3_download）使用的存储别名；RemotePath 此时是对象键或前缀
	S3 string `yaml:"s3,omitempty" json:"s3,omitempty"`
	// WaitSecs 等待型任务的秒数
	WaitSecs int `yaml:"waitSecs,omitempty" json:"waitSecs,omitempty"`
	// Message 人工卡点（approve）展示给审批人的说明；也可用 Script 字段兼容旧写法
	Message string `yaml:"message,omitempty" json:"message,omitempty"`
	// PromptVars 人工卡点可编辑并写回「本次运行」的变量名（仅 approve）；继续后对后续任务生效
	PromptVars []string `yaml:"promptVars,omitempty" json:"promptVars,omitempty"`
	// OutputVar shell/ssh 成功后，把标准输出最后一行非空内容写入该运行变量（供后续卡点/任务使用）
	OutputVar string `yaml:"outputVar,omitempty" json:"outputVar,omitempty"`
	// URL / Method / ExpectStatus 健康检查任务的目标与断言
	URL          string `yaml:"url,omitempty" json:"url,omitempty"`
	Method       string `yaml:"method,omitempty" json:"method,omitempty"`
	ExpectStatus int    `yaml:"expectStatus,omitempty" json:"expectStatus,omitempty"`
	// IntervalSecs 重试间隔秒数（默认 3）
	IntervalSecs int               `yaml:"intervalSecs,omitempty" json:"intervalSecs,omitempty"`
	Env          map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	// EnvNotes 环境变量备注：只用于界面说明，不参与执行
	EnvNotes map[string]string `yaml:"envNotes,omitempty" json:"envNotes,omitempty"`
}

type pipelinesFileData struct {
	Pipelines []Pipeline `yaml:"pipelines"`
}

// ListPipelines 返回全部流水线（只读副本，已按完整性基线标注是否被平台外改动）
func (s *Service) ListPipelines() []Pipeline {
	list := s.applyPipelineGuards(s.listPipelineRecords())
	if len(list) == 0 {
		return []Pipeline{}
	}
	out := make([]Pipeline, 0, len(list))
	for _, p := range list {
		out = append(out, maskPipeline(p))
	}
	return out
}

func (s *Service) listPipelineRecords() []Pipeline {
	migrateSecureFileIfNeeded(pipelinesEncFile, pipelinesFile)
	b, err := readSecureFile(pipelinesEncFile, pipelinesFile)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			data.AppLogf("[pipeline] 读取流水线定义失败: %v", err)
		}
		return nil
	}
	if len(b) == 0 {
		return nil
	}
	var f pipelinesFileData
	if yaml.Unmarshal(b, &f) != nil {
		data.AppLogf("[pipeline] 解析流水线定义失败")
		return nil
	}
	return f.Pipelines
}

func maskPipeline(p Pipeline) Pipeline {
	out := p
	if out.Stages == nil {
		out.Stages = []PipelineStage{}
	}
	for i := range out.Stages {
		if out.Stages[i].Tasks == nil {
			out.Stages[i].Tasks = []PipelineTask{}
		}
	}
	return out
}

// PipelineByID 按 id 取流水线；找不到返回 [notfound]
func (s *Service) PipelineByID(id string) (Pipeline, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Pipeline{}, wrapErr("[notfound]", "流水线 id 为空")
	}
	for _, p := range s.applyPipelineGuards(s.listPipelineRecords()) {
		if p.ID == id {
			return maskPipeline(p), nil
		}
	}
	return Pipeline{}, wrapErr("[notfound]", "流水线不存在: "+id)
}

func (s *Service) writePipelines(list []Pipeline) error {
	if list == nil {
		list = []Pipeline{}
	}
	b, err := yaml.Marshal(pipelinesFileData{Pipelines: list})
	if err != nil {
		return err
	}
	return writeSecureFile(pipelinesEncFile, pipelinesFile, b)
}

// invalidVaultPlaceholder 形如 {{vault:...}} 但 id/field 不符合规范时返回 true，
// 避免占位符原样进 shell 造成难以排查的语法错误。
func invalidVaultPlaceholder(text string) bool {
	if !strings.Contains(text, "{{vault:") {
		return false
	}
	return strings.Contains(vaultPlaceholderRe.ReplaceAllString(text, ""), "{{vault:")
}

// validatePipelineServers 远程/S3 任务必须指向真实存在的别名
func (s *Service) validatePipelineServers(p Pipeline) error {
	for i := range p.Stages {
		for j := range p.Stages[i].Tasks {
			t := p.Stages[i].Tasks[j]
			switch t.Type {
			case PipelineTaskSSH, PipelineTaskUpload, PipelineTaskDownload:
				if _, err := s.serverByAlias(t.Server); err != nil {
					return wrapErr("[denied]", fmt.Sprintf("任务「%s」的目标服务器不存在: %s", t.Name, t.Server))
				}
			case PipelineTaskS3Upload, PipelineTaskS3Download:
				if _, err := s.s3ByAlias(t.S3); err != nil {
					return wrapErr("[denied]", fmt.Sprintf("任务「%s」的 S3 配置不存在: %s", t.Name, t.S3))
				}
			}
		}
	}
	return nil
}

// SavePipeline 新建或覆盖（按 id）。返回规范化后的流水线。
func (s *Service) SavePipeline(in Pipeline) (Pipeline, error) {
	p, err := normalizePipeline(&in)
	if err != nil {
		return Pipeline{}, err
	}
	if err := s.validatePipelineServers(p); err != nil {
		return Pipeline{}, err
	}
	// 读改写整体串行，避免并发保存互相覆盖
	s.pipelineStoreMu.Lock()
	list := s.listPipelineRecords()
	now := time.Now().Format(time.RFC3339)
	found := false
	for i := range list {
		if list[i].ID == p.ID {
			p.CreatedAt = list[i].CreatedAt
			if p.CreatedAt == "" {
				p.CreatedAt = now
			}
			// 界面只改定义时不要顺手把定时招呼掉：调度是人工设的属性，
			// 而 AI 改定义的路径会把 Schedule 显式置为停用，不会被这里回升。
			if p.Schedule == nil && list[i].Schedule != nil {
				p.Schedule = list[i].Schedule
			}
			p.UpdatedAt = now
			list[i] = p
			found = true
			break
		}
	}
	if !found {
		if p.ID == "" {
			p.ID = "pl-" + uuid.NewString()
		}
		p.CreatedAt = now
		p.UpdatedAt = now
		list = append(list, p)
	}
	err = s.writePipelines(list)
	s.pipelineStoreMu.Unlock()
	if err != nil {
		return Pipeline{}, err
	}
	// 平台保存后重置完整性基线：之后任何文件手改都会被检出
	s.recordPipelineGuard(p, false)
	s.emitPipelineChanged(p.ID)
	s.RefreshPipelineSchedules()
	return maskPipeline(p), nil
}

// DeletePipeline 删除流水线
func (s *Service) DeletePipeline(id string) error {
	id = strings.TrimSpace(id)
	s.pipelineStoreMu.Lock()
	list := s.listPipelineRecords()
	out := make([]Pipeline, 0, len(list))
	found := false
	for _, p := range list {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		s.pipelineStoreMu.Unlock()
		return wrapErr("[notfound]", "流水线不存在: "+id)
	}
	err := s.writePipelines(out)
	s.pipelineStoreMu.Unlock()
	if err != nil {
		return err
	}
	s.recordPipelineGuard(Pipeline{ID: id}, true)
	s.emitPipelineChanged(id)
	s.RefreshPipelineSchedules()
	return nil
}

// PipelineYAML 导出单条流水线 YAML（不含内部 id / 时间戳）
func (s *Service) PipelineYAML(id string) (string, error) {
	p, err := s.PipelineByID(id)
	if err != nil {
		return "", err
	}
	b, err := yaml.Marshal(exportPipelineDoc(p))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// SavePipelineYAML 用 YAML 文本新建/覆盖流水线；id 为空则新建
func (s *Service) SavePipelineYAML(text, id string) (Pipeline, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Pipeline{}, wrapErr("[denied]", "YAML 内容为空")
	}
	if len(text) > 256*1024 {
		return Pipeline{}, wrapErr("[denied]", "YAML 超过 256 KiB 上限")
	}
	var doc pipelineDoc
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return Pipeline{}, fmt.Errorf("YAML 解析失败: %w", err)
	}
	p := doc.toPipeline()
	p.ID = strings.TrimSpace(id)
	return s.SavePipeline(p)
}

// pipelineDoc YAML 文档形态（导出/导入共用）
type pipelineDoc struct {
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled     *bool             `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	AllowAIRun  *bool             `yaml:"allowAIRun,omitempty" json:"allowAIRun,omitempty"`
	Variables   map[string]string `yaml:"variables,omitempty" json:"variables,omitempty"`
	// VariableNotes 变量备注，导入导出时随变量一起走
	VariableNotes map[string]string `yaml:"variableNotes,omitempty" json:"variableNotes,omitempty"`
	Stages        []PipelineStage   `yaml:"stages" json:"stages"`
}

func exportPipelineDoc(p Pipeline) pipelineDoc {
	enabled := p.Enabled
	allowAI := p.AllowAIRun
	return pipelineDoc{
		Name:          p.Name,
		Description:   p.Description,
		Enabled:       &enabled,
		AllowAIRun:    &allowAI,
		Variables:     p.Variables,
		VariableNotes: p.VariableNotes,
		Stages:        p.Stages,
	}
}

func (d pipelineDoc) toPipeline() Pipeline {
	enabled := true
	if d.Enabled != nil {
		enabled = *d.Enabled
	}
	allowAI := false
	if d.AllowAIRun != nil {
		allowAI = *d.AllowAIRun
	}
	return Pipeline{
		Name:          d.Name,
		Description:   d.Description,
		Enabled:       enabled,
		AllowAIRun:    allowAI,
		Variables:     d.Variables,
		VariableNotes: d.VariableNotes,
		Stages:        d.Stages,
	}
}

// normalizePipeline 校验并补默认值
func normalizePipeline(in *Pipeline) (Pipeline, error) {
	p := *in
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Pipeline{}, wrapErr("[denied]", "流水线名称不能为空")
	}
	if len([]rune(p.Name)) > 80 {
		return Pipeline{}, wrapErr("[denied]", "流水线名称最长 80 字")
	}
	p.Description = strings.TrimSpace(p.Description)
	if len(p.Stages) == 0 {
		return Pipeline{}, wrapErr("[denied]", "流水线至少需要一个阶段")
	}
	if len(p.Stages) > 20 {
		return Pipeline{}, wrapErr("[denied]", "阶段数最多 20")
	}
	vars := map[string]string{}
	for k, v := range p.Variables {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if !pipelineVarKeyRe.MatchString(key) {
			return Pipeline{}, wrapErr("[denied]", "变量名非法（仅字母数字下划线，且不以数字开头）: "+key)
		}
		if invalidVaultPlaceholder(v) {
			return Pipeline{}, wrapErr("[denied]", "变量 "+key+" 含非法凭据占位符")
		}
		vars[key] = strings.TrimSpace(v)
	}
	if len(vars) == 0 {
		vars = nil
	}
	p.Variables = vars
	p.VariableNotes = cleanPipelineNotes(p.VariableNotes, vars)
	if err := normalizePipelineSchedule(&p); err != nil {
		return Pipeline{}, err
	}
	totalTasks := 0
	for i := range p.Stages {
		st := &p.Stages[i]
		st.Name = strings.TrimSpace(st.Name)
		if st.Name == "" {
			st.Name = fmt.Sprintf("阶段 %d", i+1)
		}
		if len(st.Tasks) == 0 {
			return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("阶段「%s」至少需要一个任务", st.Name))
		}
		if len(st.Tasks) > 30 {
			return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("阶段「%s」任务数最多 30", st.Name))
		}
		st.Mode = normalizeStageMode(st.Mode)
		if st.Mode == StageModeParallel {
			// 并行是默认值，不落盘，避免历史 YAML 被无意义地改写
			st.Mode = ""
		}
		st.MaxParallel = clampStageParallel(st.MaxParallel)
		if len(st.Tasks) <= 1 {
			// 单任务阶段限并发没有意义，清掉避免误导审批
			st.MaxParallel = 0
		}
		for j := range st.Tasks {
			t := &st.Tasks[j]
			totalTasks++
			t.Name = strings.TrimSpace(t.Name)
			if t.Name == "" {
				t.Name = fmt.Sprintf("任务 %d-%d", i+1, j+1)
			}
			t.Type = normalizePipelineTaskType(t.Type)
			t.Server = strings.TrimSpace(t.Server)
			switch t.Type {
			case PipelineTaskSSH, PipelineTaskUpload, PipelineTaskDownload:
				if t.Server == "" {
					return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("任务「%s」必须选择服务器", t.Name))
				}
			case PipelineTaskS3Upload, PipelineTaskS3Download:
				if t.S3 == "" {
					return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("任务「%s」必须选择 S3 配置", t.Name))
				}
			default:
				// 本机任务（脚本/等待/HTTP）不绑定服务器，避免残留值误导审批
				t.Server = ""
			}
			if blocked, berr := normalizePipelineTaskBody(t); berr != nil {
				prefix := "[denied]"
				if blocked {
					prefix = "[blocked]"
				}
				return Pipeline{}, wrapErr(prefix, fmt.Sprintf("任务「%s」%s", t.Name, berr.Error()))
			}
			// 凭据占位符格式错误时直接拒绝（执行时才报错会浪费一次审批）
			if invalidVaultPlaceholder(t.Script) || invalidVaultPlaceholder(t.WorkDir) ||
				invalidVaultPlaceholder(t.LocalPath) || invalidVaultPlaceholder(t.RemotePath) ||
				invalidVaultPlaceholder(t.URL) {
				return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("任务「%s」含非法凭据占位符，格式应为 {{vault:id}} 或 {{vault:id.field}}（id/field 仅字母数字下划线连字符）", t.Name))
			}
			if t.TimeoutSecs <= 0 {
				t.TimeoutSecs = 300
			}
			if t.TimeoutSecs < 5 {
				t.TimeoutSecs = 5
			}
			if t.TimeoutSecs > 3600 {
				t.TimeoutSecs = 3600
			}
			if t.Retry < 0 {
				t.Retry = 0
			}
			if t.Retry > 5 {
				t.Retry = 5
			}
			t.WorkDir = strings.TrimSpace(t.WorkDir)
			// 环境变量名必须是合法 shell 标识符：远端任务会拼进 export 语句，
			// 非法名（含 ; | & $ 空格等）等于命令注入，必须直接拒绝
			if len(t.Env) > 0 {
				clean := make(map[string]string, len(t.Env))
				for k, v := range t.Env {
					key := strings.TrimSpace(k)
					if key != k || !pipelineVarKeyRe.MatchString(key) {
						return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("任务「%s」环境变量名非法: %q", t.Name, k))
					}
					if invalidVaultPlaceholder(v) {
						return Pipeline{}, wrapErr("[denied]", fmt.Sprintf("任务「%s」环境变量 %s 含非法凭据占位符", t.Name, key))
					}
					clean[key] = v
				}
				t.Env = clean
			} else {
				t.Env = nil
			}
			t.EnvNotes = cleanPipelineNotes(t.EnvNotes, t.Env)
		}
	}
	if totalTasks == 0 {
		return Pipeline{}, wrapErr("[denied]", "流水线没有可执行任务")
	}
	if p.ID == "" {
		p.ID = "pl-" + uuid.NewString()
	}
	if p.Stages == nil {
		p.Stages = []PipelineStage{}
	}
	return p, nil
}

// normalizePipelineSchedule 校验定时调度：启用时必须给出合法 cron 与时区。
func normalizePipelineSchedule(p *Pipeline) error {
	if p.Schedule == nil {
		return nil
	}
	s := PipelineSchedule{
		Enabled:           p.Schedule.Enabled,
		Cron:              strings.TrimSpace(p.Schedule.Cron),
		Timezone:          strings.TrimSpace(p.Schedule.Timezone),
		CatchUp:           normalizeCatchUpMode(p.Schedule.CatchUp),
		CatchUpWindowMins: normalizeCatchUpWindowMins(p.Schedule.CatchUpWindowMins),
	}
	if !s.Enabled && s.Cron == "" {
		p.Schedule = nil
		return nil
	}
	if s.Cron == "" {
		return wrapErr("[denied]", "开启定时调度前请先填写 cron 表达式（分 时 日 月 周）")
	}
	if _, err := parseCron(s.Cron); err != nil {
		return wrapErr("[denied]", "cron 表达式无效: "+err.Error())
	}
	if s.Timezone != "" {
		if _, err := time.LoadLocation(s.Timezone); err != nil {
			return wrapErr("[denied]", "时区无效: "+s.Timezone)
		}
	}
	p.Schedule = &s
	return nil
}

func normalizePipelineTaskType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case PipelineTaskSSH, "remote":
		return PipelineTaskSSH
	case PipelineTaskUpload, "sftp_upload":
		return PipelineTaskUpload
	case PipelineTaskDownload, "sftp_download":
		return PipelineTaskDownload
	case PipelineTaskWait, "sleep", "delay":
		return PipelineTaskWait
	case PipelineTaskHTTP, "http_check", "healthcheck":
		return PipelineTaskHTTP
	case PipelineTaskS3Upload, "s3upload", "s3-upload", "oss_upload":
		return PipelineTaskS3Upload
	case PipelineTaskS3Download, "s3download", "s3-download", "oss_download":
		return PipelineTaskS3Download
	case PipelineTaskApprove, "gate", "manual", "human":
		return PipelineTaskApprove
	default:
		return PipelineTaskShell
	}
}

// normalizePipelineTaskBody 按任务类型校验并清理各自必填字段。
// 只保留当前类型用得到的字段，避免切换类型后残留值影响审批判断。
// 返回 blocked=true 表示命中命令黑名单（调用方据此返回 [blocked] 而不是 [denied]）。
func normalizePipelineTaskBody(t *PipelineTask) (blocked bool, err error) {
	switch t.Type {
	case PipelineTaskUpload, PipelineTaskDownload:
		t.Script = ""
		t.WorkDir = ""
		t.S3 = ""
		t.PromptVars = nil
		t.OutputVar = ""
		t.LocalPath = strings.TrimSpace(t.LocalPath)
		t.RemotePath = strings.TrimSpace(t.RemotePath)
		if t.LocalPath == "" {
			return false, fmt.Errorf("必须填写本机路径")
		}
		if t.RemotePath == "" {
			return false, fmt.Errorf("必须填写远端路径")
		}
		// 路径里出现换行/分号等字符时，说明多半是想拼命令，直接拒绝
		if invalidPipelinePath(t.LocalPath) || invalidPipelinePath(t.RemotePath) {
			return false, fmt.Errorf("路径含非法字符（不允许换行、分号、反引号、$() 等）")
		}
		// 敏感路径在保存时就拦下，避免等到审批/执行才发现；含变量的路径执行前还会再查一次
		if pathBlocked(t.RemotePath) {
			return true, fmt.Errorf("远端路径命中敏感路径: %s", t.RemotePath)
		}
		if t.Type == PipelineTaskDownload && pathBlocked(t.LocalPath) {
			return true, fmt.Errorf("本机路径命中敏感路径: %s", t.LocalPath)
		}
		return false, nil
	case PipelineTaskS3Upload, PipelineTaskS3Download:
		t.Script = ""
		t.WorkDir = ""
		t.Server = ""
		t.URL = ""
		t.PromptVars = nil
		t.OutputVar = ""
		t.S3 = strings.TrimSpace(t.S3)
		t.LocalPath = strings.TrimSpace(t.LocalPath)
		// 对象键可以为空前缀（上传到桶根 / 下载整个前缀），但不能带换行等拼命令字符
		t.RemotePath = strings.TrimSpace(t.RemotePath)
		if t.S3 == "" {
			return false, fmt.Errorf("必须选择 S3 配置")
		}
		if t.LocalPath == "" {
			return false, fmt.Errorf("必须填写本机路径")
		}
		if t.Type == PipelineTaskS3Download && t.RemotePath == "" {
			return false, fmt.Errorf("必须填写对象键或前缀")
		}
		if invalidPipelinePath(t.LocalPath) || strings.ContainsAny(t.RemotePath, "\n\r;`|&$(){}<>\"'") {
			return false, fmt.Errorf("路径含非法字符（不允许换行、分号、反引号、$() 等）")
		}
		if t.Type == PipelineTaskS3Download && pathBlocked(t.LocalPath) {
			return true, fmt.Errorf("本机路径命中敏感路径: %s", t.LocalPath)
		}
		return false, nil
	case PipelineTaskWait:
		t.Script = ""
		t.WorkDir = ""
		t.LocalPath = ""
		t.RemotePath = ""
		t.S3 = ""
		t.URL = ""
		t.Message = ""
		t.PromptVars = nil
		t.OutputVar = ""
		if t.WaitSecs <= 0 {
			return false, fmt.Errorf("等待秒数必须大于 0")
		}
		if t.WaitSecs > 3600 {
			return false, fmt.Errorf("等待秒数最多 3600")
		}
		if t.TimeoutSecs < t.WaitSecs {
			t.TimeoutSecs = t.WaitSecs + 5
		}
		return false, nil
	case PipelineTaskApprove:
		// 人工卡点：清空执行型字段；说明优先用 Message，兼容把文案写在 Script 里
		t.WorkDir = ""
		t.LocalPath = ""
		t.RemotePath = ""
		t.S3 = ""
		t.URL = ""
		t.Server = ""
		t.WaitSecs = 0
		t.OutputVar = ""
		msg := strings.TrimSpace(t.Message)
		if msg == "" {
			msg = strings.TrimSpace(t.Script)
		}
		t.Message = msg
		t.Script = ""
		if t.Message == "" {
			t.Message = "请人工确认后继续"
		}
		if len([]rune(t.Message)) > 500 {
			return false, fmt.Errorf("卡点说明最长 500 字")
		}
		t.PromptVars = normalizePromptVars(t.PromptVars)
		if t.TimeoutSecs <= 0 {
			t.TimeoutSecs = 1800 // 默认等人 30 分钟
		}
		if t.TimeoutSecs < 60 {
			return false, fmt.Errorf("人工卡点超时至少 60 秒")
		}
		if t.TimeoutSecs > 86400 {
			return false, fmt.Errorf("人工卡点超时最多 24 小时")
		}
		t.Retry = 0
		return false, nil
	case PipelineTaskHTTP:
		t.PromptVars = nil
		t.OutputVar = ""
		t.Script = ""
		t.WorkDir = ""
		t.LocalPath = ""
		t.RemotePath = ""
		t.S3 = ""
		t.URL = strings.TrimSpace(t.URL)
		if t.URL == "" {
			return false, fmt.Errorf("必须填写检查地址")
		}
		if !strings.HasPrefix(t.URL, "http://") && !strings.HasPrefix(t.URL, "https://") {
			return false, fmt.Errorf("检查地址必须以 http:// 或 https:// 开头")
		}
		if strings.ContainsAny(t.URL, "\n\r") {
			return false, fmt.Errorf("检查地址不能包含换行")
		}
		t.Method = strings.ToUpper(strings.TrimSpace(t.Method))
		if t.Method == "" {
			t.Method = "GET"
		}
		if t.Method != "GET" && t.Method != "HEAD" {
			return false, fmt.Errorf("方法仅支持 GET / HEAD")
		}
		if t.ExpectStatus <= 0 {
			t.ExpectStatus = 200
		}
		if t.ExpectStatus > 599 {
			return false, fmt.Errorf("期望状态码非法: %d", t.ExpectStatus)
		}
		return false, nil
	default:
		t.Script = strings.TrimSpace(t.Script)
		t.S3 = ""
		t.PromptVars = nil
		t.OutputVar = strings.TrimSpace(t.OutputVar)
		if t.OutputVar != "" && !validPipelineVarKey(t.OutputVar) {
			return false, fmt.Errorf("outputVar 非法：仅允许字母数字下划线，且不能以数字开头")
		}
		if t.Script == "" {
			return false, fmt.Errorf("脚本为空")
		}
		if len(t.Script) > 128*1024 {
			return false, fmt.Errorf("脚本超过 128 KiB")
		}
		if hit, why := lethalBlocked(t.Script); hit {
			return true, fmt.Errorf("%s", why)
		}
		if hit, why := commandBlocked(t.Script); hit {
			return true, fmt.Errorf("%s", why)
		}
		return false, nil
	}
}

func validPipelineVarKey(k string) bool {
	k = strings.TrimSpace(k)
	if k == "" || len(k) > 64 {
		return false
	}
	for i, r := range k {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			continue
		}
		if r >= '0' && r <= '9' && i > 0 {
			continue
		}
		return false
	}
	return true
}

func normalizePromptVars(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		k := strings.TrimSpace(raw)
		if !validPipelineVarKey(k) {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
		if len(out) >= 20 {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func lastNonEmptyOutputLine(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if line != "" {
			return line
		}
	}
	return ""
}

// invalidPipelinePath 路径里不允许出现的字符：能拼出额外命令或换行的都要拦
func invalidPipelinePath(p string) bool {
	return strings.ContainsAny(p, "\n\r;`|&$(){}<>\"'")
}

// cleanPipelineNotes 只保留有对应变量的备注：去掉空备注、孤儿备注，并限制单条长度
func cleanPipelineNotes(notes, vars map[string]string) map[string]string {
	if len(notes) == 0 || len(vars) == 0 {
		return nil
	}
	out := make(map[string]string, len(notes))
	for k, v := range notes {
		key := strings.TrimSpace(k)
		if _, ok := vars[key]; !ok {
			continue
		}
		note := strings.TrimSpace(v)
		if note == "" {
			continue
		}
		if r := []rune(note); len(r) > 200 {
			note = string(r[:200])
		}
		out[key] = note
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// expandPipelineVars 替换 ${KEY}：先查流水线变量，再查任务环境变量，最后查系统环境
func expandPipelineVars(text string, vars map[string]string, extra map[string]string) string {
	if !strings.Contains(text, "${") {
		return text
	}
	return pipelineVarUseRe.ReplaceAllStringFunc(text, func(m string) string {
		key := pipelineVarUseRe.FindStringSubmatch(m)[1]
		if extra != nil {
			if v, ok := extra[key]; ok {
				return v
			}
		}
		if vars != nil {
			if v, ok := vars[key]; ok {
				return v
			}
		}
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return m
	})
}

func (s *Service) emitPipelineChanged(id string) {
	if s.emit == nil {
		return
	}
	s.emit("pipeline:changed", map[string]any{"id": id})
}
