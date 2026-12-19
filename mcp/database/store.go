package database

import (
	"fmt"
	"os"
	"strings"

	"TNexus/crypto"
	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const File = "databases.yaml"

// Record 数据库登记（密码加密落盘，MCP 永不回传明文）
type Record struct {
	Alias         string   `yaml:"alias" json:"alias"`
	Name          string   `yaml:"name,omitempty" json:"name,omitempty"`
	Engine        string   `yaml:"engine" json:"engine"`
	Host          string   `yaml:"host" json:"host"`
	Port          int      `yaml:"port,omitempty" json:"port,omitempty"`
	User          string   `yaml:"user" json:"user"`
	DBName        string   `yaml:"database,omitempty" json:"database,omitempty"`
	SSLMode       string   `yaml:"sslMode,omitempty" json:"sslMode,omitempty"`
	SSHTunnel     string   `yaml:"sshTunnel,omitempty" json:"sshTunnel,omitempty"`
	EncryptedPass string   `yaml:"encryptedPassword,omitempty" json:"-"`
	AIPolicy      string   `yaml:"aiPolicy" json:"aiPolicy"`
	AIAllowlist   []string `yaml:"aiAllowlist,omitempty" json:"aiAllowlist,omitempty"`
	AIPermissions []string `yaml:"aiPermissions,omitempty" json:"aiPermissions,omitempty"`
	ReadOnly      bool     `yaml:"readOnly,omitempty" json:"readOnly,omitempty"`
	Tags          []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Password      string   `yaml:"-" json:"password,omitempty"`
	HasPassword   bool     `yaml:"-" json:"hasPassword"`
	PreviousAlias string   `yaml:"-" json:"previousAlias,omitempty"`
}

type fileData struct {
	Databases []Record `yaml:"databases"`
}

// NormalizeEngine 引擎名归一
func NormalizeEngine(e string) string {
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

// DefaultPort 默认端口
func DefaultPort(engine string) int {
	switch NormalizeEngine(engine) {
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

// IsSQL 是否 SQL 引擎
func IsSQL(engine string) bool {
	switch NormalizeEngine(engine) {
	case "mysql", "postgres", "sqlite":
		return true
	default:
		return false
	}
}

// LoadAll 读取全部登记
func LoadAll() []Record {
	root, err := storekit.HomeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(storekit.Join(root, File))
	if err != nil {
		return nil
	}
	var f fileData
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	return f.Databases
}

// WriteAll 写回
func WriteAll(list []Record) error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(fileData{Databases: list})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, File), b, 0600)
}

// Public 对外视图（去密文）
func Public(db Record) Record {
	out := db
	out.EncryptedPass = ""
	out.Password = ""
	out.HasPassword = db.EncryptedPass != ""
	out.Engine = NormalizeEngine(db.Engine)
	return out
}

// DecryptPassword 解密密码
func DecryptPassword(db Record) (string, error) {
	if db.EncryptedPass == "" {
		return "", nil
	}
	plain, err := crypto.DecryptText(db.EncryptedPass)
	if err != nil {
		return "", fmt.Errorf("解密数据库密码失败: %w", err)
	}
	return plain, nil
}
