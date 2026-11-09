package mcp

import (
	"strings"

	"TNexus/mcp/policy"
)

// SQL DML
const (
	DBPermSelect  = "select"
	DBPermInsert  = "insert"
	DBPermUpdate  = "update"
	DBPermDelete  = "delete"
	DBPermReplace = "replace"
)

// SQL DDL（细分；历史值 "ddl" 在 normalize 时展开为全部 DDL）
const (
	DBPermCreate   = "create"
	DBPermAlter    = "alter"
	DBPermDrop     = "drop"
	DBPermTruncate = "truncate"
	DBPermRename   = "rename"
	DBPermIndex    = "index"
	DBPermGrant    = "grant"
	DBPermAdmin    = "admin" // CALL/SET/USE/事务等
)

// Redis（与 SQL 权限分离）
const (
	DBPermRedisRead   = "redis_read"
	DBPermRedisWrite  = "redis_write"
	DBPermRedisDelete = "redis_delete"
	DBPermRedisAdmin  = "redis_admin"
)

// 兼容旧版笼统 ddl
const DBPermDDLLegacy = "ddl"

var sqlDMLPerms = []string{DBPermSelect, DBPermInsert, DBPermUpdate, DBPermDelete, DBPermReplace}
var sqlDDLPerms = []string{
	DBPermCreate, DBPermAlter, DBPermDrop, DBPermTruncate,
	DBPermRename, DBPermIndex, DBPermGrant, DBPermAdmin,
}
var redisPerms = []string{DBPermRedisRead, DBPermRedisWrite, DBPermRedisDelete, DBPermRedisAdmin}

var allKnownDBPerms map[string]bool

func init() {
	allKnownDBPerms = map[string]bool{}
	for _, p := range sqlDMLPerms {
		allKnownDBPerms[p] = true
	}
	for _, p := range sqlDDLPerms {
		allKnownDBPerms[p] = true
	}
	for _, p := range redisPerms {
		allKnownDBPerms[p] = true
	}
}

func normalizeDBPermissions(in []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !allKnownDBPerms[p] || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, raw := range in {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == DBPermDDLLegacy {
			for _, d := range sqlDDLPerms {
				add(d)
			}
			continue
		}
		add(p)
	}
	return out
}

func hasDBPermission(perms []string, need string) bool {
	need = strings.ToLower(strings.TrimSpace(need))
	if need == "" {
		return true
	}
	perms = normalizeDBPermissions(perms)
	for _, p := range perms {
		if p == need {
			return true
		}
	}
	return false
}

func dbHasWritePermission(perms []string) bool {
	perms = normalizeDBPermissions(perms)
	for _, p := range perms {
		switch p {
		case DBPermSelect, DBPermRedisRead:
			continue
		default:
			return true
		}
	}
	return false
}

func sqlMentionsIndex(sql string) bool {
	s := strings.ToUpper(stripSQLNoise(sql))
	return strings.Contains(s, " INDEX ") || strings.Contains(s, " INDEX\n") ||
		strings.HasSuffix(s, " INDEX") || strings.Contains(s, "INDEX ")
}

// sqlOpPermission 将 SQL 映射为细粒度权限。
func sqlOpPermission(sql string) string {
	kw := sqlLeadingKeyword(sql)
	switch kw {
	case "SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "ANALYZE":
		return DBPermSelect
	case "INSERT", "COPY", "LOAD":
		return DBPermInsert
	case "REPLACE":
		return DBPermReplace
	case "UPDATE":
		return DBPermUpdate
	case "DELETE":
		return DBPermDelete
	case "CREATE":
		if sqlMentionsIndex(sql) {
			return DBPermIndex
		}
		return DBPermCreate
	case "ALTER":
		if sqlMentionsIndex(sql) {
			return DBPermIndex
		}
		return DBPermAlter
	case "DROP":
		if sqlMentionsIndex(sql) {
			return DBPermIndex
		}
		return DBPermDrop
	case "TRUNCATE":
		return DBPermTruncate
	case "RENAME":
		return DBPermRename
	case "GRANT", "REVOKE":
		return DBPermGrant
	case "VACUUM":
		return DBPermAdmin
	case "CALL", "DO", "SET", "USE", "BEGIN", "COMMIT", "ROLLBACK":
		return DBPermAdmin
	default:
		return ""
	}
}

