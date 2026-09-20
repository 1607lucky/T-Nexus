package mcp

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

func parseRedisCommand(raw string) (cmd string, args []string) {
	raw = strings.TrimSpace(stripSQLNoise(raw))
	if raw == "" {
		return "", nil
	}
	// 简单按空白拆分（不处理复杂引号转义；够用）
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

func isReadonlyRedis(raw string) bool {
	cmd, _ := parseRedisCommand(raw)
	if cmd == "" {
		return false
	}
	_, ok := redisReadonlyCmds[cmd]
	return ok
}

func isMutatingRedis(raw string) bool {
	cmd, _ := parseRedisCommand(raw)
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

func lethalRedisBlocked(raw string) (bool, string) {
	cmd, _ := parseRedisCommand(raw)
	if cmd == "" {
		return false, ""
	}
	if _, ok := redisLethalCmds[cmd]; ok {
		return true, "命中 Redis 致命黑名单: " + cmd
	}
	return false, ""
}

// keysPatternTooBroad KEYS * 强制审批
func redisKeysTooBroad(raw string) bool {
	cmd, args := parseRedisCommand(raw)
	if cmd != "KEYS" || len(args) == 0 {
		return false
	}
	pat := args[0]
	return pat == "*" || pat == "" || regexp.MustCompile(`^\*+$`).MatchString(pat)
}
