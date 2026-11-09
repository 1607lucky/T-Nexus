package mcp

import "TNexus/mcp/policy"

// SQL 判定的实现见 mcp/policy/sql.go；这里保留包内沿用的名字做转发。

func stripSQLNoise(sql string) string { return policy.StripSQLNoise(sql) }

func rejectMultiStatement(sql string) error { return policy.RejectMultiStatement(sql) }

func lethalSQLBlocked(sql string) (bool, string) { return policy.LethalSQLBlocked(sql) }

func sqlLeadingKeyword(sql string) string { return policy.SQLLeadingKeyword(sql) }

func isReadonlySQL(sql string) bool { return policy.IsReadonlySQL(sql) }

func isExplainSQL(sql string) bool { return policy.IsExplainSQL(sql) }

func mutatingSQLMissingWhere(sql string) bool { return policy.MutatingSQLMissingWhere(sql) }

func isMutatingSQL(sql string) bool { return policy.IsMutatingSQL(sql) }
