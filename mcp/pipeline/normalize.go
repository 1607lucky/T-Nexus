package pipeline

import (
	"fmt"
	"strings"
	"time"

	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"

	"github.com/google/uuid"
)

// normalizePipeline 校验并补默认值
func Normalize(in *Pipeline) (Pipeline, error) {
	p := *in
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Pipeline{}, storekit.WrapErr("[denied]", "流水线名称不能为空")
	}
	if len([]rune(p.Name)) > 80 {
		return Pipeline{}, storekit.WrapErr("[denied]", "流水线名称最长 80 字")
	}
	p.Description = strings.TrimSpace(p.Description)
	if len(p.Stages) == 0 {
		return Pipeline{}, storekit.WrapErr("[denied]", "流水线至少需要一个阶段")
	}
	if len(p.Stages) > 20 {
		return Pipeline{}, storekit.WrapErr("[denied]", "阶段数最多 20")
	}
	vars := map[string]string{}
	for k, v := range p.Variables {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if !VarKeyRe.MatchString(key) {
			return Pipeline{}, storekit.WrapErr("[denied]", "变量名非法（仅字母数字下划线，且不以数字开头）: "+key)
		}
		if InvalidVaultPlaceholder(v) {
			return Pipeline{}, storekit.WrapErr("[denied]", "变量 "+key+" 含非法凭据占位符")
		}
		vars[key] = strings.TrimSpace(v)
	}
	if len(vars) == 0 {
		vars = nil
	}
	p.Variables = vars
	p.VariableNotes = CleanNotes(p.VariableNotes, vars)
	if err := NormalizeSchedule(&p); err != nil {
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
			return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("阶段「%s」至少需要一个任务", st.Name))
		}
		if len(st.Tasks) > 30 {
			return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("阶段「%s」任务数最多 30", st.Name))
		}
		st.Mode = NormalizeStageMode(st.Mode)
		if st.Mode == StageModeParallel {
			// 并行是默认值，不落盘，避免历史 YAML 被无意义地改写
			st.Mode = ""
		}
		st.MaxParallel = ClampStageParallel(st.MaxParallel)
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
			t.Type = NormalizeTaskType(t.Type)
			t.Server = strings.TrimSpace(t.Server)
			switch t.Type {
			case TaskSSH, TaskUpload, TaskDownload:
				if t.Server == "" {
					return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("任务「%s」必须选择服务器", t.Name))
				}
			case TaskS3Upload, TaskS3Download:
				if t.S3 == "" {
					return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("任务「%s」必须选择 S3 配置", t.Name))
				}
			case TaskDB:
				t.Server = ""
				t.Database = strings.TrimSpace(t.Database)
				if t.Database == "" {
					return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("任务「%s」必须选择数据库", t.Name))
				}
			default:
				// 本机任务（脚本/等待/HTTP）不绑定服务器，避免残留值误导审批
				t.Server = ""
				t.Database = ""
			}
			if blocked, berr := NormalizeTaskBody(t); berr != nil {
				prefix := "[denied]"
				if blocked {
					prefix = "[blocked]"
				}
				return Pipeline{}, storekit.WrapErr(prefix, fmt.Sprintf("任务「%s」%s", t.Name, berr.Error()))
			}
			// 凭据占位符格式错误时直接拒绝（执行时才报错会浪费一次审批）
			if InvalidVaultPlaceholder(t.Script) || InvalidVaultPlaceholder(t.WorkDir) ||
				InvalidVaultPlaceholder(t.LocalPath) || InvalidVaultPlaceholder(t.RemotePath) ||
				InvalidVaultPlaceholder(t.URL) {
				return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("任务「%s」含非法凭据占位符，格式应为 {{vault:id}} 或 {{vault:id.field}}（id/field 仅字母数字下划线连字符）", t.Name))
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
					if key != k || !VarKeyRe.MatchString(key) {
						return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("任务「%s」环境变量名非法: %q", t.Name, k))
					}
					if InvalidVaultPlaceholder(v) {
						return Pipeline{}, storekit.WrapErr("[denied]", fmt.Sprintf("任务「%s」环境变量 %s 含非法凭据占位符", t.Name, key))
					}
					clean[key] = v
				}
				t.Env = clean
			} else {
				t.Env = nil
			}
			t.EnvNotes = CleanNotes(t.EnvNotes, t.Env)
		}
	}
	if totalTasks == 0 {
		return Pipeline{}, storekit.WrapErr("[denied]", "流水线没有可执行任务")
	}
	if p.ID == "" {
		p.ID = "pl-" + uuid.NewString()
	}
	if p.Stages == nil {
		p.Stages = []Stage{}
	}
	return p, nil
}

