package control

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func launchStudioBackground(stateHint *wire.StateFile) error {
	bin := resolveStudioExecutable(stateHint)
	if bin == "" {
		return errors.New("未找到 Antigravity Studio 安装路径，请手动打开一次 Antigravity Studio")
	}
	cmd := exec.Command(bin, "--background")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func resolveStudioExecutable(stateHint *wire.StateFile) string {
	candidates := []string{
		strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_BIN")),
	}
	if runtime.GOOS == "linux" {
		if appImage := strings.TrimSpace(os.Getenv("APPIMAGE")); appImage != "" {
			candidates = append(candidates, appImage)
		}
	}
	if stateHint != nil && strings.TrimSpace(stateHint.Executable) != "" {
		candidates = append(candidates, strings.TrimSpace(stateHint.Executable))
	}
	if selfExe, err := os.Executable(); err == nil {
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(selfExe), "studioctl.exe") {
			candidates = append(candidates, filepath.Join(filepath.Dir(selfExe), model.AppName+".exe"))
		} else if looksLikeStudioMainBinary(selfExe) {
			candidates = append(candidates, selfExe)
		}
	}
	candidates = append(candidates, defaultStudioInstallPaths()...)

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate
		}
	}
	if found, err := exec.LookPath("antigravity-studio"); err == nil && found != "" {
		return found
	}
	return ""
}

func looksLikeStudioMainBinary(exePath string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(exePath)))
	if base == "" || strings.HasPrefix(base, "studioctl") || strings.HasSuffix(base, ".test") {
		return false
	}
	return strings.Contains(base, "antigravity") || strings.Contains(base, "studio")
}

func defaultStudioInstallPaths() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return []string{
			filepath.Join("/Applications", model.AppName+".app", "Contents", "MacOS", model.AppName),
			filepath.Join(home, "Applications", model.AppName+".app", "Contents", "MacOS", model.AppName),
		}
	case "windows":
		localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return []string{
			filepath.Join(localAppData, "Programs", model.AppName, model.AppName+".exe"),
			filepath.Join(os.Getenv("ProgramFiles"), model.AppName, model.AppName+".exe"),
		}
	default:
		return []string{
			"/usr/bin/antigravity-studio",
			"/usr/local/bin/antigravity-studio",
			filepath.Join(home, ".local", "bin", "antigravity-studio"),
		}
	}
}
