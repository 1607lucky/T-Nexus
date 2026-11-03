package mcp

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// DbSlowQueriesArgs 拉取引擎里已有的慢查询样本（只读）
type DbSlowQueriesArgs struct {
	DB          string  `json:"db" jsonschema:"数据库别名（list_databases 返回）。"`
	Limit       *int64  `json:"limit,omitempty" jsonschema:"返回条数，默认 20，上限 100。"`
	MinMs       *int64  `json:"min_ms,omitempty" jsonschema:"只看平均耗时不低于该毫秒数的语句，默认 100。"`
	Schema      *string `json:"schema,omitempty" jsonschema:"可选：只看该 schema/database（MySQL）或只过滤含该 schema 的语句（Postgres）。"`
	TimeoutSecs *int64  `json:"timeout_secs,omitempty" jsonschema:"查询超时秒数，默认 20。"`
}

// DbIndexAdviceArgs 针对某张表给出索引相关建议（只读结构分析，不改库）
type DbIndexAdviceArgs struct {
	DB          string  `json:"db" jsonschema:"数据库别名。"`
	Table       string  `json:"table" jsonschema:"表名。"`
	Schema      *string `json:"schema,omitempty" jsonschema:"可选 schema；MySQL 默认当前库，Postgres 默认 public。"`
	TimeoutSecs *int64  `json:"timeout_secs,omitempty" jsonschema:"查询超时秒数，默认 20。"`
}

func (s *Service) handleDbSlowQueries(ctx context.Context, a DbSlowQueriesArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	engine := normalizeEngine(rec.Engine)
	limit := int64(20)
	if a.Limit != nil && *a.Limit > 0 {
		limit = *a.Limit
	}
	if limit > 100 {
		limit = 100
	}
	minMs := int64(100)
	if a.MinMs != nil && *a.MinMs >= 0 {
		minMs = *a.MinMs
	}
	to := clampTimeout(a.TimeoutSecs, 20, 1, 120)
	qctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	switch engine {
	case "mysql":
		return s.mysqlSlowQueries(qctx, a.DB, rec, limit, minMs, stringPtr(a.Schema))
	case "postgres":
		return s.postgresSlowQueries(qctx, a.DB, rec, limit, minMs, stringPtr(a.Schema))
	case "sqlite":
		return map[string]any{
			"db":      rec.Alias,
			"engine":  engine,
			"queries": []any{},
			"note":    "SQLite 没有服务端慢查询聚合；请用 db_explain 对具体 SQL 看执行计划，或在本机用 .timer on",
		}, nil
	case "redis":
		return map[string]any{
			"db":      rec.Alias,
			"engine":  engine,
			"queries": []any{},
			"note":    "Redis 请用 db_query 执行 INFO / SLOWLOG GET（若权限允许），本工具不聚合 Redis 慢日志",
		}, nil
	default:
		return nil, wrapErr("[denied]", "不支持的引擎 "+rec.Engine)
	}
}

func (s *Service) handleDbIndexAdvice(ctx context.Context, a DbIndexAdviceArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	table := strings.TrimSpace(a.Table)
	if table == "" {
		return nil, wrapErr("[denied]", "table 不能为空")
	}
	if !safeIdent(table) {
		return nil, wrapErr("[denied]", "table 名含非法字符")
	}
	engine := normalizeEngine(rec.Engine)
	to := clampTimeout(a.TimeoutSecs, 20, 1, 120)
	qctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	switch engine {
	case "mysql":
		return s.mysqlIndexAdvice(qctx, a.DB, rec, table, stringPtr(a.Schema))
	case "postgres":
		return s.postgresIndexAdvice(qctx, a.DB, rec, table, stringPtr(a.Schema))
	case "sqlite":
		return s.sqliteIndexAdvice(qctx, a.DB, rec, table)
	case "redis":
		return nil, wrapErr("[denied]", "Redis 无表结构，请用 KEYS/SCAN 类只读命令排查热点键")
	default:
		return nil, wrapErr("[denied]", "不支持的引擎 "+rec.Engine)
	}
}

