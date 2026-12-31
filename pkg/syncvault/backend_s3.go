package syncvault

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// S3Config 定义零依赖 S3 兼容存储连接参数。
type S3Config struct {
	Endpoint  string
	Bucket    string
	Region    string
	Prefix    string
	AccessKey string
	SecretKey string
	PathStyle bool
}

// S3Backend 基于 Go 标准库实现 AWS Signature Version 4 与核心 S3 REST 操作，0 第三方 SDK 依赖。
// 兼容 Cloudflare R2、阿里云 OSS、腾讯云 COS、MinIO、AWS S3、Backblaze B2。
type S3Backend struct {
	endpoint  *url.URL
	bucket    string
	region    string
	prefix    string
	accessKey string
	secretKey string
	pathStyle bool
	client    *http.Client
	nowFn     func() time.Time
}

// NewS3Backend 构造 S3 兼容对象存储后端。
func NewS3Backend(cfg S3Config, httpClient *http.Client) (*S3Backend, error) {
	ep := strings.TrimSpace(cfg.Endpoint)
	if ep == "" {
		return nil, errors.New("S3 Endpoint 地址不能为空")
	}
	parsed, err := url.Parse(ep)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("无效的 S3 Endpoint 地址: %q", cfg.Endpoint)
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, errors.New("S3 Bucket 名称不能为空")
	}
	ak := strings.TrimSpace(cfg.AccessKey)
	sk := strings.TrimSpace(cfg.SecretKey)
	if ak == "" || sk == "" {
		return nil, errors.New("S3 Access Key 与 Secret Key 不能为空")
	}
	prefix, err := cleanPrefix(cfg.Prefix)
	if err != nil {
		return nil, fmt.Errorf("无效的 S3 对象前缀: %w", err)
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = inferS3Region(parsed.Host)
	}
	if httpClient == nil {
		return nil, fmt.Errorf("未配置同步存储客户端")
	}
	return &S3Backend{
		endpoint:  parsed,
		bucket:    bucket,
		region:    region,
		prefix:    prefix,
		accessKey: ak,
		secretKey: sk,
		pathStyle: cfg.PathStyle,
		client:    httpClient,
		nowFn:     func() time.Time { return time.Now().UTC() },
	}, nil
}

func inferS3Region(host string) string {
	lower := strings.ToLower(host)
	if strings.Contains(lower, "r2.cloudflarestorage.com") {
		return "auto"
	}
	// 阿里云 OSS: oss-cn-hangzhou.aliyuncs.com
	if idx := strings.Index(lower, "oss-"); idx >= 0 {
		rest := lower[idx:]
		if dot := strings.IndexByte(rest, '.'); dot > 4 {
			return rest[:dot]
		}
	}
	// 腾讯云 COS: cos.ap-shanghai.myqcloud.com
	if strings.HasPrefix(lower, "cos.") {
		parts := strings.Split(lower, ".")
		if len(parts) >= 3 && parts[1] != "" {
			return parts[1]
		}
	}
	// AWS S3: s3.us-west-2.amazonaws.com
	if strings.HasPrefix(lower, "s3.") && strings.Contains(lower, "amazonaws.com") {
		parts := strings.Split(lower, ".")
		if len(parts) >= 3 && parts[1] != "amazonaws" {
			return parts[1]
		}
	}
	return "us-east-1"
}

func (b *S3Backend) stripPrefix(full string) string {
	if b.prefix == "" {
		return strings.TrimPrefix(full, "/")
	}
	return strings.TrimPrefix(strings.TrimPrefix(full, "/"), b.prefix+"/")
}

func canonicalS3Host(scheme, rawHost string) string {
	host := strings.ToLower(strings.TrimSpace(rawHost))
	if h, p, err := net.SplitHostPort(host); err == nil {
		if (strings.EqualFold(scheme, "https") && p == "443") || (strings.EqualFold(scheme, "http") && p == "80") {
			if strings.Contains(h, ":") {
				return "[" + h + "]"
			}
			return h
		}
	}
	return host
}

