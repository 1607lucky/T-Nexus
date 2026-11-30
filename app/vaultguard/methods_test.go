package vaultguard

import "testing"

func TestVaultGuardedMethodsNonEmpty(t *testing.T) {
	list := Methods()
	if len(list) < 10 {
		t.Fatalf("guarded methods too few: %d", len(list))
	}
	seen := map[string]bool{}
	for _, m := range list {
		if m == "" {
			t.Fatal("empty method name")
		}
		if seen[m] {
			t.Fatalf("duplicate guarded method %q", m)
		}
		seen[m] = true
	}
	for _, need := range []string{"SaveServer", "SaveMCPSettings", "StartBuiltinAIChat"} {
		if !seen[need] {
			t.Fatalf("missing guarded method %s", need)
		}
	}
}
