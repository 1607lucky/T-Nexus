package policy

import (
	"strings"
	"testing"
)

func TestPipelineRemoteDenied(t *testing.T) {
	if why := PipelineRemoteDenied(Disabled, "web"); !strings.Contains(why, "disabled") {
		t.Fatalf("disabled=%q", why)
	}
	if why := PipelineRemoteDenied(Readonly, "web"); why == "" {
		t.Fatal("readonly")
	}
	if why := PipelineRemoteDenied(Trusted, "web"); why != "" {
		t.Fatalf("trusted=%q", why)
	}
	if why := PipelineRemoteDenied(Approval, "db"); why != "" {
		t.Fatalf("approval=%q", why)
	}
}
