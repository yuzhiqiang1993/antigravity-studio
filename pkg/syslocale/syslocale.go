// Package syslocale 提供带缓存、超时与 Windows 隐藏控制台的系统首选界面语言探测。
package syslocale

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

const detectTimeout = 2500 * time.Millisecond

var (
	osLocaleOnce  sync.Once
	osLocaleCache string
)

// DetectPreferredRaw 返回当前环境或操作系统首选语言的原始标签（如 "zh-CN"、"en_US.UTF-8"、"ja-JP"）。
// 优先检查 LC_ALL / LC_MESSAGES / LANG / LANGUAGE（跳过 C / POSIX），未设置时单次查询系统设置并缓存。
func DetectPreferredRaw() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if raw := FirstEffectiveEnvLocale(os.Getenv(key)); raw != "" {
			return raw
		}
	}
	osLocaleOnce.Do(func() {
		osLocaleCache = detectOSSystemLocaleRaw(detectTimeout)
	})
	return osLocaleCache
}

// FirstEffectiveEnvLocale 从冒号分隔的环境变量值中提取首个非 C/POSIX 的有效区域标签。
func FirstEffectiveEnvLocale(raw string) string {
	for part := range strings.SplitSeq(raw, ":") {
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

// ParseAppleLanguagesFirst 解析 macOS `defaults read -g AppleLanguages` 输出的首个语言项。
func ParseAppleLanguagesFirst(out string) string {
	for line := range strings.SplitSeq(out, "\n") {
		trimmed := strings.Trim(strings.TrimSpace(line), `()", `)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func detectOSSystemLocaleRaw(timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLanguages")
		if out, err := cmd.Output(); err == nil {
			return ParseAppleLanguagesFirst(string(out))
		}
	case "windows":
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", "(Get-UICulture).Name")
		hideCommandWindow(cmd)
		if out, err := cmd.Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}
