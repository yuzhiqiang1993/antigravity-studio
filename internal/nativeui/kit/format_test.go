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
