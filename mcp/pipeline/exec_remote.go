package pipeline

import (
	"fmt"
	"strings"

	"TNexus/mcp/storekit"
)

// ShellQuote 单引号包裹，供远程 sh -lc 使用
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// BuildRemoteCommand 拼工作目录与环境变量前缀后的远程脚本
func BuildRemoteCommand(script, workdir string, env map[string]string) string {
	cmd := script
	if workdir != "" {
		cmd = "cd " + ShellQuote(workdir) + " && " + script
	}
	if len(env) > 0 {
		var pre []string
		for k, v := range env {
			pre = append(pre, fmt.Sprintf("%s=%s", k, ShellQuote(v)))
		}
		cmd = "export " + strings.Join(pre, " ") + "; " + cmd
	}
	return cmd
}

// CheckDirTransferLimits 目录上传前的文件数/总大小上限
func CheckDirTransferLimits(files int, total int64) error {
	if files > storekit.TransferMaxFiles {
		return fmt.Errorf("[denied] 目录内文件数 %d 超过上限 %d，请先打包再上传", files, storekit.TransferMaxFiles)
	}
	if total > storekit.TransferMaxBytes {
		return fmt.Errorf("[denied] 目录总大小 %s 超过上限 %s，请先打包再上传", storekit.HumanBytes(total), storekit.HumanBytes(storekit.TransferMaxBytes))
	}
	return nil
}

// FormatTransferProgress 上传/下载进度文案
func FormatTransferProgress(verb string, done int, bytes int64) string {
	return fmt.Sprintf("正在%s：已完成 %d 个文件，%s\n", verb, done, storekit.HumanBytes(bytes))
}

// FormatTransferDone 传输完成文案；upload 时 local 在前，download 时 remote 在前
func FormatTransferDone(upload bool, files int, bytes int64, local, remote string) string {
	size := storekit.HumanBytes(bytes)
	if upload {
		return fmt.Sprintf("已上传 %d 个文件，共 %s\n本机：%s\n远端：%s\n", files, size, local, remote)
	}
	return fmt.Sprintf("已下载 %d 个文件，共 %s\n远端：%s\n本机：%s\n", files, size, remote, local)
}
