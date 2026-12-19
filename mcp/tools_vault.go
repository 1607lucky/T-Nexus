package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (s *Service) handleListInstalledServices(ctx context.Context, a ListInstalledArgs) (any, error) {
	sv := ""
	if a.Server != nil {
		sv = strings.TrimSpace(*a.Server)
	}
	id := ""
	if a.ID != nil {
		id = strings.TrimSpace(*a.ID)
	}
	label := ""
	if a.Label != nil {
		label = strings.ToLower(strings.TrimSpace(*a.Label))
	}
	kind := ""
	if a.Kind != nil {
		kind = strings.TrimSpace(*a.Kind)
	}
	if sv == "" && id == "" && label == "" && kind == "" {
		return nil, wrapErr("[denied]", "请传 server / id / label / kind 之一缩小范围；无 server 时一般传 id 或 label，勿无筛选扫全库")
	}
	items := s.vault.ListMeta(sv)
	tok, hasTok := s.activeToken(ctx)
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		alias := strings.TrimSpace(fmt.Sprint(it["serverAlias"]))
		if hasTok && alias != "" && !tok.SeesServer(alias) {
			continue
		}
		if id != "" && !strings.EqualFold(fmt.Sprint(it["id"]), id) {
			continue
		}
		if label != "" && !strings.Contains(strings.ToLower(fmt.Sprint(it["label"])), label) {
			continue
		}
		if kind != "" && !strings.EqualFold(fmt.Sprint(it["kind"]), kind) {
			continue
		}
		out = append(out, it)
	}
	return map[string]any{"items": out}, nil
}

func (s *Service) handleSaveCredential(_ context.Context, a SaveCredentialArgs) (any, error) {
	server := strings.TrimSpace(a.Server)
	if server != "" {
		if _, err := s.serverByAlias(server); err != nil {
			return nil, err
		}
	}
	vaultID := ""
	if a.VaultID != nil {
		vaultID = strings.TrimSpace(*a.VaultID)
	}
	pub := map[string]string{}
	sec := map[string]string{}
	for k, v := range a.Fields {
		if isSecretField(k, a.SecretFields) {
			sec[k] = v
		} else {
			pub[k] = v
		}
	}
	for k, vid := range a.FieldsFromVault {
		val, ok := s.vault.SecretValue(vid)
		if !ok {
			return nil, wrapErr("[notfound]", "fieldsFromVault 找不到 "+vid)
		}
		sec[k] = val
	}
	updating := vaultID != ""
	if !updating && len(sec) == 0 && len(a.FieldsFromVault) == 0 {
		return nil, wrapErr("[denied]", "至少提供一个敏感字段（fields 标为 secret 或 fieldsFromVault）")
	}
	var existing VaultItem
	if updating {
		var ok bool
		existing, _, ok = s.vault.Find(vaultID)
		if !ok {
			return nil, wrapErr("[notfound]", "未找到凭据 "+vaultID)
		}
	}
	item := VaultItem{
		ID:          vaultID,
		ServerAlias: server,
		Kind:        a.Kind,
		Label:       a.Label,
		Public:      pub,
		Secrets:     sec,
	}
	if item.Kind == "" {
		item.Kind = "credential"
	}
	if item.Label == "" {
		item.Label = item.Kind
	}
	if item.Public == nil {
		item.Public = map[string]string{}
	}
	if a.Notes != nil {
		item.Notes = *a.Notes
	} else if updating {
		item.Notes = existing.Notes
	}
	if updating && len(pub) == 0 && len(existing.Public) > 0 {
		for k, v := range existing.Public {
			item.Public[k] = v
		}
	}
	saved, err := s.vault.Save(item)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": saved.ID, "label": saved.Label, "kind": saved.Kind, "serverAlias": saved.ServerAlias}, nil
}

