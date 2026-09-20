package data

import (
	"testing"
)

func TestHostKeyTrustPersist(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	m := NewHostKeyManager()
	if err := m.Trust("10.0.0.1", 22, "SHA256:abc123"); err != nil {
		t.Fatal(err)
	}
	m2 := NewHostKeyManager()
	list := m2.List()
	if len(list) != 1 || list[0].Fingerprint != "SHA256:abc123" {
		t.Fatalf("%+v", list)
	}
	if err := m2.Remove("10.0.0.1", 22); err != nil {
		t.Fatal(err)
	}
	if len(NewHostKeyManager().List()) != 0 {
		t.Fatal("expected empty")
	}
}

func TestHostKeyUnknownParse(t *testing.T) {
	e := &HostKeyUnknownError{Host: "1.2.3.4", Port: 22, Fingerprint: "SHA256:abc="}
	parsed := ParseHostKeyUnknownError(e)
	if parsed == nil || parsed.Host != "1.2.3.4" || parsed.Fingerprint != "SHA256:abc=" {
		t.Fatalf("%+v", parsed)
	}
}
