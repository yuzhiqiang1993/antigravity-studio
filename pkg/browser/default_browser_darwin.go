//go:build darwin

package browser

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const darwinPlutilTimeout = 3 * time.Second

func runPlutilXML(plistPath string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), darwinPlutilTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "plutil", "-convert", "xml1", "-o", "-", plistPath).Output()
}

var (
	darwinDictBlockPattern = regexp.MustCompile(`(?s)<dict>(.*?)</dict>`)
	darwinPlistKeyVal      = regexp.MustCompile(`(?s)<key>\s*([^<]+?)\s*</key>\s*<string>\s*([^<]*?)\s*</string>`)
	darwinBundleIDPattern  = regexp.MustCompile(`(?s)<key>\s*CFBundleIdentifier\s*</key>\s*<string>\s*([^<]+?)\s*</string>`)
	darwinDefaultCacheMu   sync.Mutex
	darwinDefaultCache     struct {
		path    string
		modTime time.Time
		size    int64
		exePath string
	}
)

// detectSystemDefaultBrowserExecutable 读取 macOS LaunchServices 默认 https/http 处理器的精确主二进制路径。
// LaunchServices plist 未变化时复用解析结果，避免轮询期间重复派生 plutil 子进程。
func detectSystemDefaultBrowserExecutable() string {
	plistPath := darwinLaunchServicesPlistPath()
	var modTime time.Time
	var size int64
	if plistPath != "" {
		if fi, err := os.Stat(plistPath); err == nil {
			modTime, size = fi.ModTime(), fi.Size()
			darwinDefaultCacheMu.Lock()
			if darwinDefaultCache.path == plistPath && darwinDefaultCache.modTime.Equal(modTime) && darwinDefaultCache.size == size && isRegularFile(darwinDefaultCache.exePath) {
				cached := darwinDefaultCache.exePath
				darwinDefaultCacheMu.Unlock()
				return cached
			}
			darwinDefaultCacheMu.Unlock()
		}
	}
	bundleID := readDarwinDefaultBrowserBundleID(plistPath)
	if bundleID == "" {
		bundleID = "com.apple.Safari"
	}
	bundlePath := findDarwinBundleByID(bundleID)
	if bundlePath == "" {
		return ""
	}
	exePath := resolveDarwinAppBinary(bundlePath)
	if plistPath != "" && exePath != "" {
		darwinDefaultCacheMu.Lock()
		darwinDefaultCache.path, darwinDefaultCache.modTime, darwinDefaultCache.size, darwinDefaultCache.exePath = plistPath, modTime, size, exePath
		darwinDefaultCacheMu.Unlock()
	}
	return exePath
}

func darwinLaunchServicesPlistPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, "Library", "Preferences", "com.apple.LaunchServices", "com.apple.launchservices.secure.plist")
}

func readDarwinDefaultBrowserBundleID(plistPath string) string {
	if plistPath == "" {
		return ""
	}
	out, err := runPlutilXML(plistPath)
	if err != nil || len(out) == 0 {
		return ""
	}
	return parseDarwinDefaultBrowserBundleID(string(out))
}

func parseDarwinDefaultBrowserBundleID(xmlText string) string {
	var httpFallback string
	for _, m := range darwinDictBlockPattern.FindAllStringSubmatch(xmlText, -1) {
		body := m[1]
		if !strings.Contains(body, "LSHandlerURLScheme") {
			continue
		}
		var scheme, roleAll string
		for _, kv := range darwinPlistKeyVal.FindAllStringSubmatch(body, -1) {
			switch strings.TrimSpace(kv[1]) {
			case "LSHandlerURLScheme":
				scheme = strings.ToLower(strings.TrimSpace(kv[2]))
			case "LSHandlerRoleAll":
				roleAll = strings.TrimSpace(kv[2])
			}
		}
		if roleAll == "" {
			continue
		}
		if scheme == "https" {
			return roleAll
		}
		if scheme == "http" && httpFallback == "" {
			httpFallback = roleAll
		}
	}
	return httpFallback
}

var darwinKnownBundleApps = map[string]string{
	"com.apple.safari":                    "Safari.app",
	"com.google.chrome":                   "Google Chrome.app",
	"com.google.chrome.beta":              "Google Chrome Beta.app",
	"com.google.chrome.canary":            "Google Chrome Canary.app",
	"com.microsoft.edgemac":               "Microsoft Edge.app",
	"com.brave.browser":                   "Brave Browser.app",
	"com.vivaldi.vivaldi":                 "Vivaldi.app",
	"com.operasoftware.opera":             "Opera.app",
	"org.chromium.chromium":               "Chromium.app",
	"company.thebrowser.browser":          "Arc.app",
	"org.mozilla.firefox":                 "Firefox.app",
	"org.mozilla.firefoxdeveloperedition": "Firefox Developer Edition.app",
	"app.zen-browser.zen":                 "Zen.app",
	"org.mozilla.librewolf":               "LibreWolf.app",
}

func findDarwinBundleByID(bundleID string) string {
	target := strings.ToLower(strings.TrimSpace(bundleID))
	if target == "" {
		return ""
	}
	dirs := darwinApplicationDirs()
	if knownApp, ok := darwinKnownBundleApps[target]; ok {
		if path := findDarwinBundle(dirs, knownApp); path != "" && strings.EqualFold(readDarwinBundleID(path), target) {
			return path
		}
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".app") {
				continue
			}
			full := filepath.Join(dir, entry.Name())
			if strings.EqualFold(readDarwinBundleID(full), target) {
				return full
			}
		}
	}
	return ""
}

func darwinApplicationDirs() []string {
	dirs := []string{
		"/Applications",
		"/System/Applications",
		"/System/Volumes/Preboot/Cryptexes/App/System/Applications",
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		dirs = append([]string{filepath.Join(home, "Applications")}, dirs...)
	}
	return dirs
}

func readDarwinBundleID(appBundlePath string) string {
	plistPath := filepath.Join(appBundlePath, "Contents", "Info.plist")
	f, err := os.Open(plistPath)
	if err != nil {
		return ""
	}
	data, readErr := io.ReadAll(io.LimitReader(f, 1<<20))
	_ = f.Close()
	if readErr != nil || len(data) == 0 {
		return ""
	}
	if m := darwinBundleIDPattern.FindSubmatch(data); len(m) == 2 {
		return strings.TrimSpace(string(m[1]))
	}
	// 部分系统应用使用二进制 plist，仅在直接读取 XML 失败时回退 plutil。
	if len(data) >= 6 && string(data[:6]) == "bplist" {
		if xmlOut, err := runPlutilXML(plistPath); err == nil {
			if m := darwinBundleIDPattern.FindSubmatch(xmlOut); len(m) == 2 {
				return strings.TrimSpace(string(m[1]))
			}
		}
	}
	return ""
}
