package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// 流水线审批预览动作
const (
	PipelinePreviewCreate = "create"
	PipelinePreviewUpdate = "update"
	PipelinePreviewDelete = "delete"
	PipelinePreviewRun    = "run"
)

// 预览变更标记类型
const (
	PipelineMarkAdded    = "added"
	PipelineMarkRemoved  = "removed"
	PipelineMarkModified = "modified"
)

// PipelineFieldDiff 单个字段的变更明细：审批预览里高亮「改了哪一项」，
// Key 供前端定位高亮位置，Old/New 直接展示给审批人对比。
type PipelineFieldDiff struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// PipelineMark 审批预览中的变更标记；Task 为 -1 表示标记整个阶段
type PipelineMark struct {
	Stage int    `json:"stage"`
	Task  int    `json:"task"`
	Kind  string `json:"kind"`
	Note  string `json:"note,omitempty"`
	// Fields 本次改动涉及的字段明细（仅 modified 有值），用于逐项高亮与对比
	Fields []PipelineFieldDiff `json:"fields,omitempty"`
}

// PipelineApprovalPreview 审批面板可视化预览：
// Pipeline 为拟生效结构（删除/运行时为被操作结构），Current 仅在更新时提供变更前结构
type PipelineApprovalPreview struct {
	Action   string         `json:"action"`
	Pipeline Pipeline       `json:"pipeline"`
	Current  *Pipeline      `json:"current,omitempty"`
	Marks    []PipelineMark `json:"marks"`
	OldMarks []PipelineMark `json:"oldMarks,omitempty"`
	Changes  []string       `json:"changes"`
	// Warnings 变量展开后的高风险提示（sudo、删目录、改服务、推送等），供审批人判断
	Warnings []string `json:"warnings,omitempty"`
	// Blocked 非空表示展开后命中永久黑名单：该调用不经审批直接拒绝
	Blocked string `json:"blocked,omitempty"`
	// Fingerprint 审批时流水线定义的指纹，执行前比对，防止审批后被改写
	Fingerprint string `json:"fingerprint,omitempty"`
	// Note 数据来源说明（审计回放时提示结构来自脱敏参数，非审批快照）
	Note  string `json:"note,omitempty"`
	Error string `json:"error,omitempty"`
}

// Risky 是否需要以「高风险」样式提示审批人
func (p *PipelineApprovalPreview) Risky() bool {
	return p != nil && (len(p.Warnings) > 0 || p.Blocked != "")
}

// riskyScriptRules 展开后仍允许执行、但需要审批人重点看的高风险动作
var riskyScriptRules = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`(?i)\bsudo\b`), "使用了 sudo 提权"},
	{regexp.MustCompile(`(?i)\brm\s+-[a-zA-Z]*r[a-zA-Z]*f?[a-zA-Z]*\s+\S`), "递归删除目录"},
	{regexp.MustCompile(`(?i)\b(systemctl|service)\s+(stop|disable|restart|mask)\b`), "改动系统服务状态"},
	{regexp.MustCompile(`(?i)\b(kill|pkill|killall)\b`), "终止进程"},
	{regexp.MustCompile(`(?i)\bdocker\s+(rm|rmi|prune|stop|kill)\b`), "删除/停止容器"},
	{regexp.MustCompile(`(?i)\bkubectl\s+delete\b`), "删除 K8s 资源"},
	{regexp.MustCompile(`(?i)\b(chmod|chown)\s+-R\b`), "递归修改权限/属主"},
	{regexp.MustCompile(`(?i)\bgit\s+(push\s+.*--force|reset\s+--hard|clean\s+-[a-zA-Z]*f)\b`), "强制推送或丢弃 git 改动"},
	{regexp.MustCompile(`(?i)\b(curl|wget|scp|rsync|nc|ncat)\b`), "有网络下载/外传动作"},
	{regexp.MustCompile(`(?i)\b(apt|apt-get|yum|dnf|brew|pip3?|npm|pnpm|yarn)\s+(install|add|uninstall|remove|upgrade)\b`), "安装/卸载软件包"},
	{regexp.MustCompile(`(?i)>\s*/(etc|usr|var|boot|opt)/`), "覆写系统目录文件"},
	{regexp.MustCompile(`(?i)\bDROP\s+TABLE\b`), "删除数据表"},
	{regexp.MustCompile(`(?i)\b(ALTER|UPDATE|DELETE)\b`), "改动数据库数据/结构"},
	{regexp.MustCompile(`(?i)\b(shutdown|reboot|halt|poweroff)\b`), "关机/重启"},
	{regexp.MustCompile(`(?i)(authorized_keys|\.ssh/|crontab|/etc/cron|systemd/system/|/etc/sudoers|\.bashrc|\.zshrc|/etc/profile)`), "写入登录自启或提权配置"},
}