func stringPtr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// safeIdent 只允许字母数字下划线，避免把表名拼进 SQL 时被注入
func safeIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func (s *Service) mysqlSlowQueries(ctx context.Context, alias string, rec Database, limit, minMs int64, schema string) (any, error) {
	db, _, err := s.openSQL(ctx, alias)
	if err != nil {
		return nil, err
	}
	// performance_schema 可能未开启；失败时给出可读说明，不抛内部错误
	q := `
SELECT
  DIGEST_TEXT AS sql_text,
  COUNT_STAR AS exec_count,
  ROUND(AVG_TIMER_WAIT/1000000000, 2) AS avg_ms,
  ROUND(MAX_TIMER_WAIT/1000000000, 2) AS max_ms,
  ROUND(SUM_TIMER_WAIT/1000000000, 2) AS sum_ms,
  SUM_ROWS_EXAMINED AS rows_examined,
  SUM_ROWS_SENT AS rows_sent,
  FIRST_SEEN AS first_seen,
  LAST_SEEN AS last_seen
FROM performance_schema.events_statements_summary_by_digest
WHERE DIGEST_TEXT IS NOT NULL
  AND AVG_TIMER_WAIT/1000000000 >= ?
  AND (? = '' OR SCHEMA_NAME = ? OR DIGEST_TEXT LIKE CONCAT('%', ?, '%'))
ORDER BY AVG_TIMER_WAIT DESC
LIMIT ?`
	start := time.Now()
	rows, err := db.QueryContext(ctx, q, minMs, schema, schema, schema, limit)
	if err != nil {
		return map[string]any{
			"db":      rec.Alias,
			"engine":  "mysql",
			"queries": []any{},
			"note":    "无法读取 performance_schema（可能未开启或账号无权限）: " + sanitizeDBErr(err) + "。可改用 db_explain 对具体 SQL 分析。",
			"ms":      time.Since(start).Milliseconds(),
		}, nil
	}
	defer rows.Close()
	list, err := scanNamedRows(rows, int(limit))
	if err != nil {
		return nil, wrapErr("[denied]", "读取慢查询失败: "+sanitizeDBErr(err))
	}
	return map[string]any{
		"db":      rec.Alias,
		"engine":  "mysql",
		"source":  "performance_schema.events_statements_summary_by_digest",
		"minMs":   minMs,
		"queries": list,
		"count":   len(list),
		"ms":      time.Since(start).Milliseconds(),
		"advice":  "优先看 avg_ms / rows_examined 高的语句；再用 db_explain 对具体 SQL 确认是否缺索引或全表扫描。",
	}, nil
}

func (s *Service) postgresSlowQueries(ctx context.Context, alias string, rec Database, limit, minMs int64, schema string) (any, error) {
	db, _, err := s.openSQL(ctx, alias)
	if err != nil {
		return nil, err
	}
	// pg_stat_statements 是扩展；不存在时退回提示
	q := `
SELECT
  query AS sql_text,
  calls AS exec_count,
  ROUND(mean_exec_time::numeric, 2) AS avg_ms,
  ROUND(max_exec_time::numeric, 2) AS max_ms,
  ROUND(total_exec_time::numeric, 2) AS sum_ms,
  rows AS rows_sent
FROM pg_stat_statements
WHERE mean_exec_time >= $1
  AND ($2 = '' OR query ILIKE '%' || $2 || '%')
ORDER BY mean_exec_time DESC
LIMIT $3`
	start := time.Now()
	rows, err := db.QueryContext(ctx, q, float64(minMs), schema, limit)
	if err != nil {
		return map[string]any{
			"db":      rec.Alias,
			"engine":  "postgres",
			"queries": []any{},
			"note":    "无法读取 pg_stat_statements（扩展未安装或账号无权限）: " + sanitizeDBErr(err) + "。可改用 db_explain 对具体 SQL 分析。",
			"ms":      time.Since(start).Milliseconds(),
		}, nil
	}
	defer rows.Close()
	list, err := scanNamedRows(rows, int(limit))
	if err != nil {
		return nil, wrapErr("[denied]", "读取慢查询失败: "+sanitizeDBErr(err))
	}
	return map[string]any{
		"db":      rec.Alias,
		"engine":  "postgres",
		"source":  "pg_stat_statements",
		"minMs":   minMs,
		"queries": list,
		"count":   len(list),
		"ms":      time.Since(start).Milliseconds(),
		"advice":  "优先看 avg_ms 高且 calls 多的语句；再用 db_explain ANALYZE 验证，注意不要在高峰对生产库开 ANALYZE。",
	}, nil
}

