package s3

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestS3BuildRequestShape(t *testing.T) {
	st := S3Storage{Alias: "a", Endpoint: "oss-cn-hangzhou.aliyuncs.com", Region: "oss-cn-hangzhou", Bucket: "dmg", AccessKeyID: "ak", PathStyle: true, UseSSL: true}
	req, err := BuildRequest(context.Background(), st, "sk", http.MethodPut, "releases/v1/a.dmg", nil, nil, 0, EmptyHash, "application/octet-stream")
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
	if req.Header.Get("x-amz-content-sha256") != EmptyHash {
		t.Fatalf("payload hash 头缺失")
	}
	st.PathStyle = false
	req2, err := BuildRequest(context.Background(), st, "sk", http.MethodGet, "a.dmg", nil, nil, 0, EmptyHash, "")
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	if req2.URL.Host != "dmg.oss-cn-hangzhou.aliyuncs.com" {
		t.Fatalf("虚拟主机 Host=%s", req2.URL.Host)
	}
	if q := CanonicalQuery(nil); q != "" {
		t.Fatalf("空查询串=%q", q)
	}
}

// 验证本地假 S3 的完整上传/下载流程

func TestS3SigningMatchesAWSVector(t *testing.T) {
	st := S3Storage{
		Alias: "aws", Endpoint: "s3.amazonaws.com", Region: "us-east-1",
		Bucket: "examplebucket", AccessKeyID: "AKIAIOSFODNN7EXAMPLE", PathStyle: false, UseSSL: true,
	}
	now := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	req, err := BuildRequestAt(context.Background(), st, "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		http.MethodGet, "test.txt", nil, nil, 0, EmptyHash, "", now)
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

func TestS3AccessPointDeniedHint(t *testing.T) {
	s3err := &S3Error{Status: 403, Code: "AccessDenied", EC: "0003-00000905",
		Message: "The bucket you access does not belong to you.", HostID: "ap-x.oss-cn-shanghai.oss-accesspoint.aliyuncs.com"}
	hint := s3ConnectErrorHint(S3Storage{Endpoint: "https://ap-x.oss-cn-shanghai.oss-accesspoint.aliyuncs.com", BucketInEndpoint: true}, s3err)
	if !strings.Contains(hint, "权限委派") || !strings.Contains(hint, "DataAccessPointArn") {
		t.Fatalf("接入点提示缺少权限委派指引: %s", hint)
	}
}

// TestS3SaveLegacyRegionCorrected 校验历史上的固定默认 Region 在保存时被 Endpoint 推断值纠正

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
		if got := UploadFileKey(c.prefix, local); got != c.want {
			t.Fatalf("prefix=%q 得到 %q，期望 %q", c.prefix, got, c.want)
		}
	}
}

// TestS3URLForAddressing 校验展示用 URL 与真实寻址方式一致（接入点不拼桶名）

func TestS3URLForAddressing(t *testing.T) {
	ap := S3Storage{Endpoint: "pro-0000000000000000.oss-cn-shanghai.oss-accesspoint.aliyuncs.com", BucketInEndpoint: true, UseSSL: true}
	if got := URLFor(ap, "123/favicon.ico"); got != "https://pro-0000000000000000.oss-cn-shanghai.oss-accesspoint.aliyuncs.com/123/favicon.ico" {
		t.Fatalf("接入点 URL 异常: %s", got)
	}
	vh := S3Storage{Endpoint: "oss-cn-shanghai.aliyuncs.com", Bucket: "oss-sys", UseSSL: true}
	if got := URLFor(vh, "a.txt"); got != "https://oss-sys.oss-cn-shanghai.aliyuncs.com/a.txt" {
		t.Fatalf("虚拟主机 URL 异常: %s", got)
	}
	ps := S3Storage{Endpoint: "127.0.0.1:9000", Bucket: "dmg", PathStyle: true}
	if got := URLFor(ps, "a.txt"); got != "http://127.0.0.1:9000/dmg/a.txt" {
		t.Fatalf("路径风格 URL 异常: %s", got)
	}
}

// TestS3UploadProgress 校验上传过程中会回报百分比进度，且最终输出包含对象地址

func TestS3SpeedAndPercent(t *testing.T) {
	if got := Percent(0, 0); got != "100%" {
		t.Fatalf("分母为 0 应为 100%%，实际 %s", got)
	}
	if got := Percent(150, 100); got != "100%" {
		t.Fatalf("超过总量应封顶 100%%，实际 %s", got)
	}
	if got := Percent(1, 4); got != "25%" {
		t.Fatalf("25%% 计算错误: %s", got)
	}
	if got := HumanSpeed(0, time.Second); got != "0 B" {
		t.Fatalf("零字节速度错误: %s", got)
	}
	if got := HumanSpeed(2<<20, time.Second); !strings.Contains(got, "MiB") {
		t.Fatalf("速度单位错误: %s", got)
	}
}

// TestS3UploadPipelineLifecycle 端到端校验流水线上传：任务不会一直停在 pending，
// 运行结束后所有任务都有终态，输出里带进度与对象地址。
