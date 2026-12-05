package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type hostInstallation struct{ Root, Executable string }

// customPathWithExtensionAlias 读取宿主自定义路径；扩展未单独配置时沿用 VS Code 路径。
func customPathWithExtensionAlias(hostType model.HostType, primary, alias string) string {
	custom := strings.TrimSpace(primary)
	if custom == "" && hostType == model.HostTypeExtension {
		custom = strings.TrimSpace(alias)
	}
	return custom
}

// applyResolvedInstallation 把已解析的安装位置写入探测状态。
// macOS 上除 CLI 外，对外展示的是应用包根目录。
func applyResolvedInstallation(status *model.HostDetailedStatus, hostType model.HostType, installation hostInstallation) {
	status.IsInstalled = true
	status.InstallPath = installation.Executable
	if runtime.GOOS == "darwin" && hostType != model.HostTypeCLI {
		status.InstallPath = installation.Root
	}
}

// Settings and account snapshots share the state-db resolver's platform/XDG base.
func hostSettingsPath(hostType model.HostType) (string, error) {
	if hostType == model.HostTypeExtension {
		hostType = model.HostTypeVSCode
	}
	db, err := statedb.ResolveStateDbPath(hostType)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(filepath.Dir(db)), "settings.json"), nil
}

func hostEntryNames(goos string, hostType model.HostType) []string {
	switch hostType {
	case model.HostTypeApp:
		if goos == "windows" {
			return []string{"Antigravity.exe"}
		}
		if goos == "darwin" {
			return []string{"Antigravity", "Antigravity App", "Electron"}
		}
		return []string{"antigravity"}
	case model.HostTypeIDE:
		if goos == "windows" {
			return []string{"Antigravity IDE.exe", "Antigravity-IDE.exe"}
		}
		if goos == "darwin" {
			return []string{"Antigravity IDE", "Antigravity-IDE", "Electron"}
		}
		return []string{"antigravity-ide"}
	case model.HostTypeExtension, model.HostTypeVSCode:
		if goos == "windows" {
			return []string{"Code.exe"}
		}
		if goos == "darwin" {
			return []string{"Electron", "Code"}
		}
		return []string{"code"}
	case model.HostTypeCLI:
		if goos == "windows" {
			return []string{"agy.exe", "agy.cmd"}
		}
		return []string{"agy"}
	}
	return nil
}

func normalizeHostInstallation(path, goos string, hostType model.HostType) (hostInstallation, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return hostInstallation{}, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return hostInstallation{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return hostInstallation{}, err
	}
	names := hostEntryNames(goos, hostType)
	if len(names) == 0 {
		return hostInstallation{}, fmt.Errorf("unsupported host %q", hostType)
	}
	root := path
	if !info.IsDir() {
		root = filepath.Dir(path)
	}
	if goos == "darwin" && hostType != model.HostTypeCLI {
		for dir := path; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if strings.HasSuffix(strings.ToLower(dir), ".app") {
				root = dir
				break
			}
		}
	}
	candidates := []string{path}
	if info.IsDir() {
		candidates = nil
		for _, name := range names {
			if goos == "darwin" && hostType != model.HostTypeCLI {
				candidates = append(candidates, filepath.Join(root, "Contents", "MacOS", name))
			} else {
				candidates = append(candidates, filepath.Join(root, name))
			}
			if goos == "windows" && hostType != model.HostTypeCLI {
				candidates = append(candidates, filepath.Join(root, "_", name))
			}
		}
	}
	for _, exe := range candidates {
		fi, err := os.Stat(exe)
		if err != nil || !fi.Mode().IsRegular() || (goos != "windows" && fi.Mode()&0111 == 0) {
			continue
		}
		if goos == "windows" {
			ext := strings.ToLower(filepath.Ext(exe))
			if ext != ".exe" && !(hostType == model.HostTypeCLI && ext == ".cmd") {
				continue
			}
		}
		if goos != "darwin" || hostType == model.HostTypeCLI {
			root = filepath.Dir(exe)
			if goos == "windows" && hostType != model.HostTypeCLI {
				root = executableInstallRoot(exe)
			}
		}
		return hostInstallation{Root: root, Executable: exe}, nil
	}
	return hostInstallation{}, fmt.Errorf("no executable entry for %s at %q", hostType, path)
}

