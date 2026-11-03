package mcp

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// 流水线完整性基线：pipelines.yaml 是普通文件，AI/人可以直接到目录下改。
// 平台每次保存都会把「定义指纹 + 是否允许 AI 运行」写进单独的基线文件；
// 读取时比对指纹，不一致就标记为「平台外改动」，必须人在界面确认后才重新可信。
//
// 基线文件与定义文件分开存：定义被手改时，基线仍是平台最后写下的那一份，
// 所以 AI 改 yaml 既改不动「允许 AI 运行」，也躲不过改动检测。
const pipelineGuardsFile = "pipeline_guards.yaml"

// pipelineGuardEntry 单条流水线的完整性基线
type pipelineGuardEntry struct {
	// Hash 平台最后一次保存时的定义指纹（不含 createdAt/updatedAt）
	Hash string `yaml:"hash" json:"hash"`
	// AllowAIRun 平台侧记录的 AI 运行授权；yaml 里的同名字段不再单独生效
	AllowAIRun bool `yaml:"allowAIRun" json:"allowAIRun"`
	// ConfirmedAt 最近一次人工确认/平台保存的时间
	ConfirmedAt string `yaml:"confirmedAt,omitempty" json:"confirmedAt,omitempty"`
}

// pipelineGuardsData 基线文件结构
type pipelineGuardsData struct {
	Version   int                           `yaml:"version"`
	Pipelines map[string]pipelineGuardEntry `yaml:"pipelines"`
}

// guardRecordMu 串行化基线文件的读改写，避免并发保存互相覆盖
var guardRecordMu sync.Mutex

// guardWarned 已经提示过「平台外改动」的流水线（id|hash），避免每次读列表都刷审计
var (
	guardWarnMu sync.Mutex
	guardWarned = map[string]struct{}{}
)

func pipelineGuardPath() (string, error) {
	root, err := homeDir()
	if err != nil {
		return "", err
	}
	return join(root, pipelineGuardsFile), nil
}

// readPipelineGuards 读取基线；exists=false 表示还没有建立过基线（首次升级）
func readPipelineGuards() (pipelineGuardsData, bool) {
	data := pipelineGuardsData{Version: 1, Pipelines: map[string]pipelineGuardEntry{}}
	path, err := pipelineGuardPath()
	if err != nil {
		return data, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return data, false
	}
	if yaml.Unmarshal(b, &data) != nil {
		return pipelineGuardsData{Version: 1, Pipelines: map[string]pipelineGuardEntry{}}, true
	}
	if data.Pipelines == nil {
		data.Pipelines = map[string]pipelineGuardEntry{}
	}
	data.Version = 1
	return data, true
}

// writePipelineGuards 落盘基线（调用方需持有 guardRecordMu）
func writePipelineGuards(data pipelineGuardsData) error {
	path, err := pipelineGuardPath()
	if err != nil {
		return err
	}
	if data.Pipelines == nil {
		data.Pipelines = map[string]pipelineGuardEntry{}
	}
	data.Version = 1
	b, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, b, 0600)
}

// recordPipelineGuard 平台保存/删除流水线后同步基线
func (s *Service) recordPipelineGuard(p Pipeline, removed bool) {
	id := strings.TrimSpace(p.ID)
	if id == "" {
		return
	}
	guardRecordMu.Lock()
	defer guardRecordMu.Unlock()
	data, _ := readPipelineGuards()
	if removed {
		delete(data.Pipelines, id)
	} else {
		data.Pipelines[id] = pipelineGuardEntry{
			Hash:        pipelineFingerprint(p),
			AllowAIRun:  p.AllowAIRun,
			ConfirmedAt: time.Now().Format(time.RFC3339),
		}
	}
	if err := writePipelineGuards(data); err != nil {
		fmt.Fprintf(os.Stderr, "写入流水线完整性基线失败: %v\n", err)
	}
}

