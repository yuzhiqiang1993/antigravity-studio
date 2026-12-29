package syncvault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	maxRemoteBody          = 32 << 20
	remoteErrorPrefixBytes = 4 << 10
)

// ErrNotFound 表示远端或本地存储中不存在目标对象。
var ErrNotFound = errors.New("sync object not found")

// RemoteObject 表示存储后端中单个对象的元信息。
type RemoteObject struct {
	Key          string
	Size         int64
	LastModified time.Time
	ETag         string
}

// StorageBackend 统一抽象 LocalDir / WebDAV / S3 / GitHub / Gitee 的对象读写能力。
type StorageBackend interface {
	Check(ctx context.Context) error
	List(ctx context.Context, prefix string) ([]RemoteObject, error)
	Get(ctx context.Context, key string) ([]byte, error)
	Put(ctx context.Context, key string, data []byte) error
	Delete(ctx context.Context, key string) error
}

// BatchPutter 可选批量原子提交能力（如 GitHub Git Data API 单 Commit 提交全部分片）。
type BatchPutter interface {
	PutBatch(ctx context.Context, files map[string][]byte, message string) error
}

// BackendFactory 只在同一个同步管理器内共享 WebDAV 兼容模式的请求间隔，不缓存凭据或连接。
type BackendFactory struct {
	webDAVOnce  sync.Once
	webDAVReady chan time.Time
}

// NewBackend 为独立操作构造存储后端。
func NewBackend(cfg model.SyncTargetConfig, secret string, httpClient *http.Client) (StorageBackend, error) {
	return new(BackendFactory).Open(cfg, secret, httpClient)
}

// Open 为连接测试、预览和同步分别创建后端，使目录缓存仅在本次操作内有效。
func (f *BackendFactory) Open(cfg model.SyncTargetConfig, secret string, httpClient *http.Client) (StorageBackend, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Backend)) {
	case model.SyncBackendLocal:
		return NewLocalBackend(cfg.LocalPath)
	case model.SyncBackendWebDAV:
		b, err := NewWebDAVBackend(cfg.Endpoint, cfg.Username, secret, httpClient)
		if err != nil {
			return nil, err
		}
		b.serial = strings.EqualFold(strings.TrimSpace(cfg.Preset), "nas")
		if cfg.WebDAVCompatibility != nil {
			b.serial = *cfg.WebDAVCompatibility
		}
		if b.serial {
			b.client = f.serialWebDAVClient(httpClient)
		}
		return b, nil
	case model.SyncBackendS3:
		return NewS3Backend(S3Config{
			Endpoint:  cfg.Endpoint,
			Bucket:    cfg.Bucket,
			Region:    cfg.Region,
			Prefix:    cfg.Prefix,
			AccessKey: cfg.Username,
			SecretKey: secret,
			PathStyle: cfg.PathStyle,
		}, httpClient)
	case model.SyncBackendGitHub:
		return NewGitHubBackend(GitHubConfig{
			APIBase: cfg.Endpoint,
			Repo:    cfg.Repo,
			Branch:  cfg.Branch,
			Prefix:  cfg.Prefix,
			Token:   secret,
		}, httpClient)
	case model.SyncBackendGitee:
		return NewGiteeBackend(GiteeConfig{
			APIBase: cfg.Endpoint,
			Repo:    cfg.Repo,
			Branch:  cfg.Branch,
			Prefix:  cfg.Prefix,
			Token:   secret,
		}, httpClient)
	default:
		return nil, fmt.Errorf("不支持的同步存储类型: %q", cfg.Backend)
	}
}

func prefixedObjectKey(prefix, key string) (string, error) {
	cleaned, err := cleanObjectKey(key)
	if err != nil || prefix == "" {
		return cleaned, err
	}
	return prefix + "/" + cleaned, nil
}

// cleanObjectKey 校验并规范化相对对象键，阻止路径穿越和前导斜杠。
func cleanObjectKey(raw string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	trimmed = strings.TrimPrefix(trimmed, "/")
	if trimmed == "" {
		return "", errors.New("对象键不能为空")
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("非法对象键: %q", raw)
	}
	return cleaned, nil
}

// cleanPrefix 规范化列举前缀（允许空串表示根目录）。
func cleanPrefix(raw string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		return "", nil
	}
	cleaned, err := cleanObjectKey(trimmed)
	if err != nil {
		return "", err
	}
	return cleaned, nil
}

func readBoundedBody(r io.Reader, limit int64, label string) ([]byte, error) {
	data, exceeded, err := limitio.Read(r, limit)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, fmt.Errorf("%s超出大小上限 (%d MiB)", label, max(int64(1), limit>>20))
	}
	return data, nil
}
