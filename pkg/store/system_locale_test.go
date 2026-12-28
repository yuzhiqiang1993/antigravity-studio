package store

import (
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestDetectDefaultStudioLanguageFromEnv(t *testing.T) {
	for raw, want := range map[string]string{
		"ja_JP.UTF-8": "ja", "ko_KR.UTF-8": "ko", "zh_CN.UTF-8": "zh-CN",
		"zh_Hant_HK": "zh-TW", "en_GB.UTF-8": "en-US", "fr_FR.UTF-8": "en-US",
		"de_DE.UTF-8": "en-US", "fr_FR:zh_CN": "en-US", "C:ja_JP.UTF-8": "ja",
	} {
		t.Setenv("LC_ALL", raw)
		if got := DetectDefaultStudioLanguage(); got != want {
			t.Errorf("system locale %q resolved to %q, want %q", raw, got, want)
		}
	}
}

func TestDetectDefaultStudioLanguageSkipsPOSIXPlaceholders(t *testing.T) {
	t.Setenv("LC_ALL", "C.UTF-8")
	t.Setenv("LC_MESSAGES", "POSIX.UTF-8")
	t.Setenv("LANG", "ja_JP.UTF-8")
	if got := DetectDefaultStudioLanguage(); got != "ja" {
		t.Fatalf("expected C.UTF-8/POSIX.UTF-8 to fall through to LANG=ja_JP.UTF-8, got %q", got)
	}
}

func TestConfigStoreInitialAndUnsupportedLanguageFallback(t *testing.T) {
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	paths := NewAppDataPaths(t.TempDir())
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}
	if got := cs.Get().Language; got != model.LanguageEnglish {
		t.Fatalf("unsupported system locale initialized language = %q, want %q", got, model.LanguageEnglish)
	}

	// 旧配置写入不在支持列表中的语言时，加载应自动回退为英文。
	if err := os.WriteFile(paths.ConfigFile(), []byte(`{"language":"de-DE"}`), 0600); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatalf("reload ConfigStore failed: %v", err)
	}
	if got := reloaded.Get().Language; got != model.LanguageEnglish {
		t.Fatalf("unsupported stored language resolved to %q, want %q", got, model.LanguageEnglish)
	}
}
