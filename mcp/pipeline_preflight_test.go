package mcp

import (
	"context"
	"strings"
	"testing"
)

func TestPreflightPipelinePassesForLocalTask(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	p := Pipeline{
		ID:      "pl-ok",
		Name:    "本地任务",
		Enabled: true,
		Stages: []PipelineStage{{
			Name:  "build",
			Tasks: []PipelineTask{{Name: "echo", Type: PipelineTaskShell, Script: "echo hi"}},
		}},
	}
	pf := s.preflightPipeline(context.Background(), p, false)
	if !pf.OK {
		t.Fatalf("纯本机任务不应有阻断项: %+v", pf.Issues)
	}
	if pf.PipelineID != p.ID || pf.CheckedAt == "" {
		t.Fatalf("预检结果字段不完整: %+v", pf)
	}
}

func TestPreflightPipelineCatchesBrokenResources(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	p := Pipeline{
		ID:      "pl-bad",
		Name:    "坏配置",
		Enabled: true,
		Stages: []PipelineStage{{
			Name: "run",
			Tasks: []PipelineTask{
				{Name: "远端命令", Type: PipelineTaskSSH, Server: "missing-host", Script: "echo hi"},
				{Name: "上传", Type: PipelineTaskUpload, Server: "missing-host", LocalPath: "/no/such/file", RemotePath: "/tmp/x"},
				{Name: "对象", Type: PipelineTaskS3Upload, S3: "missing-bucket", LocalPath: "/tmp", RemotePath: "backups/x"},
				{Name: "体检", Type: PipelineTaskHTTP, URL: "not-a-url"},
				{Name: "下载", Type: PipelineTaskDownload, Server: "missing-host", LocalPath: "/", RemotePath: "/tmp/a"},
			},
		}},
	}
	pf := s.preflightPipeline(context.Background(), p, false)
	if pf.OK {
		t.Fatal("有坏资源时预检不应通过")
	}
	wants := []string{
		"服务器「missing-host」不存在",
		"本机源路径不存在",
		"S3 配置「missing-bucket」不可用",
		"URL 无效",
		"本机目标不能是根目录或用户主目录",
	}
	var all strings.Builder
	for _, is := range pf.Issues {
		all.WriteString(is.Message)
		all.WriteByte('\n')
	}
	for _, want := range wants {
		if !strings.Contains(all.String(), want) {
			t.Fatalf("预检缺少「%s」，实际：\n%s", want, all.String())
		}
	}
	if preflightBlockReason(pf) == "" || !strings.Contains(preflightBlockReason(pf), "运行前检查未通过") {
		t.Fatalf("阻断原因不合理: %s", preflightBlockReason(pf))
	}
}

func TestPreflightPipelineRejectsDisabled(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	p := Pipeline{
		ID:      "pl-disabled",
		Name:    "停用",
		Enabled: false,
		Stages: []PipelineStage{{
			Name:  "s",
			Tasks: []PipelineTask{{Name: "echo", Type: PipelineTaskShell, Script: "echo hi"}},
		}},
	}
	pf := s.preflightPipeline(context.Background(), p, false)
	if pf.OK {
		t.Fatal("停用的流水线预检应失败")
	}
	if !strings.Contains(preflightBlockReason(pf), "已停用") {
		t.Fatalf("应提示流水线停用: %s", preflightBlockReason(pf))
	}
}
