package model

import "testing"

func TestLevelStringToBudgetCompatibility(t *testing.T) {
	for raw, want := range map[string]int{
		" NONE ": 0, "disabled": 0, "minimal": 1024,
		"medium": 4096, "adaptive": 4096, "X-HIGH": 24576, "xhigh": 24576, "max": 24576,
		" +42 ": 42, "-1": 0, "25000": 24576,
		"very-high": 4096, "": 4096,
	} {
		if got := LevelStringToBudget(raw); got != want {
			t.Errorf("LevelStringToBudget(%q) = %d, want %d", raw, got, want)
		}
	}
	if got := NormalizeThinkingLevelString("very-high"); got != "HIGH" {
		t.Errorf("NormalizeThinkingLevelString(very-high) = %q, want HIGH", got)
	}
}
