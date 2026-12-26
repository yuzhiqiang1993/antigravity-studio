package network

import (
	"net/url"
	"os"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const envThemeRegistryBaseURL = "ANTIGRAVITY_THEME_REGISTRY_BASE_URL"

// StudioAPIBaseURL 返回 Studio 云端统计、公告与社区基准服务的有效基址。
// 设 ANTIGRAVITY_STUDIO_API_BASE_URL=off/none/false/0 可禁用；
// 当测试将社区主题源覆写为本地回环时默认不访问公网。
func StudioAPIBaseURL() string {
	raw := strings.TrimSpace(os.Getenv(model.EnvStudioAPIBaseURL))
	if raw != "" {
		switch strings.ToLower(raw) {
		case "off", "none", "false", "0":
			return ""
		}
		return sanitizeStudioAPIBaseURL(raw)
	}
	if reg := strings.ToLower(strings.TrimSpace(os.Getenv(envThemeRegistryBaseURL))); reg != "" {
		if strings.Contains(reg, model.LoopbackIPv4) || strings.Contains(reg, "localhost") {
			return ""
		}
	}
	return model.DefaultStudioAPIBaseURL
}

func sanitizeStudioAPIBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return trimmed
}
