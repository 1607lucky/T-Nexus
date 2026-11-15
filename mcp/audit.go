package mcp

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type AuditEntry struct {
	ID           string   `json:"id,omitempty"`
	Time         string   `json:"time"`
	Source       string   `json:"source"`
	Caller       string   `json:"caller,omitempty"`
	Tool         string   `json:"tool"`
	Server       string   `json:"server,omitempty"`
	Params       string   `json:"params,omitempty"`
	Result       string   `json:"result,omitempty"`
	Decision     string   `json:"decision,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	Ms           int64    `json:"ms,omitempty"`
	SensitiveIDs []string `json:"sensitiveIds,omitempty"`
}

// AuditFilter 审计查询过滤
type AuditFilter struct {
	Tool     string `json:"tool"`
	Server   string `json:"server"`
	Source   string `json:"source"`
	Decision string `json:"decision"`
	Keyword  string `json:"keyword"`
	Limit    int    `json:"limit"`
	Offset   int    `json:"offset"`
}

type AuditLog struct {
	mu       sync.Mutex
	onAppend func(AuditEntry)
	// writes / lastRotateCheck 用于低频检查文件大小，避免每条日志都 stat
	writes          int
	lastRotateCheck time.Time
}

const (
	// auditRotateBytes 单个 audit.jsonl 超过该大小就归档，保证全量查询不会吃掉太多内存
	auditRotateBytes = 8 << 20
	// auditArchiveKeep 最多保留的归档文件数（更早的会被删掉）
	auditArchiveKeep = 10
)

func newAuditLog() *AuditLog {
	return &AuditLog{}
}

// SetOnAppend 注册写入回调（界面实时流用）。回调在锁外执行，不可再调 AuditLog。
func (a *AuditLog) SetOnAppend(fn func(AuditEntry)) {
	a.mu.Lock()
	a.onAppend = fn
	a.mu.Unlock()
}

// AuditStorage 审计落盘占用（条数 + 文件字节）
type AuditStorage struct {
	Entries int64  `json:"entries"`
	Bytes   int64  `json:"bytes"`
	Path    string `json:"path,omitempty"`
}

// Storage 统计 audit.jsonl 条数与文件大小（不解析 JSON）
func (a *AuditLog) Storage() AuditStorage {
	a.mu.Lock()
	defer a.mu.Unlock()
	root, err := homeDir()
	if err != nil {
		return AuditStorage{}
	}
	path := join(root, auditFile)
	st, err := os.Stat(path)
	if err != nil {
		return AuditStorage{Path: path}
	}
	out := AuditStorage{Bytes: st.Size(), Path: path}
	if st.Size() == 0 {
		return out
	}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	buf := make([]byte, 64*1024)
	var lines, lastNonNL int64
	for {
		k, e := f.Read(buf)
		for i := 0; i < k; i++ {
			if buf[i] == '\n' {
				lines++
				lastNonNL = 0
			} else {
				lastNonNL = 1
			}
		}
		if e != nil {
			break
		}
	}
	out.Entries = lines + lastNonNL
	return out
}

func (a *AuditLog) Append(e AuditEntry) AuditEntry {
	a.mu.Lock()
	if e.ID == "" {
		e.ID = "aud_" + uuid.NewString()[:12]
	}
	if e.Time == "" {
		e.Time = time.Now().Format(time.RFC3339)
	}
	root, err := homeDir()
	if err != nil {
		a.mu.Unlock()
		return e
	}
	path := join(root, auditFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		a.mu.Unlock()
		return e
	}
	b, _ := json.Marshal(e)
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
	// 每 64 条或每 30 秒检查一次归档阈值，避免每条日志都 stat
	a.writes++
	if a.writes%64 == 0 || time.Since(a.lastRotateCheck) > 30*time.Second {
		a.lastRotateCheck = time.Now()
		a.rotateLocked(root)
	}
	cb := a.onAppend
	a.mu.Unlock()
	if cb != nil {
		cb(e)
	}
	return e
}

func (a *AuditLog) readAllUnlocked() []AuditEntry {
	root, err := homeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(join(root, auditFile))
	if err != nil {
		return nil
	}
	var out []AuditEntry
	for _, line := range splitLines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e AuditEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func (a *AuditLog) Query(limit int) []AuditEntry {
	return a.QueryFilter(AuditFilter{Limit: limit})
}

func (a *AuditLog) QueryFilter(filter AuditFilter) []AuditEntry {
	items, _ := a.QueryFilterWithTotal(filter)
	return items
}

// QueryFilterWithTotal 筛选并分页，同时返回匹配总数
func (a *AuditLog) QueryFilterWithTotal(filter AuditFilter) ([]AuditEntry, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	limit := filter.Limit
	if limit <= 0 || limit > 5000 {
		limit = 200
	}
	raw := a.readAllUnlocked()
	var matched []AuditEntry
	for _, e := range raw {
		if matchAudit(e, filter) {
			matched = append(matched, e)
		}
	}
	for i, j := 0, len(matched)-1; i < j; i, j = i+1, j-1 {
		matched[i], matched[j] = matched[j], matched[i]
	}
	total := len(matched)
	off := filter.Offset
	if off < 0 {
		off = 0
	}
	if off >= len(matched) {
		return []AuditEntry{}, total
	}
	matched = matched[off:]
	if len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, total
}

func matchAudit(e AuditEntry, f AuditFilter) bool {
	if t := strings.TrimSpace(f.Tool); t != "" && !strings.EqualFold(e.Tool, t) {
		return false
	}
	if sv := strings.TrimSpace(f.Server); sv != "" && !strings.EqualFold(e.Server, sv) {
		return false
	}
	if src := strings.TrimSpace(f.Source); src != "" && !strings.EqualFold(e.Source, src) {
		return false
	}
	if d := strings.TrimSpace(f.Decision); d != "" {
		dec := normalizeDecision(e.Decision)
		want := normalizeDecision(d)
		if want == "resolved" {
			if dec != "approved" && dec != "denied" {
				return false
			}
		} else if dec != want {
			return false
		}
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		low := strings.ToLower(kw)
		hay := strings.ToLower(strings.Join([]string{
			e.ID, e.Tool, e.Server, e.Source, e.Caller, e.Decision, e.Reason, e.Params, e.Result,
			strings.Join(e.SensitiveIDs, " "),
		}, " "))
		if !strings.Contains(hay, low) {
			return false
		}
	}
	return true
}

func (a *AuditLog) ExportJSONL(path string, filter AuditFilter) error {
	if filter.Limit <= 0 {
		filter.Limit = 5000
	}
	items := a.QueryFilter(filter)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	for i := len(items) - 1; i >= 0; i-- {
		b, _ := json.Marshal(items[i])
		if _, err := f.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func (a *AuditLog) ExportCSV(path string, filter AuditFilter) error {
	if filter.Limit <= 0 {
		filter.Limit = 5000
	}
	items := a.QueryFilter(filter)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"id", "time", "source", "caller", "tool", "server", "decision", "reason", "ms", "sensitiveIds", "params", "result"})
	for i := len(items) - 1; i >= 0; i-- {
		e := items[i]
		_ = w.Write([]string{
			e.ID, e.Time, e.Source, e.Caller, e.Tool, e.Server, e.Decision, e.Reason,
			fmt.Sprintf("%d", e.Ms), strings.Join(e.SensitiveIDs, " "), e.Params, e.Result,
		})
	}
	w.Flush()
	return w.Error()
}

func normalizeDecision(d string) string {
	switch strings.ToLower(strings.TrimSpace(d)) {
	case "auto", "success", "passed", "completed":
		return "auto"
	case "approved", "manual", "human":
		return "approved"
	case "denied", "rejected", "error", "timeout":
		return "denied"
	case "blocked":
		return "blocked"
	case "cancelled", "pending", "approval":
		return "cancelled"
	default:
		return d
	}
}

// PurgeOlderThan 删除保留天数之前的审计；days<=0 表示永久保留（不清理）
func (a *AuditLog) PurgeOlderThan(days int) (removed int, err error) {
	if days <= 0 {
		return 0, nil
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format(time.RFC3339)
	a.mu.Lock()
	defer a.mu.Unlock()
	root, err := homeDir()
	if err != nil {
		return 0, err
	}
	path := join(root, auditFile)
	all := a.readAllUnlocked()
	var keep []AuditEntry
	for _, e := range all {
		if e.Time >= cutoff {
			keep = append(keep, e)
		} else {
			removed++
		}
	}
	if removed == 0 {
		return 0, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	for _, e := range keep {
		raw, _ := json.Marshal(e)
		if _, err := f.Write(append(raw, '\n')); err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// rotateLocked 超过阈值时把 audit.jsonl 归档成 audit-<时间戳>.jsonl（调用方需持锁）
func (a *AuditLog) rotateLocked(root string) {
	if root == "" {
		return
	}
	path := join(root, auditFile)
	st, err := os.Stat(path)
	if err != nil || st.Size() < auditRotateBytes {
		return
	}
	stamp := time.Now().Format("20060102-150405")
	arch := join(root, "audit-"+stamp+".jsonl")
	if _, err := os.Stat(arch); err == nil {
		arch = join(root, fmt.Sprintf("audit-%s-%d.jsonl", stamp, time.Now().UnixNano()%1000000))
	}
	if err := os.Rename(path, arch); err != nil {
		return
	}
	a.pruneArchivesLocked(root, 0)
}

// pruneArchivesLocked 删除过期或超出保留数量的归档（调用方需持锁，days<=0 只按数量保留）
func (a *AuditLog) pruneArchivesLocked(root string, days int) int {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	type archive struct {
		path string
		mod  time.Time
	}
	var list []archive
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "audit-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, archive{path: join(root, name), mod: info.ModTime()})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	cut := time.Now().AddDate(0, 0, -days)
	removed := 0
	for i, it := range list {
		expired := days > 0 && it.mod.Before(cut)
		if expired || i >= auditArchiveKeep {
			if os.Remove(it.path) == nil {
				removed++
			}
		}
	}
	return removed
}

// PruneArchives 清理归档文件，返回删除数量
func (a *AuditLog) PruneArchives(days int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	root, err := homeDir()
	if err != nil {
		return 0
	}
	return a.pruneArchivesLocked(root, days)
}

// Maintain 执行一次审计维护：按大小轮转 + 清理主文件过期条目 + 清理过期归档
func (a *AuditLog) Maintain(days int) (purged, archives int) {
	a.mu.Lock()
	if root, err := homeDir(); err == nil {
		a.rotateLocked(root)
	}
	a.mu.Unlock()
	archives = a.PruneArchives(days)
	purged, _ = a.PurgeOlderThan(days)
	return purged, archives
}

// AuditStatBucket 统计分组（工具 / 服务器 / 日期 / 拒绝原因）
type AuditStatBucket struct {
	Key    string `json:"key"`
	Count  int    `json:"count"`
	Denied int    `json:"denied"`
}

// AuditStats 审计聚合（人看“AI 这周都干了什么”）
type AuditStats struct {
	Days       int               `json:"days"`
	Total      int               `json:"total"`
	Auto       int               `json:"auto"`
	Approved   int               `json:"approved"`
	Denied     int               `json:"denied"`
	Blocked    int               `json:"blocked"`
	Cancelled  int               `json:"cancelled"`
	DeniedRate float64           `json:"deniedRate"`
	AvgMs      int64             `json:"avgMs"`
	ByTool     []AuditStatBucket `json:"byTool"`
	ByServer   []AuditStatBucket `json:"byServer"`
	ByDecision []AuditStatBucket `json:"byDecision"`
	ByDay      []AuditStatBucket `json:"byDay"`
	TopReasons []AuditStatBucket `json:"topReasons"`
}

// Stats 面板统计入口：聚合最近 days 天的审计（days<=0 视为全部）
func (s *Service) Stats(days int) AuditStats {
	if s == nil || s.audit == nil {
		return AuditStats{}
	}
	return s.audit.Stats(days)
}

func (a *AuditLog) Stats(days int) AuditStats {
	a.mu.Lock()
	raw := a.readAllUnlocked()
	a.mu.Unlock()
	out := AuditStats{Days: days, ByTool: []AuditStatBucket{}, ByServer: []AuditStatBucket{},
		ByDecision: []AuditStatBucket{}, ByDay: []AuditStatBucket{}, TopReasons: []AuditStatBucket{}}
	cutoff := ""
	if days > 0 {
		cutoff = time.Now().AddDate(0, 0, -days).Format(time.RFC3339)
	}
	toolCnt := map[string]*AuditStatBucket{}
	serverCnt := map[string]*AuditStatBucket{}
	dayCnt := map[string]*AuditStatBucket{}
	reasonCnt := map[string]*AuditStatBucket{}
	decCnt := map[string]*AuditStatBucket{}
	var msSum int64
	var msN int64
	for _, e := range raw {
		if cutoff != "" && e.Time < cutoff {
			continue
		}
		out.Total++
		dec := normalizeDecision(e.Decision)
		switch dec {
		case "auto":
			out.Auto++
		case "approved":
			out.Approved++
		case "blocked":
			out.Blocked++
		case "cancelled":
			out.Cancelled++
		default:
			out.Denied++
		}
		bump(toolCnt, e.Tool, dec == "denied")
		if s := strings.TrimSpace(e.Server); s != "" {
			bump(serverCnt, s, dec == "denied")
		}
		bump(decCnt, dec, false)
		if len(e.Time) >= 10 {
			bump(dayCnt, e.Time[:10], false)
		}
		if dec == "denied" && strings.TrimSpace(e.Reason) != "" {
			bump(reasonCnt, e.Reason, false)
		}
		if e.Ms > 0 && (dec == "auto" || dec == "approved") {
			msSum += e.Ms
			msN++
		}
	}
	if out.Total > 0 {
		out.DeniedRate = float64(out.Denied) / float64(out.Total)
	}
	if msN > 0 {
		out.AvgMs = msSum / msN
	}
	out.ByTool = topBuckets(toolCnt, 0)
	out.ByServer = topBuckets(serverCnt, 0)
	out.ByDecision = topBuckets(decCnt, 0)
	out.TopReasons = topBuckets(reasonCnt, 8)
	out.ByDay = topBuckets(dayCnt, 0)
	sortBucketsByKey(out.ByDay, true)
	return out
}

func bump(m map[string]*AuditStatBucket, key string, denied bool) {
	if key == "" {
		return
	}
	b, ok := m[key]
	if !ok {
		b = &AuditStatBucket{Key: key}
		m[key] = b
	}
	b.Count++
	if denied {
		b.Denied++
	}
}

func topBuckets(m map[string]*AuditStatBucket, limit int) []AuditStatBucket {
	out := make([]AuditStatBucket, 0, len(m))
	for _, b := range m {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func sortBucketsByKey(list []AuditStatBucket, asc bool) {
	sort.Slice(list, func(i, j int) bool {
		if asc {
			return list[i].Key < list[j].Key
		}
		return list[i].Key > list[j].Key
	})
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
