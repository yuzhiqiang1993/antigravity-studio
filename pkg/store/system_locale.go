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

// DetectDefaultStudioLanguage 按系统首选语言匹配 Studio 已注册的界面语言。
func DetectDefaultStudioLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			if strings.EqualFold(v, "C") || strings.EqualFold(v, "POSIX") {
				continue
			}
			return model.ResolveStudioDefaultLanguage(v)
		}
	}
	osLocaleOnce.Do(func() {
		osLocaleCache = detectOSSystemLocaleRaw()
	})
	return model.ResolveStudioDefaultLanguage(osLocaleCache)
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
