package paging

import "testing"

func TestWindow(t *testing.T) {
	if l, o := Window(nil, nil); l != DefaultLimit || o != 0 {
		t.Fatalf("default got %d %d", l, o)
	}
	negL, negO := -5, -1
	if l, o := Window(&negL, &negO); l != DefaultLimit || o != 0 {
		t.Fatalf("neg got %d %d", l, o)
	}
	big := MaxLimit + 100
	if l, _ := Window(&big, nil); l != MaxLimit {
		t.Fatalf("cap got %d", l)
	}
}

func TestMatchKeywordsAndTag(t *testing.T) {
	if !MatchKeywords("  ", "anything") {
		t.Fatal("empty query")
	}
	if !MatchKeywords("WEB prod", "web-prod", "10.0.0.1") {
		t.Fatal("want match")
	}
	if MatchKeywords("web staging", "web-prod") {
		t.Fatal("should miss")
	}
	if !HasTag([]string{"Prod", "web"}, "prod") {
		t.Fatal("tag case")
	}
	if HasTag([]string{"production"}, "prod") {
		t.Fatal("partial tag should not match")
	}
}

func TestSlice(t *testing.T) {
	items := []map[string]any{{"i": 0}, {"i": 1}, {"i": 2}}
	out := Slice(items, 1, 1)
	if out["total"] != 3 || out["returned"] != 1 || out["hasMore"] != true {
		t.Fatalf("%v", out)
	}
	got := out["items"].([]map[string]any)
	if got[0]["i"] != 1 {
		t.Fatalf("page item %v", got)
	}
}
