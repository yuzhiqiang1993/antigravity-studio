package store

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	osLocaleOnce  sync.Once
	osLocaleCache string
)

// DetectDefaultStudioLanguage 按系统首选语言匹配 Studio 已注册的界面语言；
// 若当前系统语言不在支持列表中，默认回退为英文（en-US）。
func DetectDefaultStudioLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if raw := firstEffectiveEnvLocale(os.Getenv(key)); raw != "" {
			return model.ResolveStudioDefaultLanguage(raw)
		}
	}
	osLocaleOnce.Do(func() {
		osLocaleCache = detectOSSystemLocaleRaw()
	})
	return model.ResolveStudioDefaultLanguage(osLocaleCache)
}

func firstEffectiveEnvLocale(raw string) string {
	for _, part := range strings.Split(raw, ":") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" || isPlaceholderLocale(trimmed) {
			continue
		}
		return trimmed
	}
	return ""
}

func isPlaceholderLocale(raw string) bool {
	base := raw
	if i := strings.IndexAny(base, ".@"); i >= 0 {
		base = base[:i]
	}
	return strings.EqualFold(base, "C") || strings.EqualFold(base, "POSIX")
}

func detectOSSystemLocaleRaw() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				trimmed := strings.Trim(strings.TrimSpace(line), `()", `)
				if trimmed != "" {
					return trimmed
				}
			}
		}
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("powershell", "-NoProfile", "-Command", "(Get-UICulture).Name").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}
