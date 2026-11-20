package mcp

import (
	"os"
	"strings"

	"TNexus/data"
)

// WipeAllCredentialSecrets 清空全部凭据密文，保留连接/条目列表与元数据。
// 忘记主密码重置时调用：此时可能仍锁定，故只擦除密文字段/不可恢复的整文件密文，不依赖解密。
// 之后旧 DEK 密文不可再解；调用方应再换新 DEK。
func (s *Service) WipeAllCredentialSecrets() error {
	list := s.listServerRecords()
	for i := range list {
		list[i].EncryptedPass = ""
		list[i].EncryptedKeyPass = ""
		list[i].Proxy.EncryptedPassword = ""
		s.dropOwnedSSH(list[i].Alias)
	}
	if err := s.writeServers(list); err != nil {
		return err
	}
	dbs := s.listDatabaseRecords()
	for i := range dbs {
		dbs[i].EncryptedPass = ""
		s.dropOwnedDB(dbs[i].Alias)
	}
	if err := s.writeDatabases(dbs); err != nil {
		return err
	}
	s3list := s.listS3Records()
	for i := range s3list {
		s3list[i].EncryptedSecretKey = ""
	}
	if err := s.writeS3(s3list); err != nil {
		return err
	}
	s.closeAllDB()
	s.closeAllSSH()
	if s.vault != nil {
		if err := s.vault.WipeAllSecrets(); err != nil {
			return err
		}
	}
	if s.sensitive != nil {
		if err := s.sensitive.WipeAllSecrets(); err != nil {
			return err
		}
	}
	if err := s.wipeBuiltinAIAPIKey(); err != nil {
		return err
	}
	if err := s.wipeSettingsProxySecret(); err != nil {
		return err
	}
	if err := s.wipeWebWebhookSecrets(); err != nil {
		return err
	}
	// 整文件 DEK 密封的数据在锁定下无法改写为「去密文保留结构」，直接丢弃以免新 DEK 下误用残片
	s.discardOpaqueSecureBlobs()
	return nil
}

func (s *Service) wipeBuiltinAIAPIKey() error {
	st := loadBuiltinAISettings()
	if strings.TrimSpace(st.EncryptedAPIKey) == "" {
		return nil
	}
	st.EncryptedAPIKey = ""
	st.ApiKey = ""
	return saveBuiltinAISettings(st)
}

func (s *Service) wipeSettingsProxySecret() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(s.settings.Proxy.EncryptedPassword) == "" {
		return nil
	}
	s.settings.Proxy.EncryptedPassword = ""
	s.settings.Proxy.Password = ""
	return saveSettings(s.settings)
}

func (s *Service) wipeWebWebhookSecrets() error {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.webUsers == nil {
		return nil
	}
	changed := false
	for i := range s.webUsers.users {
		if strings.TrimSpace(s.webUsers.users[i].WebhookSecretEnc) == "" {
			continue
		}
		s.webUsers.users[i].WebhookSecretEnc = ""
		changed = true
	}
	if !changed {
		return nil
	}
	return s.webUsers.saveLocked()
}

func (s *Service) discardOpaqueSecureBlobs() {
	root, err := homeDir()
	if err != nil {
		return
	}
	names := []string{
		pipelinesEncFile, pipelinesFile,
		pipelineGuardsEncFile, pipelineGuardsFile,
		pipelineRunsEncFile, pipelineRunsFile,
		builtinAISessionsFile, builtinAISessionsLegacy,
	}
	for _, name := range names {
		p := join(root, name)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			data.AppLogf("[wipe] 删除 %s 失败: %v", name, err)
		}
	}
	s.pipelineRunMu.Lock()
	s.pipelineRuns = map[string]*PipelineRun{}
	s.pipelineRunsHydrated = false
	s.pipelineRunMu.Unlock()
	if s.builtinAI != nil {
		s.ClearBuiltinAISessionsOnLock()
	}
}
