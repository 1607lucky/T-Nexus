package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"TNexus/crypto"
)

func waitRun(t *testing.T, s *Service, runID string) PipelineRun {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		run, err := s.GetPipelineRun(runID)
		if err != nil {
			t.Fatalf("GetPipelineRun: %v", err)
		}
		if run.Status != RunStatusRunning && run.Status != RunStatusPending {
			return run
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("run 未在 15s 内结束")
	return PipelineRun{}
}

func TestPipelineLocalRunWithVariables(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name:      "本地构建",
		Enabled:   true,
		Variables: map[string]string{"WHO": "nexus"},
		Stages: []PipelineStage{
			{Name: "构建", Tasks: []PipelineTask{
				{Name: "echo", Type: PipelineTaskShell, Script: "echo hello-${WHO}"},
			}},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if p.ID == "" {
		t.Fatal("缺少流水线 id")
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("status=%s err=%s out=%s", done.Status, done.Error, done.Stages[0].Tasks[0].Output)
	}
	if !strings.Contains(done.Stages[0].Tasks[0].Output, "hello-nexus") {
		t.Fatalf("output=%q", done.Stages[0].Tasks[0].Output)
	}
}

// 流水线脚本 / 环境变量支持 {{vault:id}}，执行时本机解密，输出必须强制脱敏
func TestPipelineVaultPlaceholderRedacted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("init vault: %v", err)
	}
	s := New()
	defer s.Stop()
	saved, err := s.SaveInstalledManual(SaveInstalledOpts{
		Server: "", Kind: "credential", Label: "demo", Field: "password", Value: "S3cr3t-值",
	})
	if err != nil {
		t.Fatalf("save credential: %v", err)
	}
	id, _ := saved["id"].(string)
	p := Pipeline{
		ID: "pl-vault", Name: "带凭据", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name:        "echo",
			Type:        PipelineTaskShell,
			Script:      `echo "pwd={{vault:` + id + `.password}}"`,
			TimeoutSecs: 30,
		}}}},
	}
	_, out, err := s.runPipelineTask(context.Background(), p, p.Stages[0].Tasks[0], "ui", nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.Contains(out, "S3cr3t") {
		t.Fatalf("输出泄漏明文: %q", out)
	}
	if !strings.Contains(out, "[REDACTED:vault]") {
		t.Fatalf("输出未脱敏: %q", out)
	}
	// 环境变量里的占位符同样解析，并且不会出现在命令文本里
	envTask := PipelineTask{
		Name: "env", Type: PipelineTaskShell, TimeoutSecs: 30,
		Script: `printf '%s' "$DB_PASS"`,
		Env:    map[string]string{"DB_PASS": "{{vault:" + id + ".password}}"},
	}
	_, envOut, err := s.runPipelineTask(context.Background(), p, envTask, "ui", nil)
	if err != nil {
		t.Fatalf("env run: %v", err)
	}
	if strings.Contains(envOut, "S3cr3t") || !strings.Contains(envOut, "[REDACTED:vault]") {
		t.Fatalf("环境变量明文未脱敏: %q", envOut)
	}
}

// 「是否允许 AI 运行」只能由人在界面开启：
// AI 无法通过结构化字段或 yaml 打开它；保存即关闭——更新也会把人工开启的授权重置掉。
func TestPipelineMCPCannotToggleAllowAIRun(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	human := Pipeline{
		Name: "人工开启", Enabled: true, AllowAIRun: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{Name: "t", Type: PipelineTaskShell, Script: "echo hi"}}}},
	}
	saved, err := s.SavePipeline(human)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// 1) 结构化提交：入参里已无该字段，构造一份带 allowAIRun 的 yaml 也不能生效
	enabled := false
	yamlText := "name: 人工开启\nallowAIRun: false\nstages:\n  - name: s\n    tasks:\n      - name: t\n        script: echo hi\n"
	next, err := s.pipelineFromSaveArgs(SavePipelineArgs{
		ID:      &saved.ID,
		Name:    "人工开启",
		Enabled: &enabled,
		YAML:    &yamlText,
	})
	if err != nil {
		t.Fatalf("解析入参失败: %v", err)
	}
	if next.AllowAIRun {
		t.Fatal("AI 保存必须关闭 allowAIRun，不能沿用人工开启的值")
	}

	// 2) 新流水线即使 yaml 里写了 allowAIRun: true 也必须保持关闭
	yamlNew := "name: 想自我放行\nallowAIRun: true\nstages:\n  - name: s\n    tasks:\n      - name: t\n        script: echo hi\n"
	fresh, err := s.pipelineFromSaveArgs(SavePipelineArgs{YAML: &yamlNew})
	if err != nil {
		t.Fatalf("解析入参失败: %v", err)
	}
	if fresh.AllowAIRun {
		t.Fatal("AI 新建流水线不得自行开启 allowAIRun")
	}
	created, err := s.SavePipeline(fresh)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if created.AllowAIRun {
		t.Fatal("落盘后仍应为关闭")
	}
	if _, err := s.StartPipelineRun(context.Background(), created, "ai", "mcp"); err == nil {
		t.Fatal("未由人开启时 MCP 运行应被拒绝")
	}

	// 3) 人通过界面开启后，AI 再次保存会把它关掉，需要人重新开启
	created.AllowAIRun = true
	if _, err := s.SavePipeline(created); err != nil {
		t.Fatalf("人工开启失败: %v", err)
	}
	if cur, err := s.PipelineByID(created.ID); err != nil || !cur.AllowAIRun {
		t.Fatalf("人工开启应落盘: %+v %v", cur, err)
	}
	again, err := s.pipelineFromSaveArgs(SavePipelineArgs{ID: &created.ID, Name: "想自我放行"})
	if err != nil {
		t.Fatalf("解析入参失败: %v", err)
	}
	if again.AllowAIRun {
		t.Fatal("AI 保存应重置人工开启的 allowAIRun")
	}
	// 走真实保存路径复核：落盘后必须是关闭，且 MCP 运行被拒
	savedAgain, err := s.savePipelineFromMCP(SavePipelineArgs{
		ID:   &created.ID,
		Name: "想自我放行",
		Stages: []PipelineStageInput{{
			Name:  "s",
			Tasks: []PipelineTaskInput{{Name: "t", Type: "shell", Script: "echo hi"}},
		}},
	})
	if err != nil {
		t.Fatalf("AI 保存失败: %v", err)
	}
	after, _ := savedAgain.(Pipeline)
	if after.AllowAIRun {
		t.Fatal("AI 修改后落盘仍应为关闭")
	}
	if _, err := s.StartPipelineRun(context.Background(), after, "ai", "mcp"); err == nil {
		t.Fatal("AI 修改关闭授权后，MCP 运行应被拒绝")
	}
}

