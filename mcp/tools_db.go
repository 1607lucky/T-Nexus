package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (s *Service) handleListDatabases(ctx context.Context, a ListDatabasesArgs) (any, error) {
	tok, hasTok := s.activeToken(ctx)
	policyWant := ""
	if a.Policy != nil {
		policyWant = normalizePolicy(*a.Policy)
	}
	query := optString(a.Query)
	tagWant := optString(a.Tag)
	engineWant := normalizeEngine(optString(a.Engine))
	var out []map[string]any
	for _, db := range s.listDatabaseRecords() {
		policy := normalizePolicy(db.AIPolicy)
		if policy == PolicyDisabled {
			continue
		}
		if hasTok && !tok.SeesDatabase(db.Alias) {
			continue
		}
		if policyWant != "" && policy != policyWant {
			continue
		}
		if engineWant != "" && normalizeEngine(db.Engine) != engineWant {
			continue
		}
		if !hasTag(db.Tags, tagWant) {
			continue
		}
		if !matchKeywords(query, db.Alias, db.Name, db.Engine, db.Host, db.User, db.DBName, strings.Join(db.Tags, " ")) {
			continue
		}
		port := db.Port
		if port <= 0 {
			port = defaultDBPort(db.Engine)
		}
		tags := db.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, map[string]any{
			"alias":         db.Alias,
			"engine":        normalizeEngine(db.Engine),
			"host":          db.Host,
			"port":          port,
			"user":          db.User,
			"database":      db.DBName,
			"aiPolicy":      policy,
			"aiPermissions": normalizeDBPermissions(db.AIPermissions),
			"readOnly":      db.ReadOnly || !dbHasWritePermission(db.AIPermissions),
			"tags":          tags,
		})
	}
	limit, offset := pageWindow(a.Limit, a.Offset)
	return pageList(out, limit, offset), nil
}

func (s *Service) handleDbPing(ctx context.Context, a DbOnlyArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		cli, _, err := s.openRedis(ctx, a.DB)
		if err != nil {
			return nil, err
		}
		if err := cli.Ping(ctx).Err(); err != nil {
			return nil, wrapErr("[denied]", "ping 失败: "+sanitizeDBErr(err))
		}
		info, _ := cli.Info(ctx, "server").Result()
		ver := ""
		for _, line := range strings.Split(info, "\n") {
			if strings.HasPrefix(line, "redis_version:") {
				ver = strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
				break
			}
		}
		return map[string]any{"ok": true, "alias": rec.Alias, "engine": "redis", "version": clip(ver, 120)}, nil
	}
	db, _, err := s.openSQL(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	var ver string
	q := "SELECT version()"
	switch normalizeEngine(rec.Engine) {
	case "mysql":
		q = "SELECT VERSION()"
	case "sqlite":
		q = "SELECT sqlite_version()"
	}
	if err := db.QueryRowContext(ctx, q).Scan(&ver); err != nil {
		return nil, wrapErr("[denied]", "ping 失败: "+sanitizeDBErr(err))
	}
	return map[string]any{
		"ok":      true,
		"alias":   rec.Alias,
		"engine":  normalizeEngine(rec.Engine),
		"version": clip(ver, 120),
	}, nil
}

func (s *Service) handleDbSchemas(ctx context.Context, a DbOnlyArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		cli, _, err := s.openRedis(ctx, a.DB)
		if err != nil {
			return nil, err
		}
		info, _ := cli.Info(ctx, "keyspace").Result()
		var schemas []string
		for _, line := range strings.Split(info, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "db") {
				name := strings.SplitN(line, ":", 2)[0]
				schemas = append(schemas, name)
			}
		}
		if len(schemas) == 0 {
			schemas = []string{"db0"}
		}
		return map[string]any{"db": rec.Alias, "schemas": schemas, "note": "Redis logical DB indices"}, nil
	}
	db, _, err := s.openSQL(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	var q string
	switch normalizeEngine(rec.Engine) {
	case "mysql":
		q = `SELECT SCHEMA_NAME FROM information_schema.SCHEMATA
			WHERE SCHEMA_NAME NOT IN ('information_schema','mysql','performance_schema','sys')
			ORDER BY SCHEMA_NAME`
	case "sqlite":
		return map[string]any{"db": rec.Alias, "schemas": []string{"main"}}, nil
	default:
		q = `SELECT schema_name FROM information_schema.schemata
			WHERE schema_name NOT IN ('pg_catalog','information_schema','pg_toast')
			ORDER BY schema_name`
	}
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, wrapErr("[denied]", sanitizeDBErr(err))
	}
	defer rows.Close()
	var schemas []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		schemas = append(schemas, name)
	}
	if schemas == nil {
		schemas = []string{}
	}
	return map[string]any{"db": rec.Alias, "schemas": schemas}, nil
}

