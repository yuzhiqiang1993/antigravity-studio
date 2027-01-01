package host

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const binaryBuildCacheTTL = 10 * time.Minute

type binaryBuildCacheEntry struct {
	fileSig    string
	buildCL    string
	hubVersion string
	hubScanned bool
	at         time.Time
}

func (m *HostManager) clearBinaryBuildCache() {
	if m == nil {
		return
	}
	m.binaryBuildMu.Lock()
	clear(m.binaryBuildCache)
	m.binaryBuildMu.Unlock()
}

// resolveHostCloudCodeBuild 从宿主对应的本地官方二进制提取真实 BuildCL（及新版编辑器共享 Hub 版本）。
// 严格遵循宿主隔离边界：编辑器仅检查自带 language_server 或官方共享 ~/.gemini/bin/agy，不跨借 CLI 路径。
func (m *HostManager) resolveHostCloudCodeBuild(
	hostType model.HostType,
	status *model.HostDetailedStatus,
	installation hostInstallation,
	extDir string,
) model.HostCloudCodeBuild {
	if status == nil || !status.IsInstalled {
		return model.HostCloudCodeBuild{}
	}
	version := strings.TrimSpace(status.Version)
	if version == "" {
		return model.HostCloudCodeBuild{}
	}
	switch canonicalHostType(hostType) {
	case model.HostTypeApp:
		binPath := resolveAppLanguageServerBinary(installation)
		if cl, _ := m.cachedBinaryBuildMetadata(binPath, false); cl != "" {
			return model.HostCloudCodeBuild{Subclient: "hub", Version: version, BuildCL: cl}
		}
	case model.HostTypeCLI:
		exe := strings.TrimSpace(installation.Executable)
		if exe == "" || (runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(exe), ".cmd")) {
			return model.HostCloudCodeBuild{}
		}
		if cl, _ := m.cachedBinaryBuildMetadata(exe, false); cl != "" {
			return model.HostCloudCodeBuild{Subclient: "cli", Version: version, BuildCL: cl}
		}
	case model.HostTypeIDE:
		if binPath := resolveIDEBundledLanguageServer(installation.Root); binPath != "" {
			if cl, _ := m.cachedBinaryBuildMetadata(binPath, false); cl != "" {
				return model.HostCloudCodeBuild{Version: version, BuildCL: cl}
			}
		}
		return m.resolveSharedEditorHubBuild()
	case model.HostTypeExtension:
		if extDir != "" {
			if binPath := findLanguageServerInDir(filepath.Join(extDir, "bin")); binPath != "" {
				if cl, _ := m.cachedBinaryBuildMetadata(binPath, false); cl != "" {
					return model.HostCloudCodeBuild{Version: version, BuildCL: cl}
				}
			}
		}
		return m.resolveSharedEditorHubBuild()
	}
	return model.HostCloudCodeBuild{}
}

func (m *HostManager) resolveSharedEditorHubBuild() model.HostCloudCodeBuild {
	agyPath := sharedGeminiAgyPath()
	if agyPath == "" {
		return model.HostCloudCodeBuild{}
	}
	cl, hubVer := m.cachedBinaryBuildMetadata(agyPath, true)
	if cl == "" || hubVer == "" {
		return model.HostCloudCodeBuild{}
	}
	return model.HostCloudCodeBuild{Subclient: "hub", Version: hubVer, BuildCL: cl}
}

func resolveAppLanguageServerBinary(installation hostInstallation) string {
	if strings.TrimSpace(installation.Root) == "" {
		return ""
	}
	bin, original := appLanguageServerPaths(appLanguageServerRoot(installation), runtime.GOOS)
	switch runtime.GOOS {
	case "darwin":
		if marked, err := isLegacyMacShim(bin); err == nil && marked {
			return original
		}
	case "windows":
		if marked, err := isLegacyWindowsShim(bin); err == nil && marked {
			return original
		}
	}
	return bin
}

func resolveIDEBundledLanguageServer(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(root, "Contents", "Resources", "app", "extensions", "antigravity", "bin"),
		filepath.Join(root, "resources", "app", "extensions", "antigravity", "bin"),
		filepath.Join(root, "_", "resources", "app", "extensions", "antigravity", "bin"),
	}
	for _, dir := range candidates {
		if bin := findLanguageServerInDir(dir); bin != "" {
			return bin
		}
	}
	return ""
}

func findLanguageServerInDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, "language_server") {
			continue
		}
		if strings.Contains(lower, ".original") || strings.HasSuffix(lower, ".cmd") ||
			strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".studio-shim-recovery") {
			continue
		}
		if runtime.GOOS == "windows" && !strings.HasSuffix(lower, ".exe") {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		full := filepath.Join(dir, name)
		fi, err := os.Stat(full)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		return full
	}
	return ""
}

// sharedGeminiAgyPath 返回 IDE / VS Code 扩展官方使用的共享 agy 二进制路径（~/.gemini/bin/agy[.exe]）。
func sharedGeminiAgyPath() string {
	name := "agy"
	if runtime.GOOS == "windows" {
		name = "agy.exe"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	var homes []string
	if home != "" {
		homes = append(homes, home)
	}
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" && userProfile != home {
		homes = append(homes, userProfile)
	}
	for _, base := range homes {
		candidate := filepath.Join(base, model.GeminiDirName, "bin", name)
		fi, err := os.Stat(candidate)
		if err == nil && fi.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

func (m *HostManager) cachedBinaryBuildMetadata(path string, wantHub bool) (string, string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", ""
	}
	sig, sigOK := statCliSignature(path)
	if !sigOK {
		return "", ""
	}
	if m != nil {
		m.binaryBuildMu.Lock()
		entry, ok := m.binaryBuildCache[path]
		m.binaryBuildMu.Unlock()
		if ok && entry.fileSig == sig && time.Since(entry.at) < binaryBuildCacheTTL && (!wantHub || entry.hubScanned) {
			return entry.buildCL, entry.hubVersion
		}
	}

	buildCL, hubVersion := readBinaryBuildMetadata(path, wantHub)
	if m != nil {
		m.binaryBuildMu.Lock()
		if m.binaryBuildCache == nil {
			m.binaryBuildCache = make(map[string]binaryBuildCacheEntry, 4)
		}
		m.binaryBuildCache[path] = binaryBuildCacheEntry{
			fileSig:    sig,
			buildCL:    buildCL,
			hubVersion: hubVersion,
			hubScanned: wantHub,
			at:         time.Now(),
		}
		m.binaryBuildMu.Unlock()
	}
	return buildCL, hubVersion
}