// pipelineScriptRisks 扫描展开后的脚本，返回去重后的风险说明。
// 注意：{{vault:id}} 只提示“引用了凭据”，绝不解密——审批人也不该在面板里看到明文。
func pipelineScriptRisks(stages []PipelineStage, variables map[string]string) (warnings []string, blocked string) {
	warnings = []string{}
	varUsesVault := false
	for _, v := range variables {
		if strings.Contains(v, "{{vault:") {
			varUsesVault = true
			break
		}
	}
	for si := range stages {
		for ti := range stages[si].Tasks {
			t := stages[si].Tasks[ti]
			script := expandPipelineVars(t.Script, variables, t.Env)
			if hit, why := lethalBlocked(script); hit {
				return warnings, fmt.Sprintf("阶段「%s」任务「%s」变量展开后%s", stages[si].Name, t.Name, why)
			}
			if hit, why := commandBlocked(script); hit {
				return warnings, fmt.Sprintf("阶段「%s」任务「%s」变量展开后%s", stages[si].Name, t.Name, why)
			}
			for _, rule := range riskyScriptRules {
				if rule.re.MatchString(script) {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：%s", stages[si].Name, t.Name, rule.why))
				}
			}
			// 文件任务必须让审批人看到实际路径；敏感路径直接判为阻止
			if t.Type == PipelineTaskUpload || t.Type == PipelineTaskDownload {
				local := expandPipelineVars(t.LocalPath, variables, t.Env)
				remote := expandPipelineVars(t.RemotePath, variables, t.Env)
				if pathBlocked(local) || pathBlocked(remote) {
					return warnings, fmt.Sprintf("阶段「%s」任务「%s」变量展开后命中敏感路径", stages[si].Name, t.Name)
				}
				if t.Type == PipelineTaskUpload {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：向服务器 %s 上传 %s → %s", stages[si].Name, t.Name, t.Server, local, remote))
				} else {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：从服务器 %s 下载 %s → %s", stages[si].Name, t.Name, t.Server, remote, local))
				}
			}
			if t.Type == PipelineTaskHTTP {
				url := expandPipelineVars(t.URL, variables, t.Env)
				warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：请求 %s %s（期望 %d）", stages[si].Name, t.Name, t.Method, url, t.ExpectStatus))
			}
			if t.Type == PipelineTaskS3Upload || t.Type == PipelineTaskS3Download {
				local := expandPipelineVars(t.LocalPath, variables, t.Env)
				key := expandPipelineVars(t.RemotePath, variables, t.Env)
				if t.Type == PipelineTaskS3Download && pathBlocked(local) {
					return warnings, fmt.Sprintf("阶段「%s」任务「%s」的下载目标命中敏感路径", stages[si].Name, t.Name)
				}
				if t.Type == PipelineTaskS3Upload {
					// 让审批人看到最终对象键：前缀以 / 结尾时保留文件名，否则就是该键本身
					target := displayOr(key, "（桶根）")
					if resolved := s3UploadFileKey(key, local); resolved != strings.Trim(strings.TrimSpace(key), "/") {
						target = fmt.Sprintf("%s（对象键：%s）", displayOr(key, "（桶根）"), resolved)
					}
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：上传 %s → S3 %s / %s", stages[si].Name, t.Name, local, t.S3, target))
				} else {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：从 S3 %s / %s 下载 → %s", stages[si].Name, t.Name, t.S3, displayOr(key, "（整桶）"), local))
				}
			}
			if usesVaultPlaceholder(t) {
				warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：引用了凭据库占位符，执行时本机解密、不在面板展示明文", stages[si].Name, t.Name))
			}
		}
	}
	if varUsesVault {
		warnings = append(warnings, "流水线变量引用了凭据库占位符，执行时本机解密、不在面板展示明文")
	}
	return dedupeStrings(warnings), ""
}

