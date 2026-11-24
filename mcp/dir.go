package mcp

import (
	"os"

	mcpaudit "TNexus/mcp/audit"
	"TNexus/mcp/database"
	"TNexus/mcp/knowledge"
	"TNexus/mcp/notify"
	"TNexus/mcp/ratelimit"
	"TNexus/mcp/sensitive"
	"TNexus/mcp/servers"
	"TNexus/mcp/settings"
	"TNexus/mcp/storekit"
	"TNexus/mcp/token"
	"TNexus/mcp/vault"
)

const (
	dirName            = storekit.DirName
	settingsFile       = settings.File
	tokensFile         = token.File
	auditFile          = mcpaudit.File
	runtimeFile        = "runtime.json"
	serversFile        = servers.File
	vaultFile          = vault.File
	sensitiveVaultFile = sensitive.VaultFile
	falsePositivesFile = sensitive.FalsePositivesFile
	databasesFile      = database.File
	s3File             = storekit.S3File
	userSkillsDir      = knowledge.UserSkillsDir
	notificationsFile  = notify.File
	usageFile          = ratelimit.File
)

func homeDir() (string, error)      { return storekit.HomeDir() }
func join(elem ...string) string    { return storekit.Join(elem...) }
func mustHome() string              { return storekit.MustHome() }
func mustSubdir(name string) string { return storekit.MustSubdir(name) }
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	return storekit.WriteFileAtomic(path, b, perm)
}
