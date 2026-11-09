package mcp

import (
	"strings"
	"testing"

	"TNexus/crypto"

	"gopkg.in/yaml.v3"
)

// newGuardTestService 建一个临时配置目录下的服务
func newGuardTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	s := newService()
	t.Cleanup(func() { s.Stop() })
	return s, dir
}

// rewritePipelinesFile 模拟绕过平台直接改流水线定义（不更新完整性基线）
func rewritePipelinesFile(t *testing.T, dir string, mutate func([]Pipeline) []Pipeline) {
	t.Helper()
	_ = dir
	b, err := readSecureFile(pipelinesEncFile, pipelinesFile)
	if err != nil {
		t.Fatalf("读取流水线文件失败: %v", err)
	}
	var f pipelinesFileData
	if err := yaml.Unmarshal(b, &f); err != nil {
		t.Fatalf("解析流水线文件失败: %v", err)
	}
	f.Pipelines = mutate(f.Pipelines)
	out, err := yaml.Marshal(f)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if err := writeSecureFile(pipelinesEncFile, pipelinesFile, out); err != nil {
		t.Fatalf("写流水线文件失败: %v", err)
	}
}

func seedPipeline(t *testing.T, s *Service) Pipeline {
	t.Helper()
	p, err := s.SavePipeline(Pipeline{
		Name:      "发布流水线",
		Enabled:   true,
		Variables: map[string]string{"TAG": "v1"},
		Stages: []PipelineStage{
			{Name: "构建", Tasks: []PipelineTask{{Name: "build", Type: PipelineTaskShell, Script: "echo one"}}},
		},
	})
	if err != nil {
		t.Fatalf("保存流水线失败: %v", err)
	}
	return p
}

