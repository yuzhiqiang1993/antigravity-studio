package host

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// IsCockpitPluginInstalled 探测 Antigravity Cockpit (VS Code / IDE 插件) 是否已安装在用户系统中。
// 1:1 对齐 CMP CockpitPluginDetector.kt
func IsCockpitPluginInstalled() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}

	candidateDirs := []string{
		filepath.Join(home, ".antigravity-ide", "extensions"),
		filepath.Join(home, ".antigravity", "extensions"),
		filepath.Join(home, ".vscode", "extensions"),
		filepath.Join(home, ".vscode-insiders", "extensions"),
		filepath.Join(home, ".cursor", "extensions"),
		filepath.Join(home, ".windsurf", "extensions"),
	}

	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if appData != "" {
			candidateDirs = append(candidateDirs,
				filepath.Join(appData, "Antigravity", "extensions"),
				filepath.Join(appData, "Code", "extensions"),
			)
		}
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData != "" {
			candidateDirs = append(candidateDirs,
				filepath.Join(localAppData, "Programs", "Antigravity IDE", "resources", "app", "extensions"),
			)
		}
	}

	for _, dir := range candidateDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() && strings.Contains(strings.ToLower(entry.Name()), "antigravity-ide-cockpit") {
				return true
			}
		}
	}
	return false
}

