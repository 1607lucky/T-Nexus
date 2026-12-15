package mcp

import (
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/crypto"
	"TNexus/version"
)

const timedOutApprovalKeep = 40

// TimedOutApproval 审批超时留痕（给人在概览钉住）
type TimedOutApproval struct {
	ID         string `json:"id"`
	Tool       string `json:"tool"`
	Server     string `json:"server"`
	Summary    string `json:"summary"`
	Source     string `json:"source,omitempty"`
	IsDanger   bool   `json:"isDanger"`
	TimedOutAt string `json:"timedOutAt"`
}

// TodayDigest 概览「今日动作」
type TodayDigest struct {
	ApprovalsPending  int    `json:"approvalsPending"`
	ApprovalsTimedOut int    `json:"approvalsTimedOut"`
	PipelineSuccess   int    `json:"pipelineSuccess"`
	PipelineFailed    int    `json:"pipelineFailed"`
	MCPCalls          int    `json:"mcpCalls"`
	ConfigChanges     int    `json:"configChanges"`
	Date              string `json:"date"`
}

// MigrationHealth 升级/启动后自检
type MigrationHealth struct {
	AppVersion     string   `json:"appVersion"`
	VaultOK        bool     `json:"vaultOk"`
	VaultLocked    bool     `json:"vaultLocked"`
	PipelinesOK    bool     `json:"pipelinesOk"`
	PipelineRunsOK bool     `json:"pipelineRunsOk"`
	BackupDue      bool     `json:"backupDue"`
	BackupHint     string   `json:"backupHint,omitempty"`
	Issues         []string `json:"issues,omitempty"`
	CheckedAt      string   `json:"checkedAt"`
}

// BackupStatus 备份提醒状态
type BackupStatus struct {
	LastBackupAt string `json:"lastBackupAt,omitempty"`
	RemindDays   int    `json:"remindDays"`
	Due          bool   `json:"due"`
	Hint         string `json:"hint,omitempty"`
}

// ConfigChangeEntry 配置变更时间线条目（来自审计）
type ConfigChangeEntry struct {
	ID     string `json:"id"`
	Time   string `json:"time"`
	Source string `json:"source"`
	Tool   string `json:"tool"`
	Target string `json:"target,omitempty"`
	Detail string `json:"detail,omitempty"`
}

var (
	timedOutMu   sync.Mutex
	timedOutRing []TimedOutApproval
)

func (s *Service) rememberTimedOutApproval(item ApprovalItem) {
	row := TimedOutApproval{
		ID: item.ID, Tool: item.Tool, Server: item.Server,
		Summary: item.Summary, Source: item.Source, IsDanger: item.IsDanger,
		TimedOutAt: time.Now().Format(time.RFC3339),
	}
	if row.Summary == "" {
		row.Summary = item.Preview
	}
	timedOutMu.Lock()
	timedOutRing = append([]TimedOutApproval{row}, timedOutRing...)
	if len(timedOutRing) > timedOutApprovalKeep {
		timedOutRing = timedOutRing[:timedOutApprovalKeep]
	}
	timedOutMu.Unlock()
	if s.emit != nil {
		s.emit("approval:timeout", row)
	}
}

// ListTimedOutApprovals 近期超时自动拒绝的审批
func (s *Service) ListTimedOutApprovals() []TimedOutApproval {
	timedOutMu.Lock()
	defer timedOutMu.Unlock()
	out := make([]TimedOutApproval, len(timedOutRing))
	copy(out, timedOutRing)
	return out
}

// ClearTimedOutApprovals 清空超时钉住列表
func (s *Service) ClearTimedOutApprovals() {
	timedOutMu.Lock()
	timedOutRing = nil
	timedOutMu.Unlock()
}

// SimilarApprovalIDs 与指定审批同类（同工具+目标+摘要）的待批 id（含自身）
func (s *Service) SimilarApprovalIDs(id string) []string {
	id = strings.TrimSpace(id)
	list := s.approvals.List()
	var seed *ApprovalItem
	for i := range list {
		if list[i].ID == id {
			seed = &list[i]
			break
		}
	}
	if seed == nil {
		return nil
	}
	key := similarApprovalKey(*seed)
	out := make([]string, 0, 8)
	for _, it := range list {
		if similarApprovalKey(it) == key {
			out = append(out, it.ID)
		}
	}
	return out
}

