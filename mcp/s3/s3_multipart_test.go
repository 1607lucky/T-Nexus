package s3

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"
	"time"
)

func isolatedConfigHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "tnexus-s3-cfg-")
	if err != nil {
		t.Fatalf("建临时配置目录失败: %v", err)
	}
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Cleanup(func() {
		for i := 0; i < 100; i++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return dir
}

func TestS3MultipartSessionRoundTrip(t *testing.T) {
	isolatedConfigHome(t)
	sess := &s3MultipartSession{
		Alias:    "oss-main",
		Key:      "backups/app.tar",
		File:     "/tmp/app.tar",
		Size:     100 << 20,
		ModTime:  1730000000,
		PartSize: s3MultipartPartSize,
		UploadID: "upload-1",
		Parts:    []s3CompletedPart{{PartNumber: 1, ETag: `"etag-1"`, Size: s3MultipartPartSize}},
	}
	saveS3MultipartSession(sess)

	got := loadS3MultipartSession("oss-main", "backups/app.tar", "/tmp/app.tar", 100<<20, 1730000000)
	if got == nil {
		t.Fatal("应能读回断点会话")
	}
	if got.UploadID != "upload-1" || len(got.Parts) != 1 || got.Parts[0].ETag != `"etag-1"` {
		t.Fatalf("断点会话内容不一致: %+v", got)
	}
	if loadS3MultipartSession("oss-main", "backups/app.tar", "/tmp/app.tar", 101<<20, 1730000000) != nil {
		t.Fatal("文件大小变化后旧会话应失效")
	}
	if loadS3MultipartSession("oss-main", "backups/app.tar", "/tmp/app.tar", 100<<20, 1730000001) != nil {
		t.Fatal("文件修改时间变化后旧会话应失效")
	}

	removeS3MultipartSession(sess)
	if loadS3MultipartSession("oss-main", "backups/app.tar", "/tmp/app.tar", 100<<20, 1730000000) != nil {
		t.Fatal("删除后不应再读到会话")
	}
}

func TestS3CompleteMultipartXML(t *testing.T) {
	body, err := xml.Marshal(s3CompleteMultipartRequest{Parts: []s3CompletePartXML{
		{PartNumber: 1, ETag: `"e1"`},
		{PartNumber: 2, ETag: `"e2"`},
	}})
	if err != nil {
		t.Fatalf("序列化: %v", err)
	}
	out := string(body)
	for _, want := range []string{"<CompleteMultipartUpload>", "<PartNumber>1</PartNumber>", "<ETag>&#34;e1&#34;</ETag>", "</CompleteMultipartUpload>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("XML 缺少 %s: %s", want, out)
		}
	}
}