func (s *Service) mysqlIndexAdvice(ctx context.Context, alias string, rec Database, table, schema string) (any, error) {
	db, _, err := s.openSQL(ctx, alias)
	if err != nil {
		return nil, err
	}
	if schema == "" {
		schema = strings.TrimSpace(rec.DBName)
	}
	if schema == "" || !safeIdent(schema) {
		return nil, wrapErr("[denied]", "请提供合法 schema（MySQL database 名）")
	}
	start := time.Now()
	colsQ := `
SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_KEY, EXTRA
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
ORDER BY ORDINAL_POSITION`
	colRows, err := db.QueryContext(ctx, colsQ, schema, table)
	if err != nil {
		return nil, wrapErr("[denied]", "读取列信息失败: "+sanitizeDBErr(err))
	}
	defer colRows.Close()
	columns, err := scanNamedRows(colRows, 500)
	if err != nil {
		return nil, err
	}
	idxQ := `
SELECT INDEX_NAME, NON_UNIQUE, SEQ_IN_INDEX, COLUMN_NAME, CARDINALITY, INDEX_TYPE
FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
ORDER BY INDEX_NAME, SEQ_IN_INDEX`
	idxRows, err := db.QueryContext(ctx, idxQ, schema, table)
	if err != nil {
		return nil, wrapErr("[denied]", "读取索引失败: "+sanitizeDBErr(err))
	}
	defer idxRows.Close()
	indexes, err := scanNamedRows(idxRows, 500)
	if err != nil {
		return nil, err
	}
	advice := mysqlBuildIndexAdvice(columns, indexes, schema, table)
	return map[string]any{
		"db":       rec.Alias,
		"engine":  "mysql",
		"schema":  schema,
		"table":   table,
		"columns": columns,
		"indexes": indexes,
		"advice":  advice,
		"ms":      time.Since(start).Milliseconds(),
		"note":    "建议仅供人工评审；真正加索引请人用 db_exec / 变更流程执行 DDL。",
	}, nil
}

func mysqlBuildIndexAdvice(columns, indexes []map[string]any, schema, table string) []string {
	out := []string{}
	hasPK := false
	indexedCols := map[string]bool{}
	for _, idx := range indexes {
		name := strings.ToUpper(fmt.Sprint(idx["INDEX_NAME"]))
		col := fmt.Sprint(idx["COLUMN_NAME"])
		if name == "PRIMARY" {
			hasPK = true
		}
		indexedCols[col] = true
	}
	if !hasPK {
		out = append(out, "表缺少主键：强烈建议补 PRIMARY KEY，避免复制与 InnoDB 聚簇索引退化")
	}
	for _, c := range columns {
		name := fmt.Sprint(c["COLUMN_NAME"])
		key := strings.ToUpper(fmt.Sprint(c["COLUMN_KEY"]))
		typ := strings.ToLower(fmt.Sprint(c["COLUMN_TYPE"]))
		if key != "" || indexedCols[name] {
			continue
		}
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, "_id") || lower == "id" || strings.Contains(lower, "user") && strings.Contains(lower, "id") {
			out = append(out, fmt.Sprintf("列 %s 像外键/关联键且无索引，常见过滤条件可考虑：CREATE INDEX idx_%s_%s ON `%s`.`%s` (`%s`);", name, table, name, schema, table, name))
		}
		if strings.Contains(typ, "datetime") || strings.Contains(typ, "timestamp") || lower == "created_at" || lower == "updated_at" {
			out = append(out, fmt.Sprintf("时间列 %s 无索引：按时间范围查时可考虑单列或复合索引", name))
		}
	}
	if len(out) == 0 {
		out = append(out, "未发现明显缺索引信号；请结合 db_slow_queries + db_explain 看是否全表扫描或回表过多")
	}
	return out
}

