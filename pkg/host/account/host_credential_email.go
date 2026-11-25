package account

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const systemCredentialEmailCacheTTL = 5 * time.Second

type systemCredentialEmailCacheState struct {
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

var (
	sysCredEmailCache    systemCredentialEmailCacheState
	appStorageEmailCache sync.Map // path -> appStorageEmailCacheEntry
)

// InvalidateSystemCredentialEmailCache 在切号写入或恢复系统级凭据后清空短期邮箱缓存。
func InvalidateSystemCredentialEmailCache() {
	sysCredEmailCache.mu.Lock()
	sysCredEmailCache.email = ""
	sysCredEmailCache.expires = time.Time{}
	sysCredEmailCache.mu.Unlock()
}

func readAppStorageEmailWithTime() (string, time.Time) {
	path, err := statedb.ResolveAppStoragePath()
	if err != nil || strings.TrimSpace(path) == "" {
		return "", time.Time{}
	}
	return readAppStorageEmailFromPath(path)
}

func readAppStorageEmailFromPath(path string) (string, time.Time) {
	stamp := stampOf(path)
	if stamp.modNano == 0 && stamp.size == 0 {
		appStorageEmailCache.Delete(path)
		return "", time.Time{}
	}
	if cached, ok := appStorageEmailCache.Load(path); ok {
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
	appStorageEmailCache.Store(path, appStorageEmailCacheEntry{
		stamp:   stamp,
		email:   cleaned,
		modTime: modTime,
	})
	return cleaned, modTime
}

func readCachedSystemCredentialEmail(ctx context.Context) string {
	if DefaultSystemCredentialStore == nil {
		return ""
	}
	now := time.Now()
	sysCredEmailCache.mu.Lock()
	if now.Before(sysCredEmailCache.expires) {
		cached := sysCredEmailCache.email
		sysCredEmailCache.mu.Unlock()
		return cached
	}
	sysCredEmailCache.mu.Unlock()

	var (
		snap *SystemCredentialSnapshot
		err  error
	)
	if reader, ok := DefaultSystemCredentialStore.(systemCredentialReader); ok {
		snap, err = reader.Read(ctx)
	} else {
		snap, err = DefaultSystemCredentialStore.Capture(ctx)
	}
	if err != nil || snap == nil {
		return ""
	}
	defer snap.Clear()
	if !snap.Existed || len(snap.OriginalBytes) == 0 {
		sysCredEmailCache.mu.Lock()
		sysCredEmailCache.email = ""
		sysCredEmailCache.expires = time.Now().Add(systemCredentialEmailCacheTTL)
		sysCredEmailCache.mu.Unlock()
		return ""
	}

	email, _, _, ok := ParseSystemCredentialPayload(snap.OriginalBytes)
	cleaned := ""
	if ok && model.IsValidAccountEmail(email) {
		cleaned = strings.ToLower(strings.TrimSpace(email))
	}
	sysCredEmailCache.mu.Lock()
	sysCredEmailCache.email = cleaned
	sysCredEmailCache.expires = time.Now().Add(systemCredentialEmailCacheTTL)
	sysCredEmailCache.mu.Unlock()
	return cleaned
}

// ReadConfiguredHostEmail 只读读取指定宿主本地或系统凭据库记录的登录邮箱（带文件戳与短期内存缓存），
// 供已建立 CDP 连接的宿主在无命令行 CSRF 令牌（如 Antigravity App 2.34+）时回退识别当前登录身份。
func ReadConfiguredHostEmail(ctx context.Context, hostType model.HostType) string {
	if ctx == nil {
		ctx = context.Background()
	}
	switch hostType {
	case model.HostTypeIDE:
		if p := readStateDbProfile(ctx, model.HostTypeIDE); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	case model.HostTypeExtension, model.HostTypeVSCode:
		if p := readStateDbProfile(ctx, model.HostTypeVSCode); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	case model.HostTypeApp:
		if email, _ := readAppStorageEmailWithTime(); email != "" {
			return strings.ToLower(email)
		}
		if email := readCachedSystemCredentialEmail(ctx); email != "" {
			return email
		}
		if p := readStateDbProfile(ctx, model.HostTypeApp); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
		if p := readAppCliCredentialProfile(); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	case model.HostTypeCLI:
		if email := readCachedSystemCredentialEmail(ctx); email != "" {
			return email
		}
		if p := readAppCliCredentialProfile(); p != nil {
			return strings.ToLower(strings.TrimSpace(p.Email))
		}
	}
	return ""
}
