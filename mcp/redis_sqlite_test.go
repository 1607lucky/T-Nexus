package mcp

import (
	"path/filepath"
	"testing"

	"TNexus/crypto"
)

func TestRedisCommandClassification(t *testing.T) {
	if !isReadonlyRedis("GET foo") {
		t.Fatal("GET should be readonly")
	}
	if !isMutatingRedis("SET foo bar") {
		t.Fatal("SET should be mutating")
	}
	if hit, _ := lethalRedisBlocked("FLUSHALL"); !hit {
		t.Fatal("FLUSHALL should block")
	}
	if !redisKeysTooBroad("KEYS *") {
		t.Fatal("KEYS * too broad")
	}
	if redisKeysTooBroad("KEYS user:*") {
		t.Fatal("KEYS user:* ok")
	}
}

func TestSQLiteOpenAndPing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()
	s := New()
	dbPath := filepath.Join(dir, "test.db")
	if err := s.SaveDatabase(Database{
		Alias: "local", Engine: "sqlite", DBName: dbPath, AIPolicy: PolicyTrusted,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := s.TestDatabaseConnection("local")
	if err != nil {
		t.Fatal(err)
	}
	if res["ok"] != true {
		t.Fatalf("%v", res)
	}
}

func TestNormalizeEngineExtras(t *testing.T) {
	if normalizeEngine("sqlite3") != "sqlite" {
		t.Fatal(normalizeEngine("sqlite3"))
	}
	if normalizeEngine("redis") != "redis" {
		t.Fatal(normalizeEngine("redis"))
	}
	if !isSQLEngine("sqlite") || isSQLEngine("redis") {
		t.Fatal("isSQLEngine")
	}
}
