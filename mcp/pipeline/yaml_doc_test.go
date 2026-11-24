package pipeline

import (
	"strings"
	"testing"
	"time"
)

func TestMaskAndYAMLRoundTrip(t *testing.T) {
	p := Pipeline{Name: "n", Stages: nil}
	m := Mask(p)
	if m.Stages == nil || len(m.Stages) != 0 {
		t.Fatalf("%+v", m.Stages)
	}
	text, err := MarshalYAMLDoc(Pipeline{
		Name: "demo", Enabled: true, Stages: []Stage{{Name: "s1", Tasks: []Task{{Name: "t1", Type: TaskShell, Script: "echo 1"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseYAMLText(text)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "demo" || !got.Enabled || got.AllowAIRun {
		t.Fatalf("%+v", got)
	}
	_, err = ParseYAMLText("")
	if err == nil || !strings.Contains(err.Error(), "空") {
		t.Fatalf("err=%v", err)
	}
}

func TestUpsertAndRemove(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	plan := UpsertInList(Pipeline{Name: "a", Stages: []Stage{}}, nil, now)
	if plan.Pipeline.ID == "" || plan.Pipeline.CreatedAt == "" {
		t.Fatalf("%+v", plan.Pipeline)
	}
	id := plan.Pipeline.ID
	plan2 := UpsertInList(Pipeline{ID: id, Name: "b", Stages: []Stage{}}, plan.List, now.Add(time.Hour))
	if plan2.Pipeline.Name != "b" || plan2.Pipeline.CreatedAt != plan.Pipeline.CreatedAt {
		t.Fatalf("%+v", plan2.Pipeline)
	}
	out, found := RemoveFromList(plan2.List, id)
	if !found || len(out) != 0 {
		t.Fatalf("found=%v len=%d", found, len(out))
	}
	_, found = RemoveFromList(out, id)
	if found {
		t.Fatal("gone")
	}
}
