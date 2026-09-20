package app

import "testing"

func TestDetectMacAppPath(t *testing.T) {
	got := detectMacAppPath("/Applications/T-Nexus.app/Contents/MacOS/T-Nexus")
	want := "/Applications/T-Nexus.app"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatVersionDisplay(t *testing.T) {
	if formatVersionDisplay("0.1.0") != "v0.1.0" {
		t.Fatal(formatVersionDisplay("0.1.0"))
	}
	if formatVersionDisplay("v1.2.3") != "v1.2.3" {
		t.Fatal(formatVersionDisplay("v1.2.3"))
	}
}
