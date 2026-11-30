package database

import (
	"strings"
	"testing"
)

func TestPrepareSave_MySQL(t *testing.T) {
	plan, err := PrepareSave(Record{
		Alias: "mydb", Engine: "mysql", Host: "127.0.0.1", User: "root", DBName: "app",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Record.Port != 3306 || plan.Record.AIPolicy != "approval" {
		t.Fatalf("%+v", plan.Record)
	}
}

func TestPrepareSave_Validation(t *testing.T) {
	_, err := PrepareSave(Record{Alias: "x", Engine: "oracle"}, nil)
	if err == nil || !strings.Contains(err.Error(), "engine") {
		t.Fatalf("err=%v", err)
	}
	_, err = PrepareSave(Record{Alias: "x", Engine: "sqlite"}, nil)
	if err == nil || !strings.Contains(err.Error(), "SQLite") {
		t.Fatalf("err=%v", err)
	}
	_, err = PrepareSave(Record{Alias: "x", Engine: "redis"}, nil)
	if err == nil || !strings.Contains(err.Error(), "Redis") {
		t.Fatalf("err=%v", err)
	}
	plan, err := PrepareSave(Record{Alias: "x", Engine: "sqlite", DBName: "/tmp/a.db"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Record.Host != "/tmp/a.db" {
		t.Fatalf("host=%s", plan.Record.Host)
	}
}