func (b *S3Backend) buildRequestURL(objectKey string, query url.Values) (reqURL string, hostHeader string, canonicalURI string) {
	basePath := strings.TrimSuffix(b.endpoint.Path, "/")
	if b.pathStyle {
		hostHeader = canonicalS3Host(b.endpoint.Scheme, b.endpoint.Host)
		parts := []string{b.bucket}
		if objectKey != "" {
			parts = append(parts, objectKey)
		}
		rawPath := basePath + "/" + strings.Join(parts, "/")
		canonicalURI = encodeS3Path(rawPath)
	} else {
		hostHeader = canonicalS3Host(b.endpoint.Scheme, b.bucket+"."+b.endpoint.Host)
		rawPath := basePath + "/"
		if objectKey != "" {
			rawPath = basePath + "/" + objectKey
		}
		canonicalURI = encodeS3Path(rawPath)
	}
	reqURL = b.endpoint.Scheme + "://" + hostHeader + canonicalURI
	if encodedQuery := encodeCanonicalQuery(query); encodedQuery != "" {
		reqURL += "?" + encodedQuery
	}
	return reqURL, hostHeader, canonicalURI
}

func (b *S3Backend) doSigned(ctx context.Context, method, objectKey string, query url.Values, body []byte, contentType string) (*http.Response, error) {
	reqURL, hostHeader, canonicalURI := b.buildRequestURL(objectKey, query)
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Host = hostHeader
	now := b.nowFn().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadSum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(payloadSum[:])

	req.Header.Set("Host", hostHeader)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if contentType != "" {
		req.Header.Set(model.HeaderContentType, contentType)
	}

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", hostHeader, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		encodeCanonicalQuery(query),
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, b.region)
	crHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crHash[:]),
	}, "\n")
	sig := hex.EncodeToString(s3Sign(b.secretKey, dateStamp, b.region, "s3", stringToSign))
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		b.accessKey, scope, signedHeaders, sig)
	req.Header.Set(model.HeaderAuthorization, authHeader)
	return b.client.Do(req)
}

func (b *S3Backend) doSignedWithRetry(ctx context.Context, method, key string, query url.Values, body []byte, contentType string) (*http.Response, error) {
	const s3MaxRetries = 3
	for attempt := 0; ; attempt++ {
		resp, err := b.doSigned(ctx, method, key, query, body, contentType)
		if err != nil {
			if attempt < s3MaxRetries && ctx.Err() == nil {
				if !sleepContext(ctx, retryBackoff(attempt, "")) {
					return nil, ctx.Err()
				}
				continue
			}
			return nil, err
		}
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) && attempt < s3MaxRetries {
			retryAfter := resp.Header.Get(model.HeaderRetryAfter)
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, remoteErrorPrefixBytes))
			_ = resp.Body.Close()
			if !sleepContext(ctx, retryBackoff(attempt, retryAfter)) {
				return nil, ctx.Err()
			}
			continue
		}
		return resp, nil
	}
}

