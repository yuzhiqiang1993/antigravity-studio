package syncvault

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	webdavMaxRetries = 3
	webdavMaxBody    = 32 << 20
)

// WebDAVBackend 基于 Go 标准库 net/http + encoding/xml 实现的零依赖 WebDAV 存储后端。
// 适配坚果云、群晖/飞牛 NAS、Nextcloud、Alist 等标准 WebDAV 服务。
type WebDAVBackend struct {
	baseURL  *url.URL
	username string
	password string
	client   *http.Client

	mu           sync.Mutex
	createdDirs  map[string]bool
	moveDisabled bool
}

// NewWebDAVBackend 构造 WebDAV 后端实例。
func NewWebDAVBackend(rawEndpoint, username, password string, httpClient *http.Client) (*WebDAVBackend, error) {
	trimmed := strings.TrimSpace(rawEndpoint)
	if trimmed == "" {
		return nil, errors.New("WebDAV 目录地址不能为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("无效的 WebDAV 地址: %q", rawEndpoint)
	}
	if !strings.HasSuffix(parsed.Path, "/") {
		parsed.Path += "/"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &WebDAVBackend{
		baseURL:     parsed,
		username:    strings.TrimSpace(username),
		password:    password,
		client:      httpClient,
		createdDirs: make(map[string]bool),
	}, nil
}

func (b *WebDAVBackend) keyURL(key string) (string, error) {
	cleaned, err := cleanObjectKey(key)
	if err != nil {
		return "", err
	}
	u := *b.baseURL
	basePath := strings.TrimSuffix(b.baseURL.Path, "/")
	u.Path = basePath + "/" + cleaned
	u.RawPath = ""
	return u.String(), nil
}

func (b *WebDAVBackend) dirURL(dir string) string {
	u := *b.baseURL
	basePath := strings.TrimSuffix(b.baseURL.Path, "/")
	trimmed := strings.Trim(dir, "/")
	if trimmed == "" {
		u.Path = basePath + "/"
	} else {
		u.Path = basePath + "/" + trimmed + "/"
	}
	u.RawPath = ""
	return u.String()
}

func (b *WebDAVBackend) doWithRetry(ctx context.Context, method, targetURL string, headers map[string]string, body []byte) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt <= webdavMaxRetries; attempt++ {
		var bodyReader io.Reader
		if body != nil {
			bodyReader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
		if err != nil {
			return nil, err
		}
		if b.username != "" || b.password != "" {
			req.SetBasicAuth(b.username, b.password)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := b.client.Do(req)
		if err != nil {
			lastErr = err
			if attempt < webdavMaxRetries && ctx.Err() == nil {
				if !sleepContext(ctx, retryBackoff(attempt, "")) {
					return nil, ctx.Err()
				}
				continue
			}
			return nil, err
		}
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) && attempt < webdavMaxRetries {
			retryAfter := resp.Header.Get("Retry-After")
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if !sleepContext(ctx, retryBackoff(attempt, retryAfter)) {
				return nil, ctx.Err()
			}
			continue
		}
		return resp, nil
	}
	return nil, lastErr
}

// Check 验证 WebDAV 鉴权、根目录可创建及实际读写权限。
func (b *WebDAVBackend) Check(ctx context.Context) error {
	resp, err := b.doWithRetry(ctx, "PROPFIND", b.dirURL(""), map[string]string{
		"Depth":        "0",
		"Content-Type": "application/xml; charset=utf-8",
	}, nil)
	if err != nil {
		return fmt.Errorf("连接 WebDAV 失败: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("WebDAV 鉴权失败（HTTP %d），请检查账号与应用专用密码", resp.StatusCode)
	case http.StatusNotFound:
		if mkErr := b.ensureDir(ctx, ""); mkErr != nil {
			return fmt.Errorf("创建 WebDAV 根目录失败: %w", mkErr)
		}
	default:
		if resp.StatusCode >= 400 {
			return fmt.Errorf("WebDAV 探测失败（HTTP %d）", resp.StatusCode)
		}
	}
	probeKey := fmt.Sprintf(".agysync_probe_%d.tmp", time.Now().UnixNano())
	if err := b.putDirect(ctx, probeKey, []byte("ok")); err != nil {
		return fmt.Errorf("WebDAV 写入权限测试失败: %w", err)
	}
	_ = b.Delete(ctx, probeKey)
	return nil
}

func (b *WebDAVBackend) ensureDir(ctx context.Context, relDir string) error {
	trimmed := strings.Trim(relDir, "/")
	b.mu.Lock()
	if b.createdDirs[trimmed] {
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()

	parts := []string{""}
	if trimmed != "" {
		acc := ""
		for _, seg := range strings.Split(trimmed, "/") {
			if seg == "" {
				continue
			}
			if acc == "" {
				acc = seg
			} else {
				acc += "/" + seg
			}
			parts = append(parts, acc)
		}
	}
	for _, dir := range parts {
		b.mu.Lock()
		done := b.createdDirs[dir]
		b.mu.Unlock()
		if done {
			continue
		}
		resp, err := b.doWithRetry(ctx, "MKCOL", b.dirURL(dir), nil, nil)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		// 201 创建成功，405 已存在，301/302/200/204/409(目录已存在) 视为可用。
		if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusMethodNotAllowed ||
			resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
			b.mu.Lock()
			b.createdDirs[dir] = true
			b.mu.Unlock()
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("WebDAV 创建目录被拒绝（HTTP %d）", resp.StatusCode)
		}
	}
	return nil
}

// List 枚举 prefix 下的全部文件对象（按 Depth:1 逐层扫描兼容坚果云等禁用 Depth:infinity 的服务端）。
func (b *WebDAVBackend) List(ctx context.Context, prefix string) ([]RemoteObject, error) {
	cleanPref, err := cleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	var results []RemoteObject
	queue := []string{cleanPref}
	visited := map[string]bool{cleanPref: true}

	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		entries, subdirs, err := b.propfindDir(ctx, dir)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		results = append(results, entries...)
		for _, sub := range subdirs {
			if !visited[sub] {
				visited[sub] = true
				queue = append(queue, sub)
			}
		}
	}
	return results, nil
}

func (b *WebDAVBackend) propfindDir(ctx context.Context, relDir string) ([]RemoteObject, []string, error) {
	propBody := []byte(`<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/><d:getetag/></d:prop></d:propfind>`)
	resp, err := b.doWithRetry(ctx, "PROPFIND", b.dirURL(relDir), map[string]string{
		"Depth":        "1",
		"Content-Type": "application/xml; charset=utf-8",
	}, propBody)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, nil, fmt.Errorf("WebDAV 列举目录失败（HTTP %d）", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, webdavMaxBody))
	if err != nil {
		return nil, nil, err
	}
	return parseWebDAVMultiStatus(raw, b.baseURL.Path, relDir)
}

// Stat 获取单个对象的元信息。
func (b *WebDAVBackend) Stat(ctx context.Context, key string) (*RemoteObject, error) {
	targetURL, err := b.keyURL(key)
	if err != nil {
		return nil, err
	}
	resp, err := b.doWithRetry(ctx, http.MethodHead, targetURL, nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("WebDAV Stat 失败（HTTP %d）", resp.StatusCode)
	}
	cleaned, _ := cleanObjectKey(key)
	var lm time.Time
	if rawLM := resp.Header.Get("Last-Modified"); rawLM != "" {
		lm, _ = http.ParseTime(rawLM)
	}
	return &RemoteObject{
		Key:          cleaned,
		Size:         resp.ContentLength,
		LastModified: lm.UTC(),
		ETag:         strings.Trim(resp.Header.Get("ETag"), `"`),
	}, nil
}

// Get 下载对象内容。
func (b *WebDAVBackend) Get(ctx context.Context, key string) ([]byte, error) {
	targetURL, err := b.keyURL(key)
	if err != nil {
		return nil, err
	}
	resp, err := b.doWithRetry(ctx, http.MethodGet, targetURL, nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("WebDAV 下载对象失败（HTTP %d）", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, webdavMaxBody))
}

// Put 上传对象，自动创建父目录；优先使用临时文件 + MOVE 保证覆盖原子性，不支持 MOVE 时降级直接 PUT。
func (b *WebDAVBackend) Put(ctx context.Context, key string, data []byte) error {
	cleaned, err := cleanObjectKey(key)
	if err != nil {
		return err
	}
	parent := path.Dir(cleaned)
	if parent != "." && parent != "/" {
		if err := b.ensureDir(ctx, parent); err != nil {
			return err
		}
	}
	b.mu.Lock()
	moveDisabled := b.moveDisabled
	b.mu.Unlock()
	if moveDisabled {
		return b.putDirect(ctx, cleaned, data)
	}

	tmpKey := path.Join(parent, fmt.Sprintf(".%s.%d.tmp", path.Base(cleaned), time.Now().UnixNano()))
	if parent == "." {
		tmpKey = fmt.Sprintf(".%s.%d.tmp", path.Base(cleaned), time.Now().UnixNano())
	}
	if err := b.putDirect(ctx, tmpKey, data); err != nil {
		return err
	}
	tmpURL, _ := b.keyURL(tmpKey)
	destURL, _ := b.keyURL(cleaned)
	resp, err := b.doWithRetry(ctx, "MOVE", tmpURL, map[string]string{
		"Destination": destURL,
		"Overwrite":   "T",
	}, nil)
	if err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		if resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented || resp.StatusCode == http.StatusForbidden {
			b.mu.Lock()
			b.moveDisabled = true
			b.mu.Unlock()
		}
	}
	_ = b.Delete(ctx, tmpKey)
	return b.putDirect(ctx, cleaned, data)
}

