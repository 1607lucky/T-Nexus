package mcp

import (
	"context"
	"strings"
)

// PresignS3Args 预签名入参
type PresignS3Args struct {
	Alias          string  `json:"alias" jsonschema:"S3 配置别名（设置里的 alias 或 name）。"`
	Key            string  `json:"key" jsonschema:"对象键（桶内路径），例如 backups/app.tar.gz。"`
	Method         *string `json:"method,omitempty" jsonschema:"GET（默认，下载链接）、PUT（上传链接）或 HEAD。"`
	ExpiresSeconds *int    `json:"expires_seconds,omitempty" jsonschema:"有效期秒数，默认 900，范围 30 到 604800（7 天）。"`
}

func (s *Service) registerS3Tools() {
	// 预签名本身不改动数据，只签发一条临时链接，因此按只读工具登记；
	// 但 method=PUT 的链接等于临时写权限，描述里必须讲清楚。
	addTool(s, "s3_presign",
		"为对象存储生成临时预签名 URL：默认 GET 下载，method=PUT 时是上传链接。链接有效期内任何拿到它的人都能直接访问，最长 7 天。不看也不改对象内容。",
		nil,
		func(a PresignS3Args) string {
			return a.Alias + ":" + strings.TrimPrefix(strings.TrimSpace(a.Key), "/")
		},
		func(ctx context.Context, a PresignS3Args) (any, error) {
			method := ""
			if a.Method != nil {
				method = *a.Method
			}
			secs := 0
			if a.ExpiresSeconds != nil {
				secs = *a.ExpiresSeconds
			}
			return s.PresignS3(a.Alias, a.Key, method, secs)
		})
}