func isSecretField(k string, listed []string) bool {
	lk := strings.ToLower(strings.TrimSpace(k))
	for _, x := range listed {
		if strings.EqualFold(strings.TrimSpace(x), k) {
			return true
		}
	}
	switch lk {
	case "password", "passwd", "secret", "token", "api_key", "apikey", "access_key", "secret_key", "private_key", "value":
		return true
	default:
		return strings.Contains(lk, "password") || strings.Contains(lk, "secret") || strings.Contains(lk, "token")
	}
}

func (s *Service) handleWriteFromVault(ctx context.Context, a WriteFromVaultArgs) (any, error) {
	if pathBlocked(a.Path) {
		return nil, wrapErr("[blocked]", "敏感路径禁止写入: "+a.Path)
	}
	if _, err := s.serverByAlias(a.Server); err != nil {
		return nil, err
	}
	vid := strings.TrimSpace(a.VaultID)
	if vid == "" {
		return nil, wrapErr("[denied]", "vaultId 不能为空")
	}
	field := ""
	if a.Field != nil {
		field = strings.TrimSpace(*a.Field)
	}
	plain, err := s.vault.RevealField(vid, field)
	if err != nil {
		return nil, err
	}
	content := plain
	if a.Template != nil && strings.TrimSpace(*a.Template) != "" {
		tpl := strings.ReplaceAll(*a.Template, "{{value}}", plain)
		resolved, _, err := s.SubstituteVaultPlaceholders(tpl)
		if err != nil {
			return nil, err
		}
		content = resolved
	} else {
		appendNL := true
		if a.AppendNL != nil {
			appendNL = *a.AppendNL
		}
		if appendNL && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
	}
	if int64(len(content)) > 16*1024*1024 {
		return nil, wrapErr("[denied]", "单次写入超过 16 MiB")
	}
	c := content
	_, err = s.handleSftpWrite(ctx, SftpWriteArgs{
		Server:  a.Server,
		Path:    a.Path,
		Content: &c,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":      true,
		"path":    a.Path,
		"server":  a.Server,
		"vaultId": vid,
		"bytes":   len(content),
	}, nil
}

// SaveInstalledOpts UI：手动登记或更新服务凭据
type SaveInstalledOpts struct {
	ID        string            `json:"id,omitempty"` // 有值则更新已有条目
	Server    string            `json:"server"`
	Kind      string            `json:"kind"`
	Label     string            `json:"label"`
	Field     string            `json:"field"`
	Value     string            `json:"value"` // 更新时可留空，表示保留原密文
	Notes     string            `json:"notes,omitempty"`
	ExpiresAt string            `json:"expiresAt,omitempty"` // 可选到期日 YYYY-MM-DD
	Public    map[string]string `json:"public,omitempty"`
}

func (s *Service) SaveInstalledManual(opts SaveInstalledOpts) (map[string]any, error) {
	if s.vault == nil {
		return nil, fmt.Errorf("凭据库未初始化")
	}
	id := strings.TrimSpace(opts.ID)
	server := strings.TrimSpace(opts.Server)
	if server != "" {
		if _, err := s.serverByAlias(server); err != nil {
			return nil, err
		}
	}
	kind := strings.TrimSpace(opts.Kind)
	if kind == "" {
		kind = "credential"
	}
	label := strings.TrimSpace(opts.Label)
	if label == "" {
		label = kind
	}
	field := strings.TrimSpace(opts.Field)
	if field == "" {
		if strings.Contains(strings.ToLower(kind), "token") {
			field = "token"
		} else {
			field = "password"
		}
	}
	value := strings.TrimSpace(opts.Value)
	pub := map[string]string{}
	for k, v := range opts.Public {
		pub[k] = v
	}
	item := VaultItem{
		ID:          id,
		ServerAlias: server,
		Kind:        kind,
		Label:       label,
		Notes:       opts.Notes,
		ExpiresAt:   strings.TrimSpace(opts.ExpiresAt),
		Public:      pub,
	}
	if id != "" {
		existing, _, ok := s.vault.Find(id)
		if !ok {
			return nil, wrapErr("[notfound]", "未找到凭据 "+id)
		}
		if item.Public == nil {
			item.Public = map[string]string{}
		}
		// 未传 public 时保留原公开字段
		if len(opts.Public) == 0 && len(existing.Public) > 0 {
			for k, v := range existing.Public {
				item.Public[k] = v
			}
		}
		item.InstallPath = existing.InstallPath
		item.CreatedAt = existing.CreatedAt
		if value != "" {
			item.Secrets = map[string]string{field: opts.Value}
		}
	} else {
		if value == "" {
			return nil, fmt.Errorf("敏感值不能为空")
		}
		item.Secrets = map[string]string{field: opts.Value}
	}
	saved, err := s.vault.Save(item)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":          saved.ID,
		"label":       saved.Label,
		"kind":        saved.Kind,
		"serverAlias": saved.ServerAlias,
	}, nil
}