var redisDeleteCmds = map[string]struct{}{
	"DEL": {}, "UNLINK": {}, "HDEL": {}, "LREM": {}, "SREM": {}, "ZREM": {},
	"ZREMRANGEBYRANK": {}, "ZREMRANGEBYSCORE": {}, "ZREMRANGEBYLEX": {},
	"XDEL": {}, "XTRIM": {},
	"EXPIRE": {}, "PEXPIRE": {}, "EXPIREAT": {}, "PEXPIREAT": {},
	"PERSIST": {}, "RENAME": {}, "RENAMENX": {}, "MOVE": {},
}

var redisWriteCmds = map[string]struct{}{
	"SET": {}, "SETEX": {}, "SETNX": {}, "PSETEX": {}, "MSET": {}, "MSETNX": {},
	"APPEND": {}, "INCR": {}, "INCRBY": {}, "INCRBYFLOAT": {}, "DECR": {}, "DECRBY": {},
	"GETSET": {}, "SETRANGE": {},
	"HSET": {}, "HMSET": {}, "HSETNX": {}, "HINCRBY": {}, "HINCRBYFLOAT": {},
	"LPUSH": {}, "RPUSH": {}, "LPUSHX": {}, "RPUSHX": {}, "LSET": {}, "LINSERT": {}, "LTRIM": {},
	"SADD": {}, "SMOVE": {},
	"ZADD": {}, "ZINCRBY": {},
	"XADD": {}, "XGROUP": {}, "XACK": {}, "XCLAIM": {}, "XAUTOCLAIM": {},
	"PFADD": {}, "GEOADD": {},
	"BITOP": {}, "BITFIELD": {}, "SETBIT": {},
}

// redisOpPermission Redis 专用权限。
func redisOpPermission(raw string) string {
	cmd, _ := parseRedisCommand(raw)
	if cmd == "" {
		return ""
	}
	if policy.IsLethalCommand(raw) {
		return DBPermRedisAdmin
	}
	if policy.IsReadonlyCommand(raw) {
		return DBPermRedisRead
	}
	if _, ok := redisDeleteCmds[cmd]; ok {
		return DBPermRedisDelete
	}
	if _, ok := redisWriteCmds[cmd]; ok {
		return DBPermRedisWrite
	}
	// 未归类的可变命令默认按写
	if isMutatingRedis(raw) {
		return DBPermRedisWrite
	}
	return DBPermRedisRead
}

// checkDBOpPermission 校验语句是否在 AI 权限勾选范围内。
func checkDBOpPermission(db Database, tool, preview string) error {
	perms := normalizeDBPermissions(db.AIPermissions)
	eng := normalizeEngine(db.Engine)

	switch tool {
	case "db_ping":
		return nil
	case "db_schemas", "db_tables", "db_describe", "db_slow_queries", "db_index_advice":
		need := DBPermSelect
		denyMsg := "未授予 select 权限，禁止摸库/元数据查询"
		if eng == "redis" {
			need = DBPermRedisRead
			denyMsg = "未授予 redis_read 权限，禁止摸库/元数据查询"
		}
		if !hasDBPermission(perms, need) {
			return wrapErr("[denied]", denyMsg)
		}
		return nil
	case "db_query", "db_explain", "db_exec":
		if strings.TrimSpace(preview) == "" {
			return wrapErr("[denied]", "缺少 SQL/命令内容，无法校验权限")
		}
		var need string
		if eng == "redis" {
			need = redisOpPermission(preview)
		} else {
			need = sqlOpPermission(preview)
		}
		if need == "" {
			return wrapErr("[denied]", "无法识别语句类型，已拒绝（请检查权限勾选与语句）")
		}
		if !hasDBPermission(perms, need) {
			return wrapErr("[denied]", "未授予 "+need+" 权限，已拒绝该操作")
		}
		return nil
	default:
		return nil
	}
}
