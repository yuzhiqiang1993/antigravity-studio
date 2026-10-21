package host

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	ShimMarkerTag = "# ANTIGRAVITY_STUDIO_MANAGED_SHIM"
)

// AppHostShimManager 负责管理 Antigravity 2.0 (App) 的 language_server shim 包装与进程生命周期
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

// GetCandidateAppPaths 探测可用的 Antigravity 2.0 安装根目录
func (m *AppHostShimManager) GetCandidateAppPaths() []string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return []string{
			"/Applications/Antigravity.app",
			filepath.Join(home, "Applications/Antigravity.app"),
		}
	}
	return nil
}

// GetLanguageServerFiles 获取核心文件路径 (language_server 与 language_server.original)
func (m *AppHostShimManager) GetLanguageServerFiles() (binPath string, origPath string, found bool) {
	candidates := m.GetCandidateAppPaths()
	for _, appRoot := range candidates {
		bin := filepath.Join(appRoot, "Contents/Resources/bin/language_server")
		if _, err := os.Stat(bin); err == nil {
			return bin, bin + ".original", true
		}
		// 检查是否已经装有 shim 且 original 存在
		orig := bin + ".original"
		if _, err := os.Stat(orig); err == nil {
			return bin, orig, true
		}
	}
	return "", "", false
}

// IsShimInstalled 判断当前是否已经安装了托管 Shim
func (m *AppHostShimManager) IsShimInstalled() bool {
	bin, orig, found := m.GetLanguageServerFiles()
	if !found {
		return false
	}
	if _, err := os.Stat(orig); err != nil {
		return false
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), ShimMarkerTag)
}

// InstallLanguageServerShim 安装动态 shim 脚本
func (m *AppHostShimManager) InstallLanguageServerShim(proxyPort int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	bin, orig, found := m.GetLanguageServerFiles()
	if !found {
		return fmt.Errorf("未在系统中检测到 Antigravity 2.0 客户端组件")
	}

	// 1. 若原始备份尚未创建，先备份原始二进制
	if _, err := os.Stat(orig); os.IsNotExist(err) {
		if err := os.Rename(bin, orig); err != nil {
			return fmt.Errorf("备份 language_server 原始二进制失败: %w", err)
		}
	}

	// 2. 生成包装脚本
	scriptContent := m.buildMacShimScript(orig, proxyPort)

	// 3. 写入 shim 脚本并赋权 0755
	if err := os.WriteFile(bin, []byte(scriptContent), 0755); err != nil {
		return fmt.Errorf("写入 language_server shim 脚本失败: %w", err)
	}

	// 4. 重启运行中的 language_server 进程，使其继承新脚本
	m.restartRunningLanguageServers()

	return nil
}

// RestoreLanguageServerShim 还原官方原版二进制
func (m *AppHostShimManager) RestoreLanguageServerShim() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	bin, orig, found := m.GetLanguageServerFiles()
	if !found {
		return nil
	}

	if _, err := os.Stat(orig); err == nil {
		_ = os.Remove(bin) // 删除 shim 脚本
		if err := os.Rename(orig, bin); err != nil {
			return fmt.Errorf("还原 language_server 原始二进制失败: %w", err)
		}
	}

	// 重启进程恢复直连
	m.restartRunningLanguageServers()

	return nil
}

// buildMacShimScript 构建 POSIX 包装脚本（对齐 Kotlin buildMacShimScript）
func (m *AppHostShimManager) buildMacShimScript(origBinPath string, proxyPort int) string {
	targetURL := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	return fmt.Sprintf(`#!/bin/bash
%s
ORIGINAL_BIN="%s"

TARGET_URL="${CLOUD_CODE_URL}"
if [ -z "$TARGET_URL" ]; then
    TARGET_URL="$(launchctl getenv CLOUD_CODE_URL 2>/dev/null)"
fi
if [ -z "$TARGET_URL" ]; then
    TARGET_URL="%s"
fi

ARGS=()
SKIP_NEXT=0
HAS_ENDPOINT=0

for arg in "$@"; do
    if [ "$SKIP_NEXT" -eq 1 ]; then
        ARGS+=("$TARGET_URL")
        SKIP_NEXT=0
        HAS_ENDPOINT=1
        continue
    fi
    if [ "$arg" = "--cloud_code_endpoint" ]; then
        ARGS+=("$arg")
        SKIP_NEXT=1
        continue
    fi
    if [[ "$arg" =~ ^--cloud_code_endpoint= ]]; then
        ARGS+=("--cloud_code_endpoint=$TARGET_URL")
        HAS_ENDPOINT=1
        continue
    fi
    ARGS+=("$arg")
done

if [ "$HAS_ENDPOINT" -eq 0 ] && [ "$SKIP_NEXT" -eq 0 ]; then
    ARGS+=("--cloud_code_endpoint" "$TARGET_URL")
fi

exec "$ORIGINAL_BIN" "${ARGS[@]}"
`, ShimMarkerTag, origBinPath, targetURL)
}

func (m *AppHostShimManager) restartRunningLanguageServers() {
	if runtime.GOOS != "darwin" {
		return
	}
	// 查找并优雅终止 language_server 进程，App 宿主会自动拉起新实例
	_ = exec.Command("pkill", "-f", "language_server").Run()
	time.Sleep(200 * time.Millisecond)
}
