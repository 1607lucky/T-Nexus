package s3

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tncrypto "TNexus/crypto"

	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
	"gopkg.in/yaml.v3"
)

const (
	DefaultRegion = "us-east-1"
	s3SignService = "s3"
	EmptyHash     = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	// 目录上传的并发度：小文件靠并发吃带宽；大文件本身在分片上传里另开 4 个分片
	DirUploadConcurrency = 4
)

var (
	// 阿里云：oss-cn-shanghai、oss-ap-southeast-1；注意 oss-accesspoint 里的 accesspoint 不带连字符，不会误匹配
	s3AliyunRegionRe = regexp.MustCompile(`(?i)\boss-([a-z]{2}-[a-z]+(?:-[a-z]+)*(?:-\d+)?)\.`)
	// AWS：s3.us-east-1.amazonaws.com、s3-us-west-2.amazonaws.com
	s3AWSRegionRe = regexp.MustCompile(`(?i)\bs3[.-]([a-z]{2}-[a-z]+-\d+)\.amazonaws\.com`)
)

// S3Storage 对象存储登记（SecretKey 加密落盘，API/MCP 永不回传明文）
type S3Storage struct {
	Alias       string `yaml:"alias" json:"alias"`
	Name        string `yaml:"name,omitempty" json:"name,omitempty"`
	Vendor      string `yaml:"vendor,omitempty" json:"vendor,omitempty"` // aliyun | aws | minio | custom
	Endpoint    string `yaml:"endpoint" json:"endpoint"`
	Region      string `yaml:"region,omitempty" json:"region,omitempty"`
	Bucket      string `yaml:"bucket" json:"bucket"`
	AccessKeyID string `yaml:"accessKeyId" json:"accessKeyId"`
	// EncryptedSecretKey 落盘密文，任何列表接口都不返回
	EncryptedSecretKey string `yaml:"encryptedSecretKey,omitempty" json:"-"`
	// PathStyle 用 /bucket/key 形式（MinIO、阿里云 OSS 原生接口）；关闭则用 bucket.endpoint
	PathStyle bool `yaml:"pathStyle" json:"pathStyle"`
	// BucketInEndpoint Endpoint 已绑定桶（OSS 接入点、自定义域名），请求路径不再拼桶名
	BucketInEndpoint bool     `yaml:"bucketInEndpoint,omitempty" json:"bucketInEndpoint"`
	UseSSL           bool     `yaml:"useSSL" json:"useSSL"`
	Tags             []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	// SecretKey 仅表单入参，不落盘
	SecretKey     string `yaml:"-" json:"secretKey,omitempty"`
	HasSecretKey  bool   `yaml:"-" json:"hasSecretKey"`
	PreviousAlias string `yaml:"-" json:"previousAlias,omitempty"`
}

type s3FileData struct {
	Storages []S3Storage `yaml:"storages"`
}

func (c *Client) ListS3Records() []S3Storage {
	root, err := storekit.HomeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(storekit.Join(root, storekit.S3File))
	if err != nil {
		return nil
	}
	var f s3FileData
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	return f.Storages
}

func PublicView(st S3Storage) S3Storage {
	out := st
	out.EncryptedSecretKey = ""
	out.SecretKey = ""
	out.HasSecretKey = st.EncryptedSecretKey != ""
	out.Endpoint = NormalizeEndpointText(out.Endpoint)
	out.Region = EffectiveRegion(st)
	if !out.BucketInEndpoint && IsBucketBoundEndpoint(out.Endpoint) {
		out.BucketInEndpoint = true
	}
	return out
}

// ListS3RecordsPublic 供 UI 列出（不含密文）
func (c *Client) ListS3RecordsPublic() []S3Storage {
	list := c.ListS3Records()
	out := make([]S3Storage, 0, len(list))
	for _, st := range list {
		out = append(out, PublicView(st))
	}
	return out
}

// S3Aliases 返回全部别名，供流水线校验与下拉选择
func (c *Client) S3Aliases() []string {
	var out []string
	for _, st := range c.ListS3Records() {
		out = append(out, st.Alias)
	}
	return out
}

func (c *Client) S3ByAlias(alias string) (S3Storage, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return S3Storage{}, storekit.WrapErr("[notfound]", "S3 别名不能为空")
	}
	for _, st := range c.ListS3Records() {
		if strings.EqualFold(st.Alias, alias) || strings.EqualFold(st.Name, alias) {
			// 老配置没存 bucketInEndpoint：接入点域名按已绑定桶处理，避免路径里多拼桶名
			if !st.BucketInEndpoint && IsBucketBoundEndpoint(st.Endpoint) {
				st.BucketInEndpoint = true
			}
			return st, nil
		}
	}
	return S3Storage{}, storekit.WrapErr("[notfound]", "未找到 S3 配置 "+alias)
}

// S3ByAliasWithSecret 执行期读取配置并解密 SecretKey，明文只在内存里用
func (c *Client) S3ByAliasWithSecret(alias string) (S3Storage, string, error) {
	st, err := c.S3ByAlias(alias)
	if err != nil {
		return S3Storage{}, "", err
	}
	secret, derr := tncrypto.DecryptText(st.EncryptedSecretKey)
	if derr != nil {
		return S3Storage{}, "", fmt.Errorf("解密 S3 SecretKey 失败: %w", derr)
	}
	if strings.TrimSpace(st.AccessKeyID) == "" || strings.TrimSpace(secret) == "" {
		return S3Storage{}, "", storekit.WrapErr("[denied]", "S3 配置缺少 AccessKeyId / SecretKey: "+st.Alias)
	}
	return st, secret, nil
}

