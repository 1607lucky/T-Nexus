package mcp

import (
	"sort"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// toolTitles 工具的中文短名：用于 MCP annotations.title 与界面工具目录。
var toolTitles = map[string]string{
	"nexus_ping":               "连通性探测",
	"list_servers":             "列出服务器",
	"import_servers":           "导入服务器",
	"evaluate_skills":          "技能发现",
	"get_skill":                "读取技能",
	"save_skill":               "保存技能",
	"delete_skill":             "删除技能",
	"list_installed_services":  "列出服务凭据",
	"save_credential":          "登记或更新服务凭据",
	"delete_installed_service": "删除服务凭据",
	"write_from_vault":         "凭据写入远端",
	"install_with_secret":      "带密安装",
	"system_info":              "系统信息",
	"disk_usage":               "磁盘占用",
	"port_check":               "端口检查",
	"service_status":           "服务状态",
	"tail_log":                 "查看日志尾部",
	"sftp_list":                "列远端目录",
	"sftp_read":                "读远端文件",
	"sftp_write":               "写远端文件",
	"sftp_upload":              "上传到远端",
	"ssh_exec":                 "执行命令",
	"ssh_exec_multi":           "多机执行命令",
	"ssh_exec_script":          "执行脚本",
	"list_databases":           "列出数据库",
	"import_databases":         "导入数据库",
	"db_ping":                  "数据库连通性",
	"db_schemas":               "列出 schema",
	"db_tables":                "列出数据表",
	"db_describe":              "描述表结构",
	"db_query":                 "只读查询",
	"db_explain":               "执行计划",
	"db_slow_queries":          "慢查询样本",
	"db_index_advice":          "索引建议",
	"db_exec":                  "执行写语句",
	"demo_mutate":              "演示改动链路",
	"list_pipelines":           "列出流水线",
	"get_pipeline":             "读取流水线",
	"save_pipeline":            "保存流水线",
	"delete_pipeline":          "删除流水线",
	"run_pipeline":             "运行流水线",
	"get_pipeline_run":         "读取运行记录",
	"list_pipeline_runs":       "列出运行记录",
	"cancel_pipeline_run":      "取消运行",
	"preflight_pipeline":       "运行前检查",
	"s3_presign":               "生成临时链接",
}

// toolAnnotations 按工具类别推导 MCP 客户端可识别的只读/破坏性提示。
// 改动型一律标 destructive：产品规则是改动型必走审批，客户端多确认一次是预期行为。
func toolAnnotations(name string) *mcpsdk.ToolAnnotations {
	kind := toolKinds[name]
	falseVal := false
	trueVal := true
	ann := &mcpsdk.ToolAnnotations{
		Title:          toolTitles[name],
		OpenWorldHint:  &trueVal,
		IdempotentHint: false,
	}
	switch kind {
	case kindMeta:
		ann.ReadOnlyHint = true
		ann.DestructiveHint = &falseVal
		ann.IdempotentHint = true
		if name == "nexus_ping" {
			ann.OpenWorldHint = &falseVal
		}
	case kindReadonly:
		ann.ReadOnlyHint = true
		ann.DestructiveHint = &falseVal
		ann.IdempotentHint = true
	default:
		ann.ReadOnlyHint = false
		ann.DestructiveHint = &trueVal
	}
	return ann
}

// ToolCatalogEntry 工具目录条目（供人查看 MCP 工具面）
type ToolCatalogEntry struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	Scope       string `json:"scope"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"readOnly"`
	Idempotent  bool   `json:"idempotent"`
}

// toolScope 工具作用对象：server / database / pipeline / none
func toolScope(name string) string {
	switch name {
	case "nexus_ping", "evaluate_skills", "get_skill", "save_skill", "delete_skill":
		return "none"
	case "list_databases", "import_databases":
		return "database"
	case "s3_presign":
		return "s3"
	}
	if strings.HasPrefix(name, "db_") {
		return "database"
	}
	if isPipelineTool(name) || name == "list_pipelines" {
		return "pipeline"
	}
	return "server"
}

// ToolCatalog 返回全部工具的分类目录，按 meta → readonly → mutating 排序。
func (s *Service) ToolCatalog() []ToolCatalogEntry {
	out := make([]ToolCatalogEntry, 0, len(toolKinds))
	for name := range toolKinds {
		kind := toolKinds[name]
		ann := toolAnnotations(name)
		title := ann.Title
		if title == "" {
			title = name
		}
		out = append(out, ToolCatalogEntry{
			Name:        name,
			Title:       title,
			Kind:        kind,
			Scope:       toolScope(name),
			Description: toolDescription(name),
			ReadOnly:    ann.ReadOnlyHint,
			Idempotent:  ann.IdempotentHint,
		})
	}
	rank := map[string]int{kindMeta: 0, kindReadonly: 1, kindMutating: 2}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Kind] != rank[out[j].Kind] {
			return rank[out[i].Kind] < rank[out[j].Kind]
		}
		return out[i].Name < out[j].Name
	})
	return out
}