func s3Sign(secret, dateStamp, region, service, stringToSign string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	kSigning := hmacSHA256(kService, "aws4_request")
	return hmacSHA256(kSigning, stringToSign)
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// Check 验证 Bucket 列表权限与真实写入/删除权限。
func (b *S3Backend) Check(ctx context.Context) error {
	q := url.Values{"list-type": {"2"}, "max-keys": {"1"}}
	if b.prefix != "" {
		q.Set("prefix", b.prefix+"/")
	}
	resp, err := b.doSignedWithRetry(ctx, http.MethodGet, "", q, nil, "")
	if err != nil {
		return fmt.Errorf("连接 S3 存储失败: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, remoteErrorPrefixBytes))
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("S3 校验失败（HTTP %d）: %s", resp.StatusCode, extractS3Error(body))
	}
	probeKey := fmt.Sprintf(".agysync_probe_%d.tmp", time.Now().UnixNano())
	if err := b.Put(ctx, probeKey, []byte("ok")); err != nil {
		return fmt.Errorf("S3 写入权限测试失败: %w", err)
	}
	_ = b.Delete(ctx, probeKey)
	return nil
}

type s3ListResult struct {
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
	Contents              []struct {
		Key          string `xml:"Key"`
		Size         int64  `xml:"Size"`
		LastModified string `xml:"LastModified"`
		ETag         string `xml:"ETag"`
	} `xml:"Contents"`
}

// List 通过 ListObjectsV2 分页列举指定前缀下的对象。
func (b *S3Backend) List(ctx context.Context, prefix string) ([]RemoteObject, error) {
	cleanPref, err := cleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	fullPref := b.prefix
	if cleanPref != "" {
		if fullPref != "" {
			fullPref += "/" + cleanPref
		} else {
			fullPref = cleanPref
		}
	}
	var out []RemoteObject
	token := ""
	for {
		q := url.Values{"list-type": {"2"}}
		if fullPref != "" {
			q.Set("prefix", fullPref+"/")
		}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := b.doSignedWithRetry(ctx, http.MethodGet, "", q, nil, "")
		if err != nil {
			return nil, err
		}
		raw, readErr := readBoundedBody(resp.Body, maxRemoteBody, "S3 对象列表响应")
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("S3 列举对象失败（HTTP %d）: %s", resp.StatusCode, extractS3Error(raw))
		}
		var page s3ListResult
		if err := xml.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("解析 S3 对象列表失败: %w", err)
		}
		for _, item := range page.Contents {
			rel := b.stripPrefix(item.Key)
			if rel == "" || strings.HasSuffix(rel, "/") || strings.HasSuffix(rel, ".tmp") {
				continue
			}
			lm, _ := time.Parse(time.RFC3339, item.LastModified)
			out = append(out, RemoteObject{
				Key:          rel,
				Size:         item.Size,
				LastModified: lm.UTC(),
				ETag:         strings.Trim(item.ETag, `"`),
			})
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			break
		}
		token = page.NextContinuationToken
	}
	return out, nil
}

// Get 下载 S3 对象完整内容。
func (b *S3Backend) Get(ctx context.Context, key string) ([]byte, error) {
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return nil, err
	}
	resp, err := b.doSignedWithRetry(ctx, http.MethodGet, full, nil, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	raw, err := readBoundedBody(resp.Body, maxRemoteBody, "S3 下载对象")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("S3 下载失败（HTTP %d）: %s", resp.StatusCode, extractS3Error(raw))
	}
	return raw, nil
}

// Put 上传 S3 对象。
func (b *S3Backend) Put(ctx context.Context, key string, data []byte) error {
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return err
	}
	resp, err := b.doSignedWithRetry(ctx, http.MethodPut, full, nil, data, model.ContentTypeBinary)
	if err != nil {
		return err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, remoteErrorPrefixBytes))
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("S3 上传失败（HTTP %d）: %s", resp.StatusCode, extractS3Error(raw))
	}
	return nil
}

// Delete 删除 S3 对象（404 视为成功）。
func (b *S3Backend) Delete(ctx context.Context, key string) error {
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return err
	}
	resp, err := b.doSignedWithRetry(ctx, http.MethodDelete, full, nil, nil, "")
	if err != nil {
		return err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, remoteErrorPrefixBytes))
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	return fmt.Errorf("S3 删除失败（HTTP %d）: %s", resp.StatusCode, extractS3Error(raw))
}

func encodeS3Path(raw string) string {
	if raw == "" || raw == "/" {
		return "/"
	}
	segs := strings.Split(raw, "/")
	for i, seg := range segs {
		segs[i] = awsURIEncode(seg)
	}
	out := strings.Join(segs, "/")
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	return out
}

func encodeCanonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var pairs []string
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		slices.Sort(vals)
		ek := awsURIEncode(k)
		for _, v := range vals {
			pairs = append(pairs, ek+"="+awsURIEncode(v))
		}
	}
	return strings.Join(pairs, "&")
}

func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func extractS3Error(raw []byte) string {
	var s3Err struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if err := xml.Unmarshal(raw, &s3Err); err == nil && (s3Err.Code != "" || s3Err.Message != "") {
		if s3Err.Message != "" {
			return s3Err.Code + ": " + s3Err.Message
		}
		return s3Err.Code
	}
	return strings.TrimSpace(string(raw))
}