func executableInstallRoot(executable string) string {
	root := filepath.Dir(executable)
	if filepath.Base(root) == "_" {
		return filepath.Dir(root)
	}
	return root
}

func hostInstallationCandidates(goos, home string, hostType model.HostType, getenv func(string) string, lookPath func(string) (string, error)) []string {
	var paths []string
	names := hostEntryNames(goos, hostType)
	if goos == "windows" {
		local := getenv("LOCALAPPDATA")
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		if hostType == model.HostTypeCLI {
			paths = append(paths,
				filepath.Join(home, ".gemini", "bin", "agy.exe"),
				filepath.Join(home, "bin", "agy.exe"),
				filepath.Join(local, "agy", "bin", "agy.exe"),
			)
		} else {
			var dirs []string
			switch hostType {
			case model.HostTypeApp:
				dirs = []string{"Antigravity"}
			case model.HostTypeIDE:
				dirs = []string{"Antigravity IDE", "Antigravity-IDE"}
			case model.HostTypeExtension, model.HostTypeVSCode:
				dirs = []string{"Microsoft VS Code"}
			}
			pf := getenv("ProgramFiles")
			if pf == "" {
				pf = `C:\Program Files`
			}
			for _, base := range []string{filepath.Join(local, "Programs"), pf, getenv("ProgramFiles(x86)")} {
				if base != "" {
					for _, dir := range dirs {
						paths = append(paths, filepath.Join(base, dir))
					}
				}
			}
		}
	} else if goos == "darwin" && hostType != model.HostTypeCLI {
		var bundles []string
		switch hostType {
		case model.HostTypeApp:
			bundles = []string{"Antigravity.app", "Antigravity App.app"}
		case model.HostTypeIDE:
			bundles = []string{"Antigravity IDE.app", "Antigravity-IDE.app"}
		case model.HostTypeExtension, model.HostTypeVSCode:
			bundles = []string{"Visual Studio Code.app"}
		}
		for _, bundle := range bundles {
			paths = append(paths, filepath.Join("/Applications", bundle), filepath.Join(home, "Applications", bundle))
		}
	}
	if hostType == model.HostTypeCLI && goos != "windows" {
		for _, base := range []string{
			"/opt/homebrew/bin",
			"/usr/local/bin",
			filepath.Join(home, ".local/bin"),
			filepath.Join(home, ".gemini/bin"),
			filepath.Join(home, ".gemini/antigravity/bin"),
			filepath.Join(home, ".antigravity/bin"),
			filepath.Join(home, ".cargo/bin"),
			filepath.Join(home, "bin"),
			filepath.Join(home, "go/bin"),
		} {
			paths = append(paths, filepath.Join(base, "agy"))
		}
	}
	// Linux GUI discovery deliberately uses known PATH entry names, not guessed installations.
	if goos == "linux" || hostType == model.HostTypeCLI {
		for _, name := range names {
			if p, err := lookPath(name); err == nil && filepath.IsAbs(p) {
				paths = append(paths, p)
			}
		}
	}
	return paths
}

func resolveHostInstallation(ctx context.Context, hostType model.HostType, custom string) (hostInstallation, error) {
	if err := ctx.Err(); err != nil {
		return hostInstallation{}, err
	}
	if custom != "" {
		return normalizeHostInstallation(custom, runtime.GOOS, hostType)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return hostInstallation{}, err
	}
	return resolveHostCandidates(ctx, runtime.GOOS, hostType,
		hostInstallationCandidates(runtime.GOOS, home, hostType, os.Getenv, exec.LookPath), windowsHostAppPaths)
}

func resolveHostCandidates(ctx context.Context, goos string, hostType model.HostType, candidates []string, appPaths func(context.Context, []string) ([]string, error)) (hostInstallation, error) {
	for _, path := range candidates {
		if err := ctx.Err(); err != nil {
			return hostInstallation{}, err
		}
		if found, err := normalizeHostInstallation(path, goos, hostType); err == nil {
			return found, nil
		}
	}
	if goos == "windows" {
		paths, err := appPaths(ctx, hostEntryNames(goos, hostType))
		for _, path := range paths {
			if found, err := normalizeHostInstallation(path, goos, hostType); err == nil {
				return found, nil
			}
		}
		if err != nil {
			return hostInstallation{}, err
		}
	}
	return hostInstallation{}, os.ErrNotExist
}
