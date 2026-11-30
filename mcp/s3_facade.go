package mcp

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	objs3 "TNexus/mcp/s3"
)

type (
	S3Storage       = objs3.S3Storage
	S3Error         = objs3.S3Error
	S3PresignResult = objs3.S3PresignResult
	s3ListResult    = objs3.ListResult
)

const s3EmptyHash = objs3.EmptyHash
const s3DirUploadConcurrency = objs3.DirUploadConcurrency

func (s *Service) listS3Records() []S3Storage { return objs3.Default.ListS3Records() }

func (s *Service) ListS3RecordsPublic() []S3Storage { return objs3.Default.ListS3RecordsPublic() }

func (s *Service) S3Aliases() []string { return objs3.Default.S3Aliases() }

func (s *Service) s3ByAlias(alias string) (S3Storage, error) {
	return objs3.Default.S3ByAlias(alias)
}

func (s *Service) s3ByAliasWithSecret(alias string) (S3Storage, string, error) {
	return objs3.Default.S3ByAliasWithSecret(alias)
}

func (s *Service) SaveS3(in S3Storage) error { return objs3.Default.SaveS3(in) }

func (s *Service) DeleteS3(alias string) error { return objs3.Default.DeleteS3(alias) }

func (s *Service) writeS3(list []S3Storage) error { return objs3.Default.WriteS3(list) }

func (s *Service) TestS3Connection(alias string) (map[string]any, error) {
	return objs3.Default.TestS3Connection(alias)
}

func (s *Service) s3ListKeys(ctx context.Context, st S3Storage, secret, prefix string, limit int) ([]string, error) {
	return objs3.Default.S3ListKeys(ctx, st, secret, prefix, limit)
}

func (s *Service) s3Do(ctx context.Context, st S3Storage, secret, method, key string, query url.Values, body io.Reader, contentLength int64, payloadHash, contentType string) (*http.Response, error) {
	return objs3.Default.S3Do(ctx, st, secret, method, key, query, body, contentLength, payloadHash, contentType)
}

func (s *Service) runS3UploadTask(ctx context.Context, alias, localPath, remoteKey string, timeout time.Duration, onData func(string)) (int, string, error) {
	return objs3.Default.RunS3UploadTask(ctx, alias, localPath, remoteKey, timeout, onData)
}

func (s *Service) runS3DownloadTask(ctx context.Context, alias, localPath, remoteKey string, timeout time.Duration, onData func(string)) (int, string, error) {
	return objs3.Default.RunS3DownloadTask(ctx, alias, localPath, remoteKey, timeout, onData)
}

func (s *Service) PresignS3(alias, key, method string, expiresSeconds int) (S3PresignResult, error) {
	return objs3.Default.PresignS3(alias, key, method, expiresSeconds)
}

func (s *Service) s3UploadMultipart(ctx context.Context, st S3Storage, secret, filePath, key string, size int64, onBytes func(int64)) error {
	return objs3.Default.S3UploadMultipart(ctx, st, secret, filePath, key, size, onBytes)
}

func s3UploadFileKey(remoteKey, localFile string) string {
	return objs3.UploadFileKey(remoteKey, localFile)
}

func uploadDirConcurrent(ctx context.Context, files []string, root string, upload func(context.Context, string, string) error) error {
	return objs3.UploadDirConcurrent(ctx, files, root, upload)
}

func s3BuildRequest(ctx context.Context, st S3Storage, secret, method, key string, query url.Values, body io.Reader, contentLength int64, payloadHash, contentType string) (*http.Request, error) {
	return objs3.BuildRequest(ctx, st, secret, method, key, query, body, contentLength, payloadHash, contentType)
}

func isBucketBoundEndpoint(endpoint string) bool { return objs3.IsBucketBoundEndpoint(endpoint) }
func deriveS3Region(endpoint string) string      { return objs3.DeriveRegion(endpoint) }
func effectiveS3Region(st S3Storage) string      { return objs3.EffectiveRegion(st) }

const s3DefaultRegion = objs3.DefaultRegion
