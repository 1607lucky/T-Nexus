package s3

import (
	"TNexus/mcp/storekit"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 预签名有效期：默认 15 分钟。SigV4 规范把上限写死为 7 天，超过会被服务端拒绝，
// 所以在本地就截断，避免生成一条「看起来可用、实际 403」的链接。
const (
	s3PresignDefaultExpiry = 15 * time.Minute
	s3PresignMinExpiry     = 30 * time.Second
	s3PresignMaxExpiry     = 7 * 24 * time.Hour
)

// S3PresignResult 预签名结果：URL 可直接交给浏览器/curl 使用，不含任何密钥。
type S3PresignResult struct {
	Alias     string `json:"alias"`
	Bucket    string `json:"bucket"`
	Key       string `json:"key"`
	Method    string `json:"method"`
	URL       string `json:"url"`
	ExpiresIn int64  `json:"expiresIn"`
	ExpiresAt string `json:"expiresAt"`
}

// clampS3PresignExpiry 把有效期夹到 [30s, 7d]，0 表示用默认 15 分钟
func clampS3PresignExpiry(d time.Duration) time.Duration {
	switch {
	case d <= 0:
		return s3PresignDefaultExpiry
	case d < s3PresignMinExpiry:
		return s3PresignMinExpiry
	case d > s3PresignMaxExpiry:
		return s3PresignMaxExpiry
	}
	return d
}

// s3CanonicalURI 按 AWS 规则编码路径：逐段编码、保留分隔用的斜杠。
// 不能直接用 url.URL.EscapedPath：Go 对 + 等字符的取舍与 S3 规范不一致，会让签名对不上。
func s3CanonicalURI(fullPath string) string {
	if fullPath == "" {
		return "/"
	}
	segs := strings.Split(strings.TrimPrefix(fullPath, "/"), "/")
	for i, seg := range segs {
		segs[i] = awsURIEncode(seg)
	}
	return "/" + strings.Join(segs, "/")
}

// s3PresignURL 生成 SigV4 查询串预签名 URL（GET/PUT/HEAD）。
// 与 BuildRequestAt 不同：签名信息全部放进 query，请求方无需带任何头，
// 因此 SignedHeaders 只有 host，payload 用 UNSIGNED-PAYLOAD。
func s3PresignURL(st S3Storage, secret, method, key string, expires time.Duration, now time.Time) (string, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	switch method {
	case http.MethodGet, http.MethodPut, http.MethodHead:
	default:
		return "", storekit.WrapErr("[denied]", "预签名只支持 GET / PUT / HEAD 方法")
	}
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	if key == "" {
		return "", storekit.WrapErr("[denied]", "对象键不能为空")
	}
	accessKey := strings.TrimSpace(st.AccessKeyID)
	if accessKey == "" || strings.TrimSpace(secret) == "" {
		return "", storekit.WrapErr("[denied]", "S3 配置缺少 AccessKeyId / SecretKey: "+st.Alias)
	}
	expires = clampS3PresignExpiry(expires)

	scheme, host, err := parseS3Endpoint(st)
	if err != nil {
		return "", err
	}
	bucket := strings.TrimSpace(st.Bucket)
	fullHost := host
	fullPath := "/" + key
	switch {
	case st.BucketInEndpoint:
		// 桶已绑定在 Endpoint 上：路径里只有对象键
	case st.PathStyle:
		if bucket != "" {
			fullPath = "/" + bucket + "/" + key
		}
	default:
		if bucket != "" {
			fullHost = bucket + "." + host
		}
	}
	canonicalURI := s3CanonicalURI(fullPath)

	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	region := EffectiveRegion(st)
	scope := dateStamp + "/" + region + "/" + s3SignService + "/aws4_request"
	query := url.Values{}
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", accessKey+"/"+scope)
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", strconv.FormatInt(int64(expires/time.Second), 10))
	query.Set("X-Amz-SignedHeaders", "host")
	canonicalQuery := CanonicalQuery(query)

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		canonicalQuery,
		"host:" + fullHost + "\n",
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signature := hex.EncodeToString(hmacSHA256(s3SigningKey(secret, dateStamp, region), stringToSign))
	return scheme + "://" + fullHost + canonicalURI + "?" + canonicalQuery + "&X-Amz-Signature=" + signature, nil
}

// PresignS3 为指定对象生成临时访问链接。method 为空时默认 GET；
// expiresSeconds<=0 时用 15 分钟，最终会被夹到 [30s, 7d]。
func (c *Client) PresignS3(alias, key, method string, expiresSeconds int) (S3PresignResult, error) {
	st, secret, err := c.S3ByAliasWithSecret(alias)
	if err != nil {
		return S3PresignResult{}, err
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}
	expires := clampS3PresignExpiry(time.Duration(expiresSeconds) * time.Second)
	now := time.Now().UTC()
	link, err := s3PresignURL(st, secret, method, key, expires, now)
	if err != nil {
		return S3PresignResult{}, err
	}
	return S3PresignResult{
		Alias:     st.Alias,
		Bucket:    st.Bucket,
		Key:       strings.TrimPrefix(strings.TrimSpace(key), "/"),
		Method:    method,
		URL:       link,
		ExpiresIn: int64(expires / time.Second),
		ExpiresAt: now.Add(expires).Format(time.RFC3339),
	}, nil
}
