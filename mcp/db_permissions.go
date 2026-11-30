package mcp

import "TNexus/mcp/database"

const (
	DBPermSelect  = database.DBPermSelect
	DBPermInsert  = database.DBPermInsert
	DBPermUpdate  = database.DBPermUpdate
	DBPermDelete  = database.DBPermDelete
	DBPermReplace = database.DBPermReplace

	DBPermCreate   = database.DBPermCreate
	DBPermAlter    = database.DBPermAlter
	DBPermDrop     = database.DBPermDrop
	DBPermTruncate = database.DBPermTruncate
	DBPermRename   = database.DBPermRename
	DBPermIndex    = database.DBPermIndex
	DBPermGrant    = database.DBPermGrant
	DBPermAdmin    = database.DBPermAdmin

	DBPermRedisRead   = database.DBPermRedisRead
	DBPermRedisWrite  = database.DBPermRedisWrite
	DBPermRedisDelete = database.DBPermRedisDelete
	DBPermRedisAdmin  = database.DBPermRedisAdmin

	DBPermDDLLegacy = database.DBPermDDLLegacy
)

func normalizeDBPermissions(in []string) []string { return database.NormalizePermissions(in) }
func hasDBPermission(perms []string, need string) bool {
	return database.HasPermission(perms, need)
}
func dbHasWritePermission(perms []string) bool { return database.HasWritePermission(perms) }
func sqlOpPermission(sql string) string        { return database.SQLOpPermission(sql) }
func redisOpPermission(raw string) string      { return database.RedisOpPermission(raw) }
func checkDBOpPermission(db Database, tool, preview string) error {
	return database.CheckOpPermission(db, tool, preview)
}
