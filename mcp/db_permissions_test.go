package mcp

import "testing"

func TestSQLOpPermissionFine(t *testing.T) {
	cases := []struct {
		sql  string
		want string
	}{
		{"SELECT 1", DBPermSelect},
		{"INSERT INTO t VALUES (1)", DBPermInsert},
		{"REPLACE INTO t VALUES (1)", DBPermReplace},
		{"UPDATE t SET a=1 WHERE id=1", DBPermUpdate},
		{"DELETE FROM t WHERE id=1", DBPermDelete},
		{"CREATE TABLE t (id int)", DBPermCreate},
		{"ALTER TABLE t ADD COLUMN x int", DBPermAlter},
		{"DROP TABLE t", DBPermDrop},
		{"TRUNCATE TABLE t", DBPermTruncate},
		{"RENAME TABLE a TO b", DBPermRename},
		{"CREATE INDEX idx ON t(a)", DBPermIndex},
		{"DROP INDEX idx ON t", DBPermIndex},
		{"GRANT SELECT ON t TO u", DBPermGrant},
		{"SET NAMES utf8", DBPermAdmin},
	}
	for _, c := range cases {
		if got := sqlOpPermission(c.sql); got != c.want {
			t.Fatalf("%q got %q want %q", c.sql, got, c.want)
		}
	}
}

func TestRedisOpPermissionFine(t *testing.T) {
	if redisOpPermission("GET foo") != DBPermRedisRead {
		t.Fatal("GET")
	}
	if redisOpPermission("SET foo bar") != DBPermRedisWrite {
		t.Fatal("SET")
	}
	if redisOpPermission("DEL foo") != DBPermRedisDelete {
		t.Fatal("DEL")
	}
	if redisOpPermission("FLUSHALL") != DBPermRedisAdmin {
		t.Fatal("FLUSHALL")
	}
}

func TestNormalizeExpandsLegacyDDL(t *testing.T) {
	got := normalizeDBPermissions([]string{"select", "ddl"})
	if !hasDBPermission(got, DBPermCreate) || !hasDBPermission(got, DBPermDrop) {
		t.Fatalf("ddl should expand: %#v", got)
	}
	if hasDBPermission(got, DBPermUpdate) {
		t.Fatal("should not add update")
	}
}

func TestCheckDBOpPermissionSQL(t *testing.T) {
	db := Database{Engine: "mysql", AIPermissions: []string{DBPermSelect, DBPermCreate}}
	if err := checkDBOpPermission(db, "db_query", "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	if err := checkDBOpPermission(db, "db_exec", "CREATE TABLE t(id int)"); err != nil {
		t.Fatal(err)
	}
	if err := checkDBOpPermission(db, "db_exec", "DROP TABLE t"); err == nil {
		t.Fatal("drop should deny")
	}
	if err := checkDBOpPermission(db, "db_exec", "UPDATE t SET a=1 WHERE id=1"); err == nil {
		t.Fatal("update should deny")
	}
}

func TestCheckDBOpPermissionRedis(t *testing.T) {
	db := Database{Engine: "redis", AIPermissions: []string{DBPermRedisRead}}
	if err := checkDBOpPermission(db, "db_query", "GET k"); err != nil {
		t.Fatal(err)
	}
	if err := checkDBOpPermission(db, "db_exec", "SET k v"); err == nil {
		t.Fatal("write should deny")
	}
	if err := checkDBOpPermission(db, "db_tables", ""); err != nil {
		t.Fatal(err)
	}
	db2 := Database{Engine: "redis", AIPermissions: []string{DBPermSelect}} // SQL 权限对 Redis 无效
	if err := checkDBOpPermission(db2, "db_query", "GET k"); err == nil {
		t.Fatal("sql select should not satisfy redis_read")
	}
}
