package pipeline

import (
	"fmt"
	"strings"

	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const MaxYAMLBytes = 256 * 1024

// YAMLDoc YAML 文档形态（导出/导入共用）
type YAMLDoc struct {
	Name          string            `yaml:"name" json:"name"`
	Description   string            `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled       *bool             `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	AllowAIRun    *bool             `yaml:"allowAIRun,omitempty" json:"allowAIRun,omitempty"`
	Variables     map[string]string `yaml:"variables,omitempty" json:"variables,omitempty"`
	VariableNotes map[string]string `yaml:"variableNotes,omitempty" json:"variableNotes,omitempty"`
	Stages        []Stage           `yaml:"stages" json:"stages"`
}

// ExportYAMLDoc 导出不含内部 id / 时间戳的文档
func ExportYAMLDoc(p Pipeline) YAMLDoc {
	enabled := p.Enabled
	allowAI := p.AllowAIRun
	return YAMLDoc{
		Name:          p.Name,
		Description:   p.Description,
		Enabled:       &enabled,
		AllowAIRun:    &allowAI,
		Variables:     p.Variables,
		VariableNotes: p.VariableNotes,
		Stages:        p.Stages,
	}
}

// ToPipeline 文档转流水线（默认 enabled=true、allowAIRun=false）
func (d YAMLDoc) ToPipeline() Pipeline {
	enabled := true
	if d.Enabled != nil {
		enabled = *d.Enabled
	}
	allowAI := false
	if d.AllowAIRun != nil {
		allowAI = *d.AllowAIRun
	}
	return Pipeline{
		Name:          d.Name,
		Description:   d.Description,
		Enabled:       enabled,
		AllowAIRun:    allowAI,
		Variables:     d.Variables,
		VariableNotes: d.VariableNotes,
		Stages:        d.Stages,
	}
}

// Mask 保证 Stages/Tasks 非 nil，便于 JSON 稳定
func Mask(p Pipeline) Pipeline {
	out := p
	if out.Stages == nil {
		out.Stages = []Stage{}
	}
	for i := range out.Stages {
		if out.Stages[i].Tasks == nil {
			out.Stages[i].Tasks = []Task{}
		}
	}
	return out
}

// ParseYAMLText 解析 YAML 文本为流水线（不做 Normalize）
func ParseYAMLText(text string) (Pipeline, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Pipeline{}, storekit.WrapErr("[denied]", "YAML 内容为空")
	}
	if len(text) > MaxYAMLBytes {
		return Pipeline{}, storekit.WrapErr("[denied]", "YAML 超过 256 KiB 上限")
	}
	var doc YAMLDoc
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return Pipeline{}, fmt.Errorf("YAML 解析失败: %w", err)
	}
	return doc.ToPipeline(), nil
}

// MarshalYAMLDoc 导出单条流水线 YAML 文本
func MarshalYAMLDoc(p Pipeline) (string, error) {
	b, err := yaml.Marshal(ExportYAMLDoc(p))
	if err != nil {
		return "", err
	}
	return string(b), nil
}
