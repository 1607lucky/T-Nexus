package mcp

import (
	"strings"
	"testing"
)

func TestSQLReadonlyClassification(t *testing.T) {
	cases := []struct {
		sql  string
		ro   bool
		mut  bool
	}{
		{"SELECT 1", true, false},
		{"WITH x AS (SELECT 1) SELECT * FROM x", true, false},
		{"SHOW TABLES", true, false},
		{"EXPLAIN SELECT 1", true, false},
		{"INSERT INTO t VALUES (1)", false, true},
		{"UPDATE t SET a=1 WHERE id=1", false, true},
		{"DELETE FROM t WHERE id=1", false, true},
	}
	for _, c := range cases {
		if isReadonlySQL(c.sql) != c.ro {
			t.Fatalf("readonly %q got %v want %v", c.sql, isReadonlySQL(c.sql), c.ro)
		}
		if isMutatingSQL(c.sql) != c.mut {
			t.Fatalf("mutating %q got %v want %v", c.sql, isMutatingSQL(c.sql), c.mut)
		}
	}
}

func TestLethalSQLBlocked(t *testing.T) {
	if hit, _ := lethalSQLBlocked("DROP DATABASE foo"); !hit {
		t.Fatal("DROP DATABASE should block")
	}
	if hit, _ := lethalSQLBlocked("TRUNCATE TABLE t"); !hit {
		t.Fatal("TRUNCATE should block")
	}
	if hit, _ := lethalSQLBlocked("SELECT 1"); hit {
		t.Fatal("SELECT should not block")
	}
}

func TestMutatingMissingWhere(t *testing.T) {
	if !mutatingSQLMissingWhere("UPDATE users SET active=0") {
		t.Fatal("UPDATE without WHERE")
	}
	if mutatingSQLMissingWhere("UPDATE users SET active=0 WHERE id=1") {
		t.Fatal("UPDATE with WHERE should be ok")
	}
	if !mutatingSQLMissingWhere("DELETE FROM users") {
		t.Fatal("DELETE without WHERE")
	}
}

func TestRejectMultiStatement(t *testing.T) {
	if err := rejectMultiStatement("SELECT 1; SELECT 2"); err == nil {
		t.Fatal("expected multi-statement deny")
	}
	if err := rejectMultiStatement("SELECT 1;"); err != nil {
		t.Fatalf("trailing semicolon ok: %v", err)
	}
}

func TestNormalizeEngine(t *testing.T) {
	if normalizeEngine("PostgreSQL") != "postgres" {
		t.Fatal(normalizeEngine("PostgreSQL"))
	}
	if normalizeEngine("mariadb") != "mysql" {
		t.Fatal(normalizeEngine("mariadb"))
	}
}

func TestIsDBTool(t *testing.T) {
	if !isDBTool("db_query") || isDBTool("ssh_exec") {
		t.Fatal("isDBTool mismatch")
	}
}

func TestStripSQLNoiseComments(t *testing.T) {
	s := stripSQLNoise("-- evil\nSELECT 1 /* x */")
	if !strings.Contains(strings.ToUpper(s), "SELECT") {
		t.Fatalf("got %q", s)
	}
}
