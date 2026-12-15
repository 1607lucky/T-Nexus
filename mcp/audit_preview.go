package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// AuditPreviewField 审计详情预览中的一项配置（键值对，按 Label 顺序展示）
type AuditPreviewField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// AuditPreview 审计详情预览：按工具类型还原「当时要做什么」。
// 所有内容来自已脱敏的审计参数，不含凭据明文。
type AuditPreview struct {
	// Kind 预览类型：pipeline / sql / shell / path / text / json / empty
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Server string `json:"server,omitempty"`
	// Label 预览标题（如「命令 / SQL 预览」）
	Label string `json:"label,omitempty"`
	// Text 主体内容（命令、SQL、脚本、路径等）
	Text string `json:"text,omitempty"`
	// Meta 其余配置项
	Meta []AuditPreviewField `json:"meta"`
	// Danger 是否为改动型操作（审计只提示性质，不代表当时被拒绝）
	Danger bool `json:"danger,omitempty"`
	// Note 数据来源或脱敏说明
	Note string `json:"note,omitempty"`
	// Pipeline 流水线类工具的专属可视化预览
	Pipeline *PipelineApprovalPreview `json:"pipeline,omitempty"`
}

// auditPreviewTools 需要独立预览的 SQL 类工具
func isSQLTool(tool string) bool {
	switch tool {
	case "db_query", "db_exec", "db_explain":
		return true
	default:
		return false
	}
}