func (s *Service) postgresIndexAdvice(ctx context.Context, alias string, rec Database, table, schema string) (any, error) {
	db, _, err := s.openSQL(ctx, alias)
	if err != nil {
		return nil, err
	}
	if schema == "" {
		schema = "public"
	}
	if !safeIdent(schema) {
		return nil, wrapErr("[denied]", "schema 名含非法字符")
	}
	start := time.Now()
	colsQ := `
SELECT a.attname AS column_name,
       pg_catalog.format_type(a.atttypid, a.atttypmod) AS data_type,
       NOT a.attnotnull AS is_nullable
FROM pg_attribute a
JOIN pg_class c ON a.attrelid = c.oid
JOIN pg_namespace n ON c.relnamespace = n.oid
WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
ORDER BY a.attnum`
	colRows, err := db.QueryContext(ctx, colsQ, schema, table)
	if err != nil {
		return nil, wrapErr("[denied]", "读取列信息失败: "+sanitizeDBErr(err))
	}
	defer colRows.Close()
	columns, err := scanNamedRows(colRows, 500)
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, wrapErr("[notfound]", fmt.Sprintf("表不存在或无权访问: %s.%s", schema, table))
	}
	idxQ := `
SELECT i.relname AS index_name,
       ix.indisunique AS is_unique,
       ix.indisprimary AS is_primary,
       array_to_string(ARRAY(
         SELECT a.attname FROM pg_attribute a
         WHERE a.attrelid = t.oid AND a.attnum = ANY(ix.indkey)
         ORDER BY array_position(ix.indkey, a.attnum)
       ), ',') AS columns
FROM pg_index ix
JOIN pg_class t ON t.oid = ix.indrelid
JOIN pg_class i ON i.oid = ix.indexrelid
JOIN pg_namespace n ON n.oid = t.relnamespace
WHERE n.nspname = $1 AND t.relname = $2`
	idxRows, err := db.QueryContext(ctx, idxQ, schema, table)
	if err != nil {
		return nil, wrapErr("[denied]", "读取索引失败: "+sanitizeDBErr(err))
	}
	defer idxRows.Close()
	indexes, err := scanNamedRows(idxRows, 500)
	if err != nil {
		return nil, err
	}
	advice := postgresBuildIndexAdvice(columns, indexes, schema, table)
	// 可选：seq_scan 统计（表级）
	var seqScan, idxScan sql.NullInt64
	_ = db.QueryRowContext(ctx, `
SELECT seq_scan, idx_scan FROM pg_stat_user_tables
WHERE schemaname = $1 AND relname = $2`, schema, table).Scan(&seqScan, &idxScan)
	stats := map[string]any{}
	if seqScan.Valid {
		stats["seqScan"] = seqScan.Int64
	}
	if idxScan.Valid {
		stats["idxScan"] = idxScan.Int64
	}
	if seqScan.Valid && idxScan.Valid && seqScan.Int64 > idxScan.Int64*3 && seqScan.Int64 > 100 {
		advice = append([]string{fmt.Sprintf("pg_stat_user_tables 显示顺序扫描远多于索引扫描（seq=%d idx=%d），请用 db_explain 核对热点 SQL", seqScan.Int64, idxScan.Int64)}, advice...)
	}
	return map[string]any{
		"db":       rec.Alias,
		"engine":  "postgres",
		"schema":  schema,
		"table":   table,
		"columns": columns,
		"indexes": indexes,
		"stats":   stats,
		"advice":  advice,
		"ms":      time.Since(start).Milliseconds(),
		"note":    "建议仅供人工评审；真正加索引请人执行 DDL。",
	}, nil
}