// AI 运行必须显式开启 allowAIRun；界面运行不受限
func TestPipelineAllowAIRunRequired(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name: "仅人工", Enabled: true, AllowAIRun: false,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{Name: "t", Type: PipelineTaskShell, Script: "echo hi"}}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := s.StartPipelineRun(context.Background(), p, "ai", "mcp"); err == nil {
		t.Fatal("未开启 allowAIRun 时 MCP 运行应被拒绝")
	}
	run, err := s.StartPipelineRun(context.Background(), p, "human", "ui")
	if err != nil {
		t.Fatalf("界面运行不应受限: %v", err)
	}
	waitRun(t, s, run.ID)
	// 开启后 AI 才可运行
	p.AllowAIRun = true
	if _, err := s.SavePipeline(p); err != nil {
		t.Fatalf("update: %v", err)
	}
	run, err = s.StartPipelineRun(context.Background(), p, "ai", "mcp")
	if err != nil {
		t.Fatalf("开启后应允许 AI 运行: %v", err)
	}
	waitRun(t, s, run.ID)
}

// 开启 allowAIRun 后，run_pipeline 过闸免审批；save_pipeline 仍进审批
func TestGateRunPipelineSkipsApprovalWhenAllowAIRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("init vault: %v", err)
	}
	s := New()
	defer s.Stop()

	p, err := s.SavePipeline(Pipeline{
		Name: "AI可跑", Enabled: true, AllowAIRun: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{Name: "t", Type: PipelineTaskShell, Script: "echo hi"}}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	intent := "跑一次冒烟"
	via, reason, gerr := s.gate(context.Background(), "run_pipeline", "", "运行流水线", RunPipelineArgs{ID: p.ID, Intent: &intent})
	if gerr != nil {
		t.Fatalf("gate: %v", gerr)
	}
	if via {
		t.Fatal("开启 allowAIRun 后不应走人工审批")
	}
	if !strings.Contains(reason, "免人工审批") {
		t.Fatalf("reason=%q", reason)
	}
	if n := len(s.approvals.List()); n != 0 {
		t.Fatalf("审批队列应为空，实际 %d", n)
	}

	// 缺 intent 仍拒（即便已开 AllowAIRun）
	if _, _, err := s.gate(context.Background(), "run_pipeline", "", "运行流水线", RunPipelineArgs{ID: p.ID}); err == nil {
		t.Fatal("AllowAIRun 开启时缺 intent 仍应拒绝")
	}

	// save 仍需审批
	saveIntent := "改脚本"
	args := SavePipelineArgs{
		ID: &p.ID, Name: p.Name, Intent: &saveIntent,
		Stages: []PipelineStageInput{{Name: "s", Tasks: []PipelineTaskInput{{Name: "t", Script: "echo next"}}}},
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := s.gate(context.Background(), "save_pipeline", "", "更新流水线", args)
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		if len(s.approvals.List()) > 0 {
			found = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatal("save_pipeline 仍应进入审批")
	}
	_ = s.approvals.Resolve(s.approvals.List()[0].ID, false, "测试拒绝")
	<-done
}

// 取消是止损操作：免审批、免 intent
func TestCancelPipelineRunNeedsNoApproval(t *testing.T) {
	if kind := toolKinds["cancel_pipeline_run"]; kind != kindMeta {
		t.Fatalf("cancel_pipeline_run 应为 kindMeta，实际 %q", kind)
	}
}

func TestPipelineStageFailureStopsLaterStages(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name:    "失败中断",
		Enabled: true,
		Stages: []PipelineStage{
			{Name: "构建", Tasks: []PipelineTask{{Name: "bad", Type: PipelineTaskShell, Script: "exit 3"}}},
			{Name: "发布", Tasks: []PipelineTask{{Name: "never", Type: PipelineTaskShell, Script: "echo should-not-run"}}},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusFailed {
		t.Fatalf("status=%s", done.Status)
	}
	if done.Stages[0].Tasks[0].ExitCode != 3 {
		t.Fatalf("exit=%d", done.Stages[0].Tasks[0].ExitCode)
	}
	if done.Stages[1].Status != RunStatusSkipped {
		t.Fatalf("后续阶段应收敛为 skipped（避免界面一直显示执行中），实际=%s", done.Stages[1].Status)
	}
	for _, tr := range done.Stages[1].Tasks {
		if tr.Status != RunStatusSkipped {
			t.Fatalf("未执行的任务应标为 skipped，实际=%s", tr.Status)
		}
	}
}

// MCP 保存流水线必须进入人工审批，且审批项携带可视化预览
func TestGateSavePipelineRequiresApprovalWithPreview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("init vault: %v", err)
	}
	s := New()
	defer s.Stop()

	intent := "新建一条发布流水线"
	args := SavePipelineArgs{
		Name:   "审批预览流水线",
		Intent: &intent,
		Stages: []PipelineStageInput{
			{Name: "构建", Tasks: []PipelineTaskInput{{Name: "build", Script: "echo build"}}},
		},
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := s.gate(context.Background(), "save_pipeline", "", "新建流水线「审批预览流水线」", args)
		done <- err
	}()

	var item ApprovalItem
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list := s.approvals.List()
		if len(list) > 0 {
			item = list[0]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if item.ID == "" {
		t.Fatal("save_pipeline 未进入审批队列")
	}
	if item.Pipeline == nil {
		t.Fatal("审批项缺少流水线可视化预览")
	}
	if item.Pipeline.Action != PipelinePreviewCreate {
		t.Fatalf("预览动作=%s", item.Pipeline.Action)
	}
	if len(item.Pipeline.Pipeline.Stages) != 1 || len(item.Pipeline.Marks) == 0 {
		t.Fatalf("预览结构不完整: %+v", item.Pipeline)
	}
	if err := s.approvals.Resolve(item.ID, true, ""); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("放行后 gate 应通过: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("放行后 gate 未返回")
	}
}

// 审批预览应给出新建/更新/删除动作与结构变更标记
func TestPipelineApprovalPreviewMarks(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	base, err := s.SavePipeline(Pipeline{
		Name:    "原流水线",
		Enabled: true,
		Stages: []PipelineStage{
			{Name: "构建", Tasks: []PipelineTask{{Name: "build", Type: PipelineTaskShell, Script: "echo one"}}},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// 新建：整条流水线的阶段都应标记新增
	created := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		Name: "全新流水线",
		Stages: []PipelineStageInput{
			{Name: "部署", Tasks: []PipelineTaskInput{{Name: "deploy", Script: "echo deploy"}}},
		},
	})
	if created == nil || created.Action != PipelinePreviewCreate {
		t.Fatalf("新建预览异常: %+v", created)
	}
	if len(created.Marks) != 1 || created.Marks[0].Kind != PipelineMarkAdded || created.Marks[0].Task != -1 {
		t.Fatalf("新建标记=%+v", created.Marks)
	}

	// 更新：改名 + 改脚本 + 追加阶段
	id := base.ID
	updated := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		ID:   &id,
		Name: "改后的流水线",
		Stages: []PipelineStageInput{
			{Name: "构建", Tasks: []PipelineTaskInput{{Name: "build", Script: "echo two"}}},
			{Name: "发布", Tasks: []PipelineTaskInput{{Name: "release", Script: "echo release"}}},
		},
	})
	if updated == nil || updated.Action != PipelinePreviewUpdate || updated.Current == nil {
		t.Fatalf("更新预览异常: %+v", updated)
	}
	var modified, added bool
	for _, m := range updated.Marks {
		if m.Stage == 0 && m.Task == 0 && m.Kind == PipelineMarkModified {
			modified = true
		}
		if m.Stage == 1 && m.Task == -1 && m.Kind == PipelineMarkAdded {
			added = true
		}
	}
	if !modified || !added {
		t.Fatalf("更新标记不完整: %+v", updated.Marks)
	}
	if len(updated.Changes) == 0 || !strings.Contains(strings.Join(updated.Changes, "|"), "名称") {
		t.Fatalf("流水线级变更说明缺失: %+v", updated.Changes)
	}

	// 删除：每个阶段都应标记为移除
	del := s.pipelineApprovalPreview("delete_pipeline", DeletePipelineArgs{ID: base.ID})
	if del == nil || del.Action != PipelinePreviewDelete || len(del.Marks) != len(base.Stages) {
		t.Fatalf("删除预览异常: %+v", del)
	}
	if del.Marks[0].Kind != PipelineMarkRemoved {
		t.Fatalf("删除标记=%+v", del.Marks)
	}
}

