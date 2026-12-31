package accounts

import (
	"slices"
	"testing"
)

func TestBatchTagMergeAndPoolForecastFormatting(t *testing.T) {
	added := mergeBatchTags([]string{"work", "jp"}, []string{"jp", "vip"}, false)
	if !slices.Equal(added, []string{"work", "jp", "vip"}) {
		t.Fatalf("unexpected added tags: %+v", added)
	}
	removed := mergeBatchTags([]string{"work", "jp", "vip"}, []string{"jp"}, true)
	if !slices.Equal(removed, []string{"work", "vip"}) {
		t.Fatalf("unexpected removed tags: %+v", removed)
	}

	if got := formatPoolUSD(148.6); got != "$149" {
		t.Fatalf("formatPoolUSD(148.6) = %q, want $149", got)
	}
	if got := formatPoolUSD(24.36); got != "$24.4" {
		t.Fatalf("formatPoolUSD(24.36) = %q, want $24.4", got)
	}
	if got := formatPoolUSD(3.45); got != "$3.45" {
		t.Fatalf("formatPoolUSD(3.45) = %q, want $3.45", got)
	}
	if got := formatPoolETA(2400); got != "~40m" {
		t.Fatalf("formatPoolETA(2400) = %q, want ~40m", got)
	}
	if got := formatPoolETA(7200 + 1800); got != "~2h 30m" {
		t.Fatalf("formatPoolETA(9000) = %q, want ~2h 30m", got)
	}
	if got := formatPoolETA(30 * 3600); got != "~1d 6h" {
		t.Fatalf("formatPoolETA(108000) = %q, want ~1d 6h", got)
	}
}
