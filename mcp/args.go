package mcp

type EmptyArgs struct{}

type ServerOnly struct {
	Server string `json:"server" jsonschema:"目标服务器别名。"`
}

type SshExecArgs struct {
	Server      string  `json:"server" jsonschema:"目标服务器别名（list_servers 返回的 alias；不是 IP / 不是凭据）。"`
	Command     string  `json:"command" jsonschema:"要执行的 shell 命令。"`
	TimeoutSecs *int64  `json:"timeout_secs,omitempty" jsonschema:"可选：超时秒数（默认 30，范围 1～600）。"`
	Intent      *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type SshExecMultiArgs struct {
	Servers     []string `json:"servers" jsonschema:"目标服务器别名数组（必填，1～50；每个都按各自服务器的策略档独立裁决）。"`
	Command     string   `json:"command" jsonschema:"要并发执行的 shell 命令（每台跑同一条；危险黑名单、sudo 强制审批仍生效）。"`
	TimeoutSecs *int64   `json:"timeout_secs,omitempty" jsonschema:"可选：单台超时秒数（默认 30，范围 1～600）。"`
	Intent      *string  `json:"intent,omitempty" jsonschema:"一句话说明这批操作要达成什么。只用于审批展示，不参与策略判定。"`
}

type SshExecScriptArgs struct {
	Server      string  `json:"server" jsonschema:"目标服务器别名。"`
	Script      string  `json:"script" jsonschema:"完整脚本内容（多行 OK）。会经 base64 包装在远端解码后执行，策略引擎按原始脚本明文判定。"`
	Interpreter *string `json:"interpreter,omitempty" jsonschema:"可选解释器：bash(默认) / sh / python3 / python。"`
	TimeoutSecs *int64  `json:"timeout_secs,omitempty" jsonschema:"可选超时秒数（默认 60，范围 1～600）。"`
	Intent      *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type DiskUsageArgs struct {
	Server string  `json:"server" jsonschema:"目标服务器别名。"`
	Path   *string `json:"path,omitempty" jsonschema:"可选：要查的路径（如 /var）。留空则列所有文件系统。"`
}

type PortCheckArgs struct {
	Server string `json:"server" jsonschema:"目标服务器别名。"`
	Port   int    `json:"port" jsonschema:"端口号 1～65535。"`
}

type ServiceStatusArgs struct {
	Server  string `json:"server" jsonschema:"目标服务器别名。"`
	Service string `json:"service" jsonschema:"systemd unit 名（如 nginx / sshd.service / docker）。"`
}

type TailLogArgs struct {
	Server string `json:"server" jsonschema:"目标服务器别名。"`
	Path   string `json:"path" jsonschema:"文件绝对路径（如 /var/log/syslog）。"`
	Lines  *int64 `json:"lines,omitempty" jsonschema:"可选：要看的最末行数（默认 200，范围 1～5000）。"`
}

type SftpListArgs struct {
	Server string  `json:"server" jsonschema:"目标服务器别名。"`
	Path   *string `json:"path,omitempty" jsonschema:"远端目录路径；留空则用家目录。"`
}

type SftpReadArgs struct {
	Server   string `json:"server" jsonschema:"目标服务器别名。"`
	Path     string `json:"path" jsonschema:"远端文件绝对路径。"`
	MaxBytes *int64 `json:"max_bytes,omitempty" jsonschema:"可选：最大读取字节数，默认 262144（256 KiB），上限 4 MiB。"`
}

type SftpWriteArgs struct {
	Server        string  `json:"server" jsonschema:"目标服务器别名。"`
	Path          string  `json:"path" jsonschema:"远端文件绝对路径。"`
	Content       *string `json:"content,omitempty" jsonschema:"文本内容（utf-8）。与 content_base64 二选一。"`
	ContentBase64 *string `json:"content_base64,omitempty" jsonschema:"二进制内容（base64）。与 content 二选一。"`
	Intent        *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type SftpUploadArgs struct {
	Server     string  `json:"server" jsonschema:"目标服务器别名。"`
	LocalPath  string  `json:"local_path" jsonschema:"本机（运行 T-Nexus 那台机器）上的文件绝对路径。"`
	RemotePath string  `json:"remote_path" jsonschema:"远端目标绝对路径。"`
	Intent     *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type DemoMutateArgs struct {
	Server string  `json:"server" jsonschema:"目标服务器别名（演示用）。"`
	Action string  `json:"action" jsonschema:"演示动作描述（不会真实执行远程命令）。"`
	Intent *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type EvaluateSkillsArgs struct {
	Prompt *string `json:"prompt,omitempty" jsonschema:"可选。填写任务描述则按触发词匹配并返回摘要；留空则返回全部技能短目录（name/source/description）。"`
	Limit  *int64  `json:"limit,omitempty" jsonschema:"有 prompt 时最多返回几条命中，默认 5，上限 10；无 prompt 列目录时忽略。"`
}

// ListServersArgs list_servers 的过滤与分页参数（全部可选；参数为空时行为不变）
type ListServersArgs struct {
	Query  *string `json:"query,omitempty" jsonschema:"可选。关键字，空格分词后逐个匹配别名/名称/主机/用户/系统/标签（不区分大小写）。"`
	Tag    *string `json:"tag,omitempty" jsonschema:"可选。只返回带该标签的服务器（整值匹配，不区分大小写）。"`
	Policy *string `json:"policy,omitempty" jsonschema:"可选。按 AI 策略过滤：readonly / approval / allowlist / trusted。"`
	Limit  *int    `json:"limit,omitempty" jsonschema:"可选。本页最多返回几条，默认 50，上限 200。"`
	Offset *int    `json:"offset,omitempty" jsonschema:"可选。跳过前多少条（分页用），默认 0。"`
}

// ListDatabasesArgs list_databases 的过滤与分页参数（全部可选；参数为空时行为不变）
type ListDatabasesArgs struct {
	Query  *string `json:"query,omitempty" jsonschema:"可选。关键字，空格分词后逐个匹配别名/名称/引擎/主机/用户/库名/标签（不区分大小写）。"`
	Tag    *string `json:"tag,omitempty" jsonschema:"可选。只返回带该标签的数据库（整值匹配，不区分大小写）。"`
	Engine *string `json:"engine,omitempty" jsonschema:"可选。按引擎过滤：mysql / postgres / redis / sqlite。"`
	Policy *string `json:"policy,omitempty" jsonschema:"可选。按 AI 策略过滤：readonly / approval / allowlist / trusted。"`
	Limit  *int    `json:"limit,omitempty" jsonschema:"可选。本页最多返回几条，默认 50，上限 200。"`
	Offset *int    `json:"offset,omitempty" jsonschema:"可选。跳过前多少条（分页用），默认 0。"`
}

type NameOnly struct {
	Name string `json:"name" jsonschema:"名字（不带 .md 后缀；仅字母数字 . _ -）"`
}

// GetSkillArgs 循序披露：先 outline 再 full
type GetSkillArgs struct {
	Name   string  `json:"name" jsonschema:"技能名（不带 .md；仅字母数字 ._-）。"`
	Detail *string `json:"detail,omitempty" jsonschema:"披露级别：outline（默认，仅 frontmatter 与标题提纲）或 full（完整正文）。禁止对多个技能一次拉 full。"`
}

type SaveSkillArgs struct {
	Name   string  `json:"name" jsonschema:"技能名（字母数字 ._-/，不可与内置技能同名）。"`
	Body   string  `json:"body" jsonschema:"完整 Markdown 正文（建议含 YAML frontmatter：description / triggers）。上限 64 KiB。"`
	Intent *string `json:"intent,omitempty" jsonschema:"一句话说明为何新增/修改该技能。只用于审批展示。"`
}

type DeleteSkillArgs struct {
	Name   string  `json:"name" jsonschema:"要删除的用户技能名（不可删内置）。"`
	Intent *string `json:"intent,omitempty" jsonschema:"一句话说明为何删除。只用于审批展示。"`
}

type ListInstalledArgs struct {
	Server *string `json:"server,omitempty" jsonschema:"可选：只列某台服务器（按别名）。与 id/label/kind 至少传一个。"`
	ID     *string `json:"id,omitempty" jsonschema:"可选：按凭据 id 精确匹配。"`
	Label  *string `json:"label,omitempty" jsonschema:"可选：按 label 筛选（不区分大小写，子串匹配）。"`
	Kind   *string `json:"kind,omitempty" jsonschema:"可选：按凭据类型精确筛选。"`
}

type SaveCredentialArgs struct {
	VaultID         *string           `json:"vaultId,omitempty" jsonschema:"可选：更新已有凭据时传 list_installed_services 返回的 id；留空则新建。"`
	Server          string            `json:"server" jsonschema:"目标服务器别名；空表示各机共用凭据。"`
	Kind            string            `json:"kind"`
	Label           string            `json:"label"`
	Notes           *string           `json:"notes,omitempty"`
	Fields          map[string]string `json:"fields,omitempty"`
	FieldsFromVault map[string]string `json:"fieldsFromVault,omitempty" jsonschema:"从已有 vaultId 复制敏感字段，AI 不见明文。"`
	SecretFields    []string          `json:"secretFields,omitempty"`
	Intent          *string           `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type DeleteInstalledArgs struct {
	VaultID string  `json:"vaultId" jsonschema:"要删的服务凭据 id。"`
	Intent  *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type WriteFromVaultArgs struct {
	Server   string  `json:"server" jsonschema:"目标服务器别名。"`
	Path     string  `json:"path" jsonschema:"远端文件绝对路径。"`
	VaultID  string  `json:"vaultId" jsonschema:"服务凭据 id（list_installed_services 返回的 id）。"`
	Field    *string `json:"field,omitempty" jsonschema:"可选：敏感字段名。空则按 value→token→password→首个非空。"`
	Template *string `json:"template,omitempty" jsonschema:"可选写入模板；空则只写字段明文。"`
	AppendNL *bool   `json:"appendNewline,omitempty" jsonschema:"可选：无模板时是否在末尾追加换行，默认 true。"`
	Intent   *string `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type SecretSpec struct {
	Kind     string `json:"kind" jsonschema:"random_string / random_hex / uuid / random_port。"`
	Length   int    `json:"length,omitempty"`
	Alphabet string `json:"alphabet,omitempty"`
	Min      int    `json:"min,omitempty"`
	Max      int    `json:"max,omitempty"`
}

type InstallWithSecretArgs struct {
	Server        string                `json:"server" jsonschema:"目标服务器别名。"`
	Label         string                `json:"label"`
	Kind          string                `json:"kind"`
	Secrets       map[string]SecretSpec `json:"secrets"`
	InstallScript string                `json:"installScript" jsonschema:"安装脚本；用 {{字段名}} 占位，本机替换明文。"`
	SaveFields    []string              `json:"saveFields" jsonschema:"要入库的字段名（来自 secrets 或 public）。"`
	Public        map[string]string     `json:"public,omitempty"`
	Notes         *string               `json:"notes,omitempty"`
	InstallPath   *string               `json:"installPath,omitempty"`
	TimeoutSecs   *int64                `json:"timeoutSecs,omitempty"`
	VerifyScript  *string               `json:"verifyScript,omitempty"`
	Intent        *string               `json:"intent,omitempty" jsonschema:"一句话说明本次要达成什么。只用于审批展示，不参与策略判定。"`
}

type DbOnlyArgs struct {
	DB string `json:"db" jsonschema:"数据库别名（list_databases 返回的 alias）。"`
}

type DbTablesArgs struct {
	DB     string  `json:"db" jsonschema:"数据库别名。"`
	Schema *string `json:"schema,omitempty" jsonschema:"可选 schema；MySQL 即 database 名，Postgres 默认 public。"`
}

type DbDescribeArgs struct {
	DB     string  `json:"db" jsonschema:"数据库别名。"`
	Table  string  `json:"table" jsonschema:"表名。"`
	Schema *string `json:"schema,omitempty" jsonschema:"可选 schema。"`
}

type DbQueryArgs struct {
	DB          string `json:"db" jsonschema:"数据库别名。"`
	SQL         string `json:"sql" jsonschema:"只读 SQL（SELECT/WITH/SHOW/DESCRIBE/EXPLAIN）。"`
	MaxRows     *int64 `json:"max_rows,omitempty" jsonschema:"最大返回行数，默认 200，上限 2000。"`
	TimeoutSecs *int64 `json:"timeout_secs,omitempty" jsonschema:"语句超时秒数，默认 30。"`
	Params      []any  `json:"params,omitempty" jsonschema:"可选绑定参数（? / $n）。"`
}

type DbExecArgs struct {
	DB              string  `json:"db" jsonschema:"数据库别名。"`
	SQL             string  `json:"sql" jsonschema:"写语句（INSERT/UPDATE/DELETE 等）。"`
	Intent          *string `json:"intent,omitempty" jsonschema:"必填：一句话说明本次要达成什么。只用于审批展示，不参与策略判定；缺省会 [denied]。"`
	TimeoutSecs     *int64  `json:"timeout_secs,omitempty" jsonschema:"语句超时秒数，默认 30。"`
	MaxRowsAffected *int64  `json:"max_rows_affected,omitempty" jsonschema:"可选：影响行数上限，超过则报错。"`
	Params          []any   `json:"params,omitempty" jsonschema:"可选绑定参数。"`
}