func (s *Service) handleDbTables(ctx context.Context, a DbTablesArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		cli, _, err := s.openRedis(ctx, a.DB)
		if err != nil {
			return nil, err
		}
		var keys []string
		iter := cli.Scan(ctx, 0, "*", 50).Iterator()
		for iter.Next(ctx) {
			keys = append(keys, iter.Val())
			if len(keys) >= 50 {
				break
			}
		}
		if err := iter.Err(); err != nil {
			return nil, wrapErr("[denied]", sanitizeDBErr(err))
		}
		tables := make([]map[string]any, 0, len(keys))
		for _, k := range keys {
			tables = append(tables, map[string]any{"name": k, "type": "key"})
		}
		return map[string]any{"db": rec.Alias, "schema": "redis", "tables": tables, "note": "sample keys via SCAN (max 50)"}, nil
	}
	db, _, err := s.openSQL(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	schema := ""
	if a.Schema != nil {
		schema = strings.TrimSpace(*a.Schema)
	}
	engine := normalizeEngine(rec.Engine)
	if schema == "" {
		schema = strings.TrimSpace(rec.DBName)
	}
	if schema == "" {
		if engine == "postgres" {
			schema = "public"
		} else if engine == "sqlite" {
			schema = "main"
		} else {
			return nil, wrapErr("[denied]", "请指定 schema，或在登记时填写默认 database")
		}
	}
	var q string
	var rows *sql.Rows
	switch engine {
	case "mysql":
		q = `SELECT TABLE_NAME, TABLE_TYPE FROM information_schema.TABLES
			WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME`
		rows, err = db.QueryContext(ctx, q, schema)
	case "sqlite":
		q = `SELECT name, type FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY name`
		rows, err = db.QueryContext(ctx, q)
	default:
		q = `SELECT table_name, table_type FROM information_schema.tables
			WHERE table_schema = $1 ORDER BY table_name`
		rows, err = db.QueryContext(ctx, q, schema)
	}
	if err != nil {
		return nil, wrapErr("[denied]", sanitizeDBErr(err))
	}
	defer rows.Close()
	var tables []map[string]any
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, err
		}
		tables = append(tables, map[string]any{"name": name, "type": typ})
	}
	if tables == nil {
		tables = []map[string]any{}
	}
	return map[string]any{"db": rec.Alias, "schema": schema, "tables": tables}, nil
}

