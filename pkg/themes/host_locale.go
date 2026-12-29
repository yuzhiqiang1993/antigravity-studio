package themes

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syslocale"
)

const maxAppStorageBytes = 4 << 20

// DetectSystemLocaleTag 检测当前操作系统首选界面语言的规范 BCP 47 标签（如 "zh-CN"、"ja-JP"、"en-US"）。
// 无法检测时返回空串，由调用方回退至 "en"。
func DetectSystemLocaleTag() string {
	if raw := syslocale.DetectPreferredRaw(); raw != "" {
		return NormalizeLocaleTag(raw)
	}
	return ""
}

// DetectSystemChineseLocale 检测当前操作系统首选界面语言是否为中文（zh-*）。
// Antigravity App 开启 enable-i18n 后默认跟随系统语言展示中文或英文。
func DetectSystemChineseLocale() bool {
	return isChineseLocaleTag(DetectSystemLocaleTag())
}

// ReadHostI18nEnabled 只读检查 Antigravity App 的 app_storage.json 中是否手动开启了 enable-i18n。
// 文件不存在、超限或无该标志时返回 (false, false)。
func ReadHostI18nEnabled(appStoragePath string) (enabled bool, found bool) {
	if strings.TrimSpace(appStoragePath) == "" {
		return false, false
	}
	raw, exceeded, err := limitio.ReadFile(appStoragePath, maxAppStorageBytes)
	if err != nil || exceeded || len(raw) == 0 {
		return false, false
	}
	var storage map[string]json.RawMessage
	if err := json.Unmarshal(raw, &storage); err != nil {
		return false, false
	}
	rawOverrides, ok := storage["jetski.developer.customFlagOverrides"]
	if !ok {
		return false, false
	}
	var overrideStr string
	if err := json.Unmarshal(rawOverrides, &overrideStr); err != nil {
		return false, false
	}
	var flags map[string]bool
	if err := json.Unmarshal([]byte(overrideStr), &flags); err != nil {
		return false, false
	}
	val, exists := flags["enable-i18n"]
	return val, exists
}

// ResolveHostUsesChinese 结合 Studio 实验开关、宿主 app_storage.json 的 enable-i18n 覆写与系统语言，
// 判定 Antigravity App 界面当前是否处于中文模式。
// 遵循 Antigravity 规则：本地 Developer customFlagOverrides 优先于 Studio 网关覆写。
func ResolveHostUsesChinese(studioExpEnabled bool, studioOverrides map[string]bool, appStoragePath string) bool {
	i18nOn := false
	if localVal, found := ReadHostI18nEnabled(appStoragePath); found {
		i18nOn = localVal
	} else if studioExpEnabled && studioOverrides != nil {
		if v, ok := studioOverrides["enable-i18n"]; ok {
			i18nOn = v
		}
	}
	if !i18nOn {
		return false
	}
	return DetectSystemChineseLocale()
}

func isChineseLocaleTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	return strings.HasPrefix(lower, "zh")
}
