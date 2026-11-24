package clients

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJSONUpsertAndHasServer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	if HasServer(path) {
		t.Fatal("missing file")
	}
	if err := UpsertServer(path, map[string]any{"url": "http://127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if !HasServer(path) {
		t.Fatal("expect linked")
	}
	root, err := ReadJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	servers := ServersMap(root)
	if _, ok := servers[ServerKey]; !ok {
		t.Fatal("key")
	}
	if err := RemoveServer(path); err != nil {
		t.Fatal(err)
	}
	if HasServer(path) {
		t.Fatal("removed")
	}
	_ = os.WriteFile(path, []byte("{"), 0o600)
	if _, err := ReadJSON(path); err == nil {
		t.Fatal("bad json")
	}
}
