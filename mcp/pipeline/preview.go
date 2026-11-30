package pipeline

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"TNexus/mcp/policy"
	objs3 "TNexus/mcp/s3"
)

// auditScriptPlaceholder 审计未保存脚本明文时的占位说明
const auditScriptPlaceholder = "（脚本内容未写入审计，仅保留结构与配置）"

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
func ScriptRisks(stages []Stage, variables map[string]string) (warnings []string, blocked string) {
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
			script := ExpandVars(t.Script, variables, t.Env)
			if hit, why := policy.LethalBlocked(script); hit {
				return warnings, fmt.Sprintf("阶段「%s」任务「%s」变量展开后%s", stages[si].Name, t.Name, why)
			}
			if hit, why := policy.CommandBlocked(script); hit {
				return warnings, fmt.Sprintf("阶段「%s」任务「%s」变量展开后%s", stages[si].Name, t.Name, why)
			}
			for _, rule := range riskyScriptRules {
				if rule.re.MatchString(script) {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：%s", stages[si].Name, t.Name, rule.why))
				}
			}
			// 文件任务必须让审批人看到实际路径；敏感路径直接判为阻止
			if t.Type == TaskUpload || t.Type == TaskDownload {
				local := ExpandVars(t.LocalPath, variables, t.Env)
				remote := ExpandVars(t.RemotePath, variables, t.Env)
				if policy.PathBlocked(local) || policy.PathBlocked(remote) {
					return warnings, fmt.Sprintf("阶段「%s」任务「%s」变量展开后命中敏感路径", stages[si].Name, t.Name)
				}
				if t.Type == TaskUpload {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：向服务器 %s 上传 %s → %s", stages[si].Name, t.Name, t.Server, local, remote))
				} else {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：从服务器 %s 下载 %s → %s", stages[si].Name, t.Name, t.Server, remote, local))
				}
			}
			if t.Type == TaskHTTP {
				url := ExpandVars(t.URL, variables, t.Env)
				warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：请求 %s %s（期望 %d）", stages[si].Name, t.Name, t.Method, url, t.ExpectStatus))
			}
			if t.Type == TaskS3Upload || t.Type == TaskS3Download {
				local := ExpandVars(t.LocalPath, variables, t.Env)
				key := ExpandVars(t.RemotePath, variables, t.Env)
				if t.Type == TaskS3Download && policy.PathBlocked(local) {
					return warnings, fmt.Sprintf("阶段「%s」任务「%s」的下载目标命中敏感路径", stages[si].Name, t.Name)
				}
				if t.Type == TaskS3Upload {
					// 让审批人看到最终对象键：前缀以 / 结尾时保留文件名，否则就是该键本身
					target := displayOr(key, "（桶根）")
					if resolved := objs3.UploadFileKey(key, local); resolved != strings.Trim(strings.TrimSpace(key), "/") {
						target = fmt.Sprintf("%s（对象键：%s）", displayOr(key, "（桶根）"), resolved)
					}
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：上传 %s → S3 %s / %s", stages[si].Name, t.Name, local, t.S3, target))
				} else {
					warnings = append(warnings, fmt.Sprintf("阶段「%s」任务「%s」：从 S3 %s / %s 下载 → %s", stages[si].Name, t.Name, t.S3, displayOr(key, "（整桶）"), local))
				}
			}
			if UsesVaultPlaceholder(t) {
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
func UsesVaultPlaceholder(t Task) bool {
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

func WithAuditScriptPlaceholder(p Pipeline) Pipeline {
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
func DiffPipelines(cur, next Pipeline) (marks, oldMarks []PipelineMark, changes []string) {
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
	changes = append(changes, DiffVariables(cur.Variables, next.Variables)...)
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
func DiffVariables(cur, next map[string]string) []string {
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
			out = append(out, fmt.Sprintf("变量 %s 新增：%s", k, ClipValue(nv)))
		case cok && !nok:
			out = append(out, fmt.Sprintf("变量 %s 移除：%s", k, ClipValue(cv)))
		case cv != nv:
			out = append(out, fmt.Sprintf("变量 %s：%s → %s", k, ClipValue(cv), ClipValue(nv)))
		}
	}
	return out
}

// clipValue 单行展示变量值，避免长文本把变更条撑爆
func ClipValue(v string) string {
	v = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(v), "\r\n", " "), "\n", " ")
	if v == "" {
		return "（空）"
	}
	return clip(v, 60)
}

// diffStageFields 对比阶段级设置；字段顺序固定，方便审批页稳定展示
func diffStageFields(a, b Stage) []PipelineFieldDiff {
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
	if NormalizeStageMode(m) == StageModeSerial {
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
func diffTaskFields(a, b Task) []PipelineFieldDiff {
	out := []PipelineFieldDiff{}
	add := func(key, label, oldV, newV string) {
		out = append(out, PipelineFieldDiff{Key: key, Label: label, Old: oldV, New: newV})
	}
	if strings.TrimSpace(a.Name) != strings.TrimSpace(b.Name) {
		add("name", "任务名", displayOr(a.Name, "—"), displayOr(b.Name, "—"))
	}
	if NormalizeTaskType(a.Type) != NormalizeTaskType(b.Type) {
		// 类型值交给前端翻译成中文，后端只给标识
		add("type", "执行位置", displayOr(NormalizeTaskType(a.Type), "—"), displayOr(NormalizeTaskType(b.Type), "—"))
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

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}