// NormalizeSchedule 校验定时调度：启用时必须给出合法 cron 与时区。
func NormalizeSchedule(p *Pipeline) error {
	if p.Schedule == nil {
		return nil
	}
	s := Schedule{
		Enabled:           p.Schedule.Enabled,
		Cron:              strings.TrimSpace(p.Schedule.Cron),
		Timezone:          strings.TrimSpace(p.Schedule.Timezone),
		CatchUp:           NormalizeCatchUpMode(p.Schedule.CatchUp),
		CatchUpWindowMins: NormalizeCatchUpWindowMins(p.Schedule.CatchUpWindowMins),
	}
	if !s.Enabled && s.Cron == "" {
		p.Schedule = nil
		return nil
	}
	if s.Cron == "" {
		return storekit.WrapErr("[denied]", "开启定时调度前请先填写 cron 表达式（分 时 日 月 周）")
	}
	if _, err := ParseCron(s.Cron); err != nil {
		return storekit.WrapErr("[denied]", "cron 表达式无效: "+err.Error())
	}
	if s.Timezone != "" {
		if _, err := time.LoadLocation(s.Timezone); err != nil {
			return storekit.WrapErr("[denied]", "时区无效: "+s.Timezone)
		}
	}
	p.Schedule = &s
	return nil
}

// NormalizeTaskBody 按任务类型校验并清理各自必填字段。
// 只保留当前类型用得到的字段，避免切换类型后残留值影响审批判断。
// 返回 blocked=true 表示命中命令黑名单（调用方据此返回 [blocked] 而不是 [denied]）。
func NormalizeTaskBody(t *Task) (blocked bool, err error) {
	switch t.Type {
	case TaskUpload, TaskDownload:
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
		if InvalidPath(t.LocalPath) || InvalidPath(t.RemotePath) {
			return false, fmt.Errorf("路径含非法字符（不允许换行、分号、反引号、$() 等）")
		}
		// 敏感路径在保存时就拦下，避免等到审批/执行才发现；含变量的路径执行前还会再查一次
		if policy.PathBlocked(t.RemotePath) {
			return true, fmt.Errorf("远端路径命中敏感路径: %s", t.RemotePath)
		}
		if t.Type == TaskDownload && policy.PathBlocked(t.LocalPath) {
			return true, fmt.Errorf("本机路径命中敏感路径: %s", t.LocalPath)
		}
		return false, nil
	case TaskS3Upload, TaskS3Download:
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
		if t.Type == TaskS3Download && t.RemotePath == "" {
			return false, fmt.Errorf("必须填写对象键或前缀")
		}
		if InvalidPath(t.LocalPath) || strings.ContainsAny(t.RemotePath, "\n\r;`|&$(){}<>\"'") {
			return false, fmt.Errorf("路径含非法字符（不允许换行、分号、反引号、$() 等）")
		}
		if t.Type == TaskS3Download && policy.PathBlocked(t.LocalPath) {
			return true, fmt.Errorf("本机路径命中敏感路径: %s", t.LocalPath)
		}
		return false, nil
	case TaskWait:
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
	case TaskApprove:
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
		t.PromptVars = NormalizePromptVars(t.PromptVars)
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
	case TaskDB:
		t.WorkDir = ""
		t.LocalPath = ""
		t.RemotePath = ""
		t.S3 = ""
		t.URL = ""
		t.Server = ""
		t.WaitSecs = 0
		t.Message = ""
		t.PromptVars = nil
		t.Database = strings.TrimSpace(t.Database)
		t.Script = strings.TrimSpace(t.Script)
		if t.Database == "" {
			return false, fmt.Errorf("必须选择数据库")
		}
		if t.Script == "" {
			return false, fmt.Errorf("SQL 或命令不能为空")
		}
		if hit, why := policy.LethalBlocked(t.Script); hit {
			return true, fmt.Errorf("%s", why)
		}
		return false, nil
	case TaskHTTP:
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
		if t.OutputVar != "" && !ValidVarKey(t.OutputVar) {
			return false, fmt.Errorf("outputVar 非法：仅允许字母数字下划线，且不能以数字开头")
		}
		if t.Script == "" {
			return false, fmt.Errorf("脚本为空")
		}
		if len(t.Script) > 128*1024 {
			return false, fmt.Errorf("脚本超过 128 KiB")
		}
		if hit, why := policy.LethalBlocked(t.Script); hit {
			return true, fmt.Errorf("%s", why)
		}
		if hit, why := policy.CommandBlocked(t.Script); hit {
			return true, fmt.Errorf("%s", why)
		}
		return false, nil
	}
}
