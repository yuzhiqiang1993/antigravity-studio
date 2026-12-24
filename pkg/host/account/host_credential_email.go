package account

import (
	"context"
	"os"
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

	store    SystemCredentialStore
	mu       sync.Mutex
	email    string
	slot     credentialSlot
	revision uint64
	expires  time.Time
}

type systemCredentialReader interface {
	Read(ctx context.Context) (*SystemCredentialSnapshot, error)
}

type appStorageEmailCacheEntry struct {
	stamp          fileStamp
	email          string
	loginChangedAt time.Time
}

func NewSystemCredentials(store SystemCredentialStore) *SystemCredentials {
	return &SystemCredentials{store: store}
}

func (c *SystemCredentials) invalidateEmail() {
	c.mu.Lock()
	c.email = ""
	c.revision++
	c.expires = time.Time{}
	c.mu.Unlock()
}

func (c *SystemCredentials) readAppStorageEmailWithTime() (string, time.Time) {
	entry := c.readAppStorageLogin()
	if entry.stamp.modNano == 0 {
		return entry.email, time.Time{}
	}
	// 切号重启核验仍需知道 App 是否在启动后写过文件。
	return entry.email, time.Unix(0, entry.stamp.modNano)
}

func (c *SystemCredentials) readAppStorageLogin() appStorageEmailCacheEntry {
	path, err := statedb.ResolveAppStoragePath()
	if err != nil || strings.TrimSpace(path) == "" {
		return appStorageEmailCacheEntry{}
	}
	stamp := stampOf(path)
	if stamp == (fileStamp{}) {
		c.appStorageEmailCache.Delete(path)
		return appStorageEmailCacheEntry{}
	}
	cached, _ := c.appStorageEmailCache.Load(path)
	previous, _ := cached.(appStorageEmailCacheEntry)
	if previous.stamp == stamp {
		return previous
	}
	email, err := statedb.ReadAppStorageEmail(path)
	if err != nil {
		return appStorageEmailCacheEntry{}
	}
	entry := appStorageEmailCacheEntry{stamp: stamp, email: email, loginChangedAt: time.Unix(0, stamp.modNano)}
	// App 也会因其它偏好变化重写整个文件，旧邮箱不能因此变成一次新登录。
	if strings.EqualFold(previous.email, email) && previous.loginChangedAt.Before(entry.loginChangedAt) {
		entry.loginChangedAt = previous.loginChangedAt
	}
	c.appStorageEmailCache.Store(path, entry)
	return entry
}

func (c *SystemCredentials) readSystemCredential(ctx context.Context, slot credentialSlot) (*SystemCredentialSnapshot, error) {
	backend := c.storeFor(slot)
	if reader, ok := backend.(systemCredentialReader); ok {
		return reader.Read(ctx)
	}
	return backend.Capture(ctx)
}

func (c *SystemCredentials) readCachedSystemCredentialEmail(ctx context.Context) string {
	if c == nil || c.store == nil {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || forceFileTokenStorage() {
		return ""
	}
	slot, err := activeCredentialSlot(home)
	if err != nil {
		return ""
	}
	now := time.Now()
	c.mu.Lock()
	if slot == c.slot && now.Before(c.expires) {
		cached := c.email
		c.mu.Unlock()
		return cached
	}
	revision := c.revision
	c.mu.Unlock()

	snap, err := c.readSystemCredential(ctx, slot)
	if err != nil || snap == nil {
		return ""
	}
	defer snap.Clear()
	cleaned := ""
	if snap.Existed {
		if email, _, _, ok := ParseSystemCredentialPayload(snap.OriginalBytes); ok && model.IsValidAccountEmail(email) {
			cleaned = strings.ToLower(strings.TrimSpace(email))
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// 读取系统凭据可能等待授权，切号前发起的查询不能覆盖切号后的缓存。
	if revision != c.revision {
		return ""
	}
	c.slot, c.email = slot, cleaned
	c.expires = time.Now().Add(systemCredentialEmailCacheTTL)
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
