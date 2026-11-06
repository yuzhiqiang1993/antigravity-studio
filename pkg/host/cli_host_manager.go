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

// UninstallCliLauncher 安全卸载 agy-studio 启动脚本
func UninstallCliLauncher() error {
	path := GetDefaultCliLauncherPath()
	paths := cliLauncherFiles(path)
	for _, file := range paths {
		data, existed, err := readOwnedCliLauncher(file)
		if err != nil {
			return err
		}
		// 卸载 CMP 旧版脚本前同样留档，避免升级用户失去唯一的启动入口。
		if existed && !ownedCliLauncher(data) && legacyCmpCliLauncher(data) {
			if err := backupLegacyCmpLauncher(file, data); err != nil {
				return err
			}
		}
	}
	// Remove the entry first so a partially uninstalled launcher cannot run.
	for i := len(paths) - 1; i >= 0; i-- {
		if err := os.Remove(paths[i]); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除启动器脚本失败: %w", err)
		}
	}
	return nil
}

// IsCliLauncherInstalled 检查启动器脚本是否已安装且可执行
func IsCliLauncherInstalled() bool {
	path := GetDefaultCliLauncherPath()
	_, exists, err := readOwnedCliLauncher(path)
	if err != nil || !exists {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" {
		return fi.Mode()&0111 != 0
	}
	_, exists, err = readOwnedCliLauncher(path + ".ps1")
	return err == nil && exists
}
