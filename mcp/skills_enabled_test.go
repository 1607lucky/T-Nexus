package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUserSkillEnableDisable(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()
	name := "my-custom-skill"
	body := "---\ndescription: custom\ntriggers: [自定义探测]\nenabled: true\n---\n# hi\n"
	if err := k.SaveUserSkill(name, body); err != nil {
		t.Fatal(err)
	}
	cat := k.ListSkillsCatalog()
	found := false
	for _, row := range cat {
		if row["name"] == name {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("enabled skill should appear in MCP catalog")
	}
	hits := k.EvaluateLimit("自定义探测", 5)
	hit := false
	for _, h := range hits {
		if h.Name == name {
			hit = true
			break
		}
	}
	if !hit {
		t.Fatal("enabled skill should match evaluate")
	}
	if err := k.SetUserSkillEnabled(name, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "mcp", "skills-user", name+".md"))
	if !strings.Contains(string(b), "enabled: false") {
		t.Fatalf("frontmatter not updated: %s", b)
	}
	for _, row := range k.ListSkillsCatalog() {
		if row["name"] == name {
			t.Fatal("disabled skill must not appear in MCP catalog")
		}
	}
	for _, h := range k.EvaluateLimit("自定义探测", 5) {
		if h.Name == name {
			t.Fatal("disabled skill must not match evaluate")
		}
	}
	if _, err := k.GetSkillDetail(name, "outline"); err == nil {
		t.Fatal("get_skill should fail when disabled")
	}
	// UI list still shows it
	uiFound := false
	for _, row := range k.ListSkills() {
		if row["name"] == name {
			uiFound = true
			if row["enabled"] != false {
				t.Fatalf("UI list enabled=%v", row["enabled"])
			}
		}
	}
	if !uiFound {
		t.Fatal("UI list should still show disabled skill")
	}
	if err := k.SetUserSkillEnabled(name, true); err != nil {
		t.Fatal(err)
	}
	if _, err := k.GetSkillDetail(name, "outline"); err != nil {
		t.Fatal(err)
	}
}
