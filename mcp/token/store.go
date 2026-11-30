package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

const File = "tokens.yaml"

// Token 作用域令牌（只存 SHA256）
type Token struct {
	ID        string   `yaml:"id" json:"id"`
	Name      string   `yaml:"name" json:"name"`
	Client    string   `yaml:"client" json:"client"`
	Hash      string   `yaml:"hash,omitempty" json:"-"`
	Servers   []string `yaml:"servers,omitempty" json:"servers"`
	Databases []string `yaml:"databases,omitempty" json:"databases"`
	CIDRs     []string `yaml:"cidrs,omitempty" json:"cidrs"`
	// DeniedTools 按工具名禁用（比整档策略更细）；空=不额外禁
	DeniedTools []string `yaml:"deniedTools,omitempty" json:"deniedTools,omitempty"`
	CreatedAt   string   `yaml:"createdAt" json:"createdAt"`
	LastUsedAt  string   `yaml:"lastUsedAt,omitempty" json:"lastUsedAt,omitempty"`
	// Calls 累计工具调用次数（用于识别僵尸 Token 与用量观察）
	Calls int64 `yaml:"calls,omitempty" json:"calls"`
}

// IssuedToken 签发响应：Plaintext 仅返回一次
type IssuedToken struct {
	Token
	Plaintext string `json:"token"`
}

type IssueOpts struct {
	Name      string   `json:"name"`
	Client    string   `json:"client"`
	Servers   []string `json:"servers"`
	Databases []string `json:"databases"`
	CIDRs     []string `json:"cidrs"`
}

type UpdateTokenOpts struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Servers     []string `json:"servers"`
	Databases   []string `json:"databases"`
	CIDRs       []string `json:"cidrs"`
	DeniedTools []string `json:"deniedTools"`
}

type tokenFile struct {
	Tokens []Token `yaml:"tokens"`
}

type TokenStore struct {
	mu     sync.Mutex
	tokens []Token
}

func Load() *TokenStore {
	st := &TokenStore{}
	_ = st.reload()
	return st
}

func tokensPath() (string, error) {
	root, err := storekit.HomeDir()
	if err != nil {
		return "", err
	}
	return storekit.Join(root, File), nil
}

func (st *TokenStore) reload() error {
	path, err := tokensPath()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			st.tokens = nil
			return nil
		}
		return err
	}
	var f tokenFile
	if err := yaml.Unmarshal(b, &f); err != nil {
		return err
	}
	for i := range f.Tokens {
		if len(f.Tokens[i].CIDRs) == 0 {
			f.Tokens[i].CIDRs = []string{"127.0.0.1/32"}
		}
	}
	st.tokens = f.Tokens
	return nil
}

func (st *TokenStore) saveLocked() error {
	path, err := tokensPath()
	if err != nil {
		return err
	}
	out := make([]Token, len(st.tokens))
	copy(out, st.tokens)
	b, err := yaml.Marshal(tokenFile{Tokens: out})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(path, b, 0600)
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func (st *TokenStore) List() []Token {
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	out := make([]Token, len(st.tokens))
	for i, t := range st.tokens {
		t.Hash = ""
		out[i] = t
	}
	return out
}

func (st *TokenStore) Get(id string) (Token, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	for _, t := range st.tokens {
		if t.ID == id {
			t.Hash = ""
			return t, true
		}
	}
	return Token{}, false
}

func normalizeCIDRs(cidrs []string) ([]string, error) {
	var out []string
	for _, c := range cidrs {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if !strings.Contains(c, "/") {
			if ip := net.ParseIP(c); ip != nil {
				if ip.To4() != nil {
					c = c + "/32"
				} else {
					c = c + "/128"
				}
			}
		}
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			return nil, fmt.Errorf("无效 CIDR: %s", c)
		}
		if isPublicCIDR(n) {
			return nil, fmt.Errorf("不允许公网 CIDR: %s", c)
		}
		out = append(out, n.String())
	}
	if len(out) == 0 {
		out = []string{"127.0.0.1/32"}
	}
	return out, nil
}

func isPublicCIDR(n *net.IPNet) bool {
	ip := n.IP
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return false
	}
	ones, bits := n.Mask.Size()
	if ones == 0 && bits > 0 {
		return true
	}
	return !ip.IsLoopback() && !ip.IsPrivate()
}

