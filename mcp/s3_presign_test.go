package mcp

import (
	"strings"
	"testing"
	"time"
)

// AWS 官方 SigV4 查询串签名示例（GET Object），用来校验 canonical request 拼装正确
func TestS3PresignMatchesAWSVector(t *testing.T) {
	st := S3Storage{
		Alias:       "aws-demo",
		Endpoint:    "s3.amazonaws.com",
		Region:      "us-east-1",
		Bucket:      "examplebucket",
		AccessKeyID: "AKIAIOSFODNN7EXAMPLE",
		UseSSL:      true,
	}
	now := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	got, err := s3PresignURL(st, "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "GET", "test.txt", 24*time.Hour, now)
	if err != nil {
		t.Fatalf("生成预签名失败: %v", err)
	}
	want := "https://examplebucket.s3.amazonaws.com/test.txt?" +
		"X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F20130524%2Fus-east-1%2Fs3%2Faws4_request" +
		"&X-Amz-Date=20130524T000000Z" +
		"&X-Amz-Expires=86400" +
		"&X-Amz-SignedHeaders=host" +
		"&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if got != want {
		t.Fatalf("预签名与 AWS 示例不一致:\n got=%s\nwant=%s", got, want)
	}
}

func TestS3PresignPathStyleAndEncoding(t *testing.T) {
	st := S3Storage{
		Alias:       "minio",
		Endpoint:    "http://127.0.0.1:9000",
		Region:      "cn-hangzhou",
		Bucket:      "backups",
		AccessKeyID: "minioadmin",
		PathStyle:   true,
		UseSSL:      false,
	}
	now := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	got, err := s3PresignURL(st, "minio-secret", "put", "/dir/合同 2026.pdf", 0, now)
	if err != nil {
		t.Fatalf("生成预签名失败: %v", err)
	}
	if !strings.HasPrefix(got, "http://127.0.0.1:9000/backups/dir/%E5%90%88%E5%90%8C%202026.pdf?") {
		t.Fatalf("path-style 路径或编码不对: %s", got)
	}
	if !strings.Contains(got, "X-Amz-Expires=900") {
		t.Fatalf("缺省有效期应为 900 秒: %s", got)
	}
	if !strings.Contains(got, "&X-Amz-Signature=") {
		t.Fatalf("缺少签名: %s", got)
	}
}

func TestS3PresignBucketInEndpoint(t *testing.T) {
	st := S3Storage{
		Alias:            "oss-ap",
		Endpoint:         "https://cn-hangzhou.oss-accesspoint.aliyuncs.com",
		Bucket:           "ap-bucket",
		AccessKeyID:      "ak",
		BucketInEndpoint: true,
		UseSSL:           true,
	}
	got, err := s3PresignURL(st, "sk", "HEAD", "a.txt", time.Minute, time.Now())
	if err != nil {
		t.Fatalf("生成预签名失败: %v", err)
	}
	if !strings.HasPrefix(got, "https://cn-hangzhou.oss-accesspoint.aliyuncs.com/a.txt?") {
		t.Fatalf("桶绑定 Endpoint 时路径不应再拼桶名: %s", got)
	}
}

func TestS3PresignExpiryClamp(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want time.Duration
	}{
		{0, s3PresignDefaultExpiry},
		{time.Second, s3PresignMinExpiry},
		{time.Hour, time.Hour},
		{30 * 24 * time.Hour, s3PresignMaxExpiry},
	}
	for _, c := range cases {
		if got := clampS3PresignExpiry(c.in); got != c.want {
			t.Fatalf("clampS3PresignExpiry(%v)=%v，期望 %v", c.in, got, c.want)
		}
	}
}

func TestS3PresignRejectsBadInput(t *testing.T) {
	st := S3Storage{Alias: "x", Endpoint: "s3.amazonaws.com", Bucket: "b", AccessKeyID: "ak"}
	if _, err := s3PresignURL(st, "sk", "DELETE", "a.txt", time.Minute, time.Now()); err == nil {
		t.Fatal("DELETE 应被拒绝")
	}
	if _, err := s3PresignURL(st, "sk", "GET", "  ", time.Minute, time.Now()); err == nil {
		t.Fatal("空对象键应被拒绝")
	}
	if _, err := s3PresignURL(st, "", "GET", "a.txt", time.Minute, time.Now()); err == nil {
		t.Fatal("缺 SecretKey 应被拒绝")
	}
}
