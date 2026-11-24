package servers

import (
	"strings"
	"testing"
)

func TestPrepareSave_NewAndRename(t *testing.T) {
	plan, err := PrepareSave(Record{Alias: " web ", Host: "1.2.3.4", User: "u"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Record.Alias != "web" || plan.Record.Port != 22 {
		t.Fatalf("%+v", plan.Record)
	}
	if plan.Record.AIPolicy != "approval" {
		t.Fatalf("default policy=%q", plan.Record.AIPolicy)
	}
	if plan.Renamed || len(plan.List) != 1 {
		t.Fatalf("plan=%+v", plan)
	}

	list := plan.List
	_, err = PrepareSave(Record{Alias: "web2", PreviousAlias: "web", Host: "1.2.3.4", User: "u"}, list)
	if err != nil {
		t.Fatal(err)
	}
	_, err = PrepareSave(Record{Alias: "web", PreviousAlias: "missing", Host: "1.2.3.4"}, list)
	if err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("err=%v", err)
	}
	list = append(list, Record{Alias: "other"})
	_, err = PrepareSave(Record{Alias: "other", PreviousAlias: "web", Host: "1.2.3.4"}, list)
	if err == nil || !strings.Contains(err.Error(), "占用") {
		t.Fatalf("err=%v", err)
	}
}

func TestPrepareSave_EmptyAlias(t *testing.T) {
	_, err := PrepareSave(Record{}, nil)
	if err == nil || !strings.Contains(err.Error(), "别名") {
		t.Fatalf("err=%v", err)
	}
}
