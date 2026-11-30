package mcp

import (
	"TNexus/crypto"
	"TNexus/mcp/backup"
)

// 备份只打包已加密落盘的配置文件，绝不解密、不导出明文密码。
var backupIncludeFiles = []string{
	settingsFile,
	tokensFile,
	serversFile,
	databasesFile,
	s3File,
	pipelinesEncFile,
	pipelinesFile,
	pipelineGuardsEncFile,
	pipelineGuardsFile,
	pipelineRunsEncFile,
	vaultFile,
	sensitiveVaultFile,
	falsePositivesFile,
	"redaction.yaml",
	notificationsFile,
	webConsoleFile,
	webUsersFile,
	webPushFile,
	builtinAIFile,
	builtinAISessionsFile,
	builtinAISessionsLegacy,
}

var backupAllowedNames = map[string]bool{
	settingsFile:                     true,
	tokensFile:                       true,
	serversFile:                      true,
	databasesFile:                    true,
	s3File:                           true,
	pipelinesEncFile:                 true,
	pipelinesFile:                    true,
	pipelineGuardsEncFile:            true,
	pipelineGuardsFile:               true,
	pipelineRunsEncFile:              true,
	vaultFile:                        true,
	sensitiveVaultFile:               true,
	falsePositivesFile:               true,
	"redaction.yaml":                 true,
	notificationsFile:                true,
	webConsoleFile:                   true,
	webUsersFile:                     true,
	webPushFile:                      true,
	builtinAIFile:                    true,
	builtinAISessionsFile:            true,
	builtinAISessionsLegacy:          true,
	auditFile:                        true,
	"known_hosts.json":               true,
	"MANIFEST.txt":                   true,
	crypto.BackupVaultMetaName:       true,
	crypto.BackupVaultWrappedDEKName: true,
	crypto.BackupVaultDEKName:        true,
}

type ImportBackupResult = backup.Result

func (s *Service) backupSpec() backup.Spec {
	return backup.Spec{
		Include:   append([]string(nil), backupIncludeFiles...),
		Allowed:   backupAllowedNames,
		SkillsDir: userSkillsDir,
		AuditFile: auditFile,
	}
}

// ExportConfigBackup 将 mcp 配置目录中的加密 YAML 打成 zip（不含明文密码）。
func (s *Service) ExportConfigBackup(destPath string, includeAudit bool) (string, error) {
	return backup.Export(destPath, includeAudit, s.backupSpec())
}

// ImportConfigBackup 从加密配置 zip 恢复；先把当前 mcp 目录备份为 .pre-import-<ts>，再覆盖允许的文件。
func (s *Service) ImportConfigBackup(zipPath string) (ImportBackupResult, error) {
	return backup.Import(zipPath, s.backupSpec(), s)
}

// SanitizeBackupLabel 规范化备份标识
func SanitizeBackupLabel(raw string) (string, error) { return backup.SanitizeLabel(raw) }

// ManualBackupFilename 手动导出默认文件名
func ManualBackupFilename(label string) string { return backup.ManualFilename(label) }

// AutoBackupFilename 自动备份文件名
func AutoBackupFilename(label string) string { return backup.AutoFilename(label) }