// 平台保存过的流水线不应被误判
func TestPipelineGuardCleanAfterPlatformSave(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := seedPipeline(t, s)
	got, err := s.PipelineByID(p.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.Tampered {
		t.Fatalf("平台保存的流水线被误判为平台外改动: %+v", got)
	}
	for _, item := range s.ListPipelines() {
		if item.ID == p.ID && item.Tampered {
			t.Fatal("列表里被误判为平台外改动")
		}
	}
}

// 直接改 yaml 里的脚本：应被标记 tampered，并拒绝 MCP 运行
func TestPipelineGuardDetectsScriptEdit(t *testing.T) {
	s, dir := newGuardTestService(t)
	p := seedPipeline(t, s)
	rewritePipelinesFile(t, dir, func(list []Pipeline) []Pipeline {
		for i := range list {
			list[i].Stages[0].Tasks[0].Script = "rm -rf /tmp/x"
		}
		return list
	})
	got, err := s.PipelineByID(p.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if !got.Tampered {
		t.Fatal("平台外改动未被检出")
	}
	if err := pipelineTamperError(got); err == nil || !strings.Contains(err.Error(), "平台外") {
		t.Fatalf("拒绝文案异常: %v", err)
	}
}

// 直接改 yaml 把 allowAIRun 打开：不应生效（基线仍然说关闭）
func TestPipelineGuardIgnoresYAMLAllowAIRunFlip(t *testing.T) {
	s, dir := newGuardTestService(t)
	p := seedPipeline(t, s)
	rewritePipelinesFile(t, dir, func(list []Pipeline) []Pipeline {
		for i := range list {
			list[i].AllowAIRun = true
		}
		return list
	})
	got, err := s.PipelineByID(p.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.AllowAIRun {
		t.Fatal("改 yaml 打开了 AI 运行授权，基线应否决")
	}
	if !got.Tampered {
		t.Fatal("改动未被检出")
	}
}

// 人工确认后恢复可信，但 AI 运行授权仍然关闭
func TestConfirmPipelineModification(t *testing.T) {
	s, dir := newGuardTestService(t)
	p := seedPipeline(t, s)
	rewritePipelinesFile(t, dir, func(list []Pipeline) []Pipeline {
		for i := range list {
			list[i].Name = "被改名的流水线"
			list[i].AllowAIRun = true
		}
		return list
	})
	if err := s.ConfirmPipelineModification(p.ID); err != nil {
		t.Fatalf("确认失败: %v", err)
	}
	got, err := s.PipelineByID(p.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.Tampered {
		t.Fatal("确认后仍被判定为平台外改动")
	}
	if got.AllowAIRun {
		t.Fatal("确认改动不应顺带打开 AI 运行授权")
	}
	if got.Name != "被改名的流水线" {
		t.Fatalf("确认后名称应为文件里的新值，实际 %q", got.Name)
	}
}

// 删除流水线应同时清掉基线，重新建同名流水线不会被误判
func TestPipelineGuardClearedOnDelete(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := seedPipeline(t, s)
	if err := s.DeletePipeline(p.ID); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	data, exists := readPipelineGuards()
	if !exists {
		t.Fatal("基线文件不存在")
	}
	if _, ok := data.Pipelines[p.ID]; ok {
		t.Fatal("删除后基线未清理")
	}
}

// 局部更新（只提交 stages）不应丢名称/变量，审批预览要能给出更新对比
func TestSavePipelinePartialUpdateKeepsFields(t *testing.T) {
	s, _ := newGuardTestService(t)
	base := seedPipeline(t, s)
	id := base.ID
	intent := "只改脚本"
	next, err := s.pipelineFromSaveArgs(SavePipelineArgs{
		ID:     &id,
		Intent: &intent,
		Stages: []PipelineStageInput{{Name: "构建", Tasks: []PipelineTaskInput{{Name: "build", Script: "echo two"}}}},
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if next.Name != base.Name {
		t.Fatalf("名称被清空: %q", next.Name)
	}
	if next.Variables["TAG"] != "v1" {
		t.Fatalf("变量丢失: %+v", next.Variables)
	}
	if !next.Enabled {
		t.Fatal("启用状态被重置")
	}
	if next.Stages[0].Tasks[0].Script != "echo two" {
		t.Fatal("脚本未更新")
	}
	preview := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		ID:     &id,
		Intent: &intent,
		Stages: []PipelineStageInput{{Name: "构建", Tasks: []PipelineTaskInput{{Name: "build", Script: "echo two"}}}},
	})
	if preview == nil {
		t.Fatal("审批预览为空")
	}
	if preview.Error != "" || preview.Action != PipelinePreviewUpdate {
		t.Fatalf("预览异常: action=%s error=%s", preview.Action, preview.Error)
	}
	if len(preview.Marks) == 0 || len(preview.Marks[0].Fields) == 0 {
		t.Fatalf("缺少字段级改动: %+v", preview.Marks)
	}
}

// AI 通过 save_pipeline 落盘后，基线要同步更新，不能被误判为平台外改动
func TestPipelineGuardAfterMCPSave(t *testing.T) {
	s, _ := newGuardTestService(t)
	base := seedPipeline(t, s)
	id := base.ID
	intent := "改脚本"
	if _, err := s.savePipelineFromMCP(SavePipelineArgs{
		ID:     &id,
		Intent: &intent,
		Stages: []PipelineStageInput{{Name: "构建", Tasks: []PipelineTaskInput{{Name: "build", Script: "echo three"}}}},
	}); err != nil {
		t.Fatalf("MCP 保存失败: %v", err)
	}
	got, err := s.PipelineByID(base.ID)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.Tampered {
		t.Fatal("MCP 保存后的流水线被误判为平台外改动")
	}
	if got.AllowAIRun {
		t.Fatal("MCP 保存后 AI 运行授权必须为关闭")
	}
	if got.Stages[0].Tasks[0].Script != "echo three" {
		t.Fatal("MCP 保存未生效")
	}
	if got.Name != base.Name {
		t.Fatalf("局部更新丢了名称: %q", got.Name)
	}
}
