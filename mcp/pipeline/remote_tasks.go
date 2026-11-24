package pipeline

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	sshx "TNexus/connector/ssh"
	"TNexus/mcp/storekit"

	"golang.org/x/crypto/ssh"
)

// RemoteHost 远程 SSH/SFTP 任务依赖（由 mcp.Service 实现）
type RemoteHost interface {
	CheckPipelineServer(ctx context.Context, alias, trigger string) error
	PathBlocked(p string) bool
	DangerousLocalTarget(p string) bool
	WithSSHRetry(ctx context.Context, alias string, fn func(*ssh.Client) error) error
	RedactOutput(ctx context.Context, text, alias string) string
}

// RunUploadTask SFTP 上传（文件或目录）
func RunUploadTask(ctx context.Context, host RemoteHost, alias, localPath, remotePath string, timeout time.Duration, trigger string, onData func(string)) (int, string, error) {
	if err := host.CheckPipelineServer(ctx, alias, trigger); err != nil {
		return 0, "", err
	}
	if host.PathBlocked(remotePath) {
		return 0, "", fmt.Errorf("[blocked] 敏感路径禁止写入: %s", remotePath)
	}
	local := storekit.ExpandHome(localPath)
	st, err := os.Stat(local)
	if err != nil {
		return 0, "", fmt.Errorf("本机路径不存在: %w", err)
	}
	say := func(text string) string {
		if onData != nil {
			onData(text)
		}
		return text
	}
	if st.IsDir() {
		files, total, cerr := storekit.CountLocalFiles(local)
		if cerr != nil {
			return 0, "", cerr
		}
		if limErr := CheckDirTransferLimits(files, total); limErr != nil {
			return 0, "", limErr
		}
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var files int
	var bytes int64
	lastReport := time.Now()
	report := func(done int, sent int64) {
		if onData == nil || time.Since(lastReport) < time.Second {
			return
		}
		lastReport = time.Now()
		onData(FormatTransferProgress("上传", done, sent))
	}
	err = host.WithSSHRetry(tctx, alias, func(cli *ssh.Client) error {
		n, b, uerr := sshx.SFTPUploadPath(tctx, cli, local, remotePath, report)
		files, bytes = n, b
		return uerr
	})
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return 124, "", fmt.Errorf("[timeout] 上传超时（%s）", timeout)
		}
		if ctx.Err() != nil {
			return 130, "", fmt.Errorf("[cancelled] 已取消")
		}
		return 1, "", fmt.Errorf("上传失败: %w", err)
	}
	return 0, say(FormatTransferDone(true, files, bytes, local, remotePath)), nil
}

// RunDownloadTask SFTP 下载
func RunDownloadTask(ctx context.Context, host RemoteHost, alias, localPath, remotePath string, timeout time.Duration, trigger string, onData func(string)) (int, string, error) {
	if err := host.CheckPipelineServer(ctx, alias, trigger); err != nil {
		return 0, "", err
	}
	if host.PathBlocked(remotePath) {
		return 0, "", fmt.Errorf("[blocked] 敏感路径禁止读取: %s", remotePath)
	}
	local := storekit.ExpandHome(localPath)
	if host.PathBlocked(local) {
		return 0, "", fmt.Errorf("[blocked] 本机目标命中敏感路径: %s", local)
	}
	if host.DangerousLocalTarget(local) {
		return 0, "", fmt.Errorf("[denied] 本机目标不能是根目录或用户主目录: %s", local)
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var files int
	var bytes int64
	lastReport := time.Now()
	report := func(done int, got int64) {
		if onData == nil || time.Since(lastReport) < time.Second {
			return
		}
		lastReport = time.Now()
		onData(FormatTransferProgress("下载", done, got))
	}
	err := host.WithSSHRetry(tctx, alias, func(cli *ssh.Client) error {
		n, b, derr := sshx.SFTPDownloadPath(tctx, cli, remotePath, local, report)
		files, bytes = n, b
		return derr
	})
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return 124, "", fmt.Errorf("[timeout] 下载超时（%s）", timeout)
		}
		if ctx.Err() != nil {
			return 130, "", fmt.Errorf("[cancelled] 已取消")
		}
		return 1, "", fmt.Errorf("下载失败: %w", err)
	}
	out := FormatTransferDone(false, files, bytes, local, remotePath)
	if onData != nil {
		onData(out)
	}
	return 0, out, nil
}

// RunRemoteTask SSH 远程脚本
func RunRemoteTask(ctx context.Context, host RemoteHost, alias, script, workdir string, env map[string]string, timeout time.Duration, trigger string) (int, string, error) {
	if err := host.CheckPipelineServer(ctx, alias, trigger); err != nil {
		return 0, "", err
	}
	cmd := BuildRemoteCommand(script, workdir, env)
	var res sshx.ExecResult
	err := host.WithSSHRetry(ctx, alias, func(cli *ssh.Client) error {
		var e error
		res, e = sshx.Exec(ctx, cli, cmd, timeout)
		return e
	})
	out := host.RedactOutput(context.Background(), res.Stdout+res.Stderr, alias)
	if err != nil {
		if strings.Contains(err.Error(), "[timeout]") {
			return 124, out, fmt.Errorf("[timeout] 任务超时（%s）", timeout)
		}
		return res.ExitCode, out, err
	}
	if res.ExitCode != 0 {
		return res.ExitCode, out, fmt.Errorf("远程命令失败，退出码 %d", res.ExitCode)
	}
	return 0, out, nil
}