func (s *Service) handleDbDescribe(ctx context.Context, a DbDescribeArgs) (any, error) {
	table := strings.TrimSpace(a.Table)
	if table == "" {
		return nil, wrapErr("[denied]", "table 不能为空")
	}
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		cli, _, err := s.openRedis(ctx, a.DB)
		if err != nil {
			return nil, err
		}
		typ, err := cli.Type(ctx, table).Result()
		if err != nil {
			return nil, wrapErr("[denied]", sanitizeDBErr(err))
		}
		ttl, _ := cli.TTL(ctx, table).Result()
		return map[string]any{
			"db": rec.Alias, "table": table, "type": typ,
			"ttlSecs": int64(ttl / time.Second),
			"columns": []map[string]any{{"name": "value", "type": typ}},
		}, nil
	}
	db, _, err := s.openSQL(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	schema := ""
	if a.Schema != nil {
		schema = strings.TrimSpace(*a.Schema)
	}
	engine := normalizeEngine(rec.Engine)
	if schema == "" {
		schema = strings.TrimSpace(rec.DBName)
	}
	if schema == "" && engine == "postgres" {
		schema = "public"
	}
	if schema == "" && engine == "sqlite" {
		schema = "main"
	}
	if schema == "" {
		return nil, wrapErr("[denied]", "请指定 schema")
	}
	var q string
	var rows *sql.Rows
	switch engine {
	case "mysql":
		q = `SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE, COLUMN_KEY, COLUMN_DEFAULT, EXTRA
			FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
			ORDER BY ORDINAL_POSITION`
		rows, err = db.QueryContext(ctx, q, schema, table)
	case "sqlite":
		q = `PRAGMA table_info(` + quoteIdentSQLite(table) + `)`
		rows, err = db.QueryContext(ctx, q)
		if err != nil {
			return nil, wrapErr("[denied]", sanitizeDBErr(err))
		}
		defer rows.Close()
		var cols []map[string]any
		for rows.Next() {
			var cid int
			var name, typ string
			var notnull int
			var dflt sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				return nil, err
			}
			nullable := "YES"
			if notnull != 0 {
				nullable = "NO"
			}
			key := ""
			if pk != 0 {
				key = "PRI"
			}
			cols = append(cols, map[string]any{
				"name": name, "type": typ, "nullable": nullable, "key": key,
				"default": nullStr(dflt), "extra": "",
			})
		}
		if cols == nil {
			cols = []map[string]any{}
		}
		return map[string]any{"db": rec.Alias, "schema": schema, "table": table, "columns": cols}, nil
	default:
		q = `SELECT column_name, data_type, is_nullable, '' AS column_key,
			column_default::text, '' AS extra
			FROM information_schema.columns
			WHERE table_schema = $1 AND table_name = $2
			ORDER BY ordinal_position`
		rows, err = db.QueryContext(ctx, q, schema, table)
	}
	if err != nil {
		return nil, wrapErr("[denied]", sanitizeDBErr(err))
	}
	defer rows.Close()
	var cols []map[string]any
	for rows.Next() {
		var name, typ, nullable, key, extra string
		var def sql.NullString
		if err := rows.Scan(&name, &typ, &nullable, &key, &def, &extra); err != nil {
			return nil, err
		}
		cols = append(cols, map[string]any{
			"name":     name,
			"type":     typ,
			"nullable": nullable,
			"key":      key,
			"default":  nullStr(def),
			"extra":    extra,
		})
	}
	if cols == nil {
		cols = []map[string]any{}
	}
	return map[string]any{"db": rec.Alias, "schema": schema, "table": table, "columns": cols}, nil
}

func quoteIdentSQLite(name string) string {
	name = strings.ReplaceAll(name, `"`, `""`)
	return `"` + name + `"`
}

func nullStr(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}

func (s *Service) handleDbQuery(ctx context.Context, a DbQueryArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		return s.runRedis(ctx, a.DB, a.SQL, a.TimeoutSecs, false)
	}
	return s.runSelect(ctx, a.DB, a.SQL, a.MaxRows, a.TimeoutSecs, a.Params, false)
}

func (s *Service) handleDbExplain(ctx context.Context, a DbQueryArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		sqlText := strings.TrimSpace(a.SQL)
		cmd, _ := parseRedisCommand(sqlText)
		if cmd == "" || cmd == "GET" || cmd == "INFO" {
			if sqlText == "" {
				sqlText = "INFO"
			}
		}
		return s.runRedis(ctx, a.DB, sqlText, a.TimeoutSecs, true)
	}
	sqlText := strings.TrimSpace(a.SQL)
	if !isExplainSQL(sqlText) {
		kw := sqlLeadingKeyword(sqlText)
		if kw == "SELECT" || kw == "WITH" || kw == "" {
			sqlText = "EXPLAIN " + sqlText
		}
	}
	return s.runSelect(ctx, a.DB, sqlText, a.MaxRows, a.TimeoutSecs, a.Params, true)
}

func (s *Service) handleDbExec(ctx context.Context, a DbExecArgs) (any, error) {
	rec, err := s.databaseByAlias(a.DB)
	if err != nil {
		return nil, err
	}
	if normalizeEngine(rec.Engine) == "redis" {
		return s.runRedis(ctx, a.DB, a.SQL, a.TimeoutSecs, false)
	}
	sqlText := strings.TrimSpace(a.SQL)
	if err := rejectMultiStatement(sqlText); err != nil {
		return nil, err
	}
	if !isMutatingSQL(sqlText) && isReadonlySQL(sqlText) {
		return nil, wrapErr("[denied]", "只读 SQL 请使用 db_query / db_explain")
	}
	to := clampTimeout(a.TimeoutSecs, 30, 1, 300)
	qctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	db, _, err := s.openSQL(qctx, a.DB)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	var res sql.Result
	if len(a.Params) > 0 {
		res, err = db.ExecContext(qctx, sqlText, a.Params...)
	} else {
		res, err = db.ExecContext(qctx, sqlText)
	}
	if err != nil {
		return nil, wrapErr("[denied]", "执行失败: "+sanitizeDBErr(err))
	}
	affected, _ := res.RowsAffected()
	if a.MaxRowsAffected != nil && *a.MaxRowsAffected > 0 && affected > *a.MaxRowsAffected {
		return nil, wrapErr("[denied]", fmt.Sprintf("影响行数 %d 超过上限 %d", affected, *a.MaxRowsAffected))
	}
	return map[string]any{
		"ok":           true,
		"db":           rec.Alias,
		"rowsAffected": affected,
		"ms":           time.Since(start).Milliseconds(),
	}, nil
}