func (s *Service) ListInstalledPublic(server string) []map[string]any {
	if s.vault == nil {
		return []map[string]any{}
	}
	s.CheckVaultExpiries()
	return s.vault.ListMeta(server)
}

func (s *Service) DeleteInstalled(id string) error {
	if s.vault == nil {
		return nil
	}
	return s.vault.Delete(id)
}

func (s *Service) handleInstallWithSecret(ctx context.Context, a InstallWithSecretArgs) (any, error) {
	if hit, why := commandBlocked(a.InstallScript); hit {
		return nil, wrapErr("[blocked]", why)
	}
	if _, err := s.serverByAlias(a.Server); err != nil {
		return nil, err
	}
	values := map[string]string{}
	for k, v := range a.Public {
		values[k] = v
	}
	secretsPlain := map[string]string{}
	for k, spec := range a.Secrets {
		val, err := generateSecret(spec)
		if err != nil {
			return nil, err
		}
		secretsPlain[k] = val
		values[k] = val
	}
	script := replacePlaceholders(a.InstallScript, values)
	to := clampTimeout(a.TimeoutSecs, 600, 1, 1800)
	res, err := s.execSSH(ctx, a.Server, script, to)
	if err != nil {
		return nil, err
	}
	if a.VerifyScript != nil && strings.TrimSpace(*a.VerifyScript) != "" {
		vs := replacePlaceholders(*a.VerifyScript, values)
		vr, err := s.execSSH(ctx, a.Server, vs, to)
		if err != nil {
			return nil, err
		}
		if vr.ExitCode != 0 {
			return nil, fmt.Errorf("verifyScript 失败 exit=%d stderr=%s", vr.ExitCode, clip(vr.Stderr, 400))
		}
	}
	secSave := map[string]string{}
	pubSave := map[string]string{}
	for _, f := range a.SaveFields {
		if v, ok := secretsPlain[f]; ok {
			secSave[f] = v
			continue
		}
		if v, ok := values[f]; ok {
			if isSecretField(f, nil) {
				secSave[f] = v
			} else {
				pubSave[f] = v
			}
		}
	}
	item := VaultItem{
		ServerAlias: a.Server,
		Kind:        a.Kind,
		Label:       a.Label,
		Public:      pubSave,
		Secrets:     secSave,
	}
	if a.Notes != nil {
		item.Notes = *a.Notes
	}
	if a.InstallPath != nil {
		item.InstallPath = *a.InstallPath
	}
	saved, err := s.vault.Save(item)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"vault_id": saved.ID,
		"label":    saved.Label,
		"kind":     saved.Kind,
		"public":   pubSave,
		"stdout":   clip(res.Stdout, 500),
		"exitCode": res.ExitCode,
	}, nil
}

