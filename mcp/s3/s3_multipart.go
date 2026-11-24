package s3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"TNexus/data"
	"TNexus/mcp/storekit"
)

const (
	// s3MultipartThreshold 超过该大小的文件走分片上传（失败可续传）
	s3MultipartThreshold = 16 << 20
	// s3MultipartPartSize 单分片大小，S3 要求除最后一片外不小于 5MB
	s3MultipartPartSize = 8 << 20
	// s3MultipartConcurrency 分片并发数
	s3MultipartConcurrency = 4
	// s3MultipartSessionKeep 断点会话保留时间
	s3MultipartSessionKeep = 7 * 24 * time.Hour
)

type s3CompletedPart struct {
	PartNumber int    `json:"partNumber"`
	ETag       string `json:"etag"`
	Size       int64  `json:"size"`
}

type s3MultipartSession struct {
	Version   int               `json:"version"`
	Alias     string            `json:"alias"`
	Key       string            `json:"key"`
	File      string            `json:"file"`
	Size      int64             `json:"size"`
	ModTime   int64             `json:"modTime"`
	PartSize  int64             `json:"partSize"`
	UploadID  string            `json:"uploadId"`
	Parts     []s3CompletedPart `json:"parts"`
	UpdatedAt string            `json:"updatedAt"`
}

type s3InitiateMultipartResult struct {
	Bucket   string `xml:"Bucket"`
	Key      string `xml:"Key"`
	UploadID string `xml:"UploadId"`
}

type s3CompletePartXML struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

type s3CompleteMultipartRequest struct {
	XMLName xml.Name            `xml:"CompleteMultipartUpload"`
	Parts   []s3CompletePartXML `xml:"Part"`
}

func s3MultipartDir() string {
	return storekit.MustSubdir("s3-multipart")
}

func s3MultipartSessionPath(alias, key, file string, size, modTime int64) string {
	dir := s3MultipartDir()
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\n%s\n%s\n%d\n%d", alias, key, file, size, modTime)))
	return storekit.Join(dir, "mp-"+hex.EncodeToString(sum[:])+".json")
}

func loadS3MultipartSession(alias, key, file string, size, modTime int64) *s3MultipartSession {
	path := s3MultipartSessionPath(alias, key, file, size, modTime)
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var sess s3MultipartSession
	if json.Unmarshal(b, &sess) != nil || sess.UploadID == "" {
		return nil
	}
	if sess.Size != size || sess.ModTime != modTime {
		return nil
	}
	return &sess
}

func saveS3MultipartSession(sess *s3MultipartSession) {
	path := s3MultipartSessionPath(sess.Alias, sess.Key, sess.File, sess.Size, sess.ModTime)
	if path == "" {
		return
	}
	sess.Version = 1
	sess.UpdatedAt = time.Now().Format(time.RFC3339)
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		data.AppLogf("[s3] 保存分片断点失败: %v", err)
		return
	}
	_ = os.Rename(tmp, path)
}

func removeS3MultipartSession(sess *s3MultipartSession) {
	path := s3MultipartSessionPath(sess.Alias, sess.Key, sess.File, sess.Size, sess.ModTime)
	if path != "" {
		_ = os.Remove(path)
	}
}

// pruneS3MultipartSessions 清理过期的断点会话，避免目录无限增长
func pruneS3MultipartSessions() {
	dir := s3MultipartDir()
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cut := time.Now().Add(-s3MultipartSessionKeep)
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() || info.ModTime().After(cut) {
			continue
		}
		_ = os.Remove(storekit.Join(dir, e.Name()))
	}
}

