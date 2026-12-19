package servers

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"

	sshx "TNexus/connector/ssh"
	"TNexus/crypto"
	"TNexus/data"
	"TNexus/mcp/proxysettings"
	"TNexus/mcp/storekit"
	"TNexus/netproxy"

	"gopkg.in/yaml.v3"
)

const File = "servers.yaml"

// Record 服务器登记（密码加密落盘，API/MCP 永不回传明文）
type Record struct {
	Alias            string                 `yaml:"alias" json:"alias"`
	Name             string                 `yaml:"name,omitempty" json:"name,omitempty"`
	Host             string                 `yaml:"host,omitempty" json:"host,omitempty"`
	Port             int                    `yaml:"port,omitempty" json:"port,omitempty"`
	User             string                 `yaml:"user,omitempty" json:"user,omitempty"`
	OS               string                 `yaml:"os,omitempty" json:"os,omitempty"`
	KeyFile          string                 `yaml:"keyFile,omitempty" json:"keyFile,omitempty"`
	EncryptedPass    string                 `yaml:"encryptedPassword,omitempty" json:"-"`
	EncryptedKeyPass string                 `yaml:"encryptedKeyPass,omitempty" json:"-"`
	AIPolicy         string                 `yaml:"aiPolicy" json:"aiPolicy"`
	AIAllowlist      []string               `yaml:"aiAllowlist,omitempty" json:"aiAllowlist,omitempty"`
	AIAllowSudo      bool                   `yaml:"aiAllowSudo,omitempty" json:"aiAllowSudo,omitempty"`
	Tags             []string               `yaml:"tags,omitempty" json:"tags,omitempty"`
	JumpHost         string                 `yaml:"jumpHost,omitempty" json:"jumpHost,omitempty"`
	Proxy            proxysettings.Settings `yaml:"proxy,omitempty" json:"proxy"`
	Password         string                 `yaml:"-" json:"password,omitempty"`
	KeyPassphrase    string                 `yaml:"-" json:"keyPassphrase,omitempty"`
	HasPassword      bool                   `yaml:"-" json:"hasPassword"`
	HasKeyPassphrase bool                   `yaml:"-" json:"hasKeyPassphrase"`
	PreviousAlias    string                 `yaml:"-" json:"previousAlias,omitempty"`
}

type fileData struct {
	Servers []Record `yaml:"servers"`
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
	return f.Servers
}

// WriteAll 写回
func WriteAll(list []Record) error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(fileData{Servers: list})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, File), b, 0600)
}

// Public 对外视图（无密文）
func Public(srv Record) Record {
	out := srv
	out.EncryptedPass = ""
	out.EncryptedKeyPass = ""
	out.Password = ""
	out.KeyPassphrase = ""
	out.HasPassword = srv.EncryptedPass != ""
	out.HasKeyPassphrase = srv.EncryptedKeyPass != ""
	out.Proxy = srv.Proxy.PublicView()
	return out
}

// ToCred 解密为 SSH 凭据
func (srv Record) ToCred() (sshx.Cred, error) {
	pass, err := crypto.DecryptText(srv.EncryptedPass)
	if err != nil {
		return sshx.Cred{}, fmt.Errorf("解密密码失败: %w", err)
	}
	keyPass, err := crypto.DecryptText(srv.EncryptedKeyPass)
	if err != nil {
		return sshx.Cred{}, fmt.Errorf("解密私钥口令失败: %w", err)
	}
	port := srv.Port
	if port <= 0 {
		port = 22
	}
	return sshx.Cred{
		Host:            srv.Host,
		Port:            port,
		User:            srv.User,
		Password:        pass,
		KeyFile:         srv.KeyFile,
		KeyPass:         keyPass,
		HostKeyCallback: data.GlobalHostKeyManager().Callback(),
	}, nil
}

// ProxyDialContext 服务器级代理 Dial（未配置则 nil）
func (srv Record) ProxyDialContext() func(context.Context, string, string) (net.Conn, error) {
	rt := srv.Proxy.ToRuntime()
	if strings.ToLower(strings.TrimSpace(rt.Mode)) != netproxy.ModeManual {
		return nil
	}
	if strings.TrimSpace(rt.Host) == "" || rt.Port <= 0 {
		return nil
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		return netproxy.DialWith(ctx, rt, network, address)
	}
}