func replacePlaceholders(script string, values map[string]string) string {
	out := script
	for k, v := range values {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

func generateSecret(spec SecretSpec) (string, error) {
	switch spec.Kind {
	case "random_hex":
		n := spec.Length
		if n <= 0 {
			n = 16
		}
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		hexStr := hex.EncodeToString(b)
		if len(hexStr) > n {
			return hexStr[:n], nil
		}
		return hexStr, nil
	case "uuid":
		return uuid.NewString(), nil
	case "random_port":
		min, max := spec.Min, spec.Max
		if min <= 0 {
			min = 20000
		}
		if max <= min {
			max = 40000
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d", min+int(n.Int64())), nil
	default: // random_string
		n := spec.Length
		if n <= 0 {
			n = 24
		}
		chars := "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
		if spec.Alphabet == "strong" {
			chars = chars + "!@#$%^&*()-_=+"
		}
		b := make([]byte, n)
		for i := 0; i < n; i++ {
			idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
			if err != nil {
				return "", err
			}
			b[i] = chars[idx.Int64()]
		}
		return string(b), nil
	}
}

func (s *Service) ListSensitiveMeta() []map[string]any {
	if s.sensitive == nil {
		return []map[string]any{}
	}
	return s.sensitive.ListMeta()
}

func (s *Service) ExpireSensitiveVault() (int, error) {
	if s.sensitive == nil {
		return 0, nil
	}
	return s.sensitive.ExpireDue(time.Now())
}

// PurgeSensitiveVault 清理列表中的过期捕获（先到期标记，再删除 expired 行）
func (s *Service) PurgeSensitiveVault() (int, error) {
	if s.sensitive == nil {
		return 0, nil
	}
	return s.sensitive.PurgeExpired(time.Now())
}

func (s *Service) RevealSensitive(id string) (string, error) {
	if s.sensitive == nil {
		return "", fmt.Errorf("敏感库未初始化")
	}
	return s.sensitive.Reveal(id)
}

func (s *Service) DiscardSensitive(id string) error {
	if s.sensitive == nil {
		return fmt.Errorf("敏感库未初始化")
	}
	return s.sensitive.Discard(id)
}

// PromoteSensitiveOpts 敏感库转服务凭据
type PromoteSensitiveOpts struct {
	ID     string `json:"id"`
	Server string `json:"server"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Field  string `json:"field"`
}

func (s *Service) PromoteSensitive(opts PromoteSensitiveOpts) (map[string]any, error) {
	if s.sensitive == nil || s.vault == nil {
		return nil, fmt.Errorf("敏感库/凭据库未初始化")
	}
	id := strings.TrimSpace(opts.ID)
	plain, err := s.sensitive.Reveal(id)
	if err != nil {
		return nil, err
	}
	meta, _ := s.sensitive.FindMeta(id)
	server := strings.TrimSpace(opts.Server)
	if server == "" && meta != nil {
		server = strings.TrimSpace(fmt.Sprint(meta["server"]))
	}
	if server != "" {
		if _, err := s.serverByAlias(server); err != nil {
			return nil, err
		}
	}
	kind := strings.TrimSpace(opts.Kind)
	if kind == "" && meta != nil {
		kind = strings.TrimSpace(fmt.Sprint(meta["kind"]))
	}
	if kind == "" {
		kind = "credential"
	}
	label := strings.TrimSpace(opts.Label)
	if label == "" && meta != nil {
		label = strings.TrimSpace(fmt.Sprint(meta["label"]))
	}
	if label == "" {
		label = kind
	}
	field := strings.TrimSpace(opts.Field)
	if field == "" {
		field = "password"
	}
	saved, err := s.vault.Save(VaultItem{
		ServerAlias: server,
		Kind:        kind,
		Label:       label,
		Secrets:     map[string]string{field: plain},
		Public:      map[string]string{},
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":          saved.ID,
		"label":       saved.Label,
		"kind":        saved.Kind,
		"serverAlias": saved.ServerAlias,
		"from":        id,
	}, nil
}
