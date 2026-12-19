package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"TNexus/mcp/database"
	"TNexus/mcp/policy"
)

// runDBTask 在流水线内执行数据库任务（MySQL / PostgreSQL / SQLite / Redis）。
// 同样经过致命黑名单拦截；查询类返回精简 JSON 表格，改动类返回影响行数。
func (s *Service) runDBTask(ctx context.Context, dbAlias, script string, timeout time.Duration) (int, string, error) {
	dbAlias = strings.TrimSpace(dbAlias)
	script = strings.TrimSpace(script)
	if dbAlias == "" {
		return 1, "", wrapErr("[denied]", "数据库任务未指定数据库别名")
	}
	if script == "" {
		return 1, "", wrapErr("[denied]", "SQL 或命令不能为空")
	}
	if hit, why := policy.LethalBlocked(script); hit {
		return 1, "", wrapErr("[blocked]", why)
	}
	rec, err := s.databaseByAlias(dbAlias)
	if err != nil {
		return 1, "", err
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	engine := database.NormalizeEngine(rec.Engine)
	if engine == "redis" {
		cli, _, err := s.acquireRedis(runCtx, dbAlias)
		if err != nil {
			return 1, "", err
		}
		fields := strings.Fields(script)
		if len(fields) == 0 {
			return 1, "", wrapErr("[denied]", "Redis 命令为空")
		}
		args := make([]any, len(fields))
		for i, f := range fields {
			args[i] = f
		}
		val, err := cli.Do(runCtx, args...).Result()
		if err != nil {
			return 1, "", wrapErr("[denied]", "Redis 执行失败: "+database.SanitizeErr(err))
		}
		b, _ := json.MarshalIndent(val, "", "  ")
		return 0, string(b), nil
	}

	db, _, err := s.acquireSQL(runCtx, dbAlias)
	if err != nil {
		return 1, "", err
	}
	upper := strings.ToUpper(strings.TrimSpace(script))
	isQuery := strings.HasPrefix(upper, "SELECT") ||
		strings.HasPrefix(upper, "SHOW") ||
		strings.HasPrefix(upper, "DESCRIBE") ||
		strings.HasPrefix(upper, "DESC ") ||
		strings.HasPrefix(upper, "EXPLAIN") ||
		strings.HasPrefix(upper, "PRAGMA") ||
		strings.HasPrefix(upper, "WITH")

	if isQuery {
		rows, err := db.QueryContext(runCtx, script)
		if err != nil {
			return 1, "", wrapErr("[denied]", "SQL 查询失败: "+database.SanitizeErr(err))
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return 1, "", err
		}
		var out []map[string]any
		const maxRows = 200
		for rows.Next() && len(out) < maxRows {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return 1, "", err
			}
			row := make(map[string]any, len(cols))
			for i, c := range cols {
				if b, ok := vals[i].([]byte); ok {
					row[c] = string(b)
				} else {
					row[c] = vals[i]
				}
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			return 1, "", err
		}
		b, _ := json.MarshalIndent(map[string]any{
			"columns": cols,
			"rows":    out,
			"count":   len(out),
		}, "", "  ")
		return 0, string(b), nil
	}

	res, err := db.ExecContext(runCtx, script)
	if err != nil {
		return 1, "", wrapErr("[denied]", "SQL 执行失败: "+database.SanitizeErr(err))
	}
	affected, _ := res.RowsAffected()
	return 0, fmt.Sprintf("执行成功，影响行数: %d", affected), nil
}
