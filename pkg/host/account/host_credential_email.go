package account

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const systemCredentialEmailCacheTTL = 5 * time.Second

// SystemCredentials 持有当前实例的系统凭据后端和只读邮箱缓存。切号与 HUD 共用。
type SystemCredentials struct {
	stateDbProfileCache   sync.Map // dbPath -> stateDbProfileEntry
	appCliCredentialCache sync.Map // path -> appCliCredentialEntry
	appStorageEmailCache  sync.Map // path -> appStorageEmailCacheEntry
	switches              switchRecovery

	store   SystemCredentialStore
	mu      sync.Mutex
	email   string
	expires time.Time
}

type systemCredentialReader interface {
	Read(ctx context.Context) (*SystemCredentialSnapshot, error)
}

type appStorageEmailCacheEntry struct {
	stamp   fileStamp
	email   string
	modTime time.Time
}

func NewSystemCredentials(store SystemCredentialStore) *SystemCredentials {
	return &SystemCredentials{store: store}
}

func (c *SystemCredentials) invalidateEmail() {
	c.mu.Lock()
	c.email = ""
	c.expires = time.Time{}
	c.mu.Unlock()
}

func (c *SystemCredentials) readAppStorageEmailWithTime() (string, time.Time) {
	path, err := statedb.ResolveAppStoragePath()
	if err != nil || strings.TrimSpace(path) == "" {
		return "", time.Time{}
	}
	return c.readAppStorageEmailFromPath(path)
}

func (c *SystemCredentials) readAppStorageEmailFromPath(path string) (string, time.Time) {
	stamp := stampOf(path)
	if stamp.modNano == 0 && stamp.size == 0 {
		c.appStorageEmailCache.Delete(path)
		return "", time.Time{}
	}
	if cached, ok := c.appStorageEmailCache.Load(path); ok {
		entry := cached.(appStorageEmailCacheEntry)
		if entry.stamp == stamp {
			return entry.email, entry.modTime
		}
	}
	email, err := statedb.ReadAppStorageEmail(path)
	if err != nil {
		return "", time.Time{}
	}
	cleaned := ""
	if model.IsValidAccountEmail(email) {
		cleaned = strings.TrimSpace(email)
	}
	modTime := time.Unix(0, stamp.modNano)
	c.appStorageEmailCache.Store(path, appStorageEmailCacheEntry{
		stamp:   stamp,
		email:   cleaned,
		modTime: modTime,
	})
	return cleaned, modTime
}

func (c *SystemCredentials) readCachedSystemCredentialEmail(ctx context.Context) string {
	if c == nil || c.store == nil {
		return ""
	}
	now := time.Now()
	c.mu.Lock()
	if now.Before(c.expires) {
		cached := c.email
		c.mu.Unlock()
		return cached
	}
	c.mu.Unlock()

	var (
		snap *SystemCredentialSnapshot
		err  error
	)
	if reader, ok := c.store.(systemCredentialReader); ok {
		snap, err = reader.Read(ctx)
	} else {
		snap, err = c.store.Capture(ctx)
	}
	if err != nil || snap == nil {
		return ""
	}
	defer snap.Clear()
	if !snap.Existed || len(snap.OriginalBytes) == 0 {
		c.mu.Lock()
		c.email = ""
		c.expires = time.Now().Add(systemCredentialEmailCacheTTL)
		c.mu.Unlock()
		return ""
	}

	email, _, _, ok := ParseSystemCredentialPayload(snap.OriginalBytes)
	cleaned := ""
	if ok && model.IsValidAccountEmail(email) {
		cleaned = strings.ToLower(strings.TrimSpace(email))
	}
	c.mu.Lock()
	c.email = cleaned
	c.expires = time.Now().Add(systemCredentialEmailCacheTTL)
	c.mu.Unlock()
	return cleaned
}

// ReadConfiguredHostEmail 只读读取指定宿主本地或系统凭据库记录的登录邮箱（带文件戳与短期内存缓存），
// 供已建立 CDP 连接的宿主在无命令行 CSRF 令牌（如 Antigravity App 2.34+）时回退识别当前登录身份。
func (c *SystemCredentials) ReadConfiguredHostEmail(ctx context.Context, hostType model.HostType) string {
	if c == nil {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	switch hostType {
	case model.HostTypeIDE:
		if p := c.readStateDbProfile(ctx, model.HostTypeIDE); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	case model.HostTypeExtension, model.HostTypeVSCode:
		if p := c.readStateDbProfile(ctx, model.HostTypeVSCode); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	case model.HostTypeApp:
		if email, _ := c.readAppStorageEmailWithTime(); email != "" {
			return strings.ToLower(email)
		}
		if email := c.readCachedSystemCredentialEmail(ctx); email != "" {
			return email
		}
		if p := c.readStateDbProfile(ctx, model.HostTypeApp); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
		if p := c.readAppCliCredentialProfile(); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	case model.HostTypeCLI:
		if email := c.readCachedSystemCredentialEmail(ctx); email != "" {
			return email
		}
		if p := c.readAppCliCredentialProfile(); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	}
	return ""
}