// 任务环境变量名会被拼进远端 export 语句，非法名必须拒绝（否则等于命令注入）
func TestPipelineRejectsUnsafeEnvKey(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	_, err := s.SavePipeline(Pipeline{
		Name:    "注入",
		Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name:   "t",
			Type:   PipelineTaskShell,
			Script: "echo hi",
			Env:    map[string]string{"A; touch /tmp/pwned #": "1"},
		}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "环境变量名非法") {
		t.Fatalf("非法环境变量名应被拒绝，err=%v", err)
	}
	// 合法名（含下划线、数字）应放行
	if _, err := s.SavePipeline(Pipeline{
		Name:    "正常",
		Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name: "t", Type: PipelineTaskShell, Script: "echo hi", Env: map[string]string{"APP_ENV2": "prod"},
		}}}},
	}); err != nil {
		t.Fatalf("合法环境变量被误拒: %v", err)
	}
}

// ${VAR} 可以把危险命令藏在原文外，执行前必须按展开后的文本再校验一次
func TestPipelineExpandedScriptBlockedAtRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("init vault: %v", err)
	}
	s := New()
	defer s.Stop()
	p := Pipeline{
		ID:        "pl-guard",
		Name:      "隐藏命令",
		Enabled:   true,
		Variables: map[string]string{"CMD": "TRUNCATE TABLE users"},
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{
			{Name: "t", Type: PipelineTaskShell, Script: "${CMD}", TimeoutSecs: 30},
		}}},
	}
	_, out, err := s.runPipelineTask(context.Background(), p, p.Stages[0].Tasks[0], "ui", nil)
	if err == nil || !strings.Contains(err.Error(), "[blocked]") {
		t.Fatalf("展开后命中黑名单应拒绝，err=%v out=%q", err, out)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("被拦截的任务不应产生输出: %q", out)
	}
}