// S3UploadMultipart 分片上传并支持断点续传；onBytes 回报本次新上传的字节数。
func (c *Client) S3UploadMultipart(ctx context.Context, st S3Storage, secret, filePath, key string, size int64, onBytes func(int64)) error {
	partSize := int64(s3MultipartPartSize)
	for size/partSize > 9000 {
		partSize *= 2
	}
	fi, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	modTime := fi.ModTime().UnixNano()

	pruneS3MultipartSessions()
	sess := loadS3MultipartSession(st.Alias, key, filePath, size, modTime)
	if sess != nil && sess.PartSize != partSize {
		sess = nil
	}
	if sess == nil {
		uploadID, err := c.S3CreateMultipart(ctx, st, secret, key)
		if err != nil {
			return err
		}
		sess = &s3MultipartSession{
			Alias:    st.Alias,
			Key:      key,
			File:     filePath,
			Size:     size,
			ModTime:  modTime,
			PartSize: partSize,
			UploadID: uploadID,
		}
		saveS3MultipartSession(sess)
	}

	done := make(map[int]s3CompletedPart, len(sess.Parts))
	for _, p := range sess.Parts {
		done[p.PartNumber] = p
		if onBytes != nil {
			onBytes(p.Size)
		}
	}

	type partJob struct {
		number int
		offset int64
		size   int64
	}
	var jobs []partJob
	for off, n := int64(0), 1; off < size; n++ {
		sz := partSize
		if off+sz > size {
			sz = size - off
		}
		if _, ok := done[n]; !ok {
			jobs = append(jobs, partJob{number: n, offset: off, size: sz})
		}
		off += sz
	}
	if len(jobs) > 0 {
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var (
			mu     sync.Mutex
			wg     sync.WaitGroup
			firstE error
		)
		sem := make(chan struct{}, s3MultipartConcurrency)
		for _, job := range jobs {
			wg.Add(1)
			sem <- struct{}{}
			go func(j partJob) {
				defer wg.Done()
				defer func() { <-sem }()
				if runCtx.Err() != nil {
					return
				}
				part, err := c.S3UploadPart(runCtx, st, secret, filePath, key, sess.UploadID, j.number, j.offset, j.size, onBytes)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if firstE == nil {
						firstE = fmt.Errorf("分片 %d 上传失败: %w", j.number, err)
						cancel()
					}
					return
				}
				done[j.number] = part
				sess.Parts = sess.Parts[:0]
				for _, p := range done {
					sess.Parts = append(sess.Parts, p)
				}
				sort.Slice(sess.Parts, func(i, j int) bool { return sess.Parts[i].PartNumber < sess.Parts[j].PartNumber })
				saveS3MultipartSession(sess)
			}(job)
		}
		wg.Wait()
		if firstE != nil {
			// 保留会话，下次同文件上传会从已完成分片继续
			return firstE
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}

	parts := make([]s3CompletePartXML, 0, len(done))
	for n := 1; n <= len(done); n++ {
		p, ok := done[n]
		if !ok {
			return fmt.Errorf("分片 %d 缺失，无法完成上传", n)
		}
		parts = append(parts, s3CompletePartXML{PartNumber: p.PartNumber, ETag: p.ETag})
	}
	if err := c.S3CompleteMultipart(ctx, st, secret, key, sess.UploadID, parts); err != nil {
		return err
	}
	removeS3MultipartSession(sess)
	return nil
}

func (c *Client) S3CreateMultipart(ctx context.Context, st S3Storage, secret, key string) (string, error) {
	q := url.Values{"uploads": {""}}
	resp, err := c.S3Do(ctx, st, secret, http.MethodPost, key, q, nil, 0, sha256Hex(nil), "application/xml")
	if err != nil {
		return "", fmt.Errorf("初始化分片上传失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("初始化分片上传失败: %s", readS3ErrorBody(resp))
	}
	var out s3InitiateMultipartResult
	if err := xml.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("解析分片上传响应失败: %w", err)
	}
	if out.UploadID == "" {
		return "", fmt.Errorf("初始化分片上传失败: 响应缺少 UploadId")
	}
	return out.UploadID, nil
}

func (c *Client) S3UploadPart(ctx context.Context, st S3Storage, secret, filePath, key, uploadID string, number int, offset, size int64, onBytes func(int64)) (s3CompletedPart, error) {
	buf := make([]byte, size)
	f, err := os.Open(filePath)
	if err != nil {
		return s3CompletedPart{}, err
	}
	_, rerr := f.ReadAt(buf, offset)
	_ = f.Close()
	if rerr != nil && rerr != io.EOF {
		return s3CompletedPart{}, rerr
	}
	hash := sha256Hex(buf)
	var body io.Reader = bytes.NewReader(buf)
	if onBytes != nil {
		body = &s3ProgressReader{r: bytes.NewReader(buf), onRead: onBytes}
	}
	q := url.Values{
		"partNumber": {strconv.Itoa(number)},
		"uploadId":   {uploadID},
	}
	resp, err := c.S3Do(ctx, st, secret, http.MethodPut, key, q, body, size, hash, "application/octet-stream")
	if err != nil {
		return s3CompletedPart{}, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s3CompletedPart{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, readS3ErrorBody(resp))
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		return s3CompletedPart{}, fmt.Errorf("响应缺少 ETag")
	}
	return s3CompletedPart{PartNumber: number, ETag: etag, Size: size}, nil
}

func (c *Client) S3CompleteMultipart(ctx context.Context, st S3Storage, secret, key, uploadID string, parts []s3CompletePartXML) error {
	body, err := xml.Marshal(s3CompleteMultipartRequest{Parts: parts})
	if err != nil {
		return err
	}
	body = append([]byte(xml.Header), body...)
	q := url.Values{"uploadId": {uploadID}}
	resp, err := c.S3Do(ctx, st, secret, http.MethodPost, key, q, bytes.NewReader(body), int64(len(body)), sha256Hex(body), "application/xml")
	if err != nil {
		return fmt.Errorf("合并分片失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("合并分片失败: %s", readS3ErrorBody(resp))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}
