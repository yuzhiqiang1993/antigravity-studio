package model

import "testing"

// 上下文窗口后缀剥离必须与 CMP 正则语义一致。
func TestStripContextWindowSuffix(t *testing.T) {
	cases := map[string]string{
		"gpt-4o[128k]": "gpt-4o",
		"gpt-4o[1M]":   "gpt-4o",
		"claude[2m]":   "claude",
		"gpt-4o[1.5t]": "gpt-4o",
		"gpt-4o[128K]": "gpt-4o",
		"gpt-4o":       "gpt-4o",
		"models/x[8k]": "models/x",
		"a[1k]b":       "ab",
		"plain":        "plain",
		"":             "",
		// CMP 正则为 \[\s*\d+(\.\d+)?[kmgt]?\s*\]，数字与单位之间不允许空格
		"gpt[ 128 k ]": "gpt[ 128 k ]",
	}
	for in, want := range cases {
		if got := StripContextWindowSuffix(in); got != want {
			t.Errorf("StripContextWindowSuffix(%q) = %q, want %q", in, got, want)
		}
	}
}

// acceptedIds 必须纳入三种 ID 及其剥离形式。
func TestAcceptedIDs(t *testing.T) {
	variant := ModelRouteVariant{
		VariantID:      "v-1",
		CatalogModelID: "models/gpt-4o",
		RuntimeModelID: "gpt-4o-rt[128k]",
	}
	got := AcceptedIDs(variant)
	wantContains := []string{"v-1", "gpt-4o", "gpt-4o-rt", "gpt-4o-rt"}
	for _, w := range wantContains {
		if !containsStr(got, w) {
			t.Errorf("acceptedIds 应包含 %q，实际 %v", w, got)
		}
	}
	// 不应重复
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Errorf("acceptedIds 含重复项 %q: %v", id, got)
		}
		seen[id] = true
	}
	// 空字段不得产生空串
	for _, id := range got {
		if id == "" {
			t.Errorf("acceptedIds 不应包含空串: %v", got)
		}
	}
}
