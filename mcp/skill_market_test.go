package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstallSkillFromURL_SHA256(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()
	s := &Service{knowledge: k}

	body := []byte("---\nname: url-skill-demo\ndescription: demo\ntriggers: [demo]\n---\n\n# demo\n")
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	if _, err := s.InstallSkillFromURL(srv.URL+"/demo.md", "deadbeef", false); err == nil {
		t.Fatal("expected sha mismatch")
	} else if !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("unexpected err: %v", err)
	}

	res, err := s.InstallSkillFromURL(srv.URL+"/demo.md", want, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Name != "url-skill-demo" || res.SHA256 != want {
		t.Fatalf("got %+v", res)
	}
	if !k.UserSkillExists("url-skill-demo") {
		t.Fatal("skill not saved")
	}
}

func TestInstallSkillMarketItem_Embedded(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()
	s := &Service{knowledge: k}
	res, err := s.InstallSkillMarketItem("pack-release-checklist", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Name != "release-checklist" {
		t.Fatalf("name=%s", res.Name)
	}
	got, err := k.GetSkill("release-checklist")
	if err != nil || !strings.Contains(got, "发布检查清单") {
		t.Fatalf("body=%q err=%v", got, err)
	}
	list := s.ListSkillMarket()
	found := false
	for _, it := range list {
		if it.ID == "pack-release-checklist" && it.Installed {
			found = true
		}
	}
	if !found {
		t.Fatal("market item should be marked installed")
	}
}
