package mcp

import (
	"fmt"
	"os"
	"strings"

	"TNexus/crypto"
	"TNexus/data"

	"gopkg.in/yaml.v3"
)

// Database 数据库登记（密码加密落盘，MCP 永不回传明文）
type Database struct {
	Alias         string   `yaml:"alias" json:"alias"`
	Name          string   `yaml:"name,omitempty" json:"name,omitempty"`
	Engine        string   `yaml:"engine" json:"engine"` // mysql | postgres | redis | sqlite
	Host          string   `yaml:"host" json:"host"`
	Port          int      `yaml:"port,omitempty" json:"port,omitempty"`
	User          string   `yaml:"user" json:"user"`
	DBName        string   `yaml:"database,omitempty" json:"database,omitempty"` // sqlite=文件路径；redis=库号
	SSLMode       string   `yaml:"sslMode,omitempty" json:"sslMode,omitempty"`
	EncryptedPass string   `yaml:"encryptedPassword,omitempty" json:"-"`
	AIPolicy      string   `yaml:"aiPolicy" json:"aiPolicy"`
	AIAllowlist   []string `yaml:"aiAllowlist,omitempty" json:"aiAllowlist,omitempty"`
	// AIPermissions AI 可执行的操作权限：select|insert|update|delete|ddl；未勾选则 MCP 拒绝对应语句
	AIPermissions []string `yaml:"aiPermissions,omitempty" json:"aiPermissions,omitempty"`
	ReadOnly      bool     `yaml:"readOnly,omitempty" json:"readOnly,omitempty"`
	Tags          []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Password      string   `yaml:"-" json:"password,omitempty"`
	HasPassword   bool     `yaml:"-" json:"hasPassword"`
	PreviousAlias string   `yaml:"-" json:"previousAlias,omitempty"`
}

type databasesFileData struct {
	Databases []Database `yaml:"databases"`
}

func normalizeEngine(e string) string {
	switch strings.ToLower(strings.TrimSpace(e)) {
	case "postgres", "postgresql", "pg":
		return "postgres"
	case "mysql", "mariadb":
		return "mysql"
	case "redis":
		return "redis"
	case "sqlite", "sqlite3":
		return "sqlite"
	default:
		return strings.ToLower(strings.TrimSpace(e))
	}
}

func defaultDBPort(engine string) int {
	switch normalizeEngine(engine) {
	case "postgres":
		return 5432
	case "redis":
		return 6379
	case "sqlite":
		return 0
	default:
		return 3306
	}
}

func isSQLEngine(engine string) bool {
	switch normalizeEngine(engine) {
	case "mysql", "postgres", "sqlite":
		return true
	default:
		return false
	}
}

func (s *Service) listDatabaseRecords() []Database {
	root, err := homeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(join(root, databasesFile))
	if err != nil {
		return nil
	}
	var f databasesFileData
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	return f.Databases
}

func publicDatabase(db Database) Database {
	out := db
	out.EncryptedPass = ""
	out.Password = ""
	out.HasPassword = db.EncryptedPass != ""
	out.Engine = normalizeEngine(db.Engine)
	return out
}

func (s *Service) ListDatabaseRecordsPublic() []Database {
	list := s.listDatabaseRecords()
	out := make([]Database, 0, len(list))
	for _, db := range list {
		out = append(out, publicDatabase(db))
	}
	return out
}

func (s *Service) databaseByAlias(alias string) (Database, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return Database{}, wrapErr("[notfound]", "db 别名不能为空")
	}
	for _, db := range s.listDatabaseRecords() {
		if strings.EqualFold(db.Alias, alias) {
			return db, nil
		}
	}
	return Database{}, wrapErr("[notfound]", "未找到数据库别名 "+alias)
}

