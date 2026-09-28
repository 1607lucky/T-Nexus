package mcp

import "testing"

func TestValidateRegexPattern(t *testing.T) {
	if err := ValidateRegexPattern(""); err == nil {
		t.Fatal("empty should fail")
	}
	if err := ValidateRegexPattern(`(?i)\brm\s+-rf\s+/tmp/`); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRegexPattern(`[invalid`); err == nil {
		t.Fatal("bad regex should fail")
	}
	res := ValidateRegexPatterns([]string{`^ok$`, `[bad`, ""})
	if len(res) != 3 || !res[0]["ok"].(bool) || res[1]["ok"].(bool) || res[2]["ok"].(bool) {
		t.Fatalf("%v", res)
	}
}
