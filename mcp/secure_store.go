package mcp

import "TNexus/mcp/storekit"

func ensureSecureDEK() error { return storekit.EnsureDEK() }

func readSecureFile(encName, legacyName string) ([]byte, error) {
	return storekit.ReadSecureFile(encName, legacyName)
}

func writeSecureFile(encName, legacyName string, plain []byte) error {
	return storekit.WriteSecureFile(encName, legacyName, plain)
}

func migrateSecureFileIfNeeded(encName, legacyName string) {
	storekit.MigrateSecureFileIfNeeded(encName, legacyName)
}