func postgresBuildIndexAdvice(columns, indexes []map[string]any, schema, table string) []string {
	out := []string{}
	hasPK := false
	indexed := map[string]bool{}
	for _, idx := range indexes {
		if fmt.Sprint(idx["is_primary"]) == "true" {
			hasPK = true
		}
		for _, c := range strings.Split(fmt.Sprint(idx["columns"]), ",") {
			c = strings.TrimSpace(c)
			if c != "" {
				indexed[c] = true
			}
		}
	}
	if !hasPK {
		out = append(out, "表缺少主键：建议补 PRIMARY KEY")
	}
	for _, c := range columns {
		name := fmt.Sprint(c["column_name"])
		if indexed[name] {
			continue
		}
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, "_id") || lower == "id" {
			out = append(out, fmt.Sprintf("列 %s 像关联键且无索引，可考虑：CREATE INDEX ON %s.%s (%s);", name, schema, table, name))
		}
		if lower == "created_at" || lower == "updated_at" || strings.Contains(lower, "time") {
			out = append(out, fmt.Sprintf("时间列 %s 无索引：范围查询多时可考虑加索引", name))
		}
	}
	if len(out) == 0 {
		out = append(out, "未发现明显缺索引信号；请结合 db_slow_queries + db_explain 看扫描方式")
	}
	return out
}

func (s *Service) sqliteIndexAdvice(ctx context.Context, alias string, rec Database, table string) (any, error) {
	db, _, err := s.openSQL(ctx, alias)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	// PRAGMA table_info / index_list 对表名不能绑定参数，已用 safeIdent 校验
	colRows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return nil, wrapErr("[denied]", "读取列信息失败: "+sanitizeDBErr(err))
	}
	defer colRows.Close()
	columns, err := scanNamedRows(colRows, 500)
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, wrapErr("[notfound]", "表不存在: "+table)
	}
	idxRows, err := db.QueryContext(ctx, "PRAGMA index_list("+table+")")
	if err != nil {
		return nil, wrapErr("[denied]", "读取索引失败: "+sanitizeDBErr(err))
	}
	defer idxRows.Close()
	indexes, err := scanNamedRows(idxRows, 500)
	if err != nil {
		return nil, err
	}
	advice := []string{"SQLite 请对热点 SQL 用 db_explain 看 QUERY PLAN；本工具只列出当前列与索引清单"}
	hasPK := false
	for _, c := range columns {
		if fmt.Sprint(c["pk"]) != "0" && fmt.Sprint(c["pk"]) != "" {
			hasPK = true
			break
		}
	}
	if !hasPK {
		advice = append([]string{"表没有主键（pk=0）：建议为行标识列建 PRIMARY KEY"}, advice...)
	}
	return map[string]any{
		"db":       rec.Alias,
		"engine":  "sqlite",
		"table":   table,
		"columns": columns,
		"indexes": indexes,
		"advice":  advice,
		"ms":      time.Since(start).Milliseconds(),
	}, nil
}

// scanNamedRows 把结果集扫成「列名→值」对象列表，方便前端/AI 直接读
func scanNamedRows(rows *sql.Rows, limit int) ([]map[string]any, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		if len(out) >= limit {
			break
		}
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, name := range cols {
			row[name] = normalizeCell(raw[i])
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