// usesVaultPlaceholder 任务脚本 / 工作目录 / 文件路径 / 检查地址 / 环境变量是否引用了凭据库
func usesVaultPlaceholder(t PipelineTask) bool {
	for _, text := range []string{t.Script, t.WorkDir, t.LocalPath, t.RemotePath, t.URL} {
		if strings.Contains(text, "{{vault:") {
			return true
		}
	}
	for _, v := range t.Env {
		if strings.Contains(v, "{{vault:") {
			return true
		}
	}
	return false
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// pipelineFingerprint 流水线定义指纹（不含创建/更新时间）
func pipelineFingerprint(p Pipeline) string {
	doc := struct {
		ID          string            `json:"id"`
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Enabled     bool              `json:"enabled"`
		AllowAIRun  bool              `json:"allowAIRun"`
		Variables   map[string]string `json:"variables"`
		Stages      []PipelineStage   `json:"stages"`
	}{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Enabled:     p.Enabled,
		AllowAIRun:  p.AllowAIRun,
		Variables:   p.Variables,
		Stages:      p.Stages,
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type approvedPipelineRun struct {
	fingerprint string
	at          time.Time
}

// rememberApprovedRun 记录审批通过时的流水线指纹
func (s *Service) rememberApprovedRun(id, fingerprint string) {
	if id == "" || fingerprint == "" {
		return
	}
	s.pipelineApprovalMu.Lock()
	defer s.pipelineApprovalMu.Unlock()
	if s.approvedRuns == nil {
		s.approvedRuns = map[string]approvedPipelineRun{}
	}
	// 顺手清理 10 分钟前的记录，避免长期占用
	for k, v := range s.approvedRuns {
		if time.Since(v.at) > 10*time.Minute {
			delete(s.approvedRuns, k)
		}
	}
	s.approvedRuns[id] = approvedPipelineRun{fingerprint: fingerprint, at: time.Now()}
}

// consumeApprovedRun 取出并删除审批记录；返回是否存在
func (s *Service) consumeApprovedRun(id string) (string, bool) {
	s.pipelineApprovalMu.Lock()
	defer s.pipelineApprovalMu.Unlock()
	v, ok := s.approvedRuns[id]
	if !ok {
		return "", false
	}
	delete(s.approvedRuns, id)
	return v.fingerprint, true
}

// pipelineApprovalPreview 按工具与入参构建可视化预览；非流水线工具返回 nil
func (s *Service) pipelineApprovalPreview(tool string, params any) *PipelineApprovalPreview {
	switch tool {
	case "save_pipeline":
		a, ok := params.(SavePipelineArgs)
		if !ok {
			return nil
		}
		next, err := s.pipelineFromSaveArgs(a)
		if err != nil {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewCreate,
				Pipeline: Pipeline{Stages: []PipelineStage{}},
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    err.Error(),
			}
		}
		out := &PipelineApprovalPreview{
			Action:  PipelinePreviewCreate,
			Marks:   []PipelineMark{},
			Changes: []string{},
		}
		// 按真实保存路径先规范化一次：审批人看到的就是最终会落盘的默认值；
		// 结构不合法（缺名称/缺任务/命中黑名单）直接给出错误，不浪费一次审批
		newPipeline := strings.TrimSpace(next.ID) == ""
		norm, nerr := normalizePipeline(&next)
		if nerr != nil {
			out.Pipeline = maskPipeline(next)
			out.Error = strings.TrimPrefix(nerr.Error(), "[denied] ")
			if strings.Contains(nerr.Error(), "[blocked]") {
				out.Blocked = strings.TrimPrefix(nerr.Error(), "[blocked] ")
			}
			return out
		}
		if newPipeline {
			norm.ID = ""
		}
		out.Pipeline = maskPipeline(norm)
		// 目标服务器不存在时保存必然失败，提前让审批人看到
		if verr := s.validatePipelineServers(norm); verr != nil {
			out.Error = strings.TrimPrefix(verr.Error(), "[denied] ")
			return out
		}
		out.Warnings, out.Blocked = pipelineScriptRisks(norm.Stages, norm.Variables)
		if !newPipeline {
			cur, cerr := s.PipelineByID(norm.ID)
			if cerr == nil {
				out.Action = PipelinePreviewUpdate
				out.Current = &cur
				out.Marks, out.OldMarks, out.Changes = diffPipelines(cur, norm)
				return out
			}
			// id 不存在：按新建处理，避免审批面板展示空对比
			out.Changes = append(out.Changes, "未找到流水线 "+norm.ID+"，将按新建保存")
			out.Pipeline.ID = ""
		}
		out.Marks, _, out.Changes = diffPipelines(Pipeline{}, norm)
		out.OldMarks = nil
		return out
	case "delete_pipeline":
		a, ok := params.(DeletePipelineArgs)
		if !ok {
			return nil
		}
		cur, err := s.PipelineByID(a.ID)
		if err != nil {
			return nil
		}
		marks := make([]PipelineMark, 0, len(cur.Stages))
		for i := range cur.Stages {
			marks = append(marks, PipelineMark{Stage: i, Task: -1, Kind: PipelineMarkRemoved, Note: "整个阶段将被删除"})
		}
		return &PipelineApprovalPreview{
			Action:   PipelinePreviewDelete,
			Pipeline: cur,
			Marks:    marks,
			Changes:  []string{"删除后不可恢复，历史运行记录会保留"},
		}
	case "run_pipeline":
		a, ok := params.(RunPipelineArgs)
		if !ok {
			return nil
		}
		cur, err := s.PipelineByID(a.ID)
		if err != nil {
			return nil
		}
		if cur.Tampered {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewRun,
				Pipeline: cur,
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    "该流水线的定义在平台外被修改过，已暂停运行；请先在流水线页面确认改动",
			}
		}
		if !cur.Enabled {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewRun,
				Pipeline: cur,
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    "流水线已停用，运行会被拒绝；请先在流水线列表启用",
			}
		}
		if !cur.AllowAIRun {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewRun,
				Pipeline: cur,
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    "该流水线未开启「允许 AI 运行」，MCP 无法运行；请人在界面运行或先在配置里开启",
			}
		}
		warnings, blocked := pipelineScriptRisks(cur.Stages, cur.Variables)
		return &PipelineApprovalPreview{
			Action:      PipelinePreviewRun,
			Pipeline:    cur,
			Marks:       []PipelineMark{},
			Changes:     []string{},
			Warnings:    warnings,
			Blocked:     blocked,
			Fingerprint: pipelineFingerprint(cur),
		}
	default:
		return nil
	}
}

