package kit

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestFormatCompactTokensMultilingual(t *testing.T) {
	for _, tc := range []struct {
		lang string
		n    int64
		want string
	}{
		{"zh-CN", 850, "850"},
		{"zh-CN", 12500, "1.25 万"},
		{"zh-CN", 57780770, "5778.08 万"},
		{"zh-CN", 124241133, "1.24 亿"},
		{"zh-TW", 57780770, "5778.08 萬"},
		{"zh-TW", 124241133, "1.24 億"},
		{"ja", 57780770, "5778.08万"},
		{"ja", 124241133, "1.24億"},
		{"ko", 57780770, "5778.08만"},
		{"ko", 124241133, "1.24억"},
		{"en-US", 850, "850"},
		{"en-US", 12500, "12.5K"},
		{"en-US", 57780770, "57.78M"},
		{"en-US", 124241133, "124.24M"},
		{"en-US", 1540000000, "1.54B"},
	} {
		if got := FormatCompactTokens(tc.lang, tc.n); got != tc.want {
			t.Errorf("FormatCompactTokens(%q, %d) = %q, want %q", tc.lang, tc.n, got, tc.want)
		}
	}
	for _, lang := range model.StudioLanguages() {
		got := FormatCompactTokens(lang, 57780770)
		if got == "" || got == "57780770" || strings.Contains(got, "57780770") {
			t.Errorf("%s 未换算紧凑单位: %q", lang, got)
		}
	}
}

func TestFormatTokenAndDurationWithCompactMultilingual(t *testing.T) {
	for _, tc := range []struct {
		lang string
		n    int64
		want string
	}{
		{"zh-CN", 0, "0"},
		{"zh-CN", 235, "235"},
		{"zh-CN", 3712, "3,712"},
		{"zh-CN", 295096, "295,096 (29.51 万)"},
		{"zh-TW", 295096, "295,096 (29.51 萬)"},
		{"ja", 295096, "295,096 (29.51万)"},
		{"ko", 295096, "295,096 (29.51만)"},
		{"en-US", 235, "235"},
		{"en-US", 3712, "3,712 (3.71K)"},
		{"en-US", 295096, "295,096 (295.1K)"},
		{"en-US", 1048576, "1,048,576 (1.05M)"},
	} {
		if got := FormatTokenWithCompact(tc.lang, tc.n); got != tc.want {
			t.Errorf("FormatTokenWithCompact(%q, %d) = %q, want %q", tc.lang, tc.n, got, tc.want)
		}
	}
	for _, tc := range []struct {
		lang string
		ms   int64
		want string
	}{
		{"zh-CN", 250, "250 ms"},
		{"zh-CN", 21154, "21,154 ms (21.15 s)"},
		{"zh-CN", 137350, "137,350 ms (2 分 17.35 秒)"},
		{"zh-CN", 120000, "120,000 ms (2 分)"},
		{"ja", 137350, "137,350 ms (2分17.35秒)"},
		{"ko", 137350, "137,350 ms (2분 17.35초)"},
		{"en-US", 21154, "21,154 ms (21.15 s)"},
		{"en-US", 137350, "137,350 ms (2m 17.35s)"},
	} {
		if got := FormatDurationWithCompact(tc.lang, tc.ms); got != tc.want {
			t.Errorf("FormatDurationWithCompact(%q, %d) = %q, want %q", tc.lang, tc.ms, got, tc.want)
		}
	}
	for _, lang := range model.StudioLanguages() {
		tok := FormatTokenWithCompact(lang, 295096)
		if !strings.Contains(tok, "(") || !strings.Contains(tok, ")") {
			t.Errorf("%s 未附带格式化 Token 括号: %q", lang, tok)
		}
		dur := FormatDurationWithCompact(lang, 137350)
		if !strings.Contains(dur, "(") || !strings.Contains(dur, ")") {
			t.Errorf("%s 未附带格式化耗时括号: %q", lang, dur)
		}
		if small := FormatTokenWithCompact(lang, 235); strings.Contains(small, "(") {
			t.Errorf("%s 小整数不应重复括号: %q", lang, small)
		}
	}
}
