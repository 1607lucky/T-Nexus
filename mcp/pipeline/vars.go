package pipeline

import (
	"os"
	"regexp"
	"strings"
)

var (
	VarKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	VarUseRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// NormalizeStageMode 空值与未知值回落到并行
func NormalizeStageMode(m string) string {
	if strings.ToLower(strings.TrimSpace(m)) == StageModeSerial {
		return StageModeSerial
	}
	return StageModeParallel
}

// ClampStageParallel 夹取单阶段并发上限；0 表示不额外限制
func ClampStageParallel(n int) int {
	if n <= 0 {
		return 0
	}
	if n > MaxStageParallel {
		return MaxStageParallel
	}
	return n
}

// NormalizeTaskType 归一化任务类型别名
func NormalizeTaskType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case TaskSSH, "remote":
		return TaskSSH
	case TaskUpload, "sftp_upload":
		return TaskUpload
	case TaskDownload, "sftp_download":
		return TaskDownload
	case TaskWait, "sleep", "delay":
		return TaskWait
	case TaskHTTP, "http_check", "healthcheck":
		return TaskHTTP
	case TaskS3Upload, "s3upload", "s3-upload", "oss_upload":
		return TaskS3Upload
	case TaskS3Download, "s3download", "s3-download", "oss_download":
		return TaskS3Download
	case TaskApprove, "gate", "manual", "human":
		return TaskApprove
	case TaskDB, "database", "sql":
		return TaskDB
	default:
		return TaskShell
	}
}

// ValidVarKey 变量名合法性
func ValidVarKey(k string) bool {
	return VarKeyRe.MatchString(k)
}

// NormalizePromptVars 去重、校验、最多 20 个
func NormalizePromptVars(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		k := strings.TrimSpace(raw)
		if !ValidVarKey(k) {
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

// LastNonEmptyOutputLine 取输出最后一行非空
func LastNonEmptyOutputLine(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if line != "" {
			return line
		}
	}
	return ""
}

// InvalidPath 路径含拼命令危险字符
func InvalidPath(p string) bool {
	return strings.ContainsAny(p, "\n\r;`|&$(){}<>\"'")
}

// CleanNotes 只保留有对应变量的备注
func CleanNotes(notes, vars map[string]string) map[string]string {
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

// ExpandVars 替换 ${KEY}：先 extra，再 vars，再系统环境
func ExpandVars(text string, vars map[string]string, extra map[string]string) string {
	if !strings.Contains(text, "${") {
		return text
	}
	return VarUseRe.ReplaceAllStringFunc(text, func(m string) string {
		key := VarUseRe.FindStringSubmatch(m)[1]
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
