package mcp

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportExportAgentSkillsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()

	// Agent Skills 目录布局
	src := filepath.Join(dir, "pkg", "demo-skill")
	if err := os.MkdirAll(src, 0700); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: Demo Skill!\ndescription: Do demo when user says demo\n---\n\n# Demo\n\nSteps here.\n"
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := k.ImportSkillsFromPath(filepath.Join(dir, "pkg"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Imported) != 1 || res.Imported[0] != "demo-skill" {
		t.Fatalf("imported=%v", res.Imported)
	}
	got, err := k.GetSkill("demo-skill")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "description:") || !strings.Contains(got, "Steps here") {
		t.Fatalf("body=%s", got)
	}

	zipPath := filepath.Join(dir, "out.zip")
	if err := k.ExportUserSkillsZip(zipPath, []string{"demo-skill"}); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	found := false
	for _, f := range zr.File {
		if f.Name == "demo-skill/SKILL.md" {
			found = true
		}
	}
	if !found {
		t.Fatal("zip missing demo-skill/SKILL.md")
	}
}

func TestImportZipAndPlainMd(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()

	md := filepath.Join(dir, "plain-runbook.md")
	if err := os.WriteFile(md, []byte("# Plain\n\nDo stuff\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := k.ImportSkillsFromPath(md, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Imported) != 1 || res.Imported[0] != "plain-runbook" {
		t.Fatalf("imported=%v", res.Imported)
	}

	// zip with Agent Skills layout
	zipPath := filepath.Join(dir, "pack.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("other-skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("---\ndescription: other\n---\n\n# Other\n"))
	_ = zw.Close()
	_ = f.Close()

	res2, err := k.ImportSkillsFromPath(zipPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Imported) != 1 || res2.Imported[0] != "other-skill" {
		t.Fatalf("imported=%v", res2.Imported)
	}
}

func TestImportSkipsBuiltinAndRespectsOverwrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()
	builtins := builtinSkills()
	if len(builtins) == 0 {
		t.Skip("no builtins")
	}
	name := builtins[0].Name
	md := filepath.Join(dir, name+".md")
	_ = os.WriteFile(md, []byte("---\ndescription: x\n---\n# x\n"), 0600)
	res, err := k.ImportSkillsFromPath(md, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) == 0 {
		t.Fatal("expected skip builtin")
	}

	user := filepath.Join(dir, "mine.md")
	_ = os.WriteFile(user, []byte("---\ndescription: v1\n---\n# v1\n"), 0600)
	if _, err := k.ImportSkillsFromPath(user, false); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(user, []byte("---\ndescription: v2\n---\n# v2\n"), 0600)
	res2, _ := k.ImportSkillsFromPath(user, false)
	if len(res2.Skipped) == 0 {
		t.Fatal("expected skip without overwrite")
	}
	res3, _ := k.ImportSkillsFromPath(user, true)
	if len(res3.Overwritten) != 1 {
		t.Fatalf("overwritten=%v", res3.Overwritten)
	}
	body, _ := k.GetSkill("mine")
	if !strings.Contains(body, "v2") {
		t.Fatalf("body=%s", body)
	}
}
