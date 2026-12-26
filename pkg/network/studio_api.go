package network

import (
	"os"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const envThemeRegistryBaseURL = "ANTIGRAVITY_THEME_REGISTRY_BASE_URL"

// StudioAPIBaseURL 返回 Studio 云端统计、公告与社区基准服务的有效基址。
// 设 ANTIGRAVITY_STUDIO_API_BASE_URL=off/none/false/0 可禁用；
// 当测试将社区主题源覆写为本地回环时默认不访问公网。
func StudioAPIBaseURL() string {
	return model.ResolveStudioAPIBaseURL(os.Getenv(model.EnvStudioAPIBaseURL), os.Getenv(envThemeRegistryBaseURL))
}
