package nodecheck

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

func kernelCandidates(home, platform string, env func(string) string) ([]string, []sourceRoot) {
	names := []string{"mihomo", "verge-mihomo", "verge-mihomo-alpha", "mihomo-smart", "mihomo-specific"}
	if platform == "windows" {
		for i := range names {
			names[i] += ".exe"
		}
	}
	var dirs []string
	for _, dir := range filepath.SplitList(env("PATH")) {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	var apps []string
	switch platform {
	case "darwin":
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
		for _, base := range []string{"/Applications", filepath.Join(home, "Applications")} {
			for _, app := range []string{"Clash Verge.app", "Clash Verge Rev.app", "Mihomo Party.app", "Clash Party.app"} {
				apps = append(apps, filepath.Join(base, app, "Contents", "MacOS"), filepath.Join(base, app, "Contents", "Resources"))
			}
		}
	case "windows":
		for _, base := range []string{env("LOCALAPPDATA"), env("ProgramFiles"), env("ProgramFiles(x86)")} {
			if base == "" || !filepath.IsAbs(base) {
				continue
			}
			for _, app := range []string{"Clash Verge", "Clash Verge Rev", "mihomo-party", "clash-party"} {
				apps = append(apps, filepath.Join(base, app), filepath.Join(base, "Programs", app))
			}
		}
	default:
		dirs = append(dirs, "/usr/bin", "/usr/local/bin", filepath.Join(home, ".local", "bin"))
		for _, app := range []string{"clash-verge", "clash-verge-rev", "mihomo-party", "clash-party"} {
			apps = append(apps, filepath.Join("/opt", app), filepath.Join("/usr/lib", app))
		}
	}
	var portable []sourceRoot
	for _, app := range apps {
		dirs = append(dirs, app, filepath.Join(app, "sidecar"), filepath.Join(app, "resources", "sidecar"))
		if strings.Contains(strings.ToLower(app), "party") && insideFile(app, "PORTABLE") != "" {
			portable = append(portable, sourceRoot{filepath.Join(app, "data"), "Clash Party", "profile.yaml"})
		}
	}
	for _, root := range append(discoveryRoots(home, platform, env), portable...) {
		if root.client == "Clash Party" {
			dirs = append(dirs, filepath.Join(root.path, "cores"))
		}
	}
	var paths []string
	if platform == "darwin" || platform == "linux" {
		paths = append(paths, userKernelCandidates(home)...)
	}
	for _, dir := range dirs {
		for _, name := range names {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	return paths, portable
}

// AutomaticKernel 只自动使用已知安装目录中的标准内核。PATH 中其他可执行文件需用户明确选择。
func AutomaticKernel(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !ValidKernel(path) {
		return false
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0002 != 0 {
		return false
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		if home, err := os.UserHomeDir(); err == nil && automaticUserKernel(path, home) {
			return true
		}
	}
	switch runtime.GOOS {
	case "darwin":
		if strings.HasPrefix(path, "/opt/homebrew/Cellar/mihomo/") || strings.HasPrefix(path, "/usr/local/Cellar/mihomo/") {
			return filepath.Base(path) == "mihomo" && filepath.Base(filepath.Dir(path)) == "bin"
		}
		if !strings.HasPrefix(path, "/Applications/") && path != "/opt/homebrew/bin/mihomo" && path != "/usr/local/bin/mihomo" {
			return false
		}
	case "windows":
		inProgramFiles := false
		for _, key := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			dir := os.Getenv(key)
			if rel, err := filepath.Rel(dir, path); filepath.IsAbs(dir) && err == nil && filepath.IsLocal(rel) {
				inProgramFiles = true
			}
		}
		if !inProgramFiles {
			return false
		}
	default:
		if !strings.HasPrefix(path, "/usr/") && !strings.HasPrefix(path, "/opt/") {
			return false
		}
	}
	candidates, _ := kernelCandidates("", runtime.GOOS, func(key string) string {
		if key == "ProgramFiles" || key == "ProgramFiles(x86)" {
			return os.Getenv(key)
		}
		return ""
	})
	for _, candidate := range candidates {
		if candidate == path {
			return true
		}
	}
	return false
}

func userKernelCandidates(home string) []string {
	if !filepath.IsAbs(home) {
		return nil
	}
	return []string{
		filepath.Join(home, ".local", "bin", "mihomo"),
		filepath.Join(home, ".cache", "flclash-node-curator", "mihomo"),
	}
}

// Build information identifies a compatible Go program, not an authentic publisher.
// Automatic execution is limited to explicit installation locations controlled by the user.
func automaticUserKernel(path, home string) bool {
	root, err := filepath.EvalSymlinks(home)
	if err != nil {
		return false
	}
	known := false
	for _, candidate := range userKernelCandidates(root) {
		known = known || path == candidate
	}
	if !known || !secureUserKernelPath(path, root) {
		return false
	}
	info, err := buildinfo.ReadFile(path)
	return err == nil && compatibleKernelBuild(info)
}

func compatibleKernelBuild(info *debug.BuildInfo) bool {
	const module = "github.com/metacubex/mihomo"
	if info == nil || info.Path != module || info.Main.Path != module {
		return false
	}
	settings := make(map[string]string)
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	return settings["GOOS"] == runtime.GOOS && settings["GOARCH"] == runtime.GOARCH
}
