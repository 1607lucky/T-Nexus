package pipeline

import (
	"os"
	"sort"
	"sync"
	"time"

	"TNexus/data"
	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const ScheduleStateFile = "pipeline_schedule_state.yaml"

// ScheduleMark 一条流水线的调度基准与上次补偿说明
type ScheduleMark struct {
	PipelineID  string `yaml:"pipelineId"`
	Cron        string `yaml:"cron,omitempty"`
	Timezone    string `yaml:"timezone,omitempty"`
	LastFiredAt string `yaml:"lastFiredAt,omitempty"`
	LastCatchUp string `yaml:"lastCatchUp,omitempty"`
}

type scheduleStateFile struct {
	Items []ScheduleMark `yaml:"items"`
}

// ScheduleState 触发基准内存表
type ScheduleState struct {
	Mu    sync.Mutex
	Marks map[string]ScheduleMark
}

// LoadScheduleState 读盘
func LoadScheduleState() *ScheduleState {
	st := &ScheduleState{Marks: map[string]ScheduleMark{}}
	root, err := storekit.HomeDir()
	if err != nil {
		data.AppLogf("[pipeline] 解析配置目录失败，调度基准不可用: %v", err)
		return st
	}
	b, err := os.ReadFile(storekit.Join(root, ScheduleStateFile))
	if err != nil {
		return st
	}
	var f scheduleStateFile
	if yaml.Unmarshal(b, &f) != nil {
		return st
	}
	for _, m := range f.Items {
		if m.PipelineID != "" {
			st.Marks[m.PipelineID] = m
		}
	}
	return st
}

func (st *ScheduleState) saveLocked() {
	root, err := storekit.HomeDir()
	if err != nil {
		data.AppLogf("[pipeline] 解析配置目录失败，调度基准未落盘: %v", err)
		return
	}
	list := make([]ScheduleMark, 0, len(st.Marks))
	for _, m := range st.Marks {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].PipelineID < list[j].PipelineID })
	b, err := yaml.Marshal(scheduleStateFile{Items: list})
	if err != nil {
		data.AppLogf("[pipeline] 序列化调度基准失败: %v", err)
		return
	}
	if err := storekit.WriteFileAtomic(storekit.Join(root, ScheduleStateFile), b, 0600); err != nil {
		data.AppLogf("[pipeline] 写入调度基准失败: %v", err)
	}
}

// Last 最近一次已处理的触发时刻
func (st *ScheduleState) Last(id string) (time.Time, bool) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	m, ok := st.Marks[id]
	if !ok || m.LastFiredAt == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, m.LastFiredAt)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// Mark 记录「截至 at 的触发点都已处理」
func (st *ScheduleState) Mark(id, cron, tz string, at time.Time) {
	if id == "" {
		return
	}
	st.Mu.Lock()
	defer st.Mu.Unlock()
	m := st.Marks[id]
	if old, err := time.Parse(time.RFC3339, m.LastFiredAt); err == nil && old.After(at) {
		return
	}
	m.PipelineID = id
	m.Cron = cron
	m.Timezone = tz
	m.LastFiredAt = at.Format(time.RFC3339)
	st.Marks[id] = m
	st.saveLocked()
}

// Ensure 表达式变更时重置基准
func (st *ScheduleState) Ensure(id, cron, tz string, at time.Time) {
	if id == "" || cron == "" {
		return
	}
	st.Mu.Lock()
	defer st.Mu.Unlock()
	m, ok := st.Marks[id]
	if !ok || (m.Cron == cron && m.Timezone == tz) {
		return
	}
	m.PipelineID = id
	m.Cron = cron
	m.Timezone = tz
	m.LastFiredAt = at.Format(time.RFC3339)
	m.LastCatchUp = "定时表达式已变更，错过补偿从本次起重新计时"
	st.Marks[id] = m
	st.saveLocked()
}

// SetNote 只更新补偿说明
func (st *ScheduleState) SetNote(id, note string) {
	if id == "" {
		return
	}
	st.Mu.Lock()
	defer st.Mu.Unlock()
	m := st.Marks[id]
	if m.LastCatchUp == note {
		return
	}
	m.PipelineID = id
	m.LastCatchUp = note
	st.Marks[id] = m
	st.saveLocked()
}

// Get 取基准
func (st *ScheduleState) Get(id string) ScheduleMark {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return st.Marks[id]
}

// Prune 丢弃已删除或不再定时的基准
func (st *ScheduleState) Prune(keep map[string]bool) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	changed := false
	for id := range st.Marks {
		if !keep[id] {
			delete(st.Marks, id)
			changed = true
		}
	}
	if changed {
		st.saveLocked()
	}
}
