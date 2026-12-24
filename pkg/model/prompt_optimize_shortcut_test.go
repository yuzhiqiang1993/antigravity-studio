package model

import "testing"

func TestNormalizePromptOptimizeShortcut(t *testing.T) {
	cases := []struct {
		name          string
		raw           string
		wantStored    string
		wantEffective string
	}{
		{name: "empty defaults", raw: "", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
		{name: "default collapses to empty", raw: "Alt+KeyP", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
		{name: "default alias collapses", raw: "option+KeyP", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
		{name: "explicit disabled", raw: "NONE", wantStored: DisabledPromptOptimizeShortcut, wantEffective: DisabledPromptOptimizeShortcut},
		{name: "custom mod key canonical order", raw: "shift+cmdorctrl+KeyP", wantStored: "Mod+Shift+KeyP", wantEffective: "Mod+Shift+KeyP"},
		{name: "custom two-key mod+quote", raw: "Mod+Quote", wantStored: "Mod+Quote", wantEffective: "Mod+Quote"},
		{name: "standalone function key", raw: "F8", wantStored: "F8", wantEffective: "F8"},
		{name: "reject reserved copy", raw: "Mod+KeyC", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
		{name: "reject alt+f4", raw: "Alt+F4", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
		{name: "reject shift-only typing key", raw: "Shift+KeyP", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
		{name: "reject unknown key", raw: "Mod+Enter", wantStored: "", wantEffective: DefaultPromptOptimizeShortcut},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizePromptOptimizeShortcut(tc.raw); got != tc.wantStored {
				t.Fatalf("NormalizePromptOptimizeShortcut(%q) = %q, want %q", tc.raw, got, tc.wantStored)
			}
			if got := EffectivePromptOptimizeShortcut(tc.raw); got != tc.wantEffective {
				t.Fatalf("EffectivePromptOptimizeShortcut(%q) = %q, want %q", tc.raw, got, tc.wantEffective)
			}
		})
	}
}
