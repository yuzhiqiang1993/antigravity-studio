package host

import (
	"fmt"
	"sync"
)

const (
	ShimMarkerTag = "# ANTIGRAVITY_STUDIO_MANAGED_SHIM"
)

// AppHostShimManager 负责识别并单向移除 Antigravity App 的历史 language_server shim。
type AppHostShimManager struct {
	mu sync.Mutex
}

var (
	defaultShimManager *AppHostShimManager
	shimOnce           sync.Once
)

func GetDefaultShimManager() *AppHostShimManager {
	shimOnce.Do(func() {
		defaultShimManager = &AppHostShimManager{}
	})
	return defaultShimManager
}

// InstallLanguageServerShim 保留旧调用契约，但不再安装或自动迁移已退役的 shim。
func (m *AppHostShimManager) InstallLanguageServerShim(proxyPort int) error {
	return fmt.Errorf("language-server shims are retired; explicitly restore the legacy shim before proxy injection")
}
