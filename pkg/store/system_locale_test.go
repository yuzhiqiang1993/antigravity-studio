package store

import "testing"

func TestDetectDefaultStudioLanguageFromEnv(t *testing.T) {
	for raw, want := range map[string]string{
		"ja_JP.UTF-8": "ja", "ko_KR.UTF-8": "ko", "zh_CN.UTF-8": "zh-CN",
		"zh_Hant_HK": "zh-TW", "en_GB.UTF-8": "en-US", "fr_FR.UTF-8": "en-US",
	} {
		t.Setenv("LC_ALL", raw)
		if got := DetectDefaultStudioLanguage(); got != want {
			t.Errorf("system locale %q resolved to %q, want %q", raw, got, want)
		}
	}
}
