package database

import (
	"strings"

	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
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

// NormalizePermissions 归一化 AI 权限勾选（展开历史 ddl）
func NormalizePermissions(in []string) []string {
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

// HasPermission 是否具备某项权限
func HasPermission(perms []string, need string) bool {
	need = strings.ToLower(strings.TrimSpace(need))
	if need == "" {
		return true
	}
	perms = NormalizePermissions(perms)
	for _, p := range perms {
		if p == need {
			return true
		}
	}
	return false
}

// HasWritePermission 是否具备任一写权限（非只读）
func HasWritePermission(perms []string) bool {
	perms = NormalizePermissions(perms)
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
	s := strings.ToUpper(policy.StripSQLNoise(sql))
	return strings.Contains(s, " INDEX ") || strings.Contains(s, " INDEX\n") ||
		strings.HasSuffix(s, " INDEX") || strings.Contains(s, "INDEX ")
}

// SQLOpPermission 将 SQL 映射为细粒度权限。
func SQLOpPermission(sql string) string {
	kw := policy.SQLLeadingKeyword(sql)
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

// RedisOpPermission Redis 专用权限。
func RedisOpPermission(raw string) string {
	cmd, _ := policy.ParseRedisCommand(raw)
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
	if policy.IsMutatingRedis(raw) {
		return DBPermRedisWrite
	}
	return DBPermRedisRead
}

// CheckOpPermission 校验语句是否在 AI 权限勾选范围内。
func CheckOpPermission(db Record, tool, preview string) error {
	perms := NormalizePermissions(db.AIPermissions)
	eng := NormalizeEngine(db.Engine)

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
		if !HasPermission(perms, need) {
			return storekit.WrapErr("[denied]", denyMsg)
		}
		return nil
	case "db_query", "db_explain", "db_exec":
		if strings.TrimSpace(preview) == "" {
			return storekit.WrapErr("[denied]", "缺少 SQL/命令内容，无法校验权限")
		}
		var need string
		if eng == "redis" {
			need = RedisOpPermission(preview)
		} else {
			need = SQLOpPermission(preview)
		}
		if need == "" {
			return storekit.WrapErr("[denied]", "无法识别语句类型，已拒绝（请检查权限勾选与语句）")
		}
		if !HasPermission(perms, need) {
			return storekit.WrapErr("[denied]", "未授予 "+need+" 权限，已拒绝该操作")
		}
		return nil
	default:
		return nil
	}
}