func similarApprovalKey(it ApprovalItem) string {
	sum := strings.TrimSpace(it.Summary)
	if sum == "" {
		sum = strings.TrimSpace(it.Preview)
	}
	// 压空白，避免无意义差异拆组
	sum = strings.Join(strings.Fields(sum), " ")
	return strings.ToLower(it.Tool) + "|" + strings.ToLower(it.Server) + "|" + sum
}

// recordConfigChange 本地配置变更审计（给人看时间线）
func (s *Service) recordConfigChange(source, tool, target, detail string) {
	if s == nil || s.audit == nil {
		return
	}
	s.audit.Append(AuditEntry{
		Source:   source,
		Caller:   "config",
		Tool:     tool,
		Server:   target,
		Params:   clip(detail, 500),
		Result:   "ok",
		Decision: "config",
		Reason:   detail,
	})
}

// ListConfigChanges 最近配置变更（审计里 decision=config 或 tool 含 .）
func (s *Service) ListConfigChanges(limit int) []ConfigChangeEntry {
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	if s.audit == nil {
		return nil
	}
	rows := s.audit.QueryFilter(AuditFilter{Decision: "config", Limit: limit})
	out := make([]ConfigChangeEntry, 0, len(rows))
	for _, e := range rows {
		out = append(out, ConfigChangeEntry{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool,
			Target: e.Server, Detail: pickNonEmpty(e.Reason, e.Params),
		})
	}
	return out
}

func pickNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// TodayDigest 今日动作汇总
func (s *Service) TodayDigest() TodayDigest {
	day := time.Now().Format("2006-01-02")
	out := TodayDigest{
		Date:             day,
		ApprovalsPending: len(s.ListApprovals()),
	}
	timedOutMu.Lock()
	for _, t := range timedOutRing {
		if strings.HasPrefix(t.TimedOutAt, day) {
			out.ApprovalsTimedOut++
		}
	}
	timedOutMu.Unlock()

	s.hydratePipelineRunsIfNeeded()
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	for _, r := range s.pipelineRuns {
		if !strings.HasPrefix(r.StartedAt, day) && !strings.HasPrefix(r.FinishedAt, day) {
			continue
		}
		switch r.Status {
		case RunStatusSuccess:
			out.PipelineSuccess++
		case RunStatusFailed, RunStatusCancelled:
			out.PipelineFailed++
		}
	}
	s.pipelineRunMu.Unlock()

	if s.audit != nil {
		entries := s.audit.QueryFilter(AuditFilter{Limit: 2000})
		for _, e := range entries {
			if !strings.HasPrefix(e.Time, day) {
				continue
			}
			out.MCPCalls++
			if e.Decision == "config" {
				out.ConfigChanges++
			}
		}
	}
	return out
}

