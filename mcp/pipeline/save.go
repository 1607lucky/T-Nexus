package pipeline

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// UpsertPlan 保存合并结果（不含写盘与 guard 副作用）
type UpsertPlan struct {
	Pipeline Pipeline
	List     []Pipeline
}

// UpsertInList 将规范化后的流水线合并进列表（保留 CreatedAt / 未显式传入的 Schedule）
func UpsertInList(p Pipeline, list []Pipeline, now time.Time) UpsertPlan {
	stamp := now.Format(time.RFC3339)
	found := false
	for i := range list {
		if list[i].ID == p.ID {
			p.CreatedAt = list[i].CreatedAt
			if p.CreatedAt == "" {
				p.CreatedAt = stamp
			}
			if p.Schedule == nil && list[i].Schedule != nil {
				p.Schedule = list[i].Schedule
			}
			p.UpdatedAt = stamp
			list[i] = p
			found = true
			break
		}
	}
	if !found {
		if p.ID == "" {
			p.ID = "pl-" + uuid.NewString()
		}
		p.CreatedAt = stamp
		p.UpdatedAt = stamp
		list = append(list, p)
	}
	return UpsertPlan{Pipeline: p, List: list}
}

// RemoveFromList 按 id 删除；found=false 表示不存在
func RemoveFromList(list []Pipeline, id string) (out []Pipeline, found bool) {
	id = strings.TrimSpace(id)
	out = make([]Pipeline, 0, len(list))
	for _, p := range list {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	return out, found
}