// PreviewAuditEntry 根据审计记录还原详情预览；参数无法解析时退化为原文展示。
func (s *Service) PreviewAuditEntry(tool, server, paramsJSON string) *AuditPreview {
	tool = strings.TrimSpace(tool)
	if tool == "" {
		return nil
	}
	out := &AuditPreview{Kind: "json", Tool: tool, Server: strings.TrimSpace(server), Meta: []AuditPreviewField{}}
	if toolKinds[tool] == kindMutating {
		out.Danger = true
	}
	// 流水线工具用审批同款画布；失败时回落到参数原文，保证详情不空白
	if isPipelineTool(tool) {
		if p := s.PreviewPipelineAudit(tool, paramsJSON); p != nil {
			out.Kind = "pipeline"
			out.Label = "流水线预览"
			out.Pipeline = p
			out.Text = ""
			return out
		}
		return out
	}
	var m map[string]any
	raw := strings.TrimSpace(paramsJSON)
	if raw == "" {
		out.Note = "该记录没有可还原的参数"
		return out
	}
	if json.Unmarshal([]byte(raw), &m) != nil {
		out.Kind = "text"
		out.Label = "参数"
		out.Text = raw
		out.Note = "参数不是合法 JSON，按原文展示"
		return out
	}

	switch {
	case isSQLTool(tool):
		out.Kind = "sql"
		out.Label = "SQL 预览"
		out.Text = auditStr(m, "sql")
		if p, ok := m["params"]; ok {
			out.Meta = append(out.Meta, AuditPreviewField{Label: "绑定参数", Value: fmt.Sprintf("%v 个", sliceLen(p))})
		}
		if tool == "db_exec" {
			appendAuditField(&out.Meta, "最大影响行数", auditStr(m, "max_rows_affected"))
			appendAuditField(&out.Meta, "超时（秒）", auditStr(m, "timeout_secs"))
		} else {
			appendAuditField(&out.Meta, "最大行数", auditStr(m, "max_rows"))
			appendAuditField(&out.Meta, "超时（秒）", auditStr(m, "timeout_secs"))
		}
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
	case tool == "ssh_exec" || tool == "ssh_exec_multi":
		out.Kind = "shell"
		out.Label = "命令预览"
		out.Text = auditStr(m, "command")
		if tool == "ssh_exec_multi" {
			appendAuditField(&out.Meta, "目标服务器", auditJoin(m, "servers"))
		}
		appendAuditField(&out.Meta, "超时（秒）", auditStr(m, "timeout_secs"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
	case tool == "ssh_exec_script":
		out.Kind = "shell"
		out.Label = "脚本预览"
		out.Text = auditStr(m, "script")
		appendAuditField(&out.Meta, "解释器", auditStr(m, "interpreter"))
		appendAuditField(&out.Meta, "超时（秒）", auditStr(m, "timeout_secs"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
	case tool == "install_with_secret":
		out.Kind = "shell"
		out.Label = "安装脚本预览"
		out.Text = auditStr(m, "installScript")
		appendAuditField(&out.Meta, "凭据类型", auditStr(m, "kind"))
		appendAuditField(&out.Meta, "凭据标签", auditStr(m, "label"))
		appendAuditField(&out.Meta, "安装路径", auditStr(m, "installPath"))
		appendAuditField(&out.Meta, "入库字段", auditJoin(m, "saveFields"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
		out.Note = "脚本中的 {{字段}} 与凭据值均为占位，审计不记录明文"
	case tool == "write_from_vault":
		out.Kind = "text"
		out.Label = "写入内容预览"
		out.Text = auditStr(m, "template")
		if strings.TrimSpace(out.Text) == "" {
			out.Text = "（按凭据字段明文写入）"
		}
		appendAuditField(&out.Meta, "目标路径", auditStr(m, "path"))
		appendAuditField(&out.Meta, "凭据 id", auditStr(m, "vaultId"))
		appendAuditField(&out.Meta, "字段", auditStr(m, "field"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
		out.Note = "凭据值不在审计中留存，执行时由本机解密后写入"
	case tool == "sftp_write":
		out.Kind = "text"
		out.Label = "写入内容预览"
		out.Text = auditStr(m, "content")
		if strings.TrimSpace(out.Text) == "" && auditStr(m, "content_base64") != "" {
			out.Text = "（二进制内容，base64 已省略）"
		}
		appendAuditField(&out.Meta, "目标路径", auditStr(m, "path"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
	case tool == "sftp_upload":
		out.Kind = "path"
		out.Label = "文件传输"
		out.Text = auditStr(m, "local_path") + " → " + auditStr(m, "remote_path")
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
	case tool == "sftp_read" || tool == "sftp_list" || tool == "tail_log":
		out.Kind = "path"
		out.Label = "目标路径"
		out.Text = auditStr(m, "path")
		appendAuditField(&out.Meta, "读取行数", auditStr(m, "lines"))
		appendAuditField(&out.Meta, "最大字节", auditStr(m, "max_bytes"))
	case tool == "db_describe":
		out.Kind = "text"
		out.Label = "查看对象"
		out.Text = auditStr(m, "table")
		appendAuditField(&out.Meta, "schema", auditStr(m, "schema"))
	case tool == "db_tables":
		out.Kind = "text"
		out.Label = "列出表"
		out.Text = auditStr(m, "schema")
	case tool == "import_servers":
		out.Kind = "text"
		out.Label = "导入服务器清单"
		out.Text = formatImportServersAudit(m["servers"])
		appendAuditField(&out.Meta, "数量", fmt.Sprintf("%d 台", sliceLen(m["servers"])))
		appendAuditField(&out.Meta, "冲突策略", auditStr(m, "on_conflict"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
		out.Note = "密码与私钥口令已脱敏且加密落盘；AI 导入不接受策略与 sudo 提权字段"
	case tool == "import_databases":
		out.Kind = "text"
		out.Label = "导入数据库清单"
		out.Text = formatImportDatabasesAudit(m["databases"])
		appendAuditField(&out.Meta, "数量", fmt.Sprintf("%d 个", sliceLen(m["databases"])))
		appendAuditField(&out.Meta, "冲突策略", auditStr(m, "on_conflict"))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
		out.Note = "密码已脱敏且加密落盘；AI 导入不接受策略与 SQL/Redis 权限提权字段"
	case tool == "save_credential":
		out.Kind = "json"
		out.Label = "凭据变更"
		out.Text = ""
		appendAuditField(&out.Meta, "凭据类型", auditStr(m, "kind"))
		appendAuditField(&out.Meta, "凭据标签", auditStr(m, "label"))
		appendAuditField(&out.Meta, "字段", auditMapKeys(m["fields"]))
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
		out.Note = "敏感字段值已脱敏，详情见参数原文"
	case tool == "save_skill" || tool == "delete_skill":
		out.Kind = "text"
		out.Label = "技能名"
		out.Text = auditStr(m, "name")
		appendAuditField(&out.Meta, "目的 intent", auditStr(m, "intent"))
	case tool == "port_check":
		out.Kind = "text"
		out.Label = "端口"
		out.Text = auditStr(m, "port")
	case tool == "service_status":
		out.Kind = "text"
		out.Label = "服务"
		out.Text = auditStr(m, "service")
	}

	if out.Label == "" {
		out.Kind = "json"
	}
	if strings.TrimSpace(out.Text) == "" && out.Kind != "json" {
		out.Label = ""
		out.Kind = "json"
	}
	// 脚本/正文类字段在审计落盘时就被脱敏，这里换成可读说明，避免详情里只有 [REDACTED]
	if strings.TrimSpace(out.Text) == "[REDACTED]" {
		out.Text = "（该字段内容未写入审计，仅保留操作对象与配置）"
		out.Note = joinAuditNote(out.Note, "审计只记录结构与配置，脚本/正文不入库；需要看原文请核对当时的审批记录")
	}
	if out.Kind == "json" {
		out.Text = raw
	}
	return out
}

// joinAuditNote 合并多段说明，避免互相覆盖
func joinAuditNote(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return b
	}
	if b == "" || strings.Contains(a, b) {
		return a
	}
	return a + "；" + b
}

// appendAuditField 只追加有值的配置项，避免详情里出现一排空行
func appendAuditField(list *[]AuditPreviewField, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" || value == "[]" {
		return
	}
	*list = append(*list, AuditPreviewField{Label: label, Value: value})
}

func auditStr(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "是"
		}
		return "否"
	case []any:
		return auditJoin(m, key)
	case map[string]any:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func auditJoin(m map[string]any, key string) string {
	v, ok := m[key].([]any)
	if !ok {
		if s, ok := m[key].(string); ok {
			return strings.TrimSpace(s)
		}
		return ""
	}
	parts := make([]string, 0, len(v))
	for _, item := range v {
		s := strings.TrimSpace(fmt.Sprint(item))
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// auditMapKeys 只输出字段名，值一律不展示（审计参数已脱敏，字段名仍有助于判断改动范围）
func auditMapKeys(v any) string {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

func sliceLen(v any) int {
	if arr, ok := v.([]any); ok {
		return len(arr)
	}
	return 0
}

func formatImportServersAudit(v any) string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return ""
	}
	lines := make([]string, 0, len(arr))
	for _, raw := range arr {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		alias := auditStr(item, "alias")
		user := auditStr(item, "user")
		host := auditStr(item, "host")
		port := auditStr(item, "port")
		if port == "" || port == "0" {
			port = "22"
		}
		line := fmt.Sprintf("%s  %s@%s:%s", alias, user, host, port)
		if kf := auditStr(item, "key_file"); kf != "" {
			line += "  key=" + kf
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func formatImportDatabasesAudit(v any) string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return ""
	}
	lines := make([]string, 0, len(arr))
	for _, raw := range arr {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		alias := auditStr(item, "alias")
		eng := auditStr(item, "engine")
		host := auditStr(item, "host")
		port := auditStr(item, "port")
		user := auditStr(item, "user")
		dbn := auditStr(item, "database")
		if strings.EqualFold(eng, "sqlite") || strings.EqualFold(eng, "sqlite3") {
			target := dbn
			if target == "" {
				target = host
			}
			lines = append(lines, fmt.Sprintf("%s  sqlite  %s", alias, target))
			continue
		}
		ep := host
		if port != "" && port != "0" {
			ep += ":" + port
		}
		if dbn != "" {
			ep += "/" + dbn
		}
		if user != "" {
			ep = user + "@" + ep
		}
		lines = append(lines, fmt.Sprintf("%s  %s  %s", alias, eng, ep))
	}
	return strings.Join(lines, "\n")
}