func normalizeS3Vendor(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "aliyun", "ali", "oss":
		return "aliyun"
	case "aws", "amazon":
		return "aws"
	case "minio":
		return "minio"
	default:
		return "custom"
	}
}

// normalizeS3Region 只做去空格；空值不再强行补默认值，交给 EffectiveRegion 按 Endpoint 推断
func normalizeS3Region(r string) string {
	return strings.TrimSpace(r)
}

// DeriveRegion 从 Endpoint 推断 Region：
// 阿里云 oss-<region>.aliyuncs.com / s3.oss-<region>.aliyuncs.com / <ap>.oss-<region>.oss-accesspoint.aliyuncs.com
// AWS s3.<region>.amazonaws.com / s3-<region>.amazonaws.com。推断不出返回空串。
func DeriveRegion(endpoint string) string {
	host := strings.ToLower(NormalizeEndpointText(endpoint))
	if host == "" {
		return ""
	}
	if m := s3AliyunRegionRe.FindStringSubmatch(host); m != nil {
		return "oss-" + strings.ToLower(m[1])
	}
	if m := s3AWSRegionRe.FindStringSubmatch(host); m != nil {
		return strings.ToLower(m[1])
	}
	// s3.amazonaws.com 为 AWS 全局端点，等价 us-east-1
	if strings.HasSuffix(host, ".amazonaws.com") && strings.HasPrefix(host, "s3.") {
		return DefaultRegion
	}
	return ""
}

// isLegacyS3RegionPreset 判断是否为历史版本预填的默认 Region，这类值只应作为占位提示，不应真正参与签名
func isLegacyS3RegionPreset(r string) bool {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case DefaultRegion, "oss-cn-hangzhou":
		return true
	default:
		return false
	}
}

// EffectiveRegion 签名实际使用的 Region：显式填写优先，其次按 Endpoint 推断，最后兜底默认值。
// Region 参与 SigV4 签名，填错会直接 SignatureDoesNotMatch，所以必须尽量推断准确。
func EffectiveRegion(st S3Storage) string {
	if r := strings.TrimSpace(st.Region); r != "" {
		return r
	}
	if r := DeriveRegion(st.Endpoint); r != "" {
		return r
	}
	return DefaultRegion
}

// NormalizeEndpointText 去掉协议前缀与尾部斜杠，界面只展示 host[:port]
func NormalizeEndpointText(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "https://")
	raw = strings.TrimPrefix(raw, "http://")
	return strings.TrimRight(raw, "/")
}

// IsBucketBoundEndpoint 判断 Endpoint 是否已绑定桶（OSS 接入点 / 自定义域名）。
// 这类域名访问时路径直接是对象键，不能再拼桶名。
func IsBucketBoundEndpoint(endpoint string) bool {
	host := strings.ToLower(NormalizeEndpointText(endpoint))
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	return strings.Contains(host, ".oss-accesspoint.") || strings.HasSuffix(host, ".oss-accesspoint.aliyuncs.com")
}

// parseS3Endpoint 拆出协议与主机；endpoint 允许带协议，默认按 UseSSL 决定
func parseS3Endpoint(st S3Storage) (scheme, host string, err error) {
	raw := strings.TrimSpace(st.Endpoint)
	if raw == "" {
		return "", "", storekit.WrapErr("[denied]", "S3 Endpoint 不能为空")
	}
	scheme = "https"
	if !st.UseSSL {
		scheme = "http"
	}
	if strings.HasPrefix(raw, "https://") {
		scheme = "https"
		raw = strings.TrimPrefix(raw, "https://")
	} else if strings.HasPrefix(raw, "http://") {
		scheme = "http"
		raw = strings.TrimPrefix(raw, "http://")
	}
	raw = strings.TrimRight(raw, "/")
	if raw == "" {
		return "", "", storekit.WrapErr("[denied]", "S3 Endpoint 格式不正确")
	}
	if strings.ContainsAny(raw, "?&#") {
		return "", "", storekit.WrapErr("[denied]", "S3 Endpoint 不能包含查询串或片段")
	}
	return scheme, raw, nil
}