// PreviewPipelineAudit 用审计记录里的参数还原可视化预览（审计详情用）。
// 审计参数已脱敏：save_pipeline 只能还原结构，脚本内容以占位说明代替；
// run/delete 只记录了 pipeline_id，按当前定义渲染并明确提示。
func (s *Service) PreviewPipelineAudit(tool, paramsJSON string) *PipelineApprovalPreview {
	tool = strings.TrimSpace(tool)
	paramsJSON = strings.TrimSpace(paramsJSON)
	switch tool {
	case "save_pipeline":
		var a SavePipelineArgs
		if paramsJSON == "" || json.Unmarshal([]byte(paramsJSON), &a) != nil {
			return nil
		}
		out := &PipelineApprovalPreview{
			Action:  PipelinePreviewCreate,
			Marks:   []PipelineMark{},
			Changes: []string{},
			Note:    "按审计参数还原结构；脚本内容未写入审计，任务详情里只能看到占位说明",
		}
		if a.ID != nil && strings.TrimSpace(*a.ID) != "" {
			out.Action = PipelinePreviewUpdate
		}
		next, err := s.pipelineFromSaveArgs(a)
		if err != nil {
			out.Pipeline = Pipeline{Stages: []PipelineStage{}}
			out.Error = err.Error()
			return out
		}
		norm, nerr := normalizePipeline(&next)
		if nerr != nil {
			out.Pipeline = maskPipeline(next)
			out.Error = strings.TrimPrefix(nerr.Error(), "[denied] ")
			return out
		}
		// 审计里没有真实 id，避免把当前同名流水线与这次记录混在一起
		norm.ID = ""
		out.Pipeline = maskPipeline(withAuditScriptPlaceholder(norm))
		return out
	case "run_pipeline", "delete_pipeline":
		id := ""
		action := PipelinePreviewRun
		if tool == "run_pipeline" {
			var a RunPipelineArgs
			if paramsJSON == "" || json.Unmarshal([]byte(paramsJSON), &a) != nil {
				return nil
			}
			id = a.ID
		} else {
			var a DeletePipelineArgs
			if paramsJSON == "" || json.Unmarshal([]byte(paramsJSON), &a) != nil {
				return nil
			}
			id = a.ID
			action = PipelinePreviewDelete
		}
		cur, err := s.PipelineByID(id)
		if err != nil {
			return &PipelineApprovalPreview{
				Action:   action,
				Pipeline: Pipeline{Stages: []PipelineStage{}},
				Marks:    []PipelineMark{},
				Changes:  []string{"流水线已不存在，审计参数里只有 id，无法还原结构"},
			}
		}
		out := &PipelineApprovalPreview{
			Action:   action,
			Pipeline: cur,
			Marks:    []PipelineMark{},
			Changes:  []string{},
			Note:     "按当前定义渲染；审计只记录了 pipeline_id，实际执行时可能是当时的版本",
		}
		if action == PipelinePreviewDelete {
			marks := make([]PipelineMark, 0, len(cur.Stages))
			for i := range cur.Stages {
				marks = append(marks, PipelineMark{Stage: i, Task: -1, Kind: PipelineMarkRemoved, Note: "整个阶段将被删除"})
			}
			out.Marks = marks
			return out
		}
		out.Warnings, out.Blocked = pipelineScriptRisks(cur.Stages, cur.Variables)
		out.Fingerprint = pipelineFingerprint(cur)
		return out
	default:
		return nil
	}
}