func (s *Service) SaveDatabase(in Database) error {
	in.Alias = strings.TrimSpace(in.Alias)
	if in.Alias == "" {
		in.Alias = strings.TrimSpace(in.Name)
	}
	if in.Alias == "" {
		return wrapErr("", "请填写数据库别名")
	}
	in.Engine = normalizeEngine(in.Engine)
	switch in.Engine {
	case "mysql", "postgres", "redis", "sqlite":
	default:
		return wrapErr("", "engine 仅支持 mysql / postgres / redis / sqlite")
	}
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.DBName = strings.TrimSpace(in.DBName)
	switch in.Engine {
	case "sqlite":
		// Host 或 database 填文件路径
		if in.DBName == "" {
			in.DBName = in.Host
		}
		if in.DBName == "" {
			return wrapErr("", "SQLite 请填写数据库文件路径（database 字段）")
		}
		in.Host = in.DBName
	case "redis":
		if in.Host == "" {
			return wrapErr("", "请填写 Redis 主机")
		}
	default:
		if in.Host == "" || in.User == "" {
			return wrapErr("", "请填写主机与用户")
		}
	}
	if in.Port <= 0 {
		in.Port = defaultDBPort(in.Engine)
	}
	if in.AIPolicy == "" {
		in.AIPolicy = PolicyDisabled
	}
	in.AIPolicy = normalizePolicy(in.AIPolicy)
	in.AIPermissions = normalizeDBPermissions(in.AIPermissions)
	// readOnly 由写权限推导：未授予任何写类权限则视为只读账号
	in.ReadOnly = !dbHasWritePermission(in.AIPermissions)
	in.SSLMode = strings.TrimSpace(in.SSLMode)
	if in.SSLMode == "" {
		if in.Engine == "postgres" {
			in.SSLMode = "disable"
		}
	}

	list := s.listDatabaseRecords()
	prevKey := strings.TrimSpace(in.PreviousAlias)
	if prevKey == "" {
		prevKey = in.Alias
	}
	in.PreviousAlias = ""
	var prev *Database
	prevIdx := -1
	for i := range list {
		if list[i].Alias == prevKey {
			prev = &list[i]
			prevIdx = i
			break
		}
	}
	if prevKey != in.Alias {
		for _, db := range list {
			if db.Alias == in.Alias {
				return wrapErr("", "别名已被占用："+in.Alias)
			}
		}
		if prev == nil {
			return wrapErr("[notfound]", "原数据库不存在："+prevKey)
		}
	}
	if strings.TrimSpace(in.Password) != "" {
		enc, err := crypto.EncryptText(in.Password)
		if err != nil {
			return err
		}
		in.EncryptedPass = enc
	} else if prev != nil {
		in.EncryptedPass = prev.EncryptedPass
	}
	in.Password = ""

	if prevIdx >= 0 {
		list[prevIdx] = in
	} else {
		list = append(list, in)
	}
	if prevKey != in.Alias {
		s.dropOwnedDB(prevKey)
		if s.tokens != nil {
			_ = s.tokens.RenameDatabaseAlias(prevKey, in.Alias)
		}
	}
	s.dropOwnedDB(in.Alias)
	return s.writeDatabases(list)
}

func (s *Service) DeleteDatabase(alias string) error {
	alias = strings.TrimSpace(alias)
	list := s.listDatabaseRecords()
	out := make([]Database, 0, len(list))
	for _, db := range list {
		if db.Alias == alias {
			continue
		}
		out = append(out, db)
	}
	s.dropOwnedDB(alias)
	return s.writeDatabases(out)
}

func (s *Service) writeDatabases(list []Database) error {
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(databasesFileData{Databases: list})
	if err != nil {
		return err
	}
	if err := data.WriteFileAtomic(join(root, databasesFile), b, 0600); err != nil {
		return err
	}
	return nil
}

func (s *Service) decryptDBPassword(db Database) (string, error) {
	if db.EncryptedPass == "" {
		return "", nil
	}
	plain, err := crypto.DecryptText(db.EncryptedPass)
	if err != nil {
		return "", fmt.Errorf("解密数据库密码失败: %w", err)
	}
	return plain, nil
}
