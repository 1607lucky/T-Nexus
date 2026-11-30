package policy

import (
	"regexp"
	"strings"
)

var redisReadonlyCmds = map[string]struct{}{
	"PING": {}, "ECHO": {}, "INFO": {}, "TIME": {}, "DBSIZE": {},
	"GET": {}, "MGET": {}, "EXISTS": {}, "TYPE": {}, "TTL": {}, "PTTL": {},
	"STRLEN": {}, "GETRANGE": {}, "KEYS": {}, "SCAN": {}, "RANDOMKEY": {},
	"HGET": {}, "HMGET": {}, "HGETALL": {}, "HKEYS": {}, "HVALS": {}, "HLEN": {}, "HEXISTS": {},
	"LRANGE": {}, "LLEN": {}, "LINDEX": {},
	"SMEMBERS": {}, "SCARD": {}, "SISMEMBER": {}, "SRANDMEMBER": {},
	"ZRANGE": {}, "ZREVRANGE": {}, "ZCARD": {}, "ZSCORE": {}, "ZRANK": {},
	"XINFO": {}, "XLEN": {}, "XRANGE": {}, "XREVRANGE": {},
	"OBJECT": {}, "MEMORY": {},
}

var redisLethalCmds = map[string]struct{}{
	"FLUSHALL": {}, "FLUSHDB": {}, "SHUTDOWN": {}, "DEBUG": {},
	"CONFIG": {}, "SLAVEOF": {}, "REPLICAOF": {}, "CLUSTER": {},
	"SCRIPT": {}, "MODULE": {}, "ACL": {},
}

// ParseRedisCommand 取出命令与参数；只处理简单空白与引号，够策略判定用
func ParseRedisCommand(raw string) (cmd string, args []string) {
	raw = strings.TrimSpace(StripSQLNoise(raw))
	if raw == "" {
		return "", nil
	}
	parts := splitRedisArgs(raw)
	if len(parts) == 0 {
		return "", nil
	}
	cmd = strings.ToUpper(parts[0])
	if len(parts) > 1 {
		args = parts[1:]
	}
	return cmd, args
}

func splitRedisArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if c == quote {
				inQuote = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = true
			quote = c
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// IsReadonlyRedis 是否在只读命令白名单内
func IsReadonlyRedis(raw string) bool {
	cmd, _ := ParseRedisCommand(raw)
	if cmd == "" {
		return false
	}
	_, ok := redisReadonlyCmds[cmd]
	return ok
}

// IsMutatingRedis 非只读即视为写操作（未知命令按危险处理）
func IsMutatingRedis(raw string) bool {
	cmd, _ := ParseRedisCommand(raw)
	if cmd == "" {
		return false
	}
	if _, lethal := redisLethalCmds[cmd]; lethal {
		return true
	}
	if _, ro := redisReadonlyCmds[cmd]; ro {
		return false
	}
	return true
}

// LethalRedisBlocked Redis 致命命令（不可审批绕过）
func LethalRedisBlocked(raw string) (bool, string) {
	cmd, _ := ParseRedisCommand(raw)
	if cmd == "" {
		return false, ""
	}
	if _, ok := redisLethalCmds[cmd]; ok {
		return true, "命中 Redis 致命黑名单: " + cmd
	}
	return false, ""
}

var reRedisBroadKey = regexp.MustCompile(`^\*+$`)

// IsLethalCommand Redis 命令名是否在致命名单内（已按空白/引号解析）
func IsLethalCommand(raw string) bool {
	cmd, _ := ParseRedisCommand(raw)
	if cmd == "" {
		cmd = strings.ToUpper(strings.TrimSpace(raw))
	}
	_, ok := redisLethalCmds[cmd]
	return ok
}

// IsReadonlyCommand Redis 命令名是否只读
func IsReadonlyCommand(raw string) bool {
	cmd, _ := ParseRedisCommand(raw)
	if cmd == "" {
		cmd = strings.ToUpper(strings.TrimSpace(raw))
	}
	_, ok := redisReadonlyCmds[cmd]
	return ok
}

// KeysTooBroad KEYS * 这类全库扫描强制审批
func KeysTooBroad(raw string) bool {
	cmd, args := ParseRedisCommand(raw)
	if cmd != "KEYS" || len(args) == 0 {
		return false
	}
	pat := args[0]
	return pat == "*" || pat == "" || reRedisBroadKey.MatchString(pat)
}