// applyPipelineGuards 给读出的流水线打上完整性状态：
//   - 指纹与基线一致：AllowAIRun 取「基线 && yaml」的与值；
//   - 指纹不一致或没有基线记录：标记 Tampered，并关闭 AI 运行授权；
//   - 基线文件整体不存在（首次升级）：以当前内容建立基线，保留原有授权。
func (s *Service) applyPipelineGuards(list []Pipeline) []Pipeline {
	if len(list) == 0 {
		return list
	}
	data, exists := readPipelineGuards()
	if !exists {
		// 首次建立基线：把当前文件当作可信起点，之后任何手改都会被检出。
		// 加锁后重新确认一次，避免桌面端与侧车同时启动时互相覆盖
		guardRecordMu.Lock()
		if _, again := readPipelineGuards(); again {
			guardRecordMu.Unlock()
			return s.applyPipelineGuards(list)
		}
		boot := pipelineGuardsData{Version: 1, Pipelines: map[string]pipelineGuardEntry{}}
		now := time.Now().Format(time.RFC3339)
		for _, p := range list {
			if strings.TrimSpace(p.ID) == "" {
				continue
			}
			boot.Pipelines[p.ID] = pipelineGuardEntry{Hash: pipelineFingerprint(p), AllowAIRun: p.AllowAIRun, ConfirmedAt: now}
		}
		err := writePipelineGuards(boot)
		guardRecordMu.Unlock()
		if err != nil {
			fmt.Fprintf(os.Stderr, "建立流水线完整性基线失败: %v\n", err)
			return list
		}
		s.audit.Append(AuditEntry{
			Source: "system", Caller: "pipeline-guard", Tool: "pipeline_guard",
			Result:   fmt.Sprintf("已为 %d 条流水线建立完整性基线；此后平台外的改动手改会被标记，需要人工确认", len(boot.Pipelines)),
			Decision: "auto", Reason: "guard-bootstrap",
		})
		return list
	}
	out := make([]Pipeline, 0, len(list))
	for _, p := range list {
		id := strings.TrimSpace(p.ID)
		entry, ok := data.Pipelines[id]
		yamlAllow := p.AllowAIRun
		switch {
		case id == "":
			// 没有 id 的记录无法校验，按不可信处理
			p.Tampered = true
			p.AllowAIRun = false
		case !ok:
			p.Tampered = true
			p.AllowAIRun = false
			s.warnPipelineTampered(p, "基线里没有这条流水线的记录")
		case entry.Hash != pipelineFingerprint(p):
			p.Tampered = true
			p.AllowAIRun = false
			s.warnPipelineTampered(p, "定义与平台最后保存的内容不一致")
		default:
			// 基线说没授权时，手改成 true 也不生效
			p.AllowAIRun = entry.AllowAIRun && yamlAllow
		}
		out = append(out, p)
	}
	return out
}

// warnPipelineTampered 平台外改动只提示一次，避免列表轮询把审计刷满
func (s *Service) warnPipelineTampered(p Pipeline, why string) {
	key := p.ID + "|" + pipelineFingerprint(p)
	guardWarnMu.Lock()
	if _, seen := guardWarned[key]; seen {
		guardWarnMu.Unlock()
		return
	}
	if len(guardWarned) > 256 {
		guardWarned = map[string]struct{}{}
	}
	guardWarned[key] = struct{}{}
	guardWarnMu.Unlock()
	s.audit.Append(AuditEntry{
		Source: "system", Caller: "pipeline-guard", Tool: "pipeline_guard",
		Server: "", Params: clip(fmt.Sprintf("pipeline=%s name=%s", p.ID, p.Name), 500),
		Result:   fmt.Sprintf("流水线「%s」%s，已暂停 AI 运行授权；请在流水线页面确认改动", p.Name, why),
		Decision: "blocked", Reason: "pipeline-tampered",
	})
}

// ConfirmPipelineModification 人工确认平台外改动：把当前内容写回基线。
// 只恢复内容可信度，不恢复「允许 AI 运行」——那需要人单独重新开启。
func (s *Service) ConfirmPipelineModification(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return wrapErr("[notfound]", "流水线 id 为空")
	}
	var target Pipeline
	found := false
	for _, p := range s.listPipelineRecords() {
		if p.ID == id {
			target = p
			found = true
			break
		}
	}
	if !found {
		return wrapErr("[notfound]", "流水线不存在: "+id)
	}
	guardRecordMu.Lock()
	data, _ := readPipelineGuards()
	data.Pipelines[id] = pipelineGuardEntry{
		Hash:        pipelineFingerprint(target),
		AllowAIRun:  false,
		ConfirmedAt: time.Now().Format(time.RFC3339),
	}
	err := writePipelineGuards(data)
	guardRecordMu.Unlock()
	if err != nil {
		return fmt.Errorf("写入流水线完整性基线失败: %w", err)
	}
	guardWarnMu.Lock()
	for k := range guardWarned {
		if strings.HasPrefix(k, id+"|") {
			delete(guardWarned, k)
		}
	}
	guardWarnMu.Unlock()
	s.audit.Append(AuditEntry{
		Source: "ui", Caller: "pipeline-guard", Tool: "pipeline_guard", Server: "",
		Params:   clip("pipeline="+id, 200),
		Result:   fmt.Sprintf("人工确认流水线「%s」的平台外改动，已更新完整性基线；AI 运行授权仍为关闭", target.Name),
		Decision: "approved", Reason: "pipeline-confirmed",
	})
	s.emitPipelineChanged(id)
	return nil
}

// pipelineTamperError 运行时的拒绝文案
func pipelineTamperError(p Pipeline) error {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = p.ID
	}
	return wrapErr("[denied]", "流水线「"+name+"」的定义在平台外被修改，已暂停运行；请先在流水线页面确认改动")
}