// 非法凭据占位符（id/field 含非法字符）保存时就该拒绝，避免执行期才炸
func TestPipelineRejectsInvalidVaultPlaceholder(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	_, err := s.SavePipeline(Pipeline{
		Name: "坏占位符", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name: "t", Type: PipelineTaskShell, Script: "echo {{vault:../etc/passwd}}",
		}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "非法凭据占位符") {
		t.Fatalf("非法占位符应被拒绝，err=%v", err)
	}
	// 合法占位符（未解锁时不解析）应能保存
	if _, err := s.SavePipeline(Pipeline{
		Name: "好占位符", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name: "t", Type: PipelineTaskShell, Script: "echo {{vault:db-1.password}}",
		}}}},
	}); err != nil {
		t.Fatalf("合法占位符被误拒: %v", err)
	}
}

// 审批预览要把展开后的风险暴露出来，永久黑名单则直接给 Blocked
func TestPipelineApprovalPreviewSurfacesRisk(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	risky := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		Name:      "部署",
		Variables: map[string]string{"CMD": "sudo systemctl restart nginx"},
		Stages: []PipelineStageInput{{Name: "执行", Tasks: []PipelineTaskInput{
			{Name: "restart", Script: "${CMD}"},
		}}},
	})
	if risky == nil || len(risky.Warnings) == 0 {
		t.Fatalf("应识别展开后的高风险动作: %+v", risky)
	}
	if !risky.Risky() {
		t.Fatal("Risky 应为 true")
	}
	blocked := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		Name:      "清库",
		Variables: map[string]string{"CMD": "TRUNCATE TABLE users"},
		Stages: []PipelineStageInput{{Name: "执行", Tasks: []PipelineTaskInput{
			{Name: "wipe", Script: "${CMD}"},
		}}},
	})
	if blocked == nil || blocked.Blocked == "" {
		t.Fatalf("展开后命中永久黑名单应给出 Blocked: %+v", blocked)
	}
}

// 审批指纹：定义变化即失效，且只能消费一次
func TestPipelineApprovalFingerprint(t *testing.T) {
	s := newService()
	p := Pipeline{ID: "pl-x", Name: "发布", Enabled: true, Stages: []PipelineStage{
		{Name: "s", Tasks: []PipelineTask{{Name: "t", Type: PipelineTaskShell, Script: "echo hi"}}},
	}}
	fp1 := pipelineFingerprint(p)
	if fp1 == "" || fp1 != pipelineFingerprint(p) {
		t.Fatal("同一定义指纹应稳定")
	}
	changed := p
	changed.Stages = []PipelineStage{{Name: "s", Tasks: []PipelineTask{{Name: "t", Type: PipelineTaskShell, Script: "echo changed"}}}}
	if pipelineFingerprint(changed) == fp1 {
		t.Fatal("定义变化后指纹必须不同")
	}
	s.rememberApprovedRun(p.ID, fp1)
	got, ok := s.consumeApprovedRun(p.ID)
	if !ok || got != fp1 {
		t.Fatalf("审批记录读取异常: ok=%v got=%s", ok, got)
	}
	if _, ok := s.consumeApprovedRun(p.ID); ok {
		t.Fatal("审批记录只能消费一次")
	}
}

// 展开后命中永久黑名单的流水线：直接拒绝且不产生审批项（审批不能成为放行通道）
func TestGateBlocksExpandedLethalWithoutApproval(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("init vault: %v", err)
	}
	s := New()
	defer s.Stop()

	intent := "做点事情"
	args := SavePipelineArgs{
		Name:      "隐藏",
		Variables: map[string]string{"CMD": "TRUNCATE TABLE users"},
		Stages: []PipelineStageInput{
			{Name: "执行", Tasks: []PipelineTaskInput{{Name: "wipe", Script: "${CMD}"}}},
		},
		Intent: &intent,
	}
	_, _, err := s.gate(context.Background(), "save_pipeline", "", "新建流水线「隐藏」", args)
	if err == nil || !strings.Contains(err.Error(), "[blocked]") {
		t.Fatalf("展开后命中黑名单应直接 [blocked]，err=%v", err)
	}
	if n := len(s.approvals.List()); n != 0 {
		t.Fatalf("黑名单命中不应进入审批队列，实际 %d 条", n)
	}

	// 结构不合法（没有阶段）也不应浪费一次审批
	bad := SavePipelineArgs{Name: "空壳", Intent: &intent}
	if _, _, err := s.gate(context.Background(), "save_pipeline", "", "新建流水线「空壳」", bad); err == nil {
		t.Fatal("缺少阶段应被拒绝")
	}
	if n := len(s.approvals.List()); n != 0 {
		t.Fatalf("非法结构不应进入审批队列，实际 %d 条", n)
	}
}

