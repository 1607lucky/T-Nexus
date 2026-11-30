package mcp

import "TNexus/mcp/vault"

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
