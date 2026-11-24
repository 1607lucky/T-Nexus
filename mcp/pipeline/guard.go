package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const (
	GuardsFile    = "pipeline_guards.yaml"
	GuardsEncFile = "pipeline_guards.enc"
)

// GuardEntry 单条流水线的完整性基线
type GuardEntry struct {
	Hash        string `yaml:"hash" json:"hash"`
	AllowAIRun  bool   `yaml:"allowAIRun" json:"allowAIRun"`
	ConfirmedAt string `yaml:"confirmedAt,omitempty" json:"confirmedAt,omitempty"`
}

// GuardsData 基线文件结构
type GuardsData struct {
	Version   int                   `yaml:"version"`
	Pipelines map[string]GuardEntry `yaml:"pipelines"`
}

// GuardRecordMu 串行化基线文件的读改写
var GuardRecordMu sync.Mutex

var (
	guardWarnMu sync.Mutex
	guardWarned = map[string]struct{}{}
)

// Fingerprint 流水线定义指纹（不含创建/更新时间）
func Fingerprint(p Pipeline) string {
	doc := struct {
		ID          string            `json:"id"`
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Enabled     bool              `json:"enabled"`
		AllowAIRun  bool              `json:"allowAIRun"`
		Variables   map[string]string `json:"variables"`
		Stages      []Stage           `json:"stages"`
	}{
		ID: p.ID, Name: p.Name, Description: p.Description,
		Enabled: p.Enabled, AllowAIRun: p.AllowAIRun,
		Variables: p.Variables, Stages: p.Stages,
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ReadGuards 读取基线；exists=false 表示还没有建立过基线
func ReadGuards() (GuardsData, bool) {
	data := GuardsData{Version: 1, Pipelines: map[string]GuardEntry{}}
	storekit.MigrateSecureFileIfNeeded(GuardsEncFile, GuardsFile)
	b, err := storekit.ReadSecureFile(GuardsEncFile, GuardsFile)
	if err != nil {
		return data, false
	}
	if yaml.Unmarshal(b, &data) != nil {
		return GuardsData{Version: 1, Pipelines: map[string]GuardEntry{}}, true
	}
	if data.Pipelines == nil {
		data.Pipelines = map[string]GuardEntry{}
	}
	data.Version = 1
	return data, true
}

// WriteGuards 落盘基线
func WriteGuards(data GuardsData) error {
	if data.Pipelines == nil {
		data.Pipelines = map[string]GuardEntry{}
	}
	data.Version = 1
	b, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	return storekit.WriteSecureFile(GuardsEncFile, GuardsFile, b)
}

// RecordGuard 平台保存/删除后同步基线
func RecordGuard(p Pipeline, removed bool) error {
	id := strings.TrimSpace(p.ID)
	if id == "" {
		return nil
	}
	GuardRecordMu.Lock()
	defer GuardRecordMu.Unlock()
	data, _ := ReadGuards()
	if removed {
		delete(data.Pipelines, id)
	} else {
		data.Pipelines[id] = GuardEntry{
			Hash:        Fingerprint(p),
			AllowAIRun:  p.AllowAIRun,
			ConfirmedAt: time.Now().Format(time.RFC3339),
		}
	}
	return WriteGuards(data)
}

// ShouldWarnTamper 平台外改动只提示一次
func ShouldWarnTamper(pipelineID, hash string) bool {
	key := pipelineID + "|" + hash
	guardWarnMu.Lock()
	defer guardWarnMu.Unlock()
	if _, seen := guardWarned[key]; seen {
		return false
	}
	if len(guardWarned) > 256 {
		guardWarned = map[string]struct{}{}
	}
	guardWarned[key] = struct{}{}
	return true
}

// ClearWarnPrefix 确认后清掉该流水线的警告记忆
func ClearWarnPrefix(pipelineID string) {
	guardWarnMu.Lock()
	defer guardWarnMu.Unlock()
	prefix := pipelineID + "|"
	for k := range guardWarned {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(guardWarned, k)
		}
	}
}
