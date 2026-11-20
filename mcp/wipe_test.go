package mcp

import (
	"strings"
	"testing"

	"TNexus/crypto"
)

func TestWipeAllCredentialSecretsKeepsLists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	crypto.SetKDFCostForTest(8, 1)
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	s := New()
	if err := s.SaveServer(Server{
		Alias: "web1", Host: "10.0.0.1", User: "root", Port: 22,
		Password: "ssh-secret", AIPolicy: PolicyApproval,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDatabase(Database{
		Alias: "db1", Engine: "mysql", Host: "127.0.0.1", Port: 3306,
		User: "u", Password: "db-secret",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveS3(S3Storage{
		Alias: "oss1", Endpoint: "s3.example.com", Bucket: "b",
		AccessKeyID: "ak", SecretKey: "sk-secret", Region: "cn",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveBuiltinAISettings(BuiltinAISettings{
		Enabled: true, BaseURL: "https://example.com/v1", Model: "m", ApiKey: "sk-ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := crypto.SetMasterPassword("master-pass", "master-pass"); err != nil {
		t.Fatal(err)
	}
	crypto.Lock()

	if err := s.WipeAllCredentialSecrets(); err != nil {
		t.Fatal(err)
	}
	if err := crypto.ResetForgotMasterPassword(); err != nil {
		t.Fatal(err)
	}
	s.ReloadConfigFromDisk()

	servers := s.ListServerRecordsPublic()
	if len(servers) != 1 || servers[0].Alias != "web1" || servers[0].HasPassword {
		t.Fatalf("server list/secret: %+v", servers)
	}
	dbs := s.ListDatabaseRecordsPublic()
	if len(dbs) != 1 || dbs[0].Alias != "db1" || dbs[0].HasPassword {
		t.Fatalf("db list/secret: %+v", dbs)
	}
	s3s := s.ListS3RecordsPublic()
	if len(s3s) != 1 || s3s[0].Alias != "oss1" || s3s[0].HasSecretKey {
		t.Fatalf("s3 list/secret: %+v", s3s)
	}
	ai := s.GetBuiltinAISettings()
	if !ai.Enabled || ai.HasAPIKey {
		t.Fatalf("ai settings: %+v", ai)
	}
	st := crypto.GetStatus()
	if !st.Unlocked || st.HasMasterPassword {
		t.Fatalf("vault after wipe+reset: %+v", st)
	}
	raw := s.listServerRecords()
	if len(raw) != 1 || strings.TrimSpace(raw[0].EncryptedPass) != "" {
		t.Fatalf("encrypted pass should be empty: %+v", raw)
	}
}
