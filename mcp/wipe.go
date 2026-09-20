package mcp

// WipeAllCredentialSecrets 清空全部凭据密文（服务器/数据库密码、凭据库、敏感捕获），
// 保留列表与元数据。忘记主密码重置时调用；之后旧 DEK 密文不可再解密。
func (s *Service) WipeAllCredentialSecrets() error {
	list := s.listServerRecords()
	for i := range list {
		list[i].EncryptedPass = ""
		list[i].EncryptedKeyPass = ""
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
	return nil
}
