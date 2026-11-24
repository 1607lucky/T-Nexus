package mcp

import (
	"TNexus/mcp/pipeline"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"TNexus/data"

	"gopkg.in/yaml.v3"
)

const (
	pipelinesFile    = "pipelines.yaml" // 旧明文，迁移后删除
	pipelinesEncFile = "pipelines.enc"
)

var (
	pipelineVarKeyRe = pipeline.VarKeyRe
)

func normalizeStageMode(m string) string { return pipeline.NormalizeStageMode(m) }
func clampStageParallel(n int) int       { return pipeline.ClampStageParallel(n) }

type pipelinesFileData struct {
	Pipelines []Pipeline `yaml:"pipelines"`
}

// ListPipelines 返回全部流水线（只读副本，已按完整性基线标注是否被平台外改动）
func (s *Service) ListPipelines() []Pipeline {
	list := s.applyPipelineGuards(s.listPipelineRecords())
	if len(list) == 0 {
		return []Pipeline{}
	}
	out := make([]Pipeline, 0, len(list))
	for _, p := range list {
		out = append(out, maskPipeline(p))
	}
	return out
}

func (s *Service) listPipelineRecords() []Pipeline {
	migrateSecureFileIfNeeded(pipelinesEncFile, pipelinesFile)
	b, err := readSecureFile(pipelinesEncFile, pipelinesFile)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			data.AppLogf("[pipeline] 读取流水线定义失败: %v", err)
		}
		return nil
	}
	if len(b) == 0 {
		return nil
	}
	var f pipelinesFileData
	if yaml.Unmarshal(b, &f) != nil {
		data.AppLogf("[pipeline] 解析流水线定义失败")
		return nil
	}
	return f.Pipelines
}

func maskPipeline(p Pipeline) Pipeline { return pipeline.Mask(p) }

// PipelineByID 按 id 取流水线；找不到返回 [notfound]
func (s *Service) PipelineByID(id string) (Pipeline, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Pipeline{}, wrapErr("[notfound]", "流水线 id 为空")
	}
	for _, p := range s.applyPipelineGuards(s.listPipelineRecords()) {
		if p.ID == id {
			return maskPipeline(p), nil
		}
	}
	return Pipeline{}, wrapErr("[notfound]", "流水线不存在: "+id)
}

func (s *Service) writePipelines(list []Pipeline) error {
	if list == nil {
		list = []Pipeline{}
	}
	b, err := yaml.Marshal(pipelinesFileData{Pipelines: list})
	if err != nil {
		return err
	}
	return writeSecureFile(pipelinesEncFile, pipelinesFile, b)
}

// validatePipelineServers 远程/S3 任务必须指向真实存在的别名
func (s *Service) validatePipelineServers(p Pipeline) error {
	for i := range p.Stages {
		for j := range p.Stages[i].Tasks {
			t := p.Stages[i].Tasks[j]
			switch t.Type {
			case PipelineTaskSSH, PipelineTaskUpload, PipelineTaskDownload:
				if _, err := s.serverByAlias(t.Server); err != nil {
					return wrapErr("[denied]", fmt.Sprintf("任务「%s」的目标服务器不存在: %s", t.Name, t.Server))
				}
			case PipelineTaskS3Upload, PipelineTaskS3Download:
				if _, err := s.s3ByAlias(t.S3); err != nil {
					return wrapErr("[denied]", fmt.Sprintf("任务「%s」的 S3 配置不存在: %s", t.Name, t.S3))
				}
			}
		}
	}
	return nil
}

// SavePipeline 新建或覆盖（按 id）。返回规范化后的流水线。
func (s *Service) SavePipeline(in Pipeline) (Pipeline, error) {
	p, err := normalizePipeline(&in)
	if err != nil {
		return Pipeline{}, err
	}
	if err := s.validatePipelineServers(p); err != nil {
		return Pipeline{}, err
	}
	s.pipelineStoreMu.Lock()
	plan := pipeline.UpsertInList(p, s.listPipelineRecords(), time.Now())
	err = s.writePipelines(plan.List)
	s.pipelineStoreMu.Unlock()
	if err != nil {
		return Pipeline{}, err
	}
	s.recordPipelineGuard(plan.Pipeline, false)
	s.emitPipelineChanged(plan.Pipeline.ID)
	s.RefreshPipelineSchedules()
	return maskPipeline(plan.Pipeline), nil
}

// DeletePipeline 删除流水线
func (s *Service) DeletePipeline(id string) error {
	id = strings.TrimSpace(id)
	s.pipelineStoreMu.Lock()
	out, found := pipeline.RemoveFromList(s.listPipelineRecords(), id)
	if !found {
		s.pipelineStoreMu.Unlock()
		return wrapErr("[notfound]", "流水线不存在: "+id)
	}
	err := s.writePipelines(out)
	s.pipelineStoreMu.Unlock()
	if err != nil {
		return err
	}
	s.recordPipelineGuard(Pipeline{ID: id}, true)
	s.emitPipelineChanged(id)
	s.RefreshPipelineSchedules()
	return nil
}

// PipelineYAML 导出单条流水线 YAML（不含内部 id / 时间戳）
func (s *Service) PipelineYAML(id string) (string, error) {
	p, err := s.PipelineByID(id)
	if err != nil {
		return "", err
	}
	return pipeline.MarshalYAMLDoc(p)
}

// SavePipelineYAML 用 YAML 文本新建/覆盖流水线；id 为空则新建
func (s *Service) SavePipelineYAML(text, id string) (Pipeline, error) {
	p, err := pipeline.ParseYAMLText(text)
	if err != nil {
		return Pipeline{}, err
	}
	p.ID = strings.TrimSpace(id)
	return s.SavePipeline(p)
}

type pipelineDoc = pipeline.YAMLDoc

func exportPipelineDoc(p Pipeline) pipelineDoc { return pipeline.ExportYAMLDoc(p) }

func normalizePipelineTaskType(t string) string { return pipeline.NormalizeTaskType(t) }

func normalizePipeline(in *Pipeline) (Pipeline, error) { return pipeline.Normalize(in) }
func normalizePipelineSchedule(p *Pipeline) error      { return pipeline.NormalizeSchedule(p) }
func normalizePipelineTaskBody(t *PipelineTask) (bool, error) {
	return pipeline.NormalizeTaskBody(t)
}

func validPipelineVarKey(k string) bool { return pipeline.ValidVarKey(k) }

func normalizePromptVars(in []string) []string { return pipeline.NormalizePromptVars(in) }

func lastNonEmptyOutputLine(out string) string { return pipeline.LastNonEmptyOutputLine(out) }

func invalidPipelinePath(p string) bool { return pipeline.InvalidPath(p) }

func cleanPipelineNotes(notes, vars map[string]string) map[string]string {
	return pipeline.CleanNotes(notes, vars)
}

func expandPipelineVars(text string, vars map[string]string, extra map[string]string) string {
	return pipeline.ExpandVars(text, vars, extra)
}

func (s *Service) emitPipelineChanged(id string) {
	if s.emit == nil {
		return
	}
	s.emit("pipeline:changed", map[string]any{"id": id})
}
