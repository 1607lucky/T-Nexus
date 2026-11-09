package policy

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reSQLCommentLine  = regexp.MustCompile(`(?m)--.*?$`)
	reSQLCommentBlock = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reSQLLeadingKW    = regexp.MustCompile(`(?i)^\s*(WITH|SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|INSERT|UPDATE|DELETE|REPLACE|CREATE|ALTER|DROP|TRUNCATE|RENAME|GRANT|REVOKE|CALL|DO|SET|USE|BEGIN|COMMIT|ROLLBACK|ANALYZE|VACUUM|COPY|LOAD)\b`)
	reSQLWhere        = regexp.MustCompile(`(?i)\bWHERE\b`)
)

// StripSQLNoise 去掉注释与多余空白，便于分类（不做完整解析）。
func StripSQLNoise(sql string) string {
	s := reSQLCommentBlock.ReplaceAllString(sql, " ")
	s = reSQLCommentLine.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// RejectMultiStatement 默认拒绝多语句（尾部分号除外）。
func RejectMultiStatement(sql string) error {
	s := StripSQLNoise(sql)
	s = strings.TrimRight(s, "; \t\r\n")
	if strings.Contains(s, ";") {
		return fmt.Errorf("[denied] 禁止多语句 SQL；请拆成单条调用")
	}
	return nil
}

var lethalSQLRules = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`(?i)\bDROP\s+(DATABASE|SCHEMA|TABLESPACE)\b`), "命中致命黑名单: DROP DATABASE/SCHEMA"},
	{regexp.MustCompile(`(?i)\bTRUNCATE\b`), "命中致命黑名单: TRUNCATE"},
	{regexp.MustCompile(`(?i)\bFLUSHALL\b`), "命中致命黑名单: FLUSHALL"},
	{regexp.MustCompile(`(?i)\bDROP\s+USER\b`), "命中致命黑名单: DROP USER"},
	{regexp.MustCompile(`(?i)\bGRANT\s+ALL\b`), "命中致命黑名单: GRANT ALL"},
}

// LethalSQLBlocked SQL 致命黑名单（不可审批绕过）
func LethalSQLBlocked(sql string) (bool, string) {
	s := StripSQLNoise(sql)
	for _, r := range lethalSQLRules {
		if r.re.MatchString(s) {
			return true, r.why
		}
	}
	return false, ""
}

// SQLLeadingKeyword 取首关键字；注释与空白已剥离
func SQLLeadingKeyword(sql string) string {
	s := StripSQLNoise(sql)
	m := reSQLLeadingKW.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return strings.ToUpper(m[1])
}

// IsReadonlySQL 只读语句（含 EXPLAIN/ANALYZE）
func IsReadonlySQL(sql string) bool {
	switch SQLLeadingKeyword(sql) {
	case "SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "ANALYZE":
		return true
	default:
		return false
	}
}

// IsExplainSQL 是否为执行计划类语句
func IsExplainSQL(sql string) bool {
	kw := SQLLeadingKeyword(sql)
	return kw == "EXPLAIN" || kw == "ANALYZE"
}

// MutatingSQLMissingWhere UPDATE/DELETE/REPLACE 无 WHERE 时升级风险。
func MutatingSQLMissingWhere(sql string) bool {
	s := StripSQLNoise(sql)
	switch SQLLeadingKeyword(s) {
	case "UPDATE", "DELETE", "REPLACE":
		return !reSQLWhere.MatchString(s)
	default:
		return false
	}
}

// IsMutatingSQL 改动型语句
func IsMutatingSQL(sql string) bool {
	switch SQLLeadingKeyword(sql) {
	case "INSERT", "UPDATE", "DELETE", "REPLACE", "CREATE", "ALTER", "DROP",
		"TRUNCATE", "GRANT", "REVOKE", "CALL", "DO", "SET", "USE", "COPY", "LOAD",
		"VACUUM", "BEGIN", "COMMIT", "ROLLBACK":
		return true
	default:
		return false
	}
}