// SaveS3 新建或覆盖 S3 配置（按别名）
func (c *Client) SaveS3(in S3Storage) error {
	in.Alias = strings.TrimSpace(in.Alias)
	if in.Alias == "" {
		in.Alias = strings.TrimSpace(in.Name)
	}
	if in.Alias == "" {
		return storekit.WrapErr("", "请填写 S3 别名")
	}
	in.Endpoint = NormalizeEndpointText(in.Endpoint)
	if in.Endpoint == "" {
		return storekit.WrapErr("", "请填写 Endpoint")
	}
	// OSS 接入点域名本身就绑定了桶，路径里再拼桶名会被当成对象键（Key=桶名）
	if !in.BucketInEndpoint && IsBucketBoundEndpoint(in.Endpoint) {
		in.BucketInEndpoint = true
	}
	in.Bucket = strings.TrimSpace(in.Bucket)
	if in.Bucket == "" && !in.BucketInEndpoint {
		return storekit.WrapErr("", "请填写 Bucket")
	}
	in.AccessKeyID = strings.TrimSpace(in.AccessKeyID)
	// Region 参与 SigV4 签名：留空时按 Endpoint 推断后落盘，避免固定默认值导致签名不匹配
	in.Region = EffectiveRegion(in)
	// 历史版本把 us-east-1 / oss-cn-hangzhou 作为表单默认值，这里按 Endpoint 纠正，避免签名地域与实际不符
	if d := DeriveRegion(in.Endpoint); d != "" && !strings.EqualFold(d, in.Region) && isLegacyS3RegionPreset(in.Region) {
		in.Region = d
	}
	in.Vendor = normalizeS3Vendor(in.Vendor)
	if in.Vendor == "" {
		in.Vendor = "custom"
	}

	list := c.ListS3Records()
	prevKey := strings.TrimSpace(in.PreviousAlias)
	if prevKey == "" {
		prevKey = in.Alias
	}
	in.PreviousAlias = ""
	var prev *S3Storage
	prevIdx := -1
	for i := range list {
		if list[i].Alias == prevKey {
			prev = &list[i]
			prevIdx = i
			break
		}
	}
	if prevKey != in.Alias {
		for _, st := range list {
			if strings.EqualFold(st.Alias, in.Alias) {
				return storekit.WrapErr("", "别名已被占用："+in.Alias)
			}
		}
		if prev == nil {
			return storekit.WrapErr("[notfound]", "原 S3 配置不存在："+prevKey)
		}
	}
	if strings.TrimSpace(in.SecretKey) != "" {
		enc, err := tncrypto.EncryptText(in.SecretKey)
		if err != nil {
			return err
		}
		in.EncryptedSecretKey = enc
	} else if prev != nil {
		in.EncryptedSecretKey = prev.EncryptedSecretKey
	}
	// AccessKeyId 留空表示沿用旧值；新建时必须填，避免存下无法使用的配置
	if in.AccessKeyID == "" && prev != nil {
		in.AccessKeyID = strings.TrimSpace(prev.AccessKeyID)
	}
	if in.AccessKeyID == "" {
		return storekit.WrapErr("", "请填写 AccessKeyId")
	}
	if in.EncryptedSecretKey == "" {
		return storekit.WrapErr("", "请填写 SecretKey")
	}
	if prev != nil {
		if len(in.Tags) == 0 && len(prev.Tags) > 0 {
			in.Tags = prev.Tags
		}
		if strings.TrimSpace(in.Name) == "" && strings.TrimSpace(prev.Name) != "" {
			in.Name = prev.Name
		}
	}
	in.SecretKey = ""

	if prevIdx >= 0 {
		list[prevIdx] = in
	} else {
		list = append(list, in)
	}
	return c.WriteS3(list)
}

// DeleteS3 删除配置；流水线里仍引用该别名时任务执行会直接报错
func (c *Client) DeleteS3(alias string) error {
	alias = strings.TrimSpace(alias)
	list := c.ListS3Records()
	out := make([]S3Storage, 0, len(list))
	found := false
	for _, st := range list {
		if st.Alias == alias {
			found = true
			continue
		}
		out = append(out, st)
	}
	if !found {
		return storekit.WrapErr("[notfound]", "S3 配置不存在: "+alias)
	}
	return c.WriteS3(out)
}

func (c *Client) WriteS3(list []S3Storage) error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(s3FileData{Storages: list})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, storekit.S3File), b, 0600)
}

// TestS3Connection 列出 1 个对象验证签名与权限，不下载内容。
// 若当前寻址方式失败且看起来是「Endpoint 已绑定桶」，会自动换一种寻址重试并提示。
func (c *Client) TestS3Connection(alias string) (map[string]any, error) {
	st, secret, err := c.S3ByAliasWithSecret(alias)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := time.Now()
	keys, firstErr := c.S3ListKeys(ctx, st, secret, "", 1)
	switched := false
	if firstErr != nil {
		if alt, ok := alternateS3Addressing(st, firstErr); ok {
			if keys2, err2 := c.S3ListKeys(ctx, alt, secret, "", 1); err2 == nil {
				st, keys, firstErr, switched = alt, keys2, nil, true
			}
		}
	}
	if firstErr != nil {
		out := map[string]any{"ok": false, "error": s3ConnectErrorHint(st, firstErr)}
		var s3err *S3Error
		if errors.As(firstErr, &s3err) {
			out["status"] = s3err.Status
			out["code"] = s3err.Code
			out["ec"] = s3err.EC
			out["hostId"] = s3err.HostID
		}
		out["endpoint"] = st.Endpoint
		out["region"] = EffectiveRegion(st)
		out["regionDerived"] = strings.TrimSpace(st.Region) == "" && DeriveRegion(st.Endpoint) != ""
		out["addressing"] = AddressingLabel(st)
		return out, nil
	}
	out := map[string]any{
		"ok":               true,
		"bucket":           st.Bucket,
		"endpoint":         st.Endpoint,
		"region":           EffectiveRegion(st),
		"regionDerived":    strings.TrimSpace(st.Region) == "" && DeriveRegion(st.Endpoint) != "",
		"objects":          len(keys),
		"bucketInEndpoint": st.BucketInEndpoint,
		"pathStyle":        st.PathStyle,
		"addressing":       AddressingLabel(st),
		"costMs":           time.Since(start).Milliseconds(),
	}
	hints := make([]string, 0, 2)
	if switched {
		out["switched"] = true
		hints = append(hints, "该 Endpoint 已绑定桶（接入点/自定义域名），已按「Endpoint 已绑定 Bucket」方式连通；保存后请勾选该选项，流水线任务才能正常访问")
	} else if d := DeriveRegion(st.Endpoint); d != "" && strings.TrimSpace(st.Region) != "" && !strings.EqualFold(d, strings.TrimSpace(st.Region)) {
		hints = append(hints, "Endpoint 推断出的 Region 为 "+d+"，与当前填写的 "+strings.TrimSpace(st.Region)+" 不一致；若后续出现 SignatureDoesNotMatch，请改用推断值")
	}
	if len(hints) > 0 {
		out["hint"] = strings.Join(hints, "；")
	}
	return out, nil
}

