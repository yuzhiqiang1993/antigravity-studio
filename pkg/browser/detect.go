package browser

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// browserCandidate 描述一个本机浏览器探测结果及其 Profile 数据根路径。
type browserCandidate struct {
	ID               string
	Name             string
	Engine           model.BrowserEngine
	ExecutablePath   string
	ExtraArgs        string
	UserDataDir      string // Chromium: User Data 根目录
	ProfilesIniPath  string // Gecko/Firefox: profiles.ini 文件路径
	SupportsProfiles bool
	IsCustom         bool
	Available        bool
}

// DetectBrowsers 扫描当前系统已安装的常见浏览器，并合并用户手动登记的自定义浏览器。
func DetectBrowsers(custom []model.CustomBrowserEntry) []model.DetectedBrowser {
	candidates := collectBrowserCandidates(custom)
	out := make([]model.DetectedBrowser, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, model.DetectedBrowser{
			ID:               c.ID,
			Name:             c.Name,
			Engine:           c.Engine,
			ExecutablePath:   c.ExecutablePath,
			ExtraArgs:        c.ExtraArgs,
			SupportsProfiles: c.SupportsProfiles,
			IsCustom:         c.IsCustom,
			Available:        c.Available,
		})
	}
	return out
}

// ScanEnvironment 一次性扫描本机浏览器与全部可读的系统既有 Profile，并回填每个浏览器的 Profile 数量。
func ScanEnvironment(custom []model.CustomBrowserEntry) ([]model.DetectedBrowser, []model.SystemBrowserProfile) {
	candidates := collectBrowserCandidates(custom)
	browsers := make([]model.DetectedBrowser, 0, len(candidates))
	var profiles []model.SystemBrowserProfile

	for _, c := range candidates {
		var found []model.SystemBrowserProfile
		if c.Available && c.SupportsProfiles {
			found = scanProfilesForCandidate(c)
			profiles = append(profiles, found...)
		}
		browsers = append(browsers, model.DetectedBrowser{
			ID:               c.ID,
			Name:             c.Name,
			Engine:           c.Engine,
			ExecutablePath:   c.ExecutablePath,
			ExtraArgs:        c.ExtraArgs,
			SupportsProfiles: c.SupportsProfiles,
			IsCustom:         c.IsCustom,
			Available:        c.Available,
			ProfileCount:     len(found),
		})
	}
	if profiles == nil {
		profiles = []model.SystemBrowserProfile{}
	}
	return browsers, profiles
}

func collectBrowserCandidates(custom []model.CustomBrowserEntry) []browserCandidate {
	detected := detectPlatformBrowsers()
	seen := make(map[string]bool, len(detected)+len(custom))
	out := make([]browserCandidate, 0, len(detected)+len(custom))
	for _, item := range detected {
		seen[item.ID] = true
		out = append(out, item)
	}
	for _, entry := range custom {
		id := strings.TrimSpace(entry.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		engine := model.NormalizeBrowserEngine(entry.Engine)
		exePath := resolveLaunchExecutable(entry.ExecutablePath)
		out = append(out, browserCandidate{
			ID:               id,
			Name:             strings.TrimSpace(entry.Name),
			Engine:           engine,
			ExecutablePath:   strings.TrimSpace(entry.ExecutablePath),
			ExtraArgs:        strings.TrimSpace(entry.ExtraArgs),
			SupportsProfiles: engine == model.BrowserEngineChromium || engine == model.BrowserEngineGecko,
			IsCustom:         true,
			Available:        exePath != "",
		})
	}
	return out
}

func findBrowserCandidate(browserID string, custom []model.CustomBrowserEntry) (browserCandidate, bool) {
	target := strings.TrimSpace(browserID)
	if target == "" {
		return browserCandidate{}, false
	}
	for _, c := range collectBrowserCandidates(custom) {
		if c.ID == target {
			return c, true
		}
	}
	return browserCandidate{}, false
}

// resolveLaunchExecutable 验证浏览器可执行路径存在；macOS 下自动展开 .app bundle 到真实二进制。
func resolveLaunchExecutable(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		return trimmed
	}
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(trimmed), ".app") {
		return resolveDarwinAppBinary(trimmed)
	}
	return ""
}

var plistExecPattern = regexp.MustCompile(`(?s)<key>\s*CFBundleExecutable\s*</key>\s*<string>\s*([^<]+?)\s*</string>`)

// resolveDarwinAppBinary 从 macOS .app bundle 解析出 Contents/MacOS/<binary> 路径。
// 优先读取 XML Info.plist 的 CFBundleExecutable；若为二进制 plist 则按应用名与可执行文件兜底。
func resolveDarwinAppBinary(appBundlePath string) string {
	macosDir := filepath.Join(appBundlePath, "Contents", "MacOS")
	plistPath := filepath.Join(appBundlePath, "Contents", "Info.plist")
	if data, err := os.ReadFile(plistPath); err == nil {
		if m := plistExecPattern.FindSubmatch(data); len(m) == 2 {
			execName := strings.TrimSpace(string(m[1]))
			if execName != "" && !strings.ContainsAny(execName, `/\`) {
				candidate := filepath.Join(macosDir, execName)
				if fi, statErr := os.Stat(candidate); statErr == nil && !fi.IsDir() {
					return candidate
				}
			}
		}
	}
	baseName := strings.TrimSuffix(filepath.Base(appBundlePath), filepath.Ext(appBundlePath))
	if candidate := filepath.Join(macosDir, baseName); isRegularFile(candidate) {
		return candidate
	}
	entries, err := os.ReadDir(macosDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		full := filepath.Join(macosDir, entry.Name())
		if fi, statErr := os.Stat(full); statErr == nil && fi.Mode().Perm()&0o111 != 0 {
			return full
		}
	}
	return ""
}

func isRegularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

func fileOrDirExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}