func (b *WebDAVBackend) putDirect(ctx context.Context, key string, data []byte) error {
	targetURL, err := b.keyURL(key)
	if err != nil {
		return err
	}
	resp, err := b.doWithRetry(ctx, http.MethodPut, targetURL, map[string]string{
		"Content-Type": "application/octet-stream",
	}, data)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("WebDAV 上传对象失败（HTTP %d）", resp.StatusCode)
	}
	return nil
}

// Delete 删除指定对象（404 视为成功）。
func (b *WebDAVBackend) Delete(ctx context.Context, key string) error {
	targetURL, err := b.keyURL(key)
	if err != nil {
		return err
	}
	resp, err := b.doWithRetry(ctx, http.MethodDelete, targetURL, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	return fmt.Errorf("WebDAV 删除对象失败（HTTP %d）", resp.StatusCode)
}

type davMultiStatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href      string        `xml:"href"`
	PropStats []davPropStat `xml:"propstat"`
}

type davPropStat struct {
	Status string  `xml:"status"`
	Prop   davProp `xml:"prop"`
}

type davProp struct {
	ResourceType  davResourceType `xml:"resourcetype"`
	ContentLength string          `xml:"getcontentlength"`
	LastModified  string          `xml:"getlastmodified"`
	ETag          string          `xml:"getetag"`
}

