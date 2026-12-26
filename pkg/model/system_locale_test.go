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

func TestLocalizedMessageFallback(t *testing.T) {
	msg := LocalizedMessage{LanguageChinese: "文件", LanguageEnglish: "File"}
	for raw, want := range map[string]string{
		"": "文件", " ZH_Hant_HK.UTF-8 ": "文件", "en-GB": "File", "zhx": "File", "xx-YY": "File",
	} {
		if got := msg.Text(raw); got != want {
			t.Errorf("Text(%q) = %q, want %q", raw, got, want)
		}
	}
	delete(msg, LanguageChinese)
	if got := msg.Text("zh-CN"); got != "File" {
		t.Fatalf("missing translation returned %q", got)
	}
	if got := ResolveToolActionLabelForLang("read_file", "xx-YY"); got != "View File" {
		t.Fatalf("unknown language returned %q", got)
	}
}