// auditScriptPlaceholder 审计未保存脚本明文时的占位说明
const auditScriptPlaceholder = "（脚本内容未写入审计，仅保留结构与配置）"

// withAuditScriptPlaceholder 把审计脱敏后的脚本占位替换成可读说明，避免详情里显示 [REDACTED]
func withAuditScriptPlaceholder(p Pipeline) Pipeline {
	for i := range p.Stages {
		for j := range p.Stages[i].Tasks {
			if strings.TrimSpace(p.Stages[i].Tasks[j].Script) == "[REDACTED]" {
				p.Stages[i].Tasks[j].Script = auditScriptPlaceholder
			}
		}
	}
	return p
}

// diffPipelines 结构对比：marks 标记新结构，oldMarks 标记旧结构
func diffPipelines(cur, next Pipeline) (marks, oldMarks []PipelineMark, changes []string) {
	marks = []PipelineMark{}
	oldMarks = []PipelineMark{}
	changes = []string{}
	if strings.TrimSpace(cur.Name) != strings.TrimSpace(next.Name) {
		changes = append(changes, fmt.Sprintf("名称：%s → %s", displayOr(cur.Name, "—"), displayOr(next.Name, "—")))
	}
	if strings.TrimSpace(cur.Description) != strings.TrimSpace(next.Description) {
		changes = append(changes, "说明："+displayOr(cur.Description, "（空）")+" → "+displayOr(next.Description, "（空）"))
	}
	if cur.Enabled != next.Enabled {
		changes = append(changes, fmt.Sprintf("启用状态：%s → %s", yesNo(cur.Enabled), yesNo(next.Enabled)))
	}
	if cur.AllowAIRun != next.AllowAIRun {
		note := fmt.Sprintf("允许 AI 运行：%s → %s", yesNo(cur.AllowAIRun), yesNo(next.AllowAIRun))
		if cur.AllowAIRun && !next.AllowAIRun {
			// AI 改过流水线后，人工开启的授权会自动失效，审批人要能看到这一点
			note += "（AI 保存会关闭该授权，需要人工重新开启）"
		}
		changes = append(changes, note)
	}
	changes = append(changes, diffVariables(cur.Variables, next.Variables)...)
	for i := 0; i < len(next.Stages); i++ {
		ns := next.Stages[i]
		if i >= len(cur.Stages) {
			marks = append(marks, PipelineMark{Stage: i, Task: -1, Kind: PipelineMarkAdded, Note: "新增阶段"})
			continue
		}
		cs := cur.Stages[i]
		// 阶段级设置（名称/执行方式/并发上限/容错）任一项变化都要让审批人看到，
		// 尤其是 mode 被改成 serial 或加上 ignoreFailure：执行语义变了但任务列表可能一模一样
		if stageFields := diffStageFields(cs, ns); len(stageFields) > 0 {
			marks = append(marks, PipelineMark{
				Stage: i, Task: -1, Kind: PipelineMarkModified,
				Note:   "阶段设置：" + strings.Join(fieldLabels(stageFields), "、"),
				Fields: stageFields,
			})
		}
		for j := 0; j < len(ns.Tasks); j++ {
			if j >= len(cs.Tasks) {
				marks = append(marks, PipelineMark{Stage: i, Task: j, Kind: PipelineMarkAdded, Note: "新增任务"})
				continue
			}
			if fields := diffTaskFields(cs.Tasks[j], ns.Tasks[j]); len(fields) > 0 {
				marks = append(marks, PipelineMark{
					Stage: i, Task: j, Kind: PipelineMarkModified,
					Note:   strings.Join(fieldLabels(fields), "、") + " 有改动",
					Fields: fields,
				})
			}
		}
		for j := len(ns.Tasks); j < len(cs.Tasks); j++ {
			oldMarks = append(oldMarks, PipelineMark{Stage: i, Task: j, Kind: PipelineMarkRemoved, Note: "该任务将被删除"})
		}
	}
	for i := len(next.Stages); i < len(cur.Stages); i++ {
		oldMarks = append(oldMarks, PipelineMark{Stage: i, Task: -1, Kind: PipelineMarkRemoved, Note: "整个阶段将被删除"})
	}
	return marks, oldMarks, changes
}

