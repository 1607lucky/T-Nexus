package mcp

import (
	"fmt"
	"time"

	"TNexus/mcp/vault"
)

type (
	VaultItem = vault.Item
	Vault     = vault.Vault
)

func loadVault() *Vault { return vault.Load() }

func encryptMap(fields map[string]string) (map[string]string, error) {
	return vault.EncryptMap(fields)
}

func decryptMap(fields map[string]string) map[string]string {
	return vault.DecryptMap(fields)
}

func isRedactionCapture(it VaultItem) bool {
	return vault.IsRedactionCapture(it)
}

// CheckVaultExpiries 扫描 14 天内到期或已过期的凭据，按条目节流推送通知中心。
func (s *Service) CheckVaultExpiries() {
	if s == nil || s.vault == nil {
		return
	}
	now := time.Now()
	today := now.Format("2006-01-02")
	for _, it := range s.vault.ExpiringItems(now, 14) {
		title := fmt.Sprintf("凭据即将到期：%s", it.Label)
		body := fmt.Sprintf("凭据 %s（%s）将于 %s 到期，请及时轮换。", it.Label, it.ID, it.ExpiresAt)
		if it.ExpiresAt < today {
			title = fmt.Sprintf("凭据已过期：%s", it.Label)
			body = fmt.Sprintf("凭据 %s（%s）已于 %s 过期，请尽快更新。", it.Label, it.ID, it.ExpiresAt)
		}
		s.notify("warn", "vault_expiry", title, body, it.ID, 24*time.Hour, "vault:expiry:"+it.ID+":"+it.ExpiresAt)
	}
}
