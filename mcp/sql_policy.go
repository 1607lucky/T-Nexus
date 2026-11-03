package mcp

import (
	"regexp"
	"strings"
)

var (
	reSQLCommentLine  = regexp.MustCompile(`(?m)--.*?$`)
	reSQLCommentBlock = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reSQLLeadingKW    = regexp.MustCompile(`(?i)^\s*(WITH|SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|INSERT|UPDATE|DELETE|REPLACE|CREATE|ALTER|DROP|TRUNCATE|RENAME|GRANT|REVOKE|CALL|DO|SET|USE|BEGIN|COMMIT|ROLLBACK|ANALYZE|VACUUM|COPY|LOAD)\b`)
)

// stripSQLNoise 去掉注释与多余空白，便于分类（不做完整解析）。
func stripSQLNoise(sql string) string {
	s := reSQLCommentBlock.ReplaceAllString(sql, " ")
	s = reSQLCommentLine.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}

// rejectMultiStatement 默认拒绝多语句（尾部分号除外）。
func rejectMultiStatement(sql string) error {
	s := stripSQLNoise(sql)
	s = strings.TrimRight(s, "; \t\r\n")
	if strings.Contains(s, ";") {
		return wrapErr("[denied]", "禁止多语句 SQL；请拆成单条调用")
	}
	return nil
}

func lethalSQLBlocked(sql string) (bool, string) {
	s := stripSQLNoise(sql)
	rules := []struct {
		re  *regexp.Regexp
		why string
	}{
		{regexp.MustCompile(`(?i)\bDROP\s+(DATABASE|SCHEMA|TABLESPACE)\b`), "命中致命黑名单: DROP DATABASE/SCHEMA"},
		{regexp.MustCompile(`(?i)\bTRUNCATE\b`), "命中致命黑名单: TRUNCATE"},
		{regexp.MustCompile(`(?i)\bFLUSHALL\b`), "命中致命黑名单: FLUSHALL"},
		{regexp.MustCompile(`(?i)\bDROP\s+USER\b`), "命中致命黑名单: DROP USER"},
		{regexp.MustCompile(`(?i)\bGRANT\s+ALL\b`), "命中致命黑名单: GRANT ALL"},
	}
	for _, r := range rules {
		if r.re.MatchString(s) {
			return true, r.why
		}
	}
	return false, ""
}

func sqlLeadingKeyword(sql string) string {
	s := stripSQLNoise(sql)
	m := reSQLLeadingKW.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return strings.ToUpper(m[1])
}

func isReadonlySQL(sql string) bool {
	kw := sqlLeadingKeyword(sql)
	switch kw {
	case "SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "ANALYZE":
		return true
	default:
		return false
	}
}

func isExplainSQL(sql string) bool {
	kw := sqlLeadingKeyword(sql)
	return kw == "EXPLAIN" || kw == "ANALYZE"
}

// mutatingSQLNeedsWhere UPDATE/DELETE/REPLACE 无 WHERE 时升级风险。
func mutatingSQLMissingWhere(sql string) bool {
	s := stripSQLNoise(sql)
	kw := sqlLeadingKeyword(s)
	switch kw {
	case "UPDATE", "DELETE", "REPLACE":
		return !regexp.MustCompile(`(?i)\bWHERE\b`).MatchString(s)
	default:
		return false
	}
}

func isMutatingSQL(sql string) bool {
	kw := sqlLeadingKeyword(sql)
	switch kw {
	case "INSERT", "UPDATE", "DELETE", "REPLACE", "CREATE", "ALTER", "DROP",
		"TRUNCATE", "GRANT", "REVOKE", "CALL", "DO", "SET", "USE", "COPY", "LOAD",
		"VACUUM", "BEGIN", "COMMIT", "ROLLBACK":
		return true
	default:
		return false
	}
}