// diffVariables 对比流水线变量集合
func diffVariables(cur, next map[string]string) []string {
	out := []string{}
	keys := map[string]struct{}{}
	for k := range cur {
		keys[k] = struct{}{}
	}
	for k := range next {
		keys[k] = struct{}{}
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		cv, cok := cur[k]
		nv, nok := next[k]
		switch {
		case !cok && nok:
			out = append(out, fmt.Sprintf("变量 %s 新增：%s", k, clipValue(nv)))
		case cok && !nok:
			out = append(out, fmt.Sprintf("变量 %s 移除：%s", k, clipValue(cv)))
		case cv != nv:
			out = append(out, fmt.Sprintf("变量 %s：%s → %s", k, clipValue(cv), clipValue(nv)))
		}
	}
	return out
}

// clipValue 单行展示变量值，避免长文本把变更条撑爆
func clipValue(v string) string {
	v = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(v), "\r\n", " "), "\n", " ")
	if v == "" {
		return "（空）"
	}
	return clip(v, 60)
}

// diffStageFields 对比阶段级设置；字段顺序固定，方便审批页稳定展示
func diffStageFields(a, b PipelineStage) []PipelineFieldDiff {
	out := []PipelineFieldDiff{}
	add := func(key, label, oldV, newV string) {
		if oldV == newV {
			return
		}
		out = append(out, PipelineFieldDiff{Key: key, Label: label, Old: oldV, New: newV})
	}
	add("name", "阶段名", displayOr(a.Name, "—"), displayOr(b.Name, "—"))
	add("mode", "执行方式", stageModeLabel(a.Mode), stageModeLabel(b.Mode))
	add("maxParallel", "并发上限", stageParallelLabel(a.MaxParallel), stageParallelLabel(b.MaxParallel))
	add("ignoreFailure", "失败后继续", yesNo(a.IgnoreFailure), yesNo(b.IgnoreFailure))
	return out
}

func stageModeLabel(m string) string {
	if normalizeStageMode(m) == StageModeSerial {
		return "顺序执行"
	}
	return "并行执行"
}

func stageParallelLabel(n int) string {
	if n <= 0 {
		return "不限"
	}
	return fmt.Sprintf("最多 %d 个", n)
}

// diffTaskFields 逐字段对比任务，返回变更明细（旧值 → 新值），供审批预览高亮
func diffTaskFields(a, b PipelineTask) []PipelineFieldDiff {
	out := []PipelineFieldDiff{}
	add := func(key, label, oldV, newV string) {
		out = append(out, PipelineFieldDiff{Key: key, Label: label, Old: oldV, New: newV})
	}
	if strings.TrimSpace(a.Name) != strings.TrimSpace(b.Name) {
		add("name", "任务名", displayOr(a.Name, "—"), displayOr(b.Name, "—"))
	}
	if normalizePipelineTaskType(a.Type) != normalizePipelineTaskType(b.Type) {
		// 类型值交给前端翻译成中文，后端只给标识
		add("type", "执行位置", displayOr(normalizePipelineTaskType(a.Type), "—"), displayOr(normalizePipelineTaskType(b.Type), "—"))
	}
	if strings.TrimSpace(a.Server) != strings.TrimSpace(b.Server) {
		add("server", "目标服务器", displayOr(a.Server, "—"), displayOr(b.Server, "—"))
	}
	if strings.TrimSpace(a.S3) != strings.TrimSpace(b.S3) {
		add("s3", "S3 配置", displayOr(a.S3, "—"), displayOr(b.S3, "—"))
	}
	if strings.TrimSpace(a.LocalPath) != strings.TrimSpace(b.LocalPath) {
		add("localPath", "本机路径", displayOr(a.LocalPath, "—"), displayOr(b.LocalPath, "—"))
	}
	if strings.TrimSpace(a.RemotePath) != strings.TrimSpace(b.RemotePath) {
		add("remotePath", "远端路径/对象键", displayOr(a.RemotePath, "—"), displayOr(b.RemotePath, "—"))
	}
	if a.Script != b.Script {
		add("script", "脚本", displayOr(a.Script, "（空）"), displayOr(b.Script, "（空）"))
	}
	if strings.TrimSpace(a.WorkDir) != strings.TrimSpace(b.WorkDir) {
		add("workdir", "工作目录", displayOr(a.WorkDir, "—"), displayOr(b.WorkDir, "—"))
	}
	if a.TimeoutSecs != b.TimeoutSecs {
		add("timeoutSecs", "超时", fmt.Sprintf("%d 秒", a.TimeoutSecs), fmt.Sprintf("%d 秒", b.TimeoutSecs))
	}
	if a.Retry != b.Retry {
		add("retry", "重试", fmt.Sprintf("%d 次", a.Retry), fmt.Sprintf("%d 次", b.Retry))
	}
	if a.ContinueOnFail != b.ContinueOnFail {
		add("continueOnFail", "失败继续", yesNo(a.ContinueOnFail), yesNo(b.ContinueOnFail))
	}
	if a.WaitSecs != b.WaitSecs {
		add("waitSecs", "等待时长", fmt.Sprintf("%d 秒", a.WaitSecs), fmt.Sprintf("%d 秒", b.WaitSecs))
	}
	if strings.TrimSpace(a.URL) != strings.TrimSpace(b.URL) {
		add("url", "检查地址", displayOr(a.URL, "—"), displayOr(b.URL, "—"))
	}
	if normalizeHTTPMethodValue(a.Method) != normalizeHTTPMethodValue(b.Method) {
		add("method", "请求方法", normalizeHTTPMethodValue(a.Method), normalizeHTTPMethodValue(b.Method))
	}
	if a.ExpectStatus != b.ExpectStatus {
		add("expectStatus", "期望状态码", fmt.Sprintf("%d", a.ExpectStatus), fmt.Sprintf("%d", b.ExpectStatus))
	}
	if a.IntervalSecs != b.IntervalSecs {
		add("intervalSecs", "重试间隔", fmt.Sprintf("%d 秒", a.IntervalSecs), fmt.Sprintf("%d 秒", b.IntervalSecs))
	}
	out = append(out, diffEnvFields(a.Env, b.Env)...)
	return out
}

