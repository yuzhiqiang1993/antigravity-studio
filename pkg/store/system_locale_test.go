package store

import "testing"

func TestDetectDefaultStudioLanguageFromEnv(t *testing.T) {
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	if got := DetectDefaultStudioLanguage(); got != "en-US" {
		t.Fatalf("expected ja_JP to default to en-US, got %q", got)
	}
	t.Setenv("LC_ALL", "ko_KR.UTF-8")
	if got := DetectDefaultStudioLanguage(); got != "en-US" {
		t.Fatalf("expected ko_KR to default to en-US, got %q", got)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	if got := DetectDefaultStudioLanguage(); got != "zh-CN" {
		t.Fatalf("expected zh_CN to default to zh-CN, got %q", got)
	}
}
