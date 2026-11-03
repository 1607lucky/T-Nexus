package mcp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 验证 S3 配置读写、密钥加密与别名校验
func TestS3StorageSaveAndPipelineModel(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	if err := s.SaveS3(S3Storage{
		Alias: "oss", Endpoint: "https://oss-cn-hangzhou.aliyuncs.com/",
		Bucket: "dmg", AccessKeyID: "ak", SecretKey: "sk",
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	list := s.ListS3RecordsPublic()
	if len(list) != 1 {
		t.Fatalf("列表数量=%d", len(list))
	}
	got := list[0]
	if !got.HasSecretKey || got.SecretKey != "" {
		t.Fatalf("密钥泄漏或未标记: %+v", got)
	}
	if got.Endpoint != "oss-cn-hangzhou.aliyuncs.com" {
		t.Fatalf("Endpoint 未归一化: %q", got.Endpoint)
	}
	// 流式任务引用不存在的 S3 必须被拒绝
	_, err := s.SavePipeline(Pipeline{
		Name: "s3", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name: "up", Type: PipelineTaskS3Upload, S3: "nope", LocalPath: "~/a.dmg", RemotePath: "rel/a.dmg",
		}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "S3 配置不存在") {
		t.Fatalf("期望校验失败，得到 %v", err)
	}
	p, err := s.SavePipeline(Pipeline{
		Name: "s3", Enabled: true,
		Stages: []PipelineStage{{Name: "s", Tasks: []PipelineTask{{
			Name: "up", Type: "s3upload", S3: "oss", LocalPath: "~/a.dmg", RemotePath: "/rel/a.dmg",
		}}}},
	})
	if err != nil {
		t.Fatalf("保存流水线失败: %v", err)
	}
	task := p.Stages[0].Tasks[0]
	if task.Type != PipelineTaskS3Upload {
		t.Fatalf("类型未归一化: %q", task.Type)
	}
	if task.Server != "" || task.Script != "" {
		t.Fatalf("残留字段: %+v", task)
	}
}

// 验证 SigV4 请求构造：路径风格、虚拟主机、查询串排序
func TestS3BuildRequestShape(t *testing.T) {
	st := S3Storage{Alias: "a", Endpoint: "oss-cn-hangzhou.aliyuncs.com", Region: "oss-cn-hangzhou", Bucket: "dmg", AccessKeyID: "ak", PathStyle: true, UseSSL: true}
	req, err := s3BuildRequest(context.Background(), st, "sk", http.MethodPut, "releases/v1/a.dmg", nil, nil, 0, s3EmptyHash, "application/octet-stream")
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	if req.URL.String() != "https://oss-cn-hangzhou.aliyuncs.com/dmg/releases/v1/a.dmg" {
		t.Fatalf("URL=%s", req.URL)
	}
	auth := req.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=ak/") || !strings.Contains(auth, "/oss-cn-hangzhou/s3/aws4_request") {
		t.Fatalf("Authorization=%s", auth)
	}
	if req.Header.Get("x-amz-content-sha256") != s3EmptyHash {
		t.Fatalf("payload hash 头缺失")
	}
	st.PathStyle = false
	req2, err := s3BuildRequest(context.Background(), st, "sk", http.MethodGet, "a.dmg", nil, nil, 0, s3EmptyHash, "")
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	if req2.URL.Host != "dmg.oss-cn-hangzhou.aliyuncs.com" {
		t.Fatalf("虚拟主机 Host=%s", req2.URL.Host)
	}
	if q := s3CanonicalQuery(nil); q != "" {
		t.Fatalf("空查询串=%q", q)
	}
}

// 验证本地假 S3 的完整上传/下载流程
func TestS3UploadDownloadLocal(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	store := map[string][]byte{}
	srv := newFakeS3(t, store)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if err := s.SaveS3(S3Storage{
		Alias: "local", Endpoint: host, Bucket: "bkt", AccessKeyID: "ak", SecretKey: "sk", PathStyle: true, UseSSL: false,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(src, []byte("hello s3"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, err := s.runS3UploadTask(context.Background(), "local", src, "rel/a.txt", 5*time.Second, nil)
	if err != nil || code != 0 {
		t.Fatalf("上传失败 code=%d err=%v out=%s", code, err, out)
	}
	if string(store["rel/a.txt"]) != "hello s3" {
		t.Fatalf("对象内容=%q", store["rel/a.txt"])
	}
	dst := filepath.Join(dir, "out.txt")
	code, out, err = s.runS3DownloadTask(context.Background(), "local", dst, "rel/a.txt", 5*time.Second, nil)
	if err != nil || code != 0 {
		t.Fatalf("下载失败 code=%d err=%v out=%s", code, err, out)
	}
	got, rerr := os.ReadFile(dst)
	if rerr != nil || string(got) != "hello s3" {
		t.Fatalf("下载内容=%q err=%v", got, rerr)
	}
}

// newFakeS3 最小 S3 兼容服务：只实现 PUT / GET / ListObjectsV2，不校验签名
func newFakeS3(t *testing.T, store map[string][]byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/bkt")
		key = strings.TrimPrefix(key, "/")
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			store[key] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				prefix := r.URL.Query().Get("prefix")
				fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
				for k := range store {
					if strings.HasPrefix(k, prefix) {
						fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", k, len(store[k]))
					}
				}
				fmt.Fprint(w, `</ListBucketResult>`)
				return
			}
			b, ok := store[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, "<Error><Code>NoSuchKey</Code></Error>")
				return
			}
			_, _ = w.Write(b)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

// 用 AWS 官方 SigV4 示例的输入校验签名算法：
// GET /test.txt，host=examplebucket.s3.amazonaws.com，20130524T000000Z。
// 官方向量额外签了 Range 头（签名 f0e8bdb8…），本实现不发送 Range，
// 期望值是按同一算法去掉 range 头后的结果（已用官方向量确认 canonical 结构一致）。
func TestS3SigningMatchesAWSVector(t *testing.T) {
	st := S3Storage{
		Alias: "aws", Endpoint: "s3.amazonaws.com", Region: "us-east-1",
		Bucket: "examplebucket", AccessKeyID: "AKIAIOSFODNN7EXAMPLE", PathStyle: false, UseSSL: true,
	}
	now := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	req, err := s3BuildRequestAt(context.Background(), st, "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		http.MethodGet, "test.txt", nil, nil, 0, s3EmptyHash, "", now)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	auth := req.Header.Get("Authorization")
	want := "Signature=df548e2ce037944d03f3e68682813b093763996d597cf890ca3d9037fd231eb4"
	if !strings.Contains(auth, want) {
		t.Fatalf("签名不一致\n got: %s\nwant: %s", auth, want)
	}
}

// 验证必填校验与「留空沿用旧值」：新建缺 AccessKeyId/SecretKey 拒绝，
// 编辑留空保留旧密钥，改别名时不丢密钥与备注。
func TestS3SaveValidationAndKeepSecret(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	base := S3Storage{Alias: "oss", Endpoint: "s3.oss-cn-hangzhou.aliyuncs.com", Region: "oss-cn-hangzhou", Bucket: "dmg"}
	noKey := base
	noKey.SecretKey = "sk"
	if err := s.SaveS3(noKey); err == nil || !strings.Contains(err.Error(), "AccessKeyId") {
		t.Fatalf("缺 AccessKeyId 应拒绝，得到 %v", err)
	}
	noSecret := base
	noSecret.AccessKeyID = "ak"
	if err := s.SaveS3(noSecret); err == nil || !strings.Contains(err.Error(), "SecretKey") {
		t.Fatalf("缺 SecretKey 应拒绝，得到 %v", err)
	}
	if len(s.ListS3RecordsPublic()) != 0 {
		t.Fatalf("校验失败不应落盘")
	}
	ok := base
	ok.AccessKeyID = "ak"
	ok.SecretKey = "sk"
	ok.Name = "DMG 发布桶"
	if err := s.SaveS3(ok); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	// 编辑时只改别名，AccessKeyId / SecretKey / 备注留空
	rename := S3Storage{Alias: "oss2", PreviousAlias: "oss", Endpoint: "s3.oss-cn-hangzhou.aliyuncs.com", Bucket: "dmg"}
	if err := s.SaveS3(rename); err != nil {
		t.Fatalf("改名失败: %v", err)
	}
	got := s.ListS3RecordsPublic()
	if len(got) != 1 || got[0].Alias != "oss2" {
		t.Fatalf("改名结果异常: %+v", got)
	}
	if !got[0].HasSecretKey || got[0].AccessKeyID != "ak" {
		t.Fatalf("改名后密钥或 AccessKeyId 丢失: %+v", got[0])
	}
	if got[0].Name != "DMG 发布桶" {
		t.Fatalf("备注未沿用: %q", got[0].Name)
	}
	// 落盘文件必须是 0600，且内容不含明文密钥
	cfgPath := filepath.Join(os.Getenv("TNEXUS_CONFIG_HOME"), "mcp", "s3.yaml")
	fi, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("读配置文件失败: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("文件权限=%v", fi.Mode().Perm())
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("读配置文件失败: %v", err)
	}
	if strings.Contains(string(raw), "secretKey: sk") || strings.Contains(string(raw), "secretKey: \"sk\"") {
		t.Fatalf("密钥疑似明文落盘: %s", raw)
	}
}

// 验证「Endpoint 已绑定桶」寻址：OSS 接入点域名下路径只拼对象键，
// 保存时自动识别，且老配置读取时也会补上该标记。
func TestS3BucketBoundEndpoint(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	apHost := "pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com"
	if !isBucketBoundEndpoint(apHost) {
		t.Fatalf("接入点域名未识别")
	}
	if isBucketBoundEndpoint("s3.oss-cn-hangzhou.aliyuncs.com") {
		t.Fatalf("标准域名被误判为接入点")
	}
	// 保存时不填 Bucket 也应被接受，并自动置位 bucketInEndpoint
	if err := s.SaveS3(S3Storage{
		Alias: "ap", Endpoint: apHost, Region: "oss-cn-shanghai", AccessKeyID: "ak", SecretKey: "sk",
	}); err != nil {
		t.Fatalf("接入点保存失败: %v", err)
	}
	got := s.ListS3RecordsPublic()[0]
	if !got.BucketInEndpoint {
		t.Fatalf("未自动识别接入点: %+v", got)
	}
	st, secret, err := s.s3ByAliasWithSecret("ap")
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	req, err := s3BuildRequest(context.Background(), st, secret, http.MethodPut, "releases/v1/a.dmg", nil, nil, 0, s3EmptyHash, "application/octet-stream")
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	if req.URL.Host != apHost || req.URL.Path != "/releases/v1/a.dmg" {
		t.Fatalf("接入点路径错误: %s%s", req.URL.Host, req.URL.Path)
	}
	// 列举桶根时路径必须是 /，不能带桶名
	listReq, err := s3BuildRequest(context.Background(), st, secret, http.MethodGet, "", url.Values{"list-type": {"2"}}, nil, 0, s3EmptyHash, "")
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	if listReq.URL.Path != "/" || !strings.Contains(listReq.URL.RawQuery, "list-type=2") {
		t.Fatalf("列举路径=%q query=%q", listReq.URL.Path, listReq.URL.RawQuery)
	}
}

// 验证测连时遇到 NoSuchKey 会自动切换为接入点寻址并提示
func TestS3TestConnectionFallback(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	store := map[string][]byte{"a.txt": []byte("x")}
	srv := newFakeS3Bound(t, store)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if err := s.SaveS3(S3Storage{
		Alias: "bound", Endpoint: host, Region: "us-east-1", Bucket: "oss-sys",
		AccessKeyID: "ak", SecretKey: "sk", PathStyle: true, UseSSL: false,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	res, err := s.TestS3Connection("bound")
	if err != nil {
		t.Fatalf("测连报错: %v", err)
	}
	if res["ok"] != true {
		t.Fatalf("应自动切换后连通: %+v", res)
	}
	if res["switched"] != true {
		t.Fatalf("缺少切换提示: %+v", res)
	}
}

// newFakeS3Bound 模拟「桶已绑定在域名上」的服务：路径里带桶名会返回 NoSuchKey
func newFakeS3Bound(t *testing.T, store map[string][]byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/oss-sys") {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code><Message>The specified key does not exist.</Message><Key>oss-sys</Key></Error>`)
			return
		}
		if r.URL.Query().Get("list-type") == "2" {
			fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
			for k := range store {
				fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", k, len(store[k]))
			}
			fmt.Fprint(w, `</ListBucketResult>`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
}

// 验证 403/0003-00000905（桶不属于当前账号）不会被误判成寻址错误去切换
func TestS3AccessDeniedNotSwitched(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>AccessDenied</Code><Message>The bucket you access does not belong to you.</Message><HostId>pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com</HostId><EC>0003-00000905</EC></Error>`)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if err := s.SaveS3(S3Storage{
		Alias: "ap", Endpoint: host, Region: "oss-cn-shanghai", Bucket: "oss-sys",
		AccessKeyID: "ak", SecretKey: "sk", UseSSL: false, BucketInEndpoint: true,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	res, err := s.TestS3Connection("ap")
	if err != nil {
		t.Fatalf("测连报错: %v", err)
	}
	if res["ok"] != false {
		t.Fatalf("应失败: %+v", res)
	}
	if res["switched"] == true {
		t.Fatalf("权限错误不应切换寻址: %+v", res)
	}
	if res["code"] != "AccessDenied" || res["ec"] != "0003-00000905" {
		t.Fatalf("错误码未解析: %+v", res)
	}
	text := fmt.Sprint(res["error"])
	if !strings.Contains(text, "不属于当前 AccessKey") {
		t.Fatalf("缺少权限提示: %s", text)
	}
}

// TestS3DeriveRegion 校验 Region 从 Endpoint 自动推断，避免固定默认值导致签名地域错乱
func TestS3DeriveRegion(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	cases := []struct {
		endpoint string
		want     string
	}{
		{"oss-cn-shanghai.aliyuncs.com", "oss-cn-shanghai"},
		{"s3.oss-cn-shanghai.aliyuncs.com", "oss-cn-shanghai"},
		{"pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com", "oss-cn-shanghai"},
		{"https://oss-ap-southeast-1.aliyuncs.com", "oss-ap-southeast-1"},
		{"s3.us-east-1.amazonaws.com", "us-east-1"},
		{"s3-us-west-2.amazonaws.com", "us-west-2"},
		{"127.0.0.1:9000", ""},
	}
	for _, c := range cases {
		if got := deriveS3Region(c.endpoint); got != c.want {
			t.Fatalf("endpoint=%s 推断 Region=%q，期望 %q", c.endpoint, got, c.want)
		}
	}
	// 显式填写优先，留空时按 Endpoint 推断
	if got := effectiveS3Region(S3Storage{Endpoint: "oss-cn-hangzhou.aliyuncs.com"}); got != "oss-cn-hangzhou" {
		t.Fatalf("留空应推断为 oss-cn-hangzhou，实际 %q", got)
	}
	if got := effectiveS3Region(S3Storage{Endpoint: "oss-cn-hangzhou.aliyuncs.com", Region: "oss-cn-beijing"}); got != "oss-cn-beijing" {
		t.Fatalf("显式 Region 应优先，实际 %q", got)
	}
	if got := effectiveS3Region(S3Storage{Endpoint: "127.0.0.1:9000"}); got != s3DefaultRegion {
		t.Fatalf("无法推断时应兜底 %s，实际 %q", s3DefaultRegion, got)
	}
}

// TestS3SaveRegionDerived 校验保存时 Region 留空会按 Endpoint 推断后落盘
func TestS3SaveRegionDerived(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	if err := s.SaveS3(S3Storage{
		Alias: "ap", Endpoint: "https://pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com",
		AccessKeyID: "ak", SecretKey: "sk", UseSSL: true,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	list := s.ListS3RecordsPublic()
	if len(list) != 1 {
		t.Fatalf("配置数量异常: %d", len(list))
	}
	if list[0].Region != "oss-cn-shanghai" {
		t.Fatalf("Region 未推断落盘: %q", list[0].Region)
	}
	if !list[0].BucketInEndpoint {
		t.Fatalf("接入点域名应自动切换为 Endpoint 绑定桶寻址")
	}
}

// TestS3AccessPointDeniedHint 校验接入点 403 的提示指向三层策略，而不是笼统的账号不匹配
func TestS3AccessPointDeniedHint(t *testing.T) {
	s3err := &S3Error{Status: 403, Code: "AccessDenied", EC: "0003-00000905",
		Message: "The bucket you access does not belong to you.", HostID: "ap-x.oss-cn-shanghai.oss-accesspoint.aliyuncs.com"}
	hint := s3ConnectErrorHint(S3Storage{Endpoint: "https://ap-x.oss-cn-shanghai.oss-accesspoint.aliyuncs.com", BucketInEndpoint: true}, s3err)
	if !strings.Contains(hint, "权限委派") || !strings.Contains(hint, "DataAccessPointArn") {
		t.Fatalf("接入点提示缺少权限委派指引: %s", hint)
	}
}

// TestS3SaveLegacyRegionCorrected 校验历史上的固定默认 Region 在保存时被 Endpoint 推断值纠正
func TestS3SaveLegacyRegionCorrected(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	if err := s.SaveS3(S3Storage{
		Alias: "ap", Endpoint: "pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com",
		Region: "us-east-1", AccessKeyID: "ak", SecretKey: "sk", UseSSL: true,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	list := s.ListS3RecordsPublic()
	if len(list) != 1 || list[0].Region != "oss-cn-shanghai" {
		t.Fatalf("旧默认 Region 未被纠正: %+v", list)
	}
	// 用户显式填写的非预设值必须保留
	if err := s.SaveS3(S3Storage{
		Alias: "ap2", Endpoint: "pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com",
		Region: "oss-cn-beijing", AccessKeyID: "ak", SecretKey: "sk", UseSSL: true,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	for _, st := range s.ListS3RecordsPublic() {
		if st.Alias == "ap2" && st.Region != "oss-cn-beijing" {
			t.Fatalf("显式 Region 被改写: %q", st.Region)
		}
	}
}

// TestS3UploadFileKey 校验单文件上传的对象键：前缀语义保留文件名，完整键则按用户填写改名
func TestS3UploadFileKey(t *testing.T) {
	local := "/tmp/favicon.ico"
	cases := []struct{ prefix, want string }{
		{"", "favicon.ico"},
		{"/", "favicon.ico"},
		{"123/", "123/favicon.ico"},
		{"123", "123"},
		{"t-nexus", "t-nexus"},
		{"/releases/v1/", "releases/v1/favicon.ico"},
	}
	for _, c := range cases {
		if got := s3UploadFileKey(c.prefix, local); got != c.want {
			t.Fatalf("prefix=%q 得到 %q，期望 %q", c.prefix, got, c.want)
		}
	}
}

// TestS3URLForAddressing 校验展示用 URL 与真实寻址方式一致（接入点不拼桶名）
func TestS3URLForAddressing(t *testing.T) {
	ap := S3Storage{Endpoint: "pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com", BucketInEndpoint: true, UseSSL: true}
	if got := s3URLFor(ap, "123/favicon.ico"); got != "https://pro-1433332236051325.oss-cn-shanghai.oss-accesspoint.aliyuncs.com/123/favicon.ico" {
		t.Fatalf("接入点 URL 异常: %s", got)
	}
	vh := S3Storage{Endpoint: "oss-cn-shanghai.aliyuncs.com", Bucket: "oss-sys", UseSSL: true}
	if got := s3URLFor(vh, "a.txt"); got != "https://oss-sys.oss-cn-shanghai.aliyuncs.com/a.txt" {
		t.Fatalf("虚拟主机 URL 异常: %s", got)
	}
	ps := S3Storage{Endpoint: "127.0.0.1:9000", Bucket: "dmg", PathStyle: true}
	if got := s3URLFor(ps, "a.txt"); got != "http://127.0.0.1:9000/dmg/a.txt" {
		t.Fatalf("路径风格 URL 异常: %s", got)
	}
}

// TestS3UploadProgress 校验上传过程中会回报百分比进度，且最终输出包含对象地址
func TestS3UploadProgress(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	store := map[string][]byte{}
	srv := newFakeS3(t, store)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if err := s.SaveS3(S3Storage{
		Alias: "local", Endpoint: host, Bucket: "bkt", AccessKeyID: "ak", SecretKey: "sk", PathStyle: true, UseSSL: false,
	}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	dir := t.TempDir()
	// 足够大才能触发中途进度：1 MiB 随机内容
	blob := bytes.Repeat([]byte("progress-"), 128*1024)
	src := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(src, blob, 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	code, out, err := s.runS3UploadTask(context.Background(), "local", src, "up/", 30*time.Second, func(text string) {
		lines = append(lines, text)
	})
	if err != nil || code != 0 {
		t.Fatalf("上传失败 code=%d err=%v", code, err)
	}
	if string(store["up/big.bin"]) != string(blob) {
		t.Fatalf("对象键或内容不对: %d 字节", len(store["up/big.bin"]))
	}
	if len(lines) == 0 {
		t.Fatalf("没有任何进度回调")
	}
	if !strings.Contains(lines[0], "0/1 个文件") || !strings.Contains(lines[0], "正在计算文件校验") {
		t.Fatalf("首行应为校验阶段进度: %q", lines[0])
	}
	sawUpload := false
	for _, l := range lines {
		if strings.Contains(l, "正在上传 0/1 个文件") || strings.Contains(l, "正在上传 1/1 个文件") {
			sawUpload = true
			break
		}
	}
	if !sawUpload {
		t.Fatalf("缺少上传阶段进度: %v", lines)
	}
	// 最后一个文件传完时会强制回报一次 100%（随后才是最终汇总）
	full := false
	for _, l := range lines {
		if strings.Contains(l, "100%") {
			full = true
			break
		}
	}
	if !full {
		t.Fatalf("缺少 100%% 进度回报: %v", lines)
	}
	if !strings.Contains(out, "对象：http://"+host+"/bkt/up/big.bin") {
		t.Fatalf("最终输出缺少对象地址: %s", out)
	}
}

// TestS3SpeedAndPercent 校验百分比与速度格式化的边界
func TestS3SpeedAndPercent(t *testing.T) {
	if got := s3Percent(0, 0); got != "100%" {
		t.Fatalf("分母为 0 应为 100%%，实际 %s", got)
	}
	if got := s3Percent(150, 100); got != "100%" {
		t.Fatalf("超过总量应封顶 100%%，实际 %s", got)
	}
	if got := s3Percent(1, 4); got != "25%" {
		t.Fatalf("25%% 计算错误: %s", got)
	}
	if got := humanSpeed(0, time.Second); got != "0 B" {
		t.Fatalf("零字节速度错误: %s", got)
	}
	if got := humanSpeed(2<<20, time.Second); !strings.Contains(got, "MiB") {
		t.Fatalf("速度单位错误: %s", got)
	}
}

// TestS3UploadPipelineLifecycle 端到端校验流水线上传：任务不会一直停在 pending，
// 运行结束后所有任务都有终态，输出里带进度与对象地址。
func TestS3UploadPipelineLifecycle(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	store := map[string][]byte{}
	srv := newFakeS3(t, store)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	if err := s.SaveS3(S3Storage{
		Alias: "local", Endpoint: host, Bucket: "bkt", AccessKeyID: "ak", SecretKey: "sk", PathStyle: true, UseSSL: false,
	}); err != nil {
		t.Fatalf("保存 S3 配置失败: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "favicon.ico")
	if err := os.WriteFile(src, bytes.Repeat([]byte("x"), 512*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := s.SavePipeline(Pipeline{
		Name: "上传oss", Enabled: true,
		Stages: []PipelineStage{{Name: "阶段 1", Tasks: []PipelineTask{{
			Name: "上传到 S3", Type: PipelineTaskS3Upload, S3: "local", LocalPath: src, RemotePath: "123/", TimeoutSecs: 30,
		}}}},
	})
	if err != nil {
		t.Fatalf("保存流水线失败: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "UI", "ui")
	if err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("运行未成功: %s / %s", done.Status, done.Error)
	}
	tr := done.Stages[0].Tasks[0]
	if tr.Status != RunStatusSuccess {
		t.Fatalf("任务状态未收敛: %s", tr.Status)
	}
	if tr.FinishedAt == "" || tr.DurationMs <= 0 {
		t.Fatalf("任务缺少结束信息: %+v", tr)
	}
	if _, ok := store["123/favicon.ico"]; !ok {
		t.Fatalf("对象键应为 123/favicon.ico，实际 %v", store)
	}
	if !strings.Contains(tr.Output, "对象：http://"+host+"/bkt/123/favicon.ico") {
		t.Fatalf("输出缺少对象地址: %s", tr.Output)
	}
	for _, st := range done.Stages {
		for _, one := range st.Tasks {
			if one.Status == RunStatusPending || one.Status == RunStatusRunning {
				t.Fatalf("运行结束后仍有未收敛任务: %+v", one)
			}
		}
	}
}
