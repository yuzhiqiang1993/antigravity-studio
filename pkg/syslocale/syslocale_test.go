package syslocale

import "testing"

func TestFirstEffectiveEnvLocaleAndAppleParser(t *testing.T) {
	if got := FirstEffectiveEnvLocale("C.UTF-8:POSIX:zh_CN.UTF-8:en_US"); got != "zh_CN.UTF-8" {
		t.Fatalf("unexpected env locale: %q", got)
	}
	if got := FirstEffectiveEnvLocale("C:POSIX"); got != "" {
		t.Fatalf("expected empty for placeholder locales, got %q", got)
	}
	appleOut := "(\n    \"zh-Hans-CN\",\n    \"en-CN\"\n)\n"
	if got := ParseAppleLanguagesFirst(appleOut); got != "zh-Hans-CN" {
		t.Fatalf("unexpected apple locale: %q", got)
	}
}
