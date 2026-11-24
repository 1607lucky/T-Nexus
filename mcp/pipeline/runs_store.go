package pipeline

import (
	"errors"
	"sort"

	"TNexus/crypto"
	"TNexus/data"
	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

type runsFileData struct {
	Runs []Run `yaml:"runs"`
}

// DecodeRunsBlob 解析运行历史；中断态标为 cancelled
func DecodeRunsBlob(b []byte) ([]Run, error) {
	if len(b) == 0 {
		return nil, nil
	}
	var f runsFileData
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	out := make([]Run, 0, len(f.Runs))
	for i := range f.Runs {
		r := f.Runs[i]
		if r.ID == "" {
			continue
		}
		if r.Status == RunStatusRunning || r.Status == RunStatusPending || r.Status == RunStatusWaiting {
			r.Status = RunStatusCancelled
			r.Error = "应用重启，运行已中断"
		}
		out = append(out, r)
	}
	return out, nil
}

// LoadRunsFromDisk 读加密运行历史
func LoadRunsFromDisk() ([]Run, error) {
	storekit.MigrateSecureFileIfNeeded(RunsEncFile, RunsFile)
	b, err := storekit.ReadSecureFile(RunsEncFile, RunsFile)
	if err != nil {
		if errors.Is(err, crypto.ErrLocked) || crypto.IsLocked() {
			return nil, err
		}
		data.AppLogf("[pipeline] 读取运行记录失败: %v", err)
		return nil, err
	}
	runs, err := DecodeRunsBlob(b)
	if err != nil {
		data.AppLogf("[pipeline] 解析运行记录失败")
		return nil, err
	}
	return runs, nil
}

// PersistRuns 加密落盘（调用方修剪 keep）
func PersistRuns(runs map[string]*Run, keep int) error {
	list := make([]Run, 0, len(runs))
	for _, r := range runs {
		if r != nil {
			list = append(list, *r)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].StartedAt > list[j].StartedAt })
	if keep > 0 && len(list) > keep {
		for _, r := range list[keep:] {
			delete(runs, r.ID)
		}
		list = list[:keep]
	}
	if len(list) == 0 {
		return nil
	}
	b, err := yaml.Marshal(runsFileData{Runs: list})
	if err != nil {
		return err
	}
	return storekit.WriteSecureFile(RunsEncFile, RunsFile, b)
}