func TestPipelineYAMLRoundTripAndBlockedScript(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	text := `name: YAML 流水线
enabled: true
variables:
  APP: demo
stages:
  - name: 构建
    tasks:
      - name: build
        type: shell
        script: echo ${APP}
`
	p, err := s.SavePipelineYAML(text, "")
	if err != nil {
		t.Fatalf("save yaml: %v", err)
	}
	out, err := s.PipelineYAML(p.ID)
	if err != nil {
		t.Fatalf("export yaml: %v", err)
	}
	if !strings.Contains(out, "YAML 流水线") || !strings.Contains(out, "echo ${APP}") {
		t.Fatalf("yaml=%s", out)
	}
	_, err = s.SavePipeline(Pipeline{
		Name:    "危险",
		Enabled: true,
		Stages:  []PipelineStage{{Name: "s", Tasks: []PipelineTask{{Name: "t", Type: PipelineTaskShell, Script: "mkfs.ext4 /dev/sda1"}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "[blocked]") {
		t.Fatalf("应命中黑名单，err=%v", err)
	}
}

// 执行中的增量输出应在任务结束前回调，供控制台实时展示
func TestPipelineLocalTaskStreamsOutput(t *testing.T) {
	got := make(chan string, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = runLocalTask(context.Background(), "echo first; sleep 1.2; echo second", "", nil, 10*time.Second, func(text string) {
			select {
			case got <- text:
			default:
			}
		})
	}()
	select {
	case v := <-got:
		if !strings.Contains(v, "first") {
			t.Fatalf("首段输出=%q", v)
		}
		if strings.Contains(v, "second") {
			t.Fatalf("不应已包含任务结尾输出：%q", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未收到增量输出")
	}
	<-done
}

// 变量备注只保留有对应变量的条目，并随流水线落盘、导出 YAML
func TestPipelineVariableNotes(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	saved, err := s.SavePipeline(Pipeline{
		Name:          "带备注",
		Enabled:       true,
		Variables:     map[string]string{"APP_DIR": "/opt/app", "EMPTY": ""},
		VariableNotes: map[string]string{"APP_DIR": "应用部署目录", "EMPTY": "  ", "ORPHAN": "没有对应变量"},
		Stages: []PipelineStage{{Name: "构建", Tasks: []PipelineTask{
			{Name: "build", Type: PipelineTaskShell, Script: "echo ${APP_DIR}", Env: map[string]string{"JAVA_HOME": "/usr/lib/jvm"}, EnvNotes: map[string]string{"JAVA_HOME": "编译用 JDK", "MISSING": "没有对应变量"}},
		}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.VariableNotes["APP_DIR"] != "应用部署目录" {
		t.Fatalf("变量备注=%v", saved.VariableNotes)
	}
	if _, ok := saved.VariableNotes["ORPHAN"]; ok {
		t.Fatalf("孤儿备注应被丢弃: %v", saved.VariableNotes)
	}
	if _, ok := saved.VariableNotes["EMPTY"]; ok {
		t.Fatalf("空备注应被丢弃: %v", saved.VariableNotes)
	}
	envNotes := saved.Stages[0].Tasks[0].EnvNotes
	if envNotes["JAVA_HOME"] != "编译用 JDK" {
		t.Fatalf("任务环境变量备注=%v", envNotes)
	}
	if _, ok := envNotes["MISSING"]; ok {
		t.Fatalf("任务环境变量孤儿备注应被丢弃: %v", envNotes)
	}
	// 重新读取验证落盘
	again, err := s.PipelineByID(saved.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if again.VariableNotes["APP_DIR"] != "应用部署目录" || again.Stages[0].Tasks[0].EnvNotes["JAVA_HOME"] != "编译用 JDK" {
		t.Fatalf("备注未持久化: %+v", again)
	}
	text, err := s.PipelineYAML(saved.ID)
	if err != nil {
		t.Fatalf("yaml: %v", err)
	}
	if !strings.Contains(text, "应用部署目录") {
		t.Fatalf("YAML 未包含变量备注: %s", text)
	}
}

// 审计详情预览：save_pipeline 只能还原结构，脱敏脚本应替换为可读占位说明
func TestPipelineAuditPreview(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	params := `{"name":"审计流水线","variables":{"APP_DIR":"/opt/app"},"stages":[{"name":"构建","tasks":[{"name":"build","type":"shell","script":"[REDACTED]"}]}]}`
	out := s.PreviewPipelineAudit("save_pipeline", params)
	if out == nil || out.Action != PipelinePreviewCreate {
		t.Fatalf("预览=%+v", out)
	}
	if len(out.Pipeline.Stages) != 1 || len(out.Pipeline.Stages[0].Tasks) != 1 {
		t.Fatalf("结构还原失败: %+v", out.Pipeline)
	}
	if strings.Contains(out.Pipeline.Stages[0].Tasks[0].Script, "[REDACTED]") {
		t.Fatalf("脚本占位未替换: %q", out.Pipeline.Stages[0].Tasks[0].Script)
	}
	if out.Note == "" {
		t.Fatal("审计回放应提示数据来源")
	}
	// 运行记录只带 pipeline_id：按当前定义渲染
	saved, err := s.SavePipeline(Pipeline{
		Name:    "可运行",
		Enabled: true,
		Stages:  []PipelineStage{{Name: "清理", Tasks: []PipelineTask{{Name: "rm", Type: PipelineTaskShell, Script: "rm -rf ${APP_DIR}/target"}}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run := s.PreviewPipelineAudit("run_pipeline", `{"pipeline_id":"`+saved.ID+`"}`)
	if run == nil || run.Action != PipelinePreviewRun || run.Pipeline.ID != saved.ID {
		t.Fatalf("运行预览=%+v", run)
	}
	if len(run.Warnings) == 0 {
		t.Fatal("递归删除应给出高风险提示")
	}
	// 已删除的流水线：给出明确提示而不是空预览
	gone := s.PreviewPipelineAudit("run_pipeline", `{"pipeline_id":"pl-missing"}`)
	if gone == nil || len(gone.Changes) == 0 {
		t.Fatalf("缺失流水线预览=%+v", gone)
	}
	if s.PreviewPipelineAudit("ssh_exec", `{}`) != nil {
		t.Fatal("非流水线工具不应生成预览")
	}
}

// 审计详情预览要覆盖所有工具类型，不只是流水线；脱敏参数不能把凭据带出来
func TestAuditPreviewAllToolKinds(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	cases := []struct {
		tool string
		args string
		kind string
		want string
	}{
		{"ssh_exec", `{"server":"web-1","command":"systemctl restart nginx","timeout_secs":30,"intent":"重启"}`, "shell", "systemctl restart nginx"},
		{"ssh_exec_script", `{"server":"web-1","script":"echo hi\necho there"}`, "shell", "echo there"},
		{"ssh_exec_multi", `{"servers":["web-1","web-2"],"command":"uptime"}`, "shell", "uptime"},
		{"db_query", `{"db":"main","sql":"SELECT * FROM t WHERE id = 1","max_rows":50}`, "sql", "SELECT * FROM t"},
		{"db_exec", `{"db":"main","sql":"UPDATE t SET a = 1","intent":"修数据"}`, "sql", "UPDATE t SET a = 1"},
		{"sftp_write", `{"server":"web-1","path":"/etc/app.conf","content":"[REDACTED]"}`, "text", "/etc/app.conf"},
		{"sftp_upload", `{"server":"web-1","local_path":"/tmp/a","remote_path":"/opt/a"}`, "path", "/opt/a"},
		{"tail_log", `{"server":"web-1","path":"/var/log/syslog","lines":100}`, "path", "/var/log/syslog"},
		{"service_status", `{"server":"web-1","service":"nginx"}`, "text", "nginx"},
		{"port_check", `{"server":"web-1","port":443}`, "text", "443"},
		{"save_credential", `{"server":"web-1","kind":"ssh","label":"运维","fields":{"password":"[REDACTED]"}}`, "json", "password"},
		{"get_skill", `{"name":"deploy"}`, "json", "deploy"},
	}
	for _, c := range cases {
		got := s.PreviewAuditEntry(c.tool, "", c.args)
		if got == nil {
			t.Fatalf("%s 未生成预览", c.tool)
		}
		if got.Kind != c.kind {
			t.Fatalf("%s kind=%s 期望 %s", c.tool, got.Kind, c.kind)
		}
		body := got.Text
		for _, f := range got.Meta {
			body += " " + f.Value
		}
		if !strings.Contains(body, c.want) {
			t.Fatalf("%s 预览缺少内容 %q: %+v", c.tool, c.want, got)
		}
		if strings.Contains(body, "S3cr3t") {
			t.Fatalf("%s 预览泄漏了敏感值", c.tool)
		}
		if toolKinds[c.tool] == kindMutating && !got.Danger {
			t.Fatalf("%s 改动型操作应标记高风险", c.tool)
		}
	}
	// 参数缺失 / 非法 JSON 时也要有可读预览，不能空白
	if empty := s.PreviewAuditEntry("nexus_ping", "", ""); empty == nil || empty.Note == "" {
		t.Fatalf("空参数预览=%+v", empty)
	}
	if broken := s.PreviewAuditEntry("ssh_exec", "", "not-json"); broken == nil || !strings.Contains(broken.Text, "not-json") {
		t.Fatalf("非法 JSON 预览=%+v", broken)
	}
}

// 审计里被脱敏成 [REDACTED] 的脚本字段要换成可读说明，而不是把占位符直接展示
func TestAuditPreviewRedactedScript(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	got := s.PreviewAuditEntry("ssh_exec_script", "web-1", `{"server":"web-1","script":"[REDACTED]"}`)
	if got == nil || strings.Contains(got.Text, "[REDACTED]") {
		t.Fatalf("脱敏脚本预览=%+v", got)
	}
	if got.Note == "" {
		t.Fatal("应提示脚本未入库")
	}
}

// 运行前临时覆盖环境变量：只影响本次运行，不写回定义，也不在历史里留值
func TestPipelineRunWithVars(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	saved, err := s.SavePipeline(Pipeline{
		Name:      "临时变量",
		Enabled:   true,
		Variables: map[string]string{"WHO": "saved", "KEEP": "1"},
		Stages: []PipelineStage{{Name: "echo", Tasks: []PipelineTask{
			{Name: "run", Type: PipelineTaskShell, Script: "echo who=${WHO} keep=${KEEP}"},
		}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRunWithVars(context.Background(), saved, "tester", "ui", map[string]string{"WHO": "override"})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if len(run.OverriddenVars) != 1 || run.OverriddenVars[0] != "WHO" {
		t.Fatalf("覆盖记录=%v", run.OverriddenVars)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("status=%s err=%s", done.Status, done.Error)
	}
	out := done.Stages[0].Tasks[0].Output
	if !strings.Contains(out, "who=override") || !strings.Contains(out, "keep=1") {
		t.Fatalf("输出没有使用临时值: %q", out)
	}
	// 定义不能被改动
	again, err := s.PipelineByID(saved.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if again.Variables["WHO"] != "saved" {
		t.Fatalf("临时值污染了定义: %v", again.Variables)
	}
	// 覆盖记录里只有键名，不含值
	summaries := s.ListPipelineRuns(saved.ID, 5)
	if len(summaries) == 0 || len(summaries[0].OverriddenVars) != 1 {
		t.Fatalf("运行摘要缺少覆盖记录: %+v", summaries)
	}
}

// 启动时若未载入成功（模拟锁定），解锁后应能从磁盘补回历史
func TestPipelineRunsReloadAfterUnlock(t *testing.T) {
	isolatedConfigHome(t)
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	s := newService()
	saved, err := s.SavePipeline(Pipeline{
		Name:    "历史保留",
		Enabled: true,
		Stages: []PipelineStage{{Name: "echo", Tasks: []PipelineTask{
			{Name: "run", Type: PipelineTaskShell, Script: "echo keep-me"},
		}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), saved, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("status=%s err=%s", done.Status, done.Error)
	}
	// 模拟启动时锁定导致未 hydrate：清内存并重置标记
	s.pipelineRunMu.Lock()
	s.pipelineRuns = map[string]*PipelineRun{}
	s.pipelineRunsHydrated = false
	s.pipelineRunMu.Unlock()
	if n := len(s.ListPipelineRuns("", 10)); n == 0 {
		t.Fatal("惰性补载后仍无历史")
	}
	got, err := s.GetPipelineRun(run.ID)
	if err != nil {
		t.Fatalf("GetPipelineRun: %v", err)
	}
	if got.ID != run.ID || got.Status != RunStatusSuccess {
		t.Fatalf("补载结果不对: %+v", got)
	}
	// 已 hydrate 后再清内存不应误报成功——标记仍在则不会重复读；再走 Unlock 钩子也是 no-op
	s.ReloadPipelineRunsAfterUnlock()
}

// 覆盖不存在的变量名要直接拒绝，避免拼错后静默不生效
func TestPipelineRunWithVarsRejectsUnknownKey(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	saved, err := s.SavePipeline(Pipeline{
		Name:      "临时变量",
		Enabled:   true,
		Variables: map[string]string{"WHO": "saved"},
		Stages: []PipelineStage{{Name: "echo", Tasks: []PipelineTask{
			{Name: "run", Type: PipelineTaskShell, Script: "echo ${WHO}"},
		}}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := s.StartPipelineRunWithVars(context.Background(), saved, "tester", "ui", map[string]string{"TYPO": "x"}); err == nil {
		t.Fatal("未定义的变量名应被拒绝")
	}
	if _, err := s.StartPipelineRunWithVars(context.Background(), saved, "tester", "ui", map[string]string{"WHO": "{{vault:坏 格式}}"}); err == nil {
		t.Fatal("非法凭据占位符应被拒绝")
	}
}

// 新增任务类型：类型别名、必填字段校验与敏感路径拦截
func TestPipelineNewTaskTypesValidation(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()

	// 旧命名 sftp_upload 归一化为 upload
	if got := normalizePipelineTaskType("sftp_upload"); got != PipelineTaskUpload {
		t.Fatalf("sftp_upload 应归一化为 upload，实际 %q", got)
	}
	if got := normalizePipelineTaskType("healthcheck"); got != PipelineTaskHTTP {
		t.Fatalf("healthcheck 应归一化为 http，实际 %q", got)
	}

	// 上传缺本机路径应拒绝
	if _, err := s.SavePipeline(Pipeline{
		Name: "缺路径", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{
			{Name: "up", Type: PipelineTaskUpload, Server: "demo", RemotePath: "/tmp/a"},
		}}},
	}); err == nil {
		t.Fatal("上传任务缺少本机路径应被拒绝")
	}

	// 敏感远端路径应判为 [blocked]
	_, err := s.SavePipeline(Pipeline{
		Name: "敏感路径", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{
			{Name: "up", Type: PipelineTaskUpload, Server: "demo", LocalPath: "/tmp/a", RemotePath: "/etc/shadow"},
		}}},
	})
	if err == nil || !strings.Contains(err.Error(), "[blocked]") {
		t.Fatalf("上传到敏感路径应被 [blocked] 拒绝，实际 %v", err)
	}

	// 等待任务执行 1 秒
	p := Pipeline{Name: "等待", Enabled: true}
	task := PipelineTask{Name: "w", Type: PipelineTaskWait, WaitSecs: 1}
	start := time.Now()
	if code, out, err := s.runPipelineTask(context.Background(), p, task, "ui", nil); err != nil || code != 0 {
		t.Fatalf("等待任务应成功，code=%d err=%v out=%s", code, err, out)
	}
	if time.Since(start) < 900*time.Millisecond {
		t.Fatal("等待任务未真正等待")
	}
}

// HTTP 检查任务：状态码一致成功，不一致失败
func TestPipelineHTTPCheckTask(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	ok := PipelineTask{Name: "ok", Type: PipelineTaskHTTP, URL: srv.URL + "/ok", Method: "GET", ExpectStatus: 200, TimeoutSecs: 10}
	if code, out, err := runHTTPCheck(context.Background(), ok.Method, ok.URL, ok.ExpectStatus, 10*time.Second); err != nil || code != 0 {
		t.Fatalf("200 应通过，code=%d err=%v out=%s", code, err, out)
	}
	bad := PipelineTask{Name: "bad", Type: PipelineTaskHTTP, URL: srv.URL + "/fail", Method: "GET", ExpectStatus: 200, TimeoutSecs: 10}
	if code, _, err := runHTTPCheck(context.Background(), bad.Method, bad.URL, bad.ExpectStatus, 10*time.Second); err == nil || code == 0 {
		t.Fatalf("500 与期望 200 不一致时应失败，code=%d err=%v", code, err)
	}
}

// TestPipelineUnfinishedTasksMarkedSkipped 校验取消/失败后未执行的任务不会一直停在 pending，
// 否则界面控制台会把它们当成「正在执行」。
func TestPipelineUnfinishedTasksMarkedSkipped(t *testing.T) {
	run := &PipelineRun{
		Status: RunStatusFailed,
		Stages: []PipelineStageRun{
			{Name: "阶段 1", Status: RunStatusSuccess, Tasks: []PipelineTaskRun{{Name: "a", Status: RunStatusSuccess}}},
			{Name: "阶段 2", Status: RunStatusPending, Tasks: []PipelineTaskRun{{Name: "b", Status: RunStatusPending}}},
			{Name: "阶段 3", Status: RunStatusRunning, Tasks: []PipelineTaskRun{{Name: "c", Status: RunStatusRunning}}},
		},
	}
	markUnfinishedSkipped(run, "阶段「阶段 1」执行失败")
	if run.Stages[1].Status != RunStatusSkipped || run.Stages[1].Tasks[0].Status != RunStatusSkipped {
		t.Fatalf("pending 阶段未收敛: %+v", run.Stages[1])
	}
	if run.Stages[2].Status != RunStatusSkipped || run.Stages[2].Tasks[0].Status != RunStatusSkipped {
		t.Fatalf("running 阶段未收敛: %+v", run.Stages[2])
	}
	if run.Stages[0].Status != RunStatusSuccess {
		t.Fatalf("已完成阶段不应被改写: %+v", run.Stages[0])
	}
}

// 修改标记要带字段明细：审批预览据此逐项高亮，并显示旧值 → 新值
func TestPipelineApprovalPreviewFieldDiff(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	base, err := s.SavePipeline(Pipeline{
		Name:    "字段对比",
		Enabled: true,
		Variables: map[string]string{
			"ENV": "staging",
		},
		Stages: []PipelineStage{{
			Name: "构建",
			Tasks: []PipelineTask{{
				Name: "build", Type: PipelineTaskShell, Script: "echo one",
				Env: map[string]string{"TOKEN": "abc", "KEEP": "1"},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	id := base.ID
	prev := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		ID:   &id,
		Name: "字段对比",
		Variables: map[string]string{
			"ENV": "prod",
		},
		Stages: []PipelineStageInput{{
			Name: "构建",
			Tasks: []PipelineTaskInput{{
				Name: "build", Type: "shell", Script: "echo two",
				Env: map[string]string{"TOKEN": "xyz", "KEEP": "1"},
			}},
		}},
	})
	if prev == nil {
		t.Fatal("预览为空")
	}
	var taskMark *PipelineMark
	for i := range prev.Marks {
		if prev.Marks[i].Stage == 0 && prev.Marks[i].Task == 0 {
			taskMark = &prev.Marks[i]
		}
	}
	if taskMark == nil || taskMark.Kind != PipelineMarkModified {
		t.Fatalf("任务标记缺失: %+v", prev.Marks)
	}
	got := map[string]PipelineFieldDiff{}
	for _, f := range taskMark.Fields {
		got[f.Key] = f
	}
	script, ok := got["script"]
	if !ok {
		t.Fatalf("脚本变更未记录: %+v", taskMark.Fields)
	}
	if script.Old != "echo one" || script.New != "echo two" {
		t.Fatalf("脚本旧新值不对: %+v", script)
	}
	env, ok := got["env:TOKEN"]
	if !ok {
		t.Fatalf("环境变量变更未记录: %+v", taskMark.Fields)
	}
	if env.Old != "abc" || env.New != "xyz" {
		t.Fatalf("环境变量旧新值不对: %+v", env)
	}
	// 没变的字段不能出现，否则审批人会被噪音干扰
	for _, key := range []string{"env:KEEP", "name", "timeoutSecs"} {
		if _, has := got[key]; has {
			t.Fatalf("未变更字段不应出现: %s", key)
		}
	}
	if !strings.Contains(taskMark.Note, "脚本") || !strings.Contains(taskMark.Note, "环境变量 TOKEN") {
		t.Fatalf("汇总说明不完整: %q", taskMark.Note)
	}

	// 阶段改名也要带旧值 → 新值
	renamed := s.pipelineApprovalPreview("save_pipeline", SavePipelineArgs{
		ID:   &id,
		Name: "字段对比",
		Stages: []PipelineStageInput{{
			Name: "编译",
			Tasks: []PipelineTaskInput{{
				Name: "build", Type: "shell", Script: "echo one",
				Env: map[string]string{"TOKEN": "abc", "KEEP": "1"},
			}},
		}},
	})
	var stageMark *PipelineMark
	for i := range renamed.Marks {
		if renamed.Marks[i].Stage == 0 && renamed.Marks[i].Task == -1 {
			stageMark = &renamed.Marks[i]
		}
	}
	if stageMark == nil || len(stageMark.Fields) != 1 {
		t.Fatalf("阶段改名字段缺失: %+v", renamed.Marks)
	}
	if stageMark.Fields[0].Old != "构建" || stageMark.Fields[0].New != "编译" {
		t.Fatalf("阶段名旧新值不对: %+v", stageMark.Fields[0])
	}
}
