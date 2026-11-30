package database

import (
	"strings"

	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
)

// HardBlock 硬拦截结论（与 gate.Verdict 同形，避免 gate↔database 互引）
type HardBlock struct {
	Done   bool
	Reason string
	Err    error
}

// EvaluateHardBlocks 数据库工具的永久黑名单与能力边界。
func EvaluateHardBlocks(rec Record, engine, tool, preview, kind string, readOnlyDB bool) HardBlock {
	deny := func(why string) HardBlock {
		return HardBlock{Done: true, Reason: why, Err: storekit.WrapErr("[denied]", why)}
	}
	block := func(why string) HardBlock {
		return HardBlock{Done: true, Reason: why, Err: storekit.WrapErr("[blocked]", why)}
	}
	if engine == "redis" {
		if hit, why := policy.LethalRedisBlocked(preview); hit {
			return block(why)
		}
	} else {
		if hit, why := policy.LethalSQLBlocked(preview); hit {
			return block(why)
		}
		if err := policy.RejectMultiStatement(preview); err != nil && (tool == "db_query" || tool == "db_explain" || tool == "db_exec") {
			return HardBlock{Done: true, Reason: err.Error(), Err: err}
		}
	}
	if readOnlyDB && kind == policy.KindMutating {
		return deny("该数据库未授予写权限，禁止 db_exec")
	}
	if err := CheckOpPermission(rec, tool, preview); err != nil {
		return HardBlock{Done: true, Reason: err.Error(), Err: err}
	}
	if (tool == "db_query" || tool == "db_explain") && preview != "" {
		if engine == "redis" {
			if !policy.IsReadonlyRedis(preview) {
				return deny("db_query/db_explain 仅允许 Redis 只读命令，写操作请用 db_exec")
			}
		} else if !policy.IsReadonlySQL(preview) {
			return deny("db_query/db_explain 仅允许只读 SQL，写操作请用 db_exec")
		}
	}
	if tool == "db_exec" && preview != "" {
		if engine == "redis" {
			if policy.IsReadonlyRedis(preview) && !policy.IsMutatingRedis(preview) {
				return deny("只读 Redis 命令请使用 db_query")
			}
		} else if policy.IsReadonlySQL(preview) && !policy.IsMutatingSQL(preview) {
			return deny("只读 SQL 请使用 db_query / db_explain")
		}
	}
	return HardBlock{}
}

// IsBlocked 是否为永久拦截类结论
func IsBlocked(h HardBlock) bool {
	return h.Done && h.Err != nil && strings.Contains(h.Err.Error(), "[blocked]")
}
