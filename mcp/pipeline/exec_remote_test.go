package pipeline

import (
	"strings"
	"testing"

	"TNexus/mcp/storekit"
)

func TestShellQuote(t *testing.T) {
	if ShellQuote("a") != "'a'" {
		t.Fatal(ShellQuote("a"))
	}
	if !strings.Contains(ShellQuote("a'b"), `'"'"'`) {
		t.Fatal(ShellQuote("a'b"))
	}
}

func TestBuildRemoteCommand(t *testing.T) {
	cmd := BuildRemoteCommand("echo hi", "/tmp", map[string]string{"A": "1"})
	if !strings.Contains(cmd, "cd '/tmp'") || !strings.Contains(cmd, "export A='1'") || !strings.HasSuffix(cmd, "echo hi") {
		t.Fatal(cmd)
	}
	if BuildRemoteCommand("ls", "", nil) != "ls" {
		t.Fatal("plain")
	}
}

func TestCheckDirTransferLimits(t *testing.T) {
	if err := CheckDirTransferLimits(1, 10); err != nil {
		t.Fatal(err)
	}
	if err := CheckDirTransferLimits(storekit.TransferMaxFiles+1, 1); err == nil {
		t.Fatal("files")
	}
	if err := CheckDirTransferLimits(1, storekit.TransferMaxBytes+1); err == nil {
		t.Fatal("bytes")
	}
}
