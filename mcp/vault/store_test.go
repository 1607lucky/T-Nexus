package vault

import "testing"

func TestListMetaSkipsRedactionCaptures(t *testing.T) {
	v := &Vault{items: []Item{
		{ID: "sv_x", Kind: "credential", Public: map[string]string{"rule": "bearer_token"}},
		{ID: "vs_ok", Kind: "redis_conn", Label: "Redis", ServerAlias: "web1"},
	}}
	out := v.ListMeta("")
	if len(out) != 1 || out[0]["id"] != "vs_ok" {
		t.Fatalf("got %+v", out)
	}
}
