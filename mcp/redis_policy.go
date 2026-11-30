package mcp

import "TNexus/mcp/policy"

// Redis 判定的实现见 mcp/policy/redis.go；这里保留包内沿用的名字做转发。

func parseRedisCommand(raw string) (cmd string, args []string) {
	return policy.ParseRedisCommand(raw)
}

func isReadonlyRedis(raw string) bool { return policy.IsReadonlyRedis(raw) }

func isMutatingRedis(raw string) bool { return policy.IsMutatingRedis(raw) }

func lethalRedisBlocked(raw string) (bool, string) { return policy.LethalRedisBlocked(raw) }

func redisKeysTooBroad(raw string) bool { return policy.KeysTooBroad(raw) }
