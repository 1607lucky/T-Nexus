package sensitive

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"TNexus/crypto"
	"TNexus/mcp/storekit"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

const (
	VaultFile          = "sensitive_vault.yaml"
	FalsePositivesFile = "false_positives.yaml"

	StatusActive    = "active"
	StatusExpired   = "expired"
	StatusDiscarded = "discarded"

	// 兼容旧名
	SensitiveStatusActive    = StatusActive
	SensitiveStatusExpired   = StatusExpired
	SensitiveStatusDiscarded = StatusDiscarded
)

// SensitiveEntry 出口脱敏被动捕获（与服务凭据库分离）。
type SensitiveEntry struct {
	ID        string            `yaml:"id" json:"id"`
	Rule      string            `yaml:"rule" json:"rule"`
	Kind      string            `yaml:"kind" json:"kind"`
	Label     string            `yaml:"label" json:"label"`
	Server    string            `yaml:"server,omitempty" json:"server,omitempty"`
	AuditID   string            `yaml:"auditId,omitempty" json:"auditId,omitempty"`
	Status    string            `yaml:"status" json:"status"`
	Hash      string            `yaml:"hash,omitempty" json:"hash,omitempty"`
	HasValue  bool              `yaml:"-" json:"hasValue"`
	Secrets   map[string]string `yaml:"secrets,omitempty" json:"-"`
	CreatedAt string            `yaml:"createdAt" json:"createdAt"`
	ExpiresAt string            `yaml:"expiresAt,omitempty" json:"expiresAt,omitempty"`
	ExpiredAt string            `yaml:"expiredAt,omitempty" json:"expiredAt,omitempty"`
}

// FalsePositiveSample 标假阳性后保留的样本（无明文）。
type FalsePositiveSample struct {
	ID        string `yaml:"id" json:"id"`
	Rule      string `yaml:"rule" json:"rule"`
	Kind      string `yaml:"kind" json:"kind"`
	Hash      string `yaml:"hash,omitempty" json:"hash,omitempty"`
	Server    string `yaml:"server,omitempty" json:"server,omitempty"`
	CreatedAt string `yaml:"createdAt" json:"createdAt"`
}

type sensitiveDoc struct {
	Items []SensitiveEntry `yaml:"items"`
}

type falsePositivesDoc struct {
	Items []FalsePositiveSample `yaml:"items"`
}

// Vault 出口脱敏捕获库
type Vault struct {
	mu    sync.Mutex
	items []SensitiveEntry
}

func Load() *Vault {
	v := &Vault{}
	root, err := storekit.HomeDir()
	if err != nil {
		return v
	}
	b, err := os.ReadFile(storekit.Join(root, VaultFile))
	if err != nil {
		return v
	}
	var f sensitiveDoc
	if yaml.Unmarshal(b, &f) == nil {
		v.items = f.Items
	}
	return v
}

func (v *Vault) saveLocked() error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	out := make([]SensitiveEntry, len(v.items))
	copy(out, v.items)
	b, err := yaml.Marshal(sensitiveDoc{Items: out})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, VaultFile), b, 0600)
}

func parseEntryTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func hashSensitivePlain(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

var (
	fpHashMu    sync.Mutex
	fpHashCache map[string]struct{}
	fpHashReady bool
)

func invalidateFalsePositiveHashCache() {
	fpHashMu.Lock()
	fpHashReady = false
	fpHashCache = nil
	fpHashMu.Unlock()
}

func loadFalsePositiveHashes() map[string]struct{} {
	fpHashMu.Lock()
	defer fpHashMu.Unlock()
	if fpHashReady && fpHashCache != nil {
		out := make(map[string]struct{}, len(fpHashCache))
		for h := range fpHashCache {
			out[h] = struct{}{}
		}
		return out
	}
	out := map[string]struct{}{}
	root, err := storekit.HomeDir()
	if err != nil {
		fpHashCache, fpHashReady = out, true
		return out
	}
	b, err := os.ReadFile(storekit.Join(root, FalsePositivesFile))
	if err != nil {
		fpHashCache, fpHashReady = out, true
		return out
	}
	var doc falsePositivesDoc
	if yaml.Unmarshal(b, &doc) != nil {
		fpHashCache, fpHashReady = out, true
		return out
	}
	for _, it := range doc.Items {
		h := strings.TrimSpace(it.Hash)
		if h != "" {
			out[h] = struct{}{}
		}
	}
	fpHashCache, fpHashReady = out, true
	copied := make(map[string]struct{}, len(out))
	for h := range out {
		copied[h] = struct{}{}
	}
	return copied
}

func (v *Vault) Capture(plain, rule, kind, server string, ttlDays int) (SensitiveEntry, error) {
	plain = strings.TrimSpace(plain)
	plain = strings.Trim(plain, `"'`)
	if plain == "" {
		return SensitiveEntry{}, fmt.Errorf("empty secret")
	}
	if ttlDays <= 0 {
		ttlDays = 30
	}
	h := hashSensitivePlain(plain)
	// 标过假阳性的同值不再入库（仍脱敏出口，只是不重复打扰人）
	if _, skip := loadFalsePositiveHashes()[h]; skip {
		return SensitiveEntry{}, fmt.Errorf("false positive")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	_, _ = v.expireDueLocked(time.Now())
	server = strings.TrimSpace(server)
	var reuse *SensitiveEntry
	for i := range v.items {
		it := &v.items[i]
		if it.Hash != h {
			continue
		}
		st := it.Status
		if st == "" {
			st = SensitiveStatusActive
		}
		// 库内已标假阳性的同值同样跳过
		if st == SensitiveStatusDiscarded {
			return SensitiveEntry{}, fmt.Errorf("false positive")
		}
		if reuse == nil && st == SensitiveStatusActive && len(it.Secrets) > 0 {
			reuse = it
		}
	}
	if reuse != nil {
		changed := false
		if reuse.Server == "" && server != "" {
			reuse.Server = server
			changed = true
		}
		if changed {
			_ = v.saveLocked()
		}
		return *reuse, nil
	}
	enc, err := encryptMap(map[string]string{"value": plain})
	if err != nil {
		return SensitiveEntry{}, err
	}
	now := time.Now()
	ent := SensitiveEntry{
		ID:        "sv_" + uuid.NewString()[:8],
		Rule:      rule,
		Kind:      kind,
		Label:     rule,
		Server:    server,
		Status:    SensitiveStatusActive,
		Hash:      h,
		Secrets:   enc,
		CreatedAt: now.Format(time.RFC3339),
		ExpiresAt: now.Add(time.Duration(ttlDays) * 24 * time.Hour).Format(time.RFC3339),
	}
	v.items = append(v.items, ent)
	if err := v.saveLocked(); err != nil {
		v.items = v.items[:len(v.items)-1]
		return SensitiveEntry{}, err
	}
	return ent, nil
}

func (v *Vault) LinkAudit(ids []string, auditID, server string) {
	if len(ids) == 0 || strings.TrimSpace(auditID) == "" {
		return
	}
	want := map[string]struct{}{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" {
			want[id] = struct{}{}
		}
	}
	if len(want) == 0 {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	changed := false
	server = strings.TrimSpace(server)
	for i := range v.items {
		it := &v.items[i]
		if _, ok := want[it.ID]; !ok {
			continue
		}
		if it.AuditID == "" {
			it.AuditID = auditID
			changed = true
		}
		if it.Server == "" && server != "" {
			it.Server = server
			changed = true
		}
	}
	if changed {
		_ = v.saveLocked()
	}
}

func (v *Vault) Reveal(id string) (string, error) {
	id = strings.TrimSpace(id)
	v.mu.Lock()
	defer v.mu.Unlock()
	_, _ = v.expireDueLocked(time.Now())
	for _, it := range v.items {
		if it.ID != id {
			continue
		}
		if it.Status == SensitiveStatusDiscarded {
			return "", fmt.Errorf("该条目已标为假阳性并丢弃")
		}
		if it.Status == SensitiveStatusExpired || len(it.Secrets) == 0 {
			return "", fmt.Errorf("明文已过期或不可用，仅保留 hash")
		}
		sec := decryptMap(it.Secrets)
		if val, ok := sec["value"]; ok && val != "" {
			return val, nil
		}
		for _, val := range sec {
			if val != "" {
				return val, nil
			}
		}
		return "", fmt.Errorf("解密失败或无明文")
	}
	return "", fmt.Errorf("[notfound] 未找到敏感条目 %s", id)
}

func (v *Vault) Discard(id string) error {
	id = strings.TrimSpace(id)
	v.mu.Lock()
	defer v.mu.Unlock()
	for i := range v.items {
		it := &v.items[i]
		if it.ID != id {
			continue
		}
		sample := FalsePositiveSample{
			ID:        it.ID,
			Rule:      it.Rule,
			Kind:      it.Kind,
			Hash:      it.Hash,
			Server:    it.Server,
			CreatedAt: time.Now().Format(time.RFC3339),
		}
		it.Secrets = nil
		it.Status = SensitiveStatusDiscarded
		it.ExpiredAt = time.Now().Format(time.RFC3339)
		if err := v.saveLocked(); err != nil {
			return err
		}
		_ = appendFalsePositive(sample)
		return nil
	}
	return fmt.Errorf("[notfound] 未找到敏感条目 %s", id)
}

func appendFalsePositive(sample FalsePositiveSample) error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	path := storekit.Join(root, FalsePositivesFile)
	var doc falsePositivesDoc
	if b, err := os.ReadFile(path); err == nil {
		_ = yaml.Unmarshal(b, &doc)
	}
	doc.Items = append(doc.Items, sample)
	b, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	if err := storekit.WriteFileAtomic(path, b, 0600); err != nil {
		return err
	}
	invalidateFalsePositiveHashCache()
	return nil
}

// WipeAllSecrets 清空全部捕获密文并标为已过期（忘记主密码重置用）
func (v *Vault) WipeAllSecrets() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now().Format(time.RFC3339)
	for i := range v.items {
		v.items[i].Secrets = nil
		if v.items[i].Status == "" || v.items[i].Status == SensitiveStatusActive {
			v.items[i].Status = SensitiveStatusExpired
			v.items[i].ExpiredAt = now
		}
	}
	return v.saveLocked()
}

