package host

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

var (
	cliLauncherMu          sync.RWMutex
	cliLauncherDirOverride string
)

// SetCliLauncherDirOverride 设置 CLI 启动器目录覆盖（主要供测试隔离使用）
func SetCliLauncherDirOverride(dir string) {
	cliLauncherMu.Lock()
	defer cliLauncherMu.Unlock()
	cliLauncherDirOverride = dir
}

// GetDefaultCliLauncherPath 获取推荐的 agy-studio 启动器脚本路径
func GetDefaultCliLauncherPath() string {
	cliLauncherMu.RLock()
	override := cliLauncherDirOverride
	cliLauncherMu.RUnlock()

	if override != "" {
		if runtime.GOOS == "windows" {
			return filepath.Join(override, "agy-studio.cmd")
		}
		return filepath.Join(override, "agy-studio")
	}

	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, "agy", "bin", "agy-studio.cmd")
	}

	return filepath.Join(home, ".local", "bin", "agy-studio")
}

// GenerateLauncherScriptContent 生成启动器脚本内容
func GenerateLauncherScriptContent(port int) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("@echo off\r\nset \"ANTIGRAVITY_LS_ADDRESS=\"\r\nset \"CLOUD_CODE_URL=http://127.0.0.1:%d\"\r\nagy %%*\r\n", port)
	}
	return fmt.Sprintf("#!/usr/bin/env sh\nunset ANTIGRAVITY_LS_ADDRESS\nexport CLOUD_CODE_URL=\"http://127.0.0.1:%d\"\nexec agy \"$@\"\n", port)
}

// InstallCliLauncher 安装或更新 agy-studio 启动脚本
func InstallCliLauncher(port int) (string, error) {
	path := GetDefaultCliLauncherPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("创建启动器脚本目录失败: %w", err)
	}

	content := GenerateLauncherScriptContent(port)
	if err := os.WriteFile(path, []byte(content), 0755); err != nil {
		return "", fmt.Errorf("写入启动器脚本失败: %w", err)
	}
	_ = os.Chmod(path, 0755)

	return path, nil
}

// UninstallCliLauncher 安全卸载 agy-studio 启动脚本
func UninstallCliLauncher() error {
	path := GetDefaultCliLauncherPath()
	if _, err := os.Stat(path); err == nil {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除启动器脚本失败: %w", err)
		}
	}
	return nil
}

// IsCliLauncherInstalled 检查启动器脚本是否已安装且可执行
func IsCliLauncherInstalled() bool {
	path := GetDefaultCliLauncherPath()
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" {
		return fi.Mode()&0111 != 0
	}
	return true
}
