package host

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	LocalGeminiAPIKeyCredentialService = "antigravity.byok"
	LocalGeminiAPIKeyCredentialAccount = "gemini_api_key"
	LocalGeminiAPIKeyCredentialTarget  = "antigravity.byok:gemini_api_key"

	localGeminiAPIKeyCredCacheTTL = 15 * time.Second
)

type localGeminiCredentials struct {
	mu         sync.Mutex
	checkedAt  time.Time
	present    bool
	generation uint64
	check      func(context.Context) (bool, error)
	remove     func(context.Context) error
}

// SetLocalGeminiCredentials 在启动探测前注入当前宿主使用的凭据实现。
func (m *HostManager) SetLocalGeminiCredentials(check func(context.Context) (bool, error), remove func(context.Context) error) {
	m.gemini.check, m.gemini.remove = check, remove
	m.gemini.invalidate()
}

func (c *localGeminiCredentials) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	c.checkedAt = time.Time{}
}

func (c *localGeminiCredentials) exists(ctx context.Context) bool {
	c.mu.Lock()
	if time.Since(c.checkedAt) < localGeminiAPIKeyCredCacheTTL {
		present := c.present
		c.mu.Unlock()
		return present
	}
	gen := c.generation
	c.mu.Unlock()
	check := c.check
	if check == nil {
		check = existsPlatformLocalGeminiAPIKeyCredential
	}
	present, err := check(ctx)
	if err != nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen == c.generation {
		c.checkedAt, c.present = time.Now(), present
	}
	return present
}

func (c *localGeminiCredentials) delete(ctx context.Context) error {
	c.invalidate()
	defer c.invalidate()
	if c.remove != nil {
		return c.remove(ctx)
	}
	return deletePlatformLocalGeminiAPIKeyCredential(ctx)
}

func mergeLocalGeminiAPIKeySource(runtimeActive, credentialActive bool) (bool, string) {
	switch {
	case runtimeActive && credentialActive:
		return true, "both"
	case runtimeActive:
		return true, "runtime"
	case credentialActive:
		return true, "credential"
	default:
		return false, ""
	}
}

// DetectLocalGeminiAPIKeyContext 检测指定宿主当前是否存在本地 Gemini API Key 冲突（运行中 LS 或系统凭据库）。
func (m *HostManager) DetectLocalGeminiAPIKeyContext(ctx context.Context, hostType model.HostType) (bool, string) {
	if ctx == nil {
		ctx = context.Background()
	}
	if model.NormalizeCoreHostType(string(hostType)) != model.HostTypeApp {
		return false, ""
	}
	credActive := m.gemini.exists(ctx)
	runtimeActive := false
	if m != nil {
		if scan, err := m.scanHostsContext(ctx); err == nil && scan != nil {
			if info, lsErr := m.probeLanguageServerUserStatusFromSnapshotContext(ctx, string(model.HostTypeApp), scan.processes); lsErr == nil && info != nil {
				runtimeActive = info.IsUsingLocalGeminiAPIKey
			}
		}
	}
	return mergeLocalGeminiAPIKeySource(runtimeActive, credActive)
}

// ClearLocalGeminiAPIKeyContext 显式清理受管宿主的本地 Gemini API Key（运行中 LS + 系统凭据），并失效探测缓存。
func (m *HostManager) ClearLocalGeminiAPIKeyContext(ctx context.Context, hostType model.HostType) error {
	if ctx == nil {
		ctx = context.Background()
	}
	norm := model.NormalizeCoreHostType(string(hostType))
	if norm != model.HostTypeApp {
		return fmt.Errorf("当前仅支持为 %s 清除本地 Gemini API Key", model.HostDisplayName(model.HostTypeApp))
	}
	if m == nil {
		return errors.New("宿主管理器不可用")
	}
	defer m.InvalidateDetectCache()
	scan, runtimeErr := m.scanHostsContext(ctx)
	if runtimeErr == nil {
		var cleared bool
		cleared, runtimeErr = m.clearLanguageServerLocalGeminiAPIKeyContext(ctx, norm, scan.processes)
		if runtimeErr == nil && !cleared && len(scan.pidsFor(norm)) > 0 {
			runtimeErr = errors.New("未找到运行中宿主的语言服务")
		}
	}
	if runtimeErr != nil {
		runtimeErr = fmt.Errorf("无法确认运行中的本地 Gemini API Key 已清除，请在宿主的 Manage API Key 中检查: %w", runtimeErr)
	}
	return errors.Join(runtimeErr, m.gemini.delete(ctx), ctx.Err())
}