// diffEnvFields 逐个环境变量对比，便于审批人直接看到哪一项被改
func diffEnvFields(a, b map[string]string) []PipelineFieldDiff {
	out := []PipelineFieldDiff{}
	keys := map[string]struct{}{}
	for k := range a {
		keys[k] = struct{}{}
	}
	for k := range b {
		keys[k] = struct{}{}
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		av, aok := a[k]
		bv, bok := b[k]
		if aok && bok && av == bv {
			continue
		}
		out = append(out, PipelineFieldDiff{
			Key:   "env:" + k,
			Label: "环境变量 " + k,
			Old:   displayOr(av, "（未设置）"),
			New:   displayOr(bv, "（未设置）"),
		})
	}
	return out
}

// fieldLabels 变更字段的中文名（用于汇总说明）
func fieldLabels(fields []PipelineFieldDiff) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Label)
	}
	return out
}

func sameEnv(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// normalizeHTTPMethodValue 与 normalizePipeline 的 method 兜底保持一致（默认 GET、大写）
func normalizeHTTPMethodValue(m string) string {
	m = strings.ToUpper(strings.TrimSpace(m))
	if m == "" {
		return "GET"
	}
	return m
}

func displayOr(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	return s
}

func yesNo(v bool) string {
	if v {
		return "启用"
	}
	return "停用"
}

// pipelineFieldSet 记录本次提交明确带了哪些流水线级字段。
// 更新时只有「没带」的字段才回退到现值，避免只提交 stages 的局部更新把名称/变量清空。
type pipelineFieldSet struct {
	Name          bool
	Description   bool
	Enabled       bool
	Variables     bool
	VariableNotes bool
}

// parseSavePipelineArgs 把 MCP 入参转换为待保存流水线（不做校验），供保存与审批预览共用。
// 「是否允许 AI 运行」不接受 MCP 传值：结构化字段已移除，yaml 里的同名字段也在此丢弃。
func parseSavePipelineArgs(a SavePipelineArgs) (Pipeline, pipelineFieldSet, error) {
	id := ""
	if a.ID != nil {
		id = strings.TrimSpace(*a.ID)
	}
	set := pipelineFieldSet{
		Name:          strings.TrimSpace(a.Name) != "",
		Description:   a.Description != nil,
		Enabled:       a.Enabled != nil,
		Variables:     a.Variables != nil,
		VariableNotes: a.VariableNotes != nil,
	}
	var p Pipeline
	if a.YAML != nil && strings.TrimSpace(*a.YAML) != "" {
		var doc pipelineDoc
		if err := yaml.Unmarshal([]byte(*a.YAML), &doc); err != nil {
			return Pipeline{}, set, fmt.Errorf("YAML 解析失败: %w", err)
		}
		// yaml 里写了哪些流水线级字段，只有写了的才覆盖现值
		var keys map[string]any
		if yaml.Unmarshal([]byte(*a.YAML), &keys) == nil {
			_, set.Name = keys["name"]
			_, set.Description = keys["description"]
			_, set.Enabled = keys["enabled"]
			_, set.Variables = keys["variables"]
			_, set.VariableNotes = keys["variableNotes"]
			set.Name = set.Name && strings.TrimSpace(doc.Name) != ""
			set.Variables = set.Variables && doc.Variables != nil
		}
		// AI 提交的 yaml 不能夹带「允许 AI 运行」，先清掉再转换
		doc.AllowAIRun = nil
		p = doc.toPipeline()
		p.ID = id
	} else {
		stages := make([]PipelineStage, 0, len(a.Stages))
		for _, st := range a.Stages {
			tasks := make([]PipelineTask, 0, len(st.Tasks))
			for _, t := range st.Tasks {
				tasks = append(tasks, PipelineTask{
					Name:           t.Name,
					Type:           normalizePipelineTaskType(t.Type),
					Server:         t.Server,
					S3:             t.S3,
					Script:         t.Script,
					WorkDir:        t.WorkDir,
					TimeoutSecs:    t.TimeoutSecs,
					Retry:          t.Retry,
					ContinueOnFail: t.ContinueOnFail,
					LocalPath:      t.LocalPath,
					RemotePath:     t.RemotePath,
					WaitSecs:       t.WaitSecs,
					Message:        t.Message,
					PromptVars:     t.PromptVars,
					OutputVar:      t.OutputVar,
					URL:            t.URL,
					Method:         t.Method,
					ExpectStatus:   t.ExpectStatus,
					IntervalSecs:   t.IntervalSecs,
					Env:            t.Env,
					EnvNotes:       t.EnvNotes,
				})
			}
			stage := PipelineStage{Name: st.Name, Tasks: tasks}
			if st.Mode != nil {
				stage.Mode = *st.Mode
			}
			if st.MaxParallel != nil {
				stage.MaxParallel = *st.MaxParallel
			}
			if st.IgnoreFailure != nil {
				stage.IgnoreFailure = *st.IgnoreFailure
			}
			stages = append(stages, stage)
		}
		enabled := true
		if a.Enabled != nil {
			enabled = *a.Enabled
		}
		desc := ""
		if a.Description != nil {
			desc = *a.Description
		}
		p = Pipeline{
			ID:            id,
			Name:          a.Name,
			Description:   desc,
			Enabled:       enabled,
			Variables:     a.Variables,
			VariableNotes: a.VariableNotes,
			Stages:        stages,
		}
	}
	// name/description/enabled 显式传入时覆盖 YAML 中的值
	if strings.TrimSpace(a.Name) != "" {
		p.Name = strings.TrimSpace(a.Name)
		set.Name = true
	}
	if a.Description != nil {
		p.Description = strings.TrimSpace(*a.Description)
		set.Description = true
	}
	if a.Enabled != nil {
		p.Enabled = *a.Enabled
		set.Enabled = true
	}
	// 「是否允许 AI 运行」只能由人在界面设置，MCP 入口一律不采纳
	p.AllowAIRun = false
	return p, set, nil
}

// pipelineFromSaveArgs 解析 MCP 提交的流水线定义。
// 「允许 AI 运行」只能由人在界面开启：MCP 的保存（新建或更新）落盘前一律置为关闭，
// 因此一条流水线被 AI 改过之后，之前人工打开的授权会自动失效，需要人重新确认。
// 更新时未提交的流水线级字段（名称/说明/启用/变量）沿用现值，支持只改 stages 的局部提交。
func (s *Service) pipelineFromSaveArgs(a SavePipelineArgs) (Pipeline, error) {
	p, set, err := parseSavePipelineArgs(a)
	if err != nil {
		return Pipeline{}, err
	}
	p.AllowAIRun = false
	// AI 不能配置定时调度：save_pipeline 不接受 schedule 字段。
	// 若这条流水线原本是人开的定时，AI 改过定义就自动停用（cron 表达式保留，人可一键重开）——
	// 否则把危险脚本改进去，就能借已有的定时在无人盯守时触发。
	p.Schedule = nil
	if id := strings.TrimSpace(p.ID); id != "" {
		if cur, cerr := s.PipelineByID(id); cerr == nil {
			if !set.Name {
				p.Name = cur.Name
			}
			if !set.Description {
				p.Description = cur.Description
			}
			if !set.Enabled {
				p.Enabled = cur.Enabled
			}
			if !set.Variables {
				p.Variables = cur.Variables
			}
			if !set.VariableNotes {
				p.VariableNotes = cur.VariableNotes
			}
			if cur.Schedule != nil {
				sc := *cur.Schedule
				sc.Enabled = false
				p.Schedule = &sc
			}
		}
	}
	return p, nil
}