func (s *Service) runRedis(ctx context.Context, alias, raw string, timeoutSecs *int64, explain bool) (any, error) {
	raw = strings.TrimSpace(raw)
	cmd, args := parseRedisCommand(raw)
	if cmd == "" {
		return nil, wrapErr("[denied]", "Redis 命令不能为空")
	}
	to := clampTimeout(timeoutSecs, 15, 1, 120)
	qctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	cli, rec, err := s.openRedis(qctx, alias)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	argv := make([]any, 0, 1+len(args))
	argv = append(argv, cmd)
	for _, a := range args {
		argv = append(argv, a)
	}
	res, err := cli.Do(qctx, argv...).Result()
	if err != nil {
		if isConnErr(err) {
			s.dropOwnedRedis(alias)
		}
		return nil, wrapErr("[denied]", "Redis 执行失败: "+sanitizeDBErr(err))
	}
	out := map[string]any{
		"db":      rec.Alias,
		"engine":  "redis",
		"command": cmd,
		"result":  normalizeRedisResult(res),
		"ms":      time.Since(start).Milliseconds(),
	}
	if explain {
		out["explain"] = true
	}
	text := mustJSON(out)
	text = s.redactText(ctx, text, alias)
	var parsed map[string]any
	_ = json.Unmarshal([]byte(text), &parsed)
	if parsed == nil {
		return out, nil
	}
	return parsed, nil
}

func normalizeRedisResult(v any) any {
	switch t := v.(type) {
	case []byte:
		return string(t)
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = normalizeRedisResult(x)
		}
		return out
	case map[any]any:
		out := map[string]any{}
		for k, val := range t {
			out[fmt.Sprint(k)] = normalizeRedisResult(val)
		}
		return out
	default:
		return t
	}
}

func (s *Service) runSelect(ctx context.Context, alias, sqlText string, maxRows, timeoutSecs *int64, params []any, explain bool) (any, error) {
	sqlText = strings.TrimSpace(sqlText)
	if err := rejectMultiStatement(sqlText); err != nil {
		return nil, err
	}
	if !isReadonlySQL(sqlText) {
		return nil, wrapErr("[denied]", "db_query 仅允许 SELECT/WITH/SHOW/DESCRIBE/EXPLAIN 等只读语句")
	}
	limit := int64(200)
	if maxRows != nil && *maxRows > 0 {
		limit = *maxRows
	}
	if limit > 2000 {
		limit = 2000
	}
	to := clampTimeout(timeoutSecs, 30, 1, 300)
	qctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	db, rec, err := s.openSQL(qctx, alias)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	var rows *sql.Rows
	if len(params) > 0 {
		rows, err = db.QueryContext(qctx, sqlText, params...)
	} else {
		rows, err = db.QueryContext(qctx, sqlText)
	}
	if err != nil {
		return nil, wrapErr("[denied]", "查询失败: "+sanitizeDBErr(err))
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var outRows [][]any
	truncated := false
	for rows.Next() {
		if int64(len(outRows)) >= limit {
			truncated = true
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
		row := make([]any, len(cols))
		for i, v := range raw {
			row[i] = normalizeCell(v)
		}
		outRows = append(outRows, row)
	}
	if outRows == nil {
		outRows = [][]any{}
	}
	text := mustJSON(map[string]any{"columns": cols, "rows": outRows})
	text = s.redactText(ctx, text, alias)
	var parsed map[string]any
	_ = json.Unmarshal([]byte(text), &parsed)
	if parsed == nil {
		parsed = map[string]any{"columns": cols, "rows": outRows}
	}
	parsed["db"] = rec.Alias
	parsed["rowCount"] = len(outRows)
	parsed["truncated"] = truncated
	parsed["ms"] = time.Since(start).Milliseconds()
	if explain {
		parsed["explain"] = true
	}
	return parsed, nil
}

func normalizeCell(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(t)
	case time.Time:
		return t.Format(time.RFC3339)
	default:
		return t
	}
}