// AddressingLabel 当前寻址方式的中文名，便于测连结果里说明实际怎么发的请求
func AddressingLabel(st S3Storage) string {
	switch {
	case st.BucketInEndpoint:
		return "接入点/自定义域名，路径只有对象键"
	case st.PathStyle:
		return "路径风格（/bucket/key）"
	default:
		return "虚拟主机（bucket.endpoint）"
	}
}

// alternateS3Addressing 常见 404/400 时给出另一种寻址方式：
// OSS 接入点把桶名当对象键，说明桶已绑定在域名上。
func alternateS3Addressing(st S3Storage, err error) (S3Storage, bool) {
	if err == nil {
		return st, false
	}
	msg := err.Error()
	// 只对「桶位置猜错」类错误切换寻址；AccessDenied 属于权限问题，
	// 换寻址不会变好，反而会把真实的 403 掩盖成另一种失败
	looksBucketMisplaced := strings.Contains(msg, "NoSuchKey") ||
		strings.Contains(msg, "SecondLevelDomainForbidden") ||
		strings.Contains(msg, "PermanentRedirect")
	if !looksBucketMisplaced {
		return st, false
	}
	alt := st
	if !st.BucketInEndpoint && strings.TrimSpace(st.Bucket) != "" && (IsBucketBoundEndpoint(st.Endpoint) || strings.Contains(msg, "NoSuchKey")) {
		alt.BucketInEndpoint = true
		return alt, true
	}
	if st.BucketInEndpoint {
		alt.BucketInEndpoint = false
		alt.PathStyle = true
		return alt, true
	}
	return st, false
}

// s3ConnectErrorHint 把常见失败补上可操作的中文提示。
// 先按结构化错误码判断，再退回关键字匹配，避免只靠字符串猜。
func s3ConnectErrorHint(st S3Storage, err error) string {
	msg := err.Error()
	var s3err *S3Error
	if errors.As(err, &s3err) {
		switch {
		case s3err.EC == "0003-00000905" || strings.Contains(s3err.Message, "does not belong to you"):
			if IsBucketBoundEndpoint(st.Endpoint) {
				// OSS 接入点是桶的代理层：三层策略（RAM / Bucket Policy 权限委派 / AP Policy）缺一层就报这个
				return msg + "（接入点签名已通过，但接入点未获得该桶的访问授权。请在 Bucket 授权策略里按 oss:DataAccessPointArn 给接入点做权限委派，并在接入点策略里放行当前 AccessKey 身份；另外 Bucket 与 AK 必须属于同一阿里云账号）"
			}
			return msg + "（签名已通过，但该桶不属于当前 AccessKey 所属账号：接入点/自定义域名绑定的桶与 AK 不同账号，或 AK 对应 RAM 用户没有该桶的访问权限。可改用标准 S3 兼容域名 s3.<region>.aliyuncs.com + 该账号自己的 Bucket，或在桶所属账号里给该 AK 授权）"
		case s3err.Code == "SignatureDoesNotMatch", s3err.Code == "InvalidAccessKeyId", s3err.Code == "AccessDeniedForSignature":
			return msg + "（请检查 AccessKeyId / SecretKey 是否正确，以及 Region 是否与 Bucket 所在地域一致）"
		case s3err.Code == "NoSuchBucket":
			return msg + "（Bucket 名称或 Region 不正确）"
		case s3err.EC == "0002-00000408":
			return msg + "（签名格式异常，通常不会出现在本应用里；请反馈该错误码）"
		}
	}
	switch {
	case strings.Contains(msg, "NoSuchKey"):
		return msg + "（Endpoint 可能已绑定桶，例如 OSS 接入点；请勾选「Endpoint 已绑定 Bucket」）"
	case strings.Contains(msg, "SignatureDoesNotMatch"), strings.Contains(msg, "InvalidAccessKeyId"):
		return msg + "（请检查 AccessKeyId / SecretKey 与 Endpoint 是否属于同一账号）"
	case strings.Contains(msg, "SecondLevelDomainForbidden"):
		return msg + "（该 Endpoint 不支持虚拟主机寻址，请改用路径风格或勾选「Endpoint 已绑定 Bucket」）"
	default:
		return msg
	}
}

// --- S3 协议实现（AWS Signature V4，兼容阿里云 OSS / MinIO / AWS）---