func (v *Vault) ExpireDue(now time.Time) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.expireDueLocked(now)
}

func (v *Vault) expireDueLocked(now time.Time) (int, error) {
	n := 0
	for i := range v.items {
		it := &v.items[i]
		if it.Status != "" && it.Status != SensitiveStatusActive {
			continue
		}
		exp, ok := parseEntryTime(it.ExpiresAt)
		if !ok || now.Before(exp) {
			continue
		}
		it.Secrets = nil
		it.Status = SensitiveStatusExpired
		it.ExpiredAt = now.Format(time.RFC3339)
		n++
	}
	if n == 0 {
		return 0, nil
	}
	return n, v.saveLocked()
}

// PurgeExpired 先把到期项标为 expired，再删除所有已过期条目（明文本就已清空，仅清列表噪音）。
func (v *Vault) PurgeExpired(now time.Time) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.expireDueLocked(now); err != nil {
		return 0, err
	}
	kept := v.items[:0]
	removed := 0
	for _, it := range v.items {
		st := it.Status
		if st == "" {
			st = SensitiveStatusActive
		}
		if st == SensitiveStatusExpired {
			removed++
			continue
		}
		kept = append(kept, it)
	}
	if removed == 0 {
		return 0, nil
	}
	v.items = kept
	if err := v.saveLocked(); err != nil {
		return 0, err
	}
	return removed, nil
}

func sensitiveStatusRank(status string) int {
	switch status {
	case SensitiveStatusActive, "":
		return 0
	case SensitiveStatusExpired:
		return 1
	case SensitiveStatusDiscarded:
		return 2
	default:
		return 3
	}
}

func (v *Vault) ListMeta() []map[string]any {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, _ = v.expireDueLocked(time.Now())
	type row struct {
		m       map[string]any
		rank    int
		created time.Time
	}
	rows := make([]row, 0, len(v.items))
	for _, it := range v.items {
		status := it.Status
		if status == "" {
			status = SensitiveStatusActive
		}
		created, _ := parseEntryTime(it.CreatedAt)
		rows = append(rows, row{
			rank:    sensitiveStatusRank(status),
			created: created,
			m: map[string]any{
				"id":        it.ID,
				"rule":      it.Rule,
				"kind":      it.Kind,
				"label":     it.Label,
				"server":    it.Server,
				"auditId":   it.AuditID,
				"status":    status,
				"hash":      it.Hash,
				"hasValue":  len(it.Secrets) > 0,
				"createdAt": it.CreatedAt,
				"expiresAt": it.ExpiresAt,
				"expiredAt": it.ExpiredAt,
			},
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].rank != rows[j].rank {
			return rows[i].rank < rows[j].rank
		}
		return rows[i].created.After(rows[j].created)
	})
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.m)
	}
	return out
}

func (v *Vault) FindMeta(id string) (map[string]any, bool) {
	id = strings.TrimSpace(id)
	for _, m := range v.ListMeta() {
		if fmt.Sprint(m["id"]) == id {
			return m, true
		}
	}
	return nil, false
}

func encryptMap(fields map[string]string) (map[string]string, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		if v == "" {
			out[k] = ""
			continue
		}
		enc, err := crypto.EncryptText(v)
		if err != nil {
			return nil, fmt.Errorf("加密字段 %s 失败: %w", k, err)
		}
		out[k] = enc
	}
	return out, nil
}

func decryptMap(fields map[string]string) map[string]string {
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		if v == "" {
			out[k] = ""
			continue
		}
		plain, err := crypto.DecryptText(v)
		if err != nil {
			out[k] = ""
			continue
		}
		out[k] = plain
	}
	return out
}
