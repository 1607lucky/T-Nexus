package builtinai

import "testing"

func TestParseToolArgsJSON(t *testing.T) {
	if m, ok := ParseToolArgsJSON("").(map[string]any); !ok || len(m) != 0 {
		t.Fatal("empty")
	}
	if m, ok := ParseToolArgsJSON("{").(map[string]any); !ok || len(m) != 0 {
		t.Fatal("bad json")
	}
	v := ParseToolArgsJSON(`{"a":1}`)
	m, ok := v.(map[string]any)
	if !ok || m["a"].(float64) != 1 {
		t.Fatalf("%+v", v)
	}
}