type ListResult struct {
	XMLName  xml.Name `xml:"ListBucketResult"`
	Contents []struct {
		Key          string `xml:"Key"`
		Size         int64  `xml:"Size"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
}

// S3ListKeys 列出对象键（prefix 为空表示桶根）；最多取 limit 个
func (c *Client) S3ListKeys(ctx context.Context, st S3Storage, secret, prefix string, limit int) ([]string, error) {
	keys := make([]string, 0, limit)
	token := ""
	for {
		q := url.Values{}
		q.Set("list-type", "2")
		q.Set("max-keys", "1000")
		if prefix != "" {
			q.Set("prefix", prefix)
		}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := c.S3Do(ctx, st, secret, http.MethodGet, "", q, nil, 0, EmptyHash, "")
		if err != nil {
			return nil, err
		}
		var out ListResult
		derr := xml.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		if derr != nil {
			return nil, fmt.Errorf("解析 S3 列表响应失败: %w", derr)
		}
		for _, item := range out.Contents {
			keys = append(keys, item.Key)
			if limit > 0 && len(keys) >= limit {
				return keys, nil
			}
		}
		if !out.IsTruncated || out.NextContinuationToken == "" {
			return keys, nil
		}
		token = out.NextContinuationToken
	}
}

// S3Do 构造并发送签名请求；payloadHash 由调用方给出（空 body 用 EmptyHash）
func (c *Client) S3Do(ctx context.Context, st S3Storage, secret, method, key string, query url.Values, body io.Reader, contentLength int64, payloadHash, contentType string) (*http.Response, error) {
	req, err := BuildRequest(ctx, st, secret, method, key, query, body, contentLength, payloadHash, contentType)
	if err != nil {
		return nil, err
	}
	// 不跟随重定向：签名绑定 Host，跟着跳转会导致签名失效；301/307 直接暴露成错误便于排查 Region/Endpoint
	client := &http.Client{
		Timeout: 0,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("[timeout] S3 请求超时")
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("[cancelled] 已取消")
		}
		return nil, fmt.Errorf("S3 请求失败: %w", err)
	}
	if resp.StatusCode >= 300 {
		info := readS3ErrorBody(resp)
		_ = resp.Body.Close()
		return nil, &S3Error{Status: resp.StatusCode, Raw: info.raw, Code: info.code, EC: info.ec, HostID: info.hostID, Message: info.message}
	}
	return resp, nil
}

// s3ErrorBody 解析后的错误正文（阿里云 OSS 额外带 EC 字段）
type s3ErrorBody struct {
	raw     string
	code    string
	ec      string
	hostID  string
	message string
}

// S3Error 对象存储返回的非 2xx 响应，便于上层按错误码给出针对性提示
type S3Error struct {
	Status  int
	Code    string
	EC      string
	HostID  string
	Raw     string
	Message string
}

// Error 保留原始 XML 便于排查，同时附带解析出的错误码
func (e *S3Error) Error() string {
	head := fmt.Sprintf("S3 返回 %d", e.Status)
	var tags []string
	if e.Code != "" {
		tags = append(tags, "Code="+e.Code)
	}
	if e.EC != "" {
		tags = append(tags, "EC="+e.EC)
	}
	if len(tags) > 0 {
		head += "（" + strings.Join(tags, "，") + "）"
	}
	if strings.TrimSpace(e.Raw) == "" {
		return head
	}
	return head + "：" + e.Raw
}

// readS3ErrorBody 只读少量错误正文，避免大响应占内存
func readS3ErrorBody(resp *http.Response) s3ErrorBody {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	text := strings.TrimSpace(string(b))
	out := s3ErrorBody{raw: text}
	if text == "" {
		out.raw = http.StatusText(resp.StatusCode)
		return out
	}
	var parsed struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
		EC      string `xml:"EC"`
		HostID  string `xml:"HostId"`
	}
	if xml.Unmarshal([]byte(text), &parsed) == nil {
		out.code = strings.TrimSpace(parsed.Code)
		out.message = strings.TrimSpace(parsed.Message)
		out.ec = strings.TrimSpace(parsed.EC)
		out.hostID = strings.TrimSpace(parsed.HostID)
	}
	return out
}

// BuildRequest 组装 URL 与 SigV4 签名头
func BuildRequest(ctx context.Context, st S3Storage, secret, method, key string, query url.Values, body io.Reader, contentLength int64, payloadHash, contentType string) (*http.Request, error) {
	return BuildRequestAt(ctx, st, secret, method, key, query, body, contentLength, payloadHash, contentType, time.Now().UTC())
}

// BuildRequestAt 与 BuildRequest 相同，但签名时间可注入（便于用官方测试向量校验）
func BuildRequestAt(ctx context.Context, st S3Storage, secret, method, key string, query url.Values, body io.Reader, contentLength int64, payloadHash, contentType string, now time.Time) (*http.Request, error) {
	scheme, host, err := parseS3Endpoint(st)
	if err != nil {
		return nil, err
	}
	u := &url.URL{Scheme: scheme, Host: host}
	bucket := strings.TrimSpace(st.Bucket)
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	switch {
	case st.BucketInEndpoint:
		// 桶绑定在 Endpoint 上（OSS 接入点/自定义域名）：路径里只有对象键
		u.Path = "/"
		if key != "" {
			u.Path = "/" + key
		}
	case st.PathStyle:
		u.Path = "/" + bucket
		if key != "" {
			u.Path += "/" + key
		}
	default:
		u.Host = bucket + "." + host
		u.Path = "/"
		if key != "" {
			u.Path = "/" + key
		}
	}
	canonicalQuery := CanonicalQuery(query)
	u.RawQuery = canonicalQuery

	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, fmt.Errorf("构造 S3 请求失败: %w", err)
	}
	if contentLength > 0 {
		req.ContentLength = contentLength
	}
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	contentType = strings.TrimSpace(contentType)
	if contentType != "" {
		req.Header.Set("content-type", contentType)
	}

	// 只对实际发送的头签名；空 content-type 不发送也不参与签名
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := "host:" + u.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	if contentType != "" {
		signedHeaders = "content-type;" + signedHeaders
		canonicalHeaders = "content-type:" + contentType + "\n" + canonicalHeaders
	}
	canonicalRequest := strings.Join([]string{
		method,
		u.EscapedPath(),
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := dateStamp + "/" + EffectiveRegion(st) + "/" + s3SignService + "/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signingKey := s3SigningKey(secret, dateStamp, EffectiveRegion(st))
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+strings.TrimSpace(st.AccessKeyID)+"/"+scope+
		", SignedHeaders="+signedHeaders+", Signature="+signature)
	return req, nil
}

// CanonicalQuery 按 S3 规则编码并按 key 排序；空串表示无查询参数
func CanonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, awsURIEncode(k)+"="+awsURIEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

// awsURIEncode 按 AWS 规则编码：空格转 %20，斜杠转 %2F
func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			b.WriteString(fmt.Sprintf("%%%02X", c))
		}
	}
	return b.String()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}

// s3SigningKey 派生 SigV4 签名密钥
func s3SigningKey(secret, dateStamp, region string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, s3SignService)
	return hmacSHA256(kService, "aws4_request")
}

// fileSHA256 流式计算文件摘要，上传前用于 signature 的 payload hash
// fileSHA256 计算文件内容 SHA-256 与大小（SigV4 需要预置 payload 哈希）。
// onBytes 可为 nil；大文件计算哈希也要一段时间，界面应给出进度而不是干等。
func fileSHA256(path string, onBytes func(int64)) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	var n int64
	if onBytes == nil {
		n, err = io.Copy(h, f)
		if err != nil {
			return "", 0, err
		}
		return hex.EncodeToString(h.Sum(nil)), n, nil
	}
	buf := make([]byte, 512*1024)
	for {
		got, rerr := f.Read(buf)
		if got > 0 {
			_, _ = h.Write(buf[:got])
			n += int64(got)
			onBytes(n)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", 0, rerr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// s3ObjectKey 拼接前缀与相对路径，去掉两端多余斜杠
func s3ObjectKey(prefix, rel string) string {
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	rel = strings.Trim(strings.TrimPrefix(filepath.ToSlash(rel), "/"), "/")
	switch {
	case prefix == "":
		return rel
	case rel == "":
		return prefix
	default:
		return prefix + "/" + rel
	}
}

// s3IsPrefix 远程路径以 / 结尾表示按前缀批量下载
func s3IsPrefix(remotePath string) bool {
	return strings.HasSuffix(strings.TrimSpace(remotePath), "/")
}

// UploadFileKey 单个文件上传时解析最终对象键：
// 前缀为空或以 / 结尾时保留文件名（前缀目录语义），否则按用户填写的完整键（可改名）。
// 之前的实现把 `123/` 直接当成键 `123`，文件既没进目录也丢了文件名，这里必须区分。
func UploadFileKey(remoteKey, localFile string) string {
	p := strings.TrimSpace(remoteKey)
	if p == "" || strings.HasSuffix(p, "/") {
		return s3ObjectKey(p, filepath.Base(localFile))
	}
	return strings.TrimPrefix(p, "/")
}

// URLFor 生成对象在请求中实际使用的 URL，用于在执行输出里直白地展示目标地址
func URLFor(st S3Storage, key string) string {
	scheme, host, err := parseS3Endpoint(st)
	if err != nil {
		return ""
	}
	bucket := strings.TrimSpace(st.Bucket)
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	base := &url.URL{Scheme: scheme}
	switch {
	case st.BucketInEndpoint:
		base.Host = host
	case st.PathStyle:
		base.Host = host
		if bucket != "" {
			base.Path = "/" + bucket + "/"
		}
	default:
		if bucket != "" {
			base.Host = bucket + "." + host
		} else {
			base.Host = host
		}
	}
	if base.Path == "" {
		base.Path = "/"
	}
	base.Path += key
	return base.String()
}

// --- 流水线任务：上传 / 下载 ---

// s3ProgressReader 包装上传数据源，按读入字节数回报进度（PUT 是流式发送，读到即已发出）
type s3ProgressReader struct {
	r      io.Reader
	onRead func(int64)
}

// Read 读取一块数据并回报字节数
func (p *s3ProgressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 && p.onRead != nil {
		p.onRead(int64(n))
	}
	return n, err
}

// Percent 计算百分比，分母为 0 时返回 100%
func Percent(done, total int64) string {
	if total <= 0 {
		return "100%"
	}
	p := float64(done) * 100 / float64(total)
	if p > 100 {
		p = 100
	}
	return fmt.Sprintf("%.0f%%", p)
}

// HumanSpeed 按已传字节与耗时估算平均速度
func HumanSpeed(bytes int64, cost time.Duration) string {
	secs := cost.Seconds()
	if secs < 0.05 || bytes <= 0 {
		return "0 B"
	}
	return storekit.HumanBytes(int64(float64(bytes) / secs))
}

// RunS3UploadTask 上传本机文件或目录到 S3；目录递归，对象键为 前缀/相对路径
func (c *Client) RunS3UploadTask(ctx context.Context, alias, localPath, remoteKey string, timeout time.Duration, onData func(string)) (int, string, error) {
	st, secret, err := c.S3ByAliasWithSecret(alias)
	if err != nil {
		return 0, "", err
	}
	local := storekit.ExpandHome(localPath)
	info, err := os.Stat(local)
	if err != nil {
		return 0, "", fmt.Errorf("本机路径不存在: %w", err)
	}
	say := func(text string) string {
		if onData != nil {
			onData(text)
		}
		return text
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var files atomic.Int64
	var sent atomic.Int64
	// inflight 汇总所有进行中文件已上传的字节：目录并发时进度取 sent+inflight，
	// 只增不减，不会因为某一个文件刚开始传就跳回小百分比
	var inflight atomic.Int64
	var firstKeyOnce sync.Once
	firstKey := ""
	setFirstKey := func(k string) {
		firstKeyOnce.Do(func() { firstKey = k })
	}
	// 进度分母：目录用统计值，单文件就是 1 个文件
	totalFiles := 1
	var totalBytes int64
	var dirFiles []string
	if info.IsDir() {
		list, total, cerr := storekit.ListLocalFiles(local)
		if cerr != nil {
			return 0, "", cerr
		}
		dirFiles, totalFiles, totalBytes = list, len(list), total
	} else {
		totalBytes = info.Size()
	}
	startedAt := time.Now()
	// report 会被多个上传 worker 同时调用：节流状态与 onData 都必须串行，
	// 否则输出行会相互穿插，进度条也会抖动
	var reportMu sync.Mutex
	lastReport := time.Time{}
	// progressLine 生成一行进度文本：整体百分比 + 当前文件 + 速率
	// doneBytes 只统计已上传字节（校验阶段不推进整体进度，避免百分比回退）
	progressLine := func(phase string, done int, doneBytes, speedBytes, curBytes, curSize int64, curKey string) string {
		line := fmt.Sprintf("%s %d/%d 个文件 · %s / %s（%s） · %s/s",
			phase, done, totalFiles, storekit.HumanBytes(doneBytes), storekit.HumanBytes(totalBytes), Percent(doneBytes, totalBytes), HumanSpeed(speedBytes, time.Since(startedAt)))
		if curSize > 0 && curKey != "" {
			line += fmt.Sprintf("\n当前：%s  %s / %s（%s）", curKey, storekit.HumanBytes(curBytes), storekit.HumanBytes(curSize), Percent(curBytes, curSize))
		}
		return line
	}
	report := func(phase string, done int, doneBytes, speedBytes, curBytes, curSize int64, curKey string, force bool) {
		if onData == nil {
			return
		}
		reportMu.Lock()
		defer reportMu.Unlock()
		// 限流到 400ms：每次输出都会重写运行快照，过于频繁反而拖慢上传
		if !force && time.Since(lastReport) < 400*time.Millisecond {
			return
		}
		lastReport = time.Now()
		onData(progressLine(phase, done, doneBytes, speedBytes, curBytes, curSize, curKey))
	}
	uploadOne := func(uctx context.Context, filePath, rel string) error {
		key := s3ObjectKey(remoteKey, rel)
		if rel == "" {
			// 单文件：前缀语义（空或以 / 结尾）保留文件名，否则按完整键改名
			key = UploadFileKey(remoteKey, filePath)
		}
		var curBytes atomic.Int64
		sizeHint := int64(0)
		if fi, serr := os.Stat(filePath); serr == nil {
			sizeHint = fi.Size()
		}
		// 大文件走分片上传：免去整文件哈希，失败后可断点续传
		if sizeHint >= s3MultipartThreshold {
			merr := c.S3UploadMultipart(uctx, st, secret, filePath, key, sizeHint, func(n int64) {
				done := curBytes.Add(n)
				inflight.Add(n)
				total := sent.Load() + inflight.Load()
				report("正在分片上传", int(files.Load()), total, total, done, sizeHint, key, false)
			})
			if merr != nil {
				return fmt.Errorf("分片上传 %s 失败: %w", key, merr)
			}
			inflight.Add(-curBytes.Load())
			done := files.Add(1)
			total := sent.Add(sizeHint)
			setFirstKey(key)
			report("正在上传", int(done), total, total, 0, 0, "", true)
			return nil
		}
		// 先算 SHA-256：SigV4 需要预先给出 payload 哈希，大文件本身要读一遍，
		// 这段同样回报进度，否则大文件在「校验」阶段界面长时间没有动静
		hash, size, herr := fileSHA256(filePath, func(read int64) {
			report("正在计算文件校验", int(files.Load()), sent.Load()+inflight.Load(), read, read, sizeHint, key, false)
		})
		if herr != nil {
			return herr
		}
		f, oerr := os.Open(filePath)
		if oerr != nil {
			return oerr
		}
		defer f.Close()
		// 读文件时按块回报进度，大文件也能看到百分比
		pr := &s3ProgressReader{r: f, onRead: func(n int64) {
			done := curBytes.Add(n)
			inflight.Add(n)
			total := sent.Load() + inflight.Load()
			report("正在上传", int(files.Load()), total, total, done, size, key, false)
		}}
		resp, uerr := c.S3Do(uctx, st, secret, http.MethodPut, key, nil, pr, size, hash, "application/octet-stream")
		if uerr != nil {
			return fmt.Errorf("上传 %s 失败: %w", key, uerr)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		inflight.Add(-curBytes.Load())
		done := files.Add(1)
		total := sent.Add(size)
		setFirstKey(key)
		report("正在上传", int(done), total, total, 0, 0, "", true)
		return nil
	}
	if info.IsDir() {
		// 目录先统计，超过上限直接拒绝，避免把整个仓库误传到对象存储
		if totalFiles > storekit.TransferMaxFiles {
			return 0, "", storekit.WrapErr("[denied]", fmt.Sprintf("目录内文件数 %d 超过上限 %d，请先打包再上传", totalFiles, storekit.TransferMaxFiles))
		}
		if totalBytes > storekit.TransferMaxBytes {
			return 0, "", storekit.WrapErr("[denied]", fmt.Sprintf("目录总大小 %s 超过上限 %s，请先打包再上传", storekit.HumanBytes(totalBytes), storekit.HumanBytes(storekit.TransferMaxBytes)))
		}
		if walkErr := UploadDirConcurrent(tctx, dirFiles, local, uploadOne); walkErr != nil {
			if tctx.Err() == context.DeadlineExceeded {
				return 124, "", fmt.Errorf("[timeout] 上传超时（%s）", timeout)
			}
			if ctx.Err() != nil {
				return 130, "", fmt.Errorf("[cancelled] 已取消")
			}
			return 1, "", walkErr
		}
	} else {
		if err := uploadOne(tctx, local, ""); err != nil {
			if tctx.Err() == context.DeadlineExceeded {
				return 124, "", fmt.Errorf("[timeout] 上传超时（%s）", timeout)
			}
			return 1, "", err
		}
	}
	if firstKey == "" {
		firstKey = strings.Trim(strings.TrimSpace(remoteKey), "/")
	}
	// 带上真实请求地址，避免把 OSS 控制台里桶的原生域名误认为没走接入点
	out := say(fmt.Sprintf("已上传 %d 个文件，共 %s\n本机：%s\nS3：%s（%s）\n对象：%s\n",
		files.Load(), storekit.HumanBytes(sent.Load()), local, st.Alias, AddressingLabel(st), URLFor(st, firstKey)))
	return 0, out, nil
}

// UploadDirConcurrent 按固定并发度上传目录内文件；任一文件失败立即取消其余任务，
// 返回首个错误。并发度受 DirUploadConcurrency 限制，避免把小带宽跑成拥塞。
func UploadDirConcurrent(ctx context.Context, files []string, root string, upload func(context.Context, string, string) error) error {
	if len(files) == 0 {
		return nil
	}
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, DirUploadConcurrency)
	var wg sync.WaitGroup
	var once sync.Once
	var firstErr error
	for _, p := range files {
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		if wctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(path, rel string) {
			defer wg.Done()
			defer func() { <-sem }()
			if wctx.Err() != nil {
				return
			}
			if err := upload(wctx, path, rel); err != nil {
				once.Do(func() {
					firstErr = err
					cancel()
				})
			}
		}(p, rel)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

// RunS3DownloadTask 下载单个对象；remotePath 以 / 结尾时按前缀批量下载到 localPath 目录
func (c *Client) RunS3DownloadTask(ctx context.Context, alias, localPath, remoteKey string, timeout time.Duration, onData func(string)) (int, string, error) {
	st, secret, err := c.S3ByAliasWithSecret(alias)
	if err != nil {
		return 0, "", err
	}
	local := storekit.ExpandHome(localPath)
	if policy.PathBlocked(local) {
		return 0, "", storekit.WrapErr("[blocked]", "本机目标命中敏感路径: "+local)
	}
	if storekit.DangerousLocalTarget(local) {
		return 0, "", storekit.WrapErr("[denied]", "本机目标不能是根目录或用户主目录: "+local)
	}
	say := func(text string) string {
		if onData != nil {
			onData(text)
		}
		return text
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var files int
	var got int64
	lastReport := time.Now()
	report := func(done int, bytes int64) {
		if onData == nil || time.Since(lastReport) < time.Second {
			return
		}
		lastReport = time.Now()
		onData(fmt.Sprintf("正在下载：已完成 %d 个文件，%s\n", done, storekit.HumanBytes(bytes)))
	}
	downloadOne := func(key, dest string) error {
		resp, derr := c.S3Do(tctx, st, secret, http.MethodGet, key, nil, nil, 0, EmptyHash, "")
		if derr != nil {
			return fmt.Errorf("下载 %s 失败: %w", key, derr)
		}
		defer resp.Body.Close()
		if merr := os.MkdirAll(filepath.Dir(dest), 0o755); merr != nil {
			return merr
		}
		f, oerr := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if oerr != nil {
			return oerr
		}
		n, cerr := io.Copy(f, resp.Body)
		closeErr := f.Close()
		if cerr != nil {
			return cerr
		}
		if closeErr != nil {
			return closeErr
		}
		files++
		got += n
		report(files, got)
		return nil
	}
	if s3IsPrefix(remoteKey) {
		prefix := strings.TrimPrefix(strings.TrimSpace(remoteKey), "/")
		keys, lerr := c.S3ListKeys(tctx, st, secret, prefix, 0)
		if lerr != nil {
			return 1, "", lerr
		}
		if len(keys) == 0 {
			return 1, "", fmt.Errorf("前缀 %s 下没有对象", prefix)
		}
		if len(keys) > storekit.TransferMaxFiles {
			return 0, "", storekit.WrapErr("[denied]", fmt.Sprintf("前缀下对象数 %d 超过上限 %d，请先缩小范围", len(keys), storekit.TransferMaxFiles))
		}
		for _, key := range keys {
			if tctx.Err() != nil {
				return 130, "", fmt.Errorf("[cancelled] 已取消")
			}
			rel := strings.TrimPrefix(key, prefix)
			rel = strings.TrimPrefix(rel, "/")
			if rel == "" {
				rel = path.Base(key)
			}
			if derr := downloadOne(key, filepath.Join(local, filepath.FromSlash(rel))); derr != nil {
				return 1, "", derr
			}
		}
	} else {
		key := strings.TrimPrefix(strings.TrimSpace(remoteKey), "/")
		dest := local
		if st, serr := os.Stat(local); serr == nil && st.IsDir() {
			dest = filepath.Join(local, path.Base(key))
		}
		if derr := downloadOne(key, dest); derr != nil {
			return 1, "", derr
		}
	}
	out := say(fmt.Sprintf("已下载 %d 个文件，共 %s\nS3：%s / %s\n本机：%s\n", files, storekit.HumanBytes(got), st.Alias, strings.TrimSpace(remoteKey), local))
	return 0, out, nil
}
