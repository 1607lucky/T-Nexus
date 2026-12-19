package vault

import (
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

const File = "vault.yaml"

// Item 服务凭据（敏感字段加密落盘）
type Item struct {
	ID          string            `yaml:"id" json:"id"`
	ServerAlias string            `yaml:"serverAlias" json:"serverAlias"`
	Kind        string            `yaml:"kind" json:"kind"`
	Label       string            `yaml:"label" json:"label"`
	InstallPath string            `yaml:"installPath,omitempty" json:"installPath,omitempty"`
	Notes       string            `yaml:"notes,omitempty" json:"notes,omitempty"`
	ExpiresAt   string            `yaml:"expiresAt,omitempty" json:"expiresAt,omitempty"`
	Public      map[string]string `yaml:"public,omitempty" json:"public,omitempty"`
	Secrets     map[string]string `yaml:"secrets,omitempty" json:"-"`
	CreatedAt   time.Time         `yaml:"createdAt" json:"createdAt"`
}

type vaultDoc struct {
	Items []Item `yaml:"items"`
}

// Vault 服务凭据库
type Vault struct {
	mu    sync.Mutex
	items []Item
}

func Load() *Vault {
	v := &Vault{}
	root, err := storekit.HomeDir()
	if err != nil {
		return v
	}
	b, err := os.ReadFile(storekit.Join(root, File))
	if err != nil {
		return v
	}
	var f vaultDoc
	if yaml.Unmarshal(b, &f) == nil {
		v.items = f.Items
	}
	return v
}

func (v *Vault) save() error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(vaultDoc{Items: v.items})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, File), b, 0600)
}

func (v *Vault) ListMeta(server string) []map[string]any {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []map[string]any
	for _, it := range v.items {
		if IsRedactionCapture(it) {
			continue
		}
		if server != "" && it.ServerAlias != "" && !strings.EqualFold(it.ServerAlias, server) {
			continue
		}
		secretFields := make([]string, 0, len(it.Secrets))
		for k := range it.Secrets {
			secretFields = append(secretFields, k)
		}
		sort.Strings(secretFields)
		pub := map[string]string{}
		for k, val := range it.Public {
			if strings.HasPrefix(k, "__") {
				continue
			}
			pub[k] = val
		}
		created := ""
		if !it.CreatedAt.IsZero() {
			created = it.CreatedAt.Format("2006-01-02 15:04:05")
		}
		out = append(out, map[string]any{
			"id":           it.ID,
			"serverAlias":  it.ServerAlias,
			"kind":         it.Kind,
			"label":        it.Label,
			"installPath":  it.InstallPath,
			"notes":        it.Notes,
			"expiresAt":    it.ExpiresAt,
			"createdAt":    created,
			"public":       pub,
			"secretFields": secretFields,
		})
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out
}

func (v *Vault) Save(item Item) (Item, error) {
	if item.ID == "" {
		item.ID = "vs_" + uuid.NewString()[:8]
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now()
	}
	if len(item.Secrets) > 0 {
		enc, err := EncryptMap(item.Secrets)
		if err != nil {
			return item, err
		}
		item.Secrets = enc
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	replaced := false
	for i, it := range v.items {
		if it.ID != item.ID {
			continue
		}
		// 更新：保留创建时间与安装路径；密文按字段合并（空 Secrets=全保留，部分字段覆盖）
		item.CreatedAt = it.CreatedAt
		if strings.TrimSpace(item.InstallPath) == "" {
			item.InstallPath = it.InstallPath
		}
		if len(item.Secrets) == 0 {
			item.Secrets = it.Secrets
		} else if len(it.Secrets) > 0 {
			merged := make(map[string]string, len(it.Secrets)+len(item.Secrets))
			for k, val := range it.Secrets {
				merged[k] = val
			}
			for k, val := range item.Secrets {
				merged[k] = val
			}
			item.Secrets = merged
		}
		v.items[i] = item
		replaced = true
		break
	}
	if !replaced {
		v.items = append(v.items, item)
	}
	return item, v.save()
}

func (v *Vault) Delete(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	next := make([]Item, 0, len(v.items))
	found := false
	for _, it := range v.items {
		if it.ID == id {
			found = true
			continue
		}
		next = append(next, it)
	}
	if !found {
		return storekit.WrapErr("[notfound]", "未找到凭据 "+id)
	}
	v.items = next
	return v.save()
}

// WipeAllSecrets 清空全部密文字段，保留条目元数据（忘记主密码重置用）
func (v *Vault) WipeAllSecrets() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i := range v.items {
		v.items[i].Secrets = nil
	}
	return v.save()
}

func (v *Vault) Find(idOrLabel string) (Item, map[string]string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	key := strings.TrimSpace(idOrLabel)
	for _, it := range v.items {
		if it.ID == key || strings.EqualFold(it.Label, key) {
			return it, DecryptMap(it.Secrets), true
		}
	}
	return Item{}, nil, false
}

func (v *Vault) SecretValue(id string) (string, bool) {
	_, sec, ok := v.Find(id)
	if !ok {
		return "", false
	}
	if val, has := sec["value"]; has && val != "" {
		return val, true
	}
	for _, val := range sec {
		if val != "" {
			return val, true
		}
	}
	return "", false
}

// RevealField 解密指定敏感字段；field 空则取 value/token/password/首个非空
func (v *Vault) RevealField(id, field string) (string, error) {
	_, sec, ok := v.Find(id)
	if !ok {
		return "", storekit.WrapErr("[notfound]", "未找到凭据 "+id)
	}
	field = strings.TrimSpace(field)
	if field != "" {
		val, has := sec[field]
		if !has || val == "" {
			return "", storekit.WrapErr("[notfound]", "字段 "+field+" 不存在或为空")
		}
		return val, nil
	}
	for _, k := range []string{"value", "token", "password"} {
		if val := sec[k]; val != "" {
			return val, nil
		}
	}
	for _, val := range sec {
		if val != "" {
			return val, nil
		}
	}
	return "", storekit.WrapErr("[notfound]", "凭据无明文")
}

func EncryptMap(fields map[string]string) (map[string]string, error) {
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

func DecryptMap(fields map[string]string) map[string]string {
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

func IsRedactionCapture(it Item) bool {
	if strings.HasPrefix(it.ID, "sv_") {
		return true
	}
	if it.Public != nil && strings.TrimSpace(it.Public["rule"]) != "" {
		return true
	}
	return false
}

// RenameServerAlias 凭据条目跟随服务器别名变更
func (v *Vault) RenameServerAlias(oldAlias, newAlias string) error {
	oldAlias = strings.TrimSpace(oldAlias)
	newAlias = strings.TrimSpace(newAlias)
	if oldAlias == "" || newAlias == "" || oldAlias == newAlias {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	changed := false
	for i := range v.items {
		if v.items[i].ServerAlias == oldAlias {
			v.items[i].ServerAlias = newAlias
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return v.save()
}

// ExpiringItems 返回已过期或将在 withinDays 天内到期的凭据条目。
func (v *Vault) ExpiringItems(now time.Time, withinDays int) []Item {
	if withinDays < 0 {
		withinDays = 0
	}
	cutoff := now.AddDate(0, 0, withinDays)
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []Item
	for _, it := range v.items {
		if IsRedactionCapture(it) {
			continue
		}
		raw := strings.TrimSpace(it.ExpiresAt)
		if raw == "" {
			continue
		}
		exp, err := time.Parse("2006-01-02", raw)
		if err != nil {
			continue
		}
		if !exp.After(cutoff) {
			out = append(out, it)
		}
	}
	return out
}