type davResourceType struct {
	Collection *struct{} `xml:"collection"`
}

func parseWebDAVMultiStatus(raw []byte, basePath, currentRelDir string) ([]RemoteObject, []string, error) {
	var ms davMultiStatus
	if err := xml.Unmarshal(raw, &ms); err != nil {
		return nil, nil, fmt.Errorf("解析 WebDAV 目录响应失败: %w", err)
	}
	normBase := "/" + strings.Trim(basePath, "/")
	if normBase != "/" {
		normBase += "/"
	}
	normCurrent := strings.Trim(currentRelDir, "/")
	var files []RemoteObject
	var subdirs []string

	for _, r := range ms.Responses {
		rel, isDir, ok := extractWebDAVRelPath(r.Href, normBase)
		if !ok || rel == "" || rel == normCurrent {
			continue
		}
		prop := selectOKProp(r.PropStats)
		if prop.ResourceType.Collection != nil || isDir {
			subdirs = append(subdirs, rel)
			continue
		}
		base := path.Base(rel)
		if strings.HasPrefix(base, ".") && strings.HasSuffix(base, ".tmp") {
			continue
		}
		size, _ := strconv.ParseInt(strings.TrimSpace(prop.ContentLength), 10, 64)
		var lm time.Time
		if prop.LastModified != "" {
			lm, _ = http.ParseTime(strings.TrimSpace(prop.LastModified))
		}
		files = append(files, RemoteObject{
			Key:          rel,
			Size:         size,
			LastModified: lm.UTC(),
			ETag:         strings.Trim(strings.TrimSpace(prop.ETag), `"`),
		})
	}
	return files, subdirs, nil
}

func extractWebDAVRelPath(rawHref, normBase string) (string, bool, bool) {
	href := strings.TrimSpace(rawHref)
	if href == "" {
		return "", false, false
	}
	if parsed, err := url.Parse(href); err == nil && parsed.Path != "" {
		href = parsed.Path
	}
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	isDir := strings.HasSuffix(href, "/")
	if !strings.HasPrefix(href, "/") {
		href = "/" + href
	}
	if !strings.HasPrefix(href, normBase) {
		if strings.TrimSuffix(href, "/") == strings.TrimSuffix(normBase, "/") {
			return "", true, false
		}
		return "", false, false
	}
	rel := strings.Trim(strings.TrimPrefix(href, normBase), "/")
	return rel, isDir, true
}

func selectOKProp(stats []davPropStat) davProp {
	for _, st := range stats {
		if strings.Contains(st.Status, "200") || st.Status == "" {
			return st.Prop
		}
	}
	if len(stats) > 0 {
		return stats[0].Prop
	}
	return davProp{}
}

func retryBackoff(attempt int, retryAfter string) time.Duration {
	if sec, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && sec > 0 && sec <= 15 {
		return time.Duration(sec) * time.Second
	}
	return time.Duration(400*(1<<attempt)) * time.Millisecond
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