func (st *TokenStore) Issue(opts IssueOpts) (IssuedToken, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	opts.Name = strings.TrimSpace(opts.Name)
	opts.Client = strings.TrimSpace(opts.Client)
	if opts.Name == "" {
		opts.Name = "Token"
	}
	if opts.Client == "" {
		opts.Client = "manual"
	}
	cidrs, err := normalizeCIDRs(opts.CIDRs)
	if err != nil {
		return IssuedToken{}, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return IssuedToken{}, err
	}
	plain := "tnx_" + base64.RawURLEncoding.EncodeToString(raw)
	tok := Token{
		ID:        "tok_" + uuid.NewString()[:8],
		Name:      opts.Name,
		Client:    opts.Client,
		Hash:      hashToken(plain),
		Servers:   trimList(opts.Servers),
		Databases: trimList(opts.Databases),
		CIDRs:     cidrs,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	st.tokens = append(st.tokens, tok)
	if err := st.saveLocked(); err != nil {
		return IssuedToken{}, err
	}
	pub := tok
	pub.Hash = ""
	return IssuedToken{Token: pub, Plaintext: plain}, nil
}

func trimList(in []string) []string {
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (st *TokenStore) Update(opts UpdateTokenOpts) (Token, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	id := strings.TrimSpace(opts.ID)
	for i := range st.tokens {
		if st.tokens[i].ID != id {
			continue
		}
		if name := strings.TrimSpace(opts.Name); name != "" {
			st.tokens[i].Name = name
		}
		st.tokens[i].Servers = trimList(opts.Servers)
		st.tokens[i].Databases = trimList(opts.Databases)
		st.tokens[i].DeniedTools = trimList(opts.DeniedTools)
		cidrs, err := normalizeCIDRs(opts.CIDRs)
		if err != nil {
			return Token{}, err
		}
		st.tokens[i].CIDRs = cidrs
		if err := st.saveLocked(); err != nil {
			return Token{}, err
		}
		out := st.tokens[i]
		out.Hash = ""
		return out, nil
	}
	return Token{}, fmt.Errorf("token 不存在")
}

func (st *TokenStore) Revoke(id string) (Token, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	id = strings.TrimSpace(id)
	for i, t := range st.tokens {
		if t.ID != id {
			continue
		}
		st.tokens = append(st.tokens[:i], st.tokens[i+1:]...)
		if err := st.saveLocked(); err != nil {
			return Token{}, err
		}
		t.Hash = ""
		return t, nil
	}
	return Token{}, fmt.Errorf("token 不存在")
}

func (st *TokenStore) RevokeByClient(client string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	client = strings.TrimSpace(client)
	next := make([]Token, 0, len(st.tokens))
	for _, t := range st.tokens {
		if strings.EqualFold(t.Client, client) {
			continue
		}
		next = append(next, t)
	}
	st.tokens = next
	return st.saveLocked()
}

func (st *TokenStore) EnsureClient(name, client string) (IssuedToken, error) {
	st.mu.Lock()
	for _, t := range st.tokens {
		if strings.EqualFold(t.Client, client) {
			st.mu.Unlock()
			return IssuedToken{}, nil
		}
	}
	st.mu.Unlock()
	return st.Issue(IssueOpts{Name: name, Client: client})
}

func renameInList(list []string, oldAlias, newAlias string) ([]string, bool) {
	changed := false
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s == oldAlias {
			out = append(out, newAlias)
			changed = true
			continue
		}
		out = append(out, s)
	}
	return out, changed
}

// RenameServerAlias Token 可见服务器列表跟随改名
func (st *TokenStore) RenameServerAlias(oldAlias, newAlias string) error {
	return st.renameAliasInScope(oldAlias, newAlias, true)
}

// RenameDatabaseAlias Token 可见数据库列表跟随改名
func (st *TokenStore) RenameDatabaseAlias(oldAlias, newAlias string) error {
	return st.renameAliasInScope(oldAlias, newAlias, false)
}

func (st *TokenStore) renameAliasInScope(oldAlias, newAlias string, servers bool) error {
	oldAlias = strings.TrimSpace(oldAlias)
	newAlias = strings.TrimSpace(newAlias)
	if oldAlias == "" || newAlias == "" || oldAlias == newAlias {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	changed := false
	for i := range st.tokens {
		if servers {
			next, ok := renameInList(st.tokens[i].Servers, oldAlias, newAlias)
			if ok {
				st.tokens[i].Servers = next
				changed = true
			}
		} else {
			next, ok := renameInList(st.tokens[i].Databases, oldAlias, newAlias)
			if ok {
				st.tokens[i].Databases = next
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return st.saveLocked()
}

func (st *TokenStore) ValidFrom(plain, remoteAddr string) (Token, bool) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return Token{}, false
	}
	h := hashToken(plain)
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	if host == "" {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	for i, t := range st.tokens {
		if t.Hash != h {
			continue
		}
		if !cidrAllows(t.CIDRs, ip) {
			return Token{}, false
		}
		st.tokens[i].LastUsedAt = time.Now().Format(time.RFC3339)
		_ = st.saveLocked()
		out := st.tokens[i]
		out.Hash = ""
		return out, true
	}
	return Token{}, false
}

// TouchUsed 记录一次工具调用：累加计数并刷新最后使用时间。
func (st *TokenStore) TouchUsed(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = st.reload()
	for i := range st.tokens {
		if st.tokens[i].ID != id {
			continue
		}
		st.tokens[i].Calls++
		st.tokens[i].LastUsedAt = time.Now().Format(time.RFC3339)
		_ = st.saveLocked()
		return
	}
}

func cidrAllows(cidrs []string, ip net.IP) bool {
	if ip == nil {
		return false
	}
	if len(cidrs) == 0 {
		return ip.IsLoopback()
	}
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			continue
		}
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (t Token) SeesServer(alias string) bool {
	if len(t.Servers) == 0 {
		return true
	}
	alias = strings.TrimSpace(alias)
	for _, s := range t.Servers {
		if s == alias {
			return true
		}
	}
	return false
}

func (t Token) SeesDatabase(alias string) bool {
	if len(t.Databases) == 0 {
		return true
	}
	alias = strings.TrimSpace(alias)
	for _, s := range t.Databases {
		if s == alias {
			return true
		}
	}
	return false
}

// DeniesTool Token 是否显式禁用了该工具
func (t Token) DeniesTool(tool string) bool {
	tool = strings.TrimSpace(tool)
	if tool == "" || len(t.DeniedTools) == 0 {
		return false
	}
	for _, d := range t.DeniedTools {
		if strings.TrimSpace(d) == tool {
			return true
		}
	}
	return false
}
