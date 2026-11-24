package notify

import (
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// 通知等级与类别：界面铃铛按等级着色，按 kind 归类。
const (
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"

	KindApproval = "approval"
	KindBlocked  = "blocked"
	KindPipeline = "pipeline"
	KindRate     = "rate"
)

// Keep 通知保留条数：只保留最近的，防止文件无限增长。
const Keep = 200

// File 通知落盘文件名。
const File = "notifications.yaml"

// Notification 一条应用内通知（审批积压 / 危险命中 / 流水线失败 / 限流）
type Notification struct {
	ID    string `yaml:"id" json:"id"`
	Time  string `yaml:"time" json:"time"`
	Level string `yaml:"level" json:"level"`
	Kind  string `yaml:"kind" json:"kind"`
	Title string `yaml:"title" json:"title"`
	Body  string `yaml:"body,omitempty" json:"body,omitempty"`
	// Ref 关联对象：审批 id / 运行 id，便于界面跳转
	Ref  string `yaml:"ref,omitempty" json:"ref,omitempty"`
	Read bool   `yaml:"read" json:"read"`
}

type fileDoc struct {
	Items []Notification `yaml:"items"`
}

type Store struct {
	mu    sync.Mutex
	items []Notification
}

func Load() *Store {
	st := &Store{}
	path, err := storekit.HomeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(storekit.Join(path, File))
	if err != nil {
		return st
	}
	var f fileDoc
	if yaml.Unmarshal(b, &f) == nil {
		st.items = f.Items
	}
	return st
}

func (st *Store) saveLocked() error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(fileDoc{Items: st.items})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, File), b, 0600)
}

// Add 追加一条通知（最新的在前）并落盘。id/time 在这里补全，
// 并把补齐后的副本返回，便于调用方推送带 id 的事件。
func (st *Store) Add(n Notification) Notification {
	st.mu.Lock()
	defer st.mu.Unlock()
	if n.ID == "" {
		n.ID = "ntf_" + uuid.NewString()[:10]
	}
	if n.Time == "" {
		n.Time = time.Now().Format(time.RFC3339)
	}
	if n.Level == "" {
		n.Level = LevelInfo
	}
	st.items = append([]Notification{n}, st.items...)
	if len(st.items) > Keep {
		st.items = st.items[:Keep]
	}
	_ = st.saveLocked()
	return n
}

func (st *Store) List(limit int) []Notification {
	st.mu.Lock()
	defer st.mu.Unlock()
	if limit <= 0 || limit > Keep {
		limit = 50
	}
	n := len(st.items)
	if n > limit {
		n = limit
	}
	out := make([]Notification, n)
	copy(out, st.items[:n])
	return out
}

func (st *Store) UnreadCount() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	c := 0
	for _, it := range st.items {
		if !it.Read {
			c++
		}
	}
	return c
}

// MarkRead 标记已读；ids 为空表示全部已读。
func (st *Store) MarkRead(ids []string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			want[id] = true
		}
	}
	for i := range st.items {
		if len(want) == 0 || want[st.items[i].ID] {
			st.items[i].Read = true
		}
	}
	return st.saveLocked()
}

func (st *Store) Clear() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.items = nil
	return st.saveLocked()
}
