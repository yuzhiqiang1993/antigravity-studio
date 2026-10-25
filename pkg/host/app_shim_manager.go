package host

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

// GetCandidateAppPaths 探测可用的 Antigravity App 安装根目录
func (m *AppHostShimManager) GetCandidateAppPaths() []string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return []string{
			"/Applications/Antigravity.app",
			filepath.Join(home, "Applications/Antigravity.app"),
		}
	}
	if runtime.GOOS == "windows" {
		if installation, err := resolveHostInstallation(context.Background(), model.HostTypeApp, ""); err == nil {
			return []string{appLanguageServerRoot(installation)}
		}
	}
	return nil
}

// GetLanguageServerFiles 获取核心文件路径 (language_server 与 language_server.original)
func (m *AppHostShimManager) GetLanguageServerFiles() (binPath string, origPath string, found bool) {
	candidates := m.GetCandidateAppPaths()
	for _, appRoot := range candidates {
		bin, original := appLanguageServerPaths(appRoot, runtime.GOOS)
		if _, err := os.Stat(bin); err == nil {
			return bin, original, true
		}
		// 检查是否已经装有 shim 且 original 存在
		orig := original
		if _, err := os.Stat(orig); err == nil {
			return bin, orig, true
		}
	}
	return "", "", false
}

// IsShimInstalled 判断当前是否已经安装了托管 Shim
func (m *AppHostShimManager) IsShimInstalled() bool {
	bin, _, found := m.GetLanguageServerFiles()
	if !found {
		return false
	}
	if runtime.GOOS == "windows" {
		marked, _ := isLegacyWindowsShim(bin)
		return marked
	}
	marked, _ := isLegacyMacShim(bin)
	return marked
}

// InstallLanguageServerShim 保留旧调用契约，但不再安装或自动迁移已退役的 shim。
func (m *AppHostShimManager) InstallLanguageServerShim(proxyPort int) error {
	return fmt.Errorf("language-server shims are retired; explicitly restore the legacy shim before proxy injection")
}

// RestoreLanguageServerShim 是显式恢复的兼容入口；不会停止或重启任何进程。
func (m *AppHostShimManager) RestoreLanguageServerShim() error {
	return m.RestoreLegacyShimContext(context.Background(), "")
}
