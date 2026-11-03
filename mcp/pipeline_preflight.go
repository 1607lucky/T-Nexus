package mcp

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PreflightIssue 一条预检问题；Level=error 时禁止启动运行。
type PreflightIssue struct {
	Level    string `json:"level"` // error | warn
	Stage    int    `json:"stage"`
	Task     int    `json:"task"`
	TaskName string `json:"taskName"`
	Message  string `json:"message"`
}

// PipelinePreflight 运行前检查结果。
type PipelinePreflight struct {
	PipelineID   string           `json:"pipelineId"`
	PipelineName string           `json:"pipelineName"`
	OK           bool             `json:"ok"`
	Deep         bool             `json:"deep"`
	Issues       []PreflightIssue `json:"issues"`
	CheckedAt    string           `json:"checkedAt"`
}

// PreflightPipeline 对已保存的流水线做运行前检查。
// deep=true 时额外拨测 SSH 端口与 S3 Bucket（各 3~5 秒超时），适合界面「运行」前主动检查；
// 启动运行时内部只用 fast 检查，不阻塞点击。
func (s *Service) PreflightPipeline(ctx context.Context, id string, deep bool) (PipelinePreflight, error) {
	p, err := s.PipelineByID(id)
	if err != nil {
		return PipelinePreflight{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return s.preflightPipeline(ctx, p, deep), nil
}

type preflightCollector struct {
	mu     sync.Mutex
	issues []PreflightIssue
}

func (c *preflightCollector) add(level string, stage, task int, name, msg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.issues = append(c.issues, PreflightIssue{Level: level, Stage: stage, Task: task, TaskName: name, Message: msg})
}

// preflightPipeline 收集所有问题而不是遇到第一个就返回，
// 这样界面一次能把「缺服务器 + 路径不存在」都提示出来。
func (s *Service) preflightPipeline(ctx context.Context, p Pipeline, deep bool) PipelinePreflight {
	pf := PipelinePreflight{
		PipelineID:   p.ID,
		PipelineName: p.Name,
		Deep:         deep,
		Issues:       []PreflightIssue{},
		CheckedAt:    time.Now().Format(time.RFC3339),
	}
	var col preflightCollector
	if !p.Enabled {
		col.add("error", -1, -1, "", "流水线已停用，请先启用")
	}
	vaultChecked := map[string]bool{}
	checkVault := func(stage, task int, name, text string) {
		if !strings.Contains(text, "{{vault:") {
			return
		}
		var plains []string
		if _, err := s.resolvePipelineVault(text, &plains); err != nil {
			key := name + "|" + err.Error()
			if vaultChecked[key] {
				return
			}
			vaultChecked[key] = true
			col.add("error", stage, task, name, "凭据占位符无法解析: "+err.Error())
		}
	}
	for si, st := range p.Stages {
		for ti, t := range st.Tasks {
			name := t.Name
			script := expandPipelineVars(t.Script, p.Variables, t.Env)
			workdir := expandPipelineVars(t.WorkDir, p.Variables, t.Env)
			localPath := expandHomePath(expandPipelineVars(t.LocalPath, p.Variables, t.Env))
			remotePath := expandPipelineVars(t.RemotePath, p.Variables, t.Env)
			targetURL := expandPipelineVars(t.URL, p.Variables, t.Env)
			checkVault(si, ti, name, t.Script)
			checkVault(si, ti, name, t.WorkDir)
			checkVault(si, ti, name, t.LocalPath)
			checkVault(si, ti, name, t.RemotePath)
			checkVault(si, ti, name, t.URL)

			switch t.Type {
			case PipelineTaskSSH, PipelineTaskUpload, PipelineTaskDownload:
				srv, err := s.serverByAlias(t.Server)
				if err != nil {
					col.add("error", si, ti, name, "服务器「"+t.Server+"」不存在")
				} else if normalizePolicy(srv.AIPolicy) == PolicyDisabled {
					col.add("error", si, ti, name, "服务器「"+t.Server+"」的 AI 策略为 disabled")
				}
			case PipelineTaskS3Upload, PipelineTaskS3Download:
				if _, _, err := s.s3ByAliasWithSecret(t.S3); err != nil {
					col.add("error", si, ti, name, "S3 配置「"+t.S3+"」不可用: "+err.Error())
				} else if strings.TrimSpace(remotePath) == "" {
					col.add("error", si, ti, name, "对象键 / 前缀不能为空")
				}
			case PipelineTaskHTTP:
				u, perr := url.Parse(strings.TrimSpace(targetURL))
				if perr != nil || u.Scheme == "" || u.Host == "" {
					col.add("error", si, ti, name, "URL 无效: "+targetURL)
				}
			case PipelineTaskWait:
				if t.WaitSecs <= 0 {
					col.add("warn", si, ti, name, "等待秒数为 0，运行时会直接跳过")
				}
			}

			switch t.Type {
			case PipelineTaskUpload:
				info, err := os.Stat(localPath)
				if err != nil {
					col.add("error", si, ti, name, "本机源路径不存在: "+localPath)
				} else if info.IsDir() && deep {
					files, total, cerr := countLocalFiles(localPath)
					if cerr != nil {
						col.add("error", si, ti, name, "读取本机目录失败: "+cerr.Error())
					} else if files > pipelineTransferMaxFiles {
						col.add("error", si, ti, name, fmt.Sprintf("目录内文件数 %d 超过上限 %d，请先打包", files, pipelineTransferMaxFiles))
					} else if total > pipelineTransferMaxBytes {
						col.add("error", si, ti, name, fmt.Sprintf("目录总大小 %s 超过上限 %s，请先打包", humanBytes(total), humanBytes(pipelineTransferMaxBytes)))
					}
				}
			case PipelineTaskDownload, PipelineTaskS3Download:
				if pathBlocked(localPath) {
					col.add("error", si, ti, name, "本机目标命中敏感路径: "+localPath)
				} else if isDangerousLocalTarget(localPath) {
					col.add("error", si, ti, name, "本机目标不能是根目录或用户主目录: "+localPath)
				}
			}
			if isCommandTask(t.Type) && strings.TrimSpace(script) == "" {
				col.add("warn", si, ti, name, "脚本为空，运行时会直接成功")
			}
			if t.Type == PipelineTaskShell && strings.TrimSpace(workdir) != "" {
				if info, err := os.Stat(expandHomePath(workdir)); err != nil || !info.IsDir() {
					col.add("warn", si, ti, name, "工作目录不可用: "+workdir)
				}
			}
		}
	}
	if deep {
		s.preflightConnectivity(ctx, p, &col)
	}
	pf.Issues = col.issues
	pf.OK = true
	for _, is := range pf.Issues {
		if is.Level == "error" {
			pf.OK = false
			break
		}
	}
	return pf
}

// preflightConnectivity 并发拨测 SSH 端口与 S3 Bucket，只验证「可达 + 凭据可用」。
func (s *Service) preflightConnectivity(ctx context.Context, p Pipeline, col *preflightCollector) {
	type target struct {
		alias string
		stage int
		task  int
		name  string
	}
	var servers []target
	var storages []target
	seenSrv := map[string]bool{}
	seenS3 := map[string]bool{}
	for si, st := range p.Stages {
		for ti, t := range st.Tasks {
			switch t.Type {
			case PipelineTaskSSH, PipelineTaskUpload, PipelineTaskDownload:
				if strings.TrimSpace(t.Server) == "" || seenSrv[t.Server] {
					continue
				}
				seenSrv[t.Server] = true
				servers = append(servers, target{alias: t.Server, stage: si, task: ti, name: t.Name})
			case PipelineTaskS3Upload, PipelineTaskS3Download:
				if strings.TrimSpace(t.S3) == "" || seenS3[t.S3] {
					continue
				}
				seenS3[t.S3] = true
				storages = append(storages, target{alias: t.S3, stage: si, task: ti, name: t.Name})
			}
		}
	}
	var wg sync.WaitGroup
	for _, item := range servers {
		wg.Add(1)
		go func(it target) {
			defer wg.Done()
			srv, err := s.serverByAlias(it.alias)
			if err != nil {
				return
			}
			port := srv.Port
			if port <= 0 {
				port = 22
			}
			addr := net.JoinHostPort(strings.TrimSpace(srv.Host), strconv.Itoa(port))
			dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			d := net.Dialer{}
			conn, derr := d.DialContext(dctx, "tcp", addr)
			if derr != nil {
				col.add("error", it.stage, it.task, it.name, "服务器「"+it.alias+"」端口不可达（"+addr+"）: "+derr.Error())
				return
			}
			_ = conn.Close()
		}(item)
	}
	for _, item := range storages {
		wg.Add(1)
		go func(it target) {
			defer wg.Done()
			st, secret, err := s.s3ByAliasWithSecret(it.alias)
			if err != nil {
				return // 静态检查已经报过
			}
			sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			resp, derr := s.s3Do(sctx, st, secret, http.MethodHead, "", nil, nil, 0, s3EmptyHash, "")
			if derr != nil {
				col.add("error", it.stage, it.task, it.name, "S3「"+it.alias+"」不可用: "+derr.Error())
				return
			}
			_ = resp.Body.Close()
		}(item)
	}
	wg.Wait()
}

// preflightBlockReason 把预检错误压成一行，供启动失败时返回给调用方。
func preflightBlockReason(pf PipelinePreflight) string {
	var msgs []string
	errCount := 0
	for _, is := range pf.Issues {
		if is.Level != "error" {
			continue
		}
		errCount++
		if len(msgs) >= 3 {
			continue
		}
		where := is.TaskName
		if where == "" {
			where = "流水线"
		}
		msgs = append(msgs, where+"："+is.Message)
	}
	if len(msgs) == 0 {
		return "运行前检查未通过"
	}
	more := ""
	if errCount > len(msgs) {
		more = "（更多问题见「运行前检查」）"
	}
	return "运行前检查未通过：" + strings.Join(msgs, "；") + more
}