// BackupStatus 备份提醒
func (s *Service) BackupStatus() BackupStatus {
	st := s.GetSettings()
	days := st.BackupRemindDays
	if days <= 0 {
		days = 14
	}
	out := BackupStatus{LastBackupAt: st.LastBackupAt, RemindDays: days}
	if st.LastBackupAt == "" {
		out.Due = true
		out.Hint = "尚未做过加密配置备份"
		return out
	}
	t, err := time.Parse(time.RFC3339, st.LastBackupAt)
	if err != nil {
		out.Due = true
		out.Hint = "上次备份时间无效，建议重新备份"
		return out
	}
	if time.Since(t) > time.Duration(days)*24*time.Hour {
		out.Due = true
		out.Hint = "距上次备份已超过 " + itoa(days) + " 天"
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// MarkConfigBackupDone 导出备份成功后打点
func (s *Service) MarkConfigBackupDone() {
	st := s.GetSettings()
	st.LastBackupAt = time.Now().Format(time.RFC3339)
	_ = s.UpdateSettings(st)
	s.recordConfigChange("UI", "config.backup", "", "已导出加密配置备份")
}

// CheckMigrationHealth 升级/启动后自检关键加密资源是否可读
func (s *Service) CheckMigrationHealth() MigrationHealth {
	out := MigrationHealth{
		AppVersion:  version.Value,
		CheckedAt:   time.Now().Format(time.RFC3339),
		VaultLocked: crypto.IsLocked(),
	}
	// 锁定态由解锁层处理，不写进 Issues，避免概览在解锁后仍显示「未解锁」陈旧文案
	if !crypto.IsLocked() {
		out.VaultOK = true
		if _, err := readSecureFile(pipelinesEncFile, pipelinesFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			out.Issues = append(out.Issues, "流水线定义无法读取："+err.Error())
		} else {
			out.PipelinesOK = true
		}
		if _, err := readSecureFile(pipelineRunsEncFile, pipelineRunsFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			out.Issues = append(out.Issues, "流水线运行历史无法读取："+err.Error())
		} else {
			out.PipelineRunsOK = true
		}
	}

	bak := s.BackupStatus()
	out.BackupDue = bak.Due
	out.BackupHint = bak.Hint
	// 备份提醒由 BackupStatus / 概览独立横幅展示，不重复塞进 Issues

	// 版本升迁记录
	st := s.GetSettings()
	if st.LastSeenAppVersion != "" && st.LastSeenAppVersion != version.Value {
		out.Issues = append(out.Issues, "应用已从 "+st.LastSeenAppVersion+" 升到 "+version.Value)
	}
	if st.LastSeenAppVersion != version.Value && !crypto.IsLocked() {
		st.LastSeenAppVersion = version.Value
		_ = s.UpdateSettings(st)
	}
	return out
}

// CommandPaletteItem 全局命令面板条目
type CommandPaletteItem struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // view | pipeline | server | database | approval | action
	Label    string `json:"label"`
	Hint     string `json:"hint,omitempty"`
	View     string `json:"view,omitempty"`
	TargetID string `json:"targetId,omitempty"`
}

// CommandPaletteItems 供 ⌘K 搜索的扁平目录
func (s *Service) CommandPaletteItems() []CommandPaletteItem {
	out := []CommandPaletteItem{
		{ID: "view-overview", Kind: "view", Label: "概览", View: "overview"},
		{ID: "view-ai", Kind: "view", Label: "内置 AI", View: "ai"},
		{ID: "view-mcp", Kind: "view", Label: "MCP 接入", View: "mcp"},
		{ID: "view-servers", Kind: "view", Label: "服务器", View: "servers"},
		{ID: "view-databases", Kind: "view", Label: "数据库", View: "databases"},
		{ID: "view-s3", Kind: "view", Label: "S3 存储", View: "s3"},
		{ID: "view-vault", Kind: "view", Label: "凭据库", View: "vault"},
		{ID: "view-skills", Kind: "view", Label: "Skills", View: "skills"},
		{ID: "view-pipelines", Kind: "view", Label: "流水线", View: "pipelines"},
		{ID: "view-approvals", Kind: "view", Label: "审批", View: "approvals"},
		{ID: "view-audit", Kind: "view", Label: "审计", View: "audit"},
		{ID: "view-web", Kind: "view", Label: "远程审核", View: "web"},
		{ID: "view-backup", Kind: "view", Label: "备份", View: "backup"},
		{ID: "view-appearance", Kind: "view", Label: "外观与升级", View: "appearance"},
		{ID: "action-backup", Kind: "action", Label: "导出加密配置备份", Hint: "打开备份页导出", View: "backup"},
		{ID: "action-quit", Kind: "action", Label: "退出应用", Hint: "确认后退出"},
	}
	for _, p := range s.ListPipelines() {
		out = append(out, CommandPaletteItem{
			ID: "pl-" + p.ID, Kind: "pipeline", Label: p.Name,
			Hint: "流水线", View: "pipelines", TargetID: p.ID,
		})
	}
	for _, srv := range s.ListServerRecordsPublic() {
		out = append(out, CommandPaletteItem{
			ID: "srv-" + srv.Alias, Kind: "server", Label: srv.Alias,
			Hint: srv.Host, View: "servers", TargetID: srv.Alias,
		})
	}
	for _, db := range s.ListDatabaseRecordsPublic() {
		out = append(out, CommandPaletteItem{
			ID: "db-" + db.Alias, Kind: "database", Label: db.Alias,
			Hint: db.Engine, View: "databases", TargetID: db.Alias,
		})
	}
	for _, a := range s.ListApprovals() {
		out = append(out, CommandPaletteItem{
			ID: "ap-" + a.ID, Kind: "approval", Label: a.Tool + " · " + a.Server,
			Hint: "待审批", View: "approvals", TargetID: a.ID,
		})
	}
	return out
}
