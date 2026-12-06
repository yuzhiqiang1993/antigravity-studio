package host

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	LocalGeminiAPIKeyCredentialService = "antigravity.byok"
	LocalGeminiAPIKeyCredentialAccount = "gemini_api_key"
	LocalGeminiAPIKeyCredentialTarget  = "antigravity.byok:gemini_api_key"

	localGeminiAPIKeyCredCacheTTL = 15 * time.Second
)

var (
	localGeminiAPIKeyCacheMu     sync.Mutex
	localGeminiAPIKeyCacheAt     time.Time
	localGeminiAPIKeyCacheValid  bool
	localGeminiAPIKeyCacheExists bool
	localGeminiAPIKeyHookExists  func(context.Context) (bool, error)
	localGeminiAPIKeyHookDelete  func(context.Context) error
)

// SetLocalGeminiAPIKeyCredentialHooksForTest 允许单元测试替换系统凭据检测与清理逻辑，避免访问真实凭据库。
func SetLocalGeminiAPIKeyCredentialHooksForTest(
	exists func(context.Context) (bool, error),
	del func(context.Context) error,
) func() {
	localGeminiAPIKeyCacheMu.Lock()
	prevExists := localGeminiAPIKeyHookExists
	prevDelete := localGeminiAPIKeyHookDelete
	localGeminiAPIKeyHookExists = exists
	localGeminiAPIKeyHookDelete = del
	localGeminiAPIKeyCacheValid = false
	localGeminiAPIKeyCacheExists = false
	localGeminiAPIKeyCacheAt = time.Time{}
	localGeminiAPIKeyCacheMu.Unlock()

	return func() {
		localGeminiAPIKeyCacheMu.Lock()
		localGeminiAPIKeyHookExists = prevExists
		localGeminiAPIKeyHookDelete = prevDelete
		localGeminiAPIKeyCacheValid = false
		localGeminiAPIKeyCacheExists = false
		localGeminiAPIKeyCacheAt = time.Time{}
		localGeminiAPIKeyCacheMu.Unlock()
	}
}

func invalidateLocalGeminiAPIKeyCache() {
	localGeminiAPIKeyCacheMu.Lock()
	localGeminiAPIKeyCacheValid = false
	localGeminiAPIKeyCacheExists = false
	localGeminiAPIKeyCacheAt = time.Time{}
	localGeminiAPIKeyCacheMu.Unlock()
}

func hasLocalGeminiAPIKeyCredential(ctx context.Context) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	localGeminiAPIKeyCacheMu.Lock()
	if localGeminiAPIKeyCacheValid && now.Sub(localGeminiAPIKeyCacheAt) < localGeminiAPIKeyCredCacheTTL {
		exists := localGeminiAPIKeyCacheExists
		localGeminiAPIKeyCacheMu.Unlock()
		return exists
	}
	hook := localGeminiAPIKeyHookExists
	localGeminiAPIKeyCacheMu.Unlock()

	var (
		exists bool
		err    error
	)
	if hook != nil {
		exists, err = hook(ctx)
	} else {
		exists, err = existsPlatformLocalGeminiAPIKeyCredential(ctx)
	}
	if err != nil {
		return false
	}

	localGeminiAPIKeyCacheMu.Lock()
	localGeminiAPIKeyCacheAt = time.Now()
	localGeminiAPIKeyCacheValid = true
	localGeminiAPIKeyCacheExists = exists
	localGeminiAPIKeyCacheMu.Unlock()
	return exists
}

func deleteLocalGeminiAPIKeyCredential(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	invalidateLocalGeminiAPIKeyCache()

	localGeminiAPIKeyCacheMu.Lock()
	hook := localGeminiAPIKeyHookDelete
	localGeminiAPIKeyCacheMu.Unlock()

	var err error
	if hook != nil {
		err = hook(ctx)
	} else {
		err = deletePlatformLocalGeminiAPIKeyCredential(ctx)
	}
	invalidateLocalGeminiAPIKeyCache()
	return err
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
	credActive := hasLocalGeminiAPIKeyCredential(ctx)
	runtimeActive := false
	if m != nil {
		if scan, err := m.scanHostsContext(ctx); err == nil && scan != nil {
			if info, lsErr := probeLanguageServerUserStatusFromSnapshotContext(ctx, string(model.HostTypeApp), scan.processes); lsErr == nil && info != nil {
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
		cleared, runtimeErr = clearLanguageServerLocalGeminiAPIKeyContext(ctx, norm, scan.processes)
		if runtimeErr == nil && !cleared && len(scan.pidsFor(norm)) > 0 {
			runtimeErr = errors.New("未找到运行中宿主的语言服务")
		}
	}
	if runtimeErr != nil {
		runtimeErr = fmt.Errorf("无法确认运行中的本地 Gemini API Key 已清除，请在宿主的 Manage API Key 中检查: %w", runtimeErr)
	}
	return errors.Join(runtimeErr, deleteLocalGeminiAPIKeyCredential(ctx), ctx.Err())
}
