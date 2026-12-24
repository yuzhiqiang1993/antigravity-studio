package model

import "testing"

func TestResolveStudioDefaultLanguage(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"zh-CN", "zh-CN"},
		{"zh_CN.UTF-8", "zh-CN"},
		{"zh-TW", "zh-CN"},
		{"zh-Hans-CN", "zh-CN"},
		{"en-US", "en-US"},
		{"en_GB.UTF-8", "en-US"},
		{"ja-JP", "en-US"},
		{"ko_KR.UTF-8", "en-US"},
		{"fr-FR", "en-US"},
		{"", "en-US"},
	}
	for _, tc := range cases {
		if got := ResolveStudioDefaultLanguage(tc.raw); got != tc.want {
			t.Fatalf("ResolveStudioDefaultLanguage(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
