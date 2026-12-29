package relay

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestDraftPreservesSeparateWindowThresholds(t *testing.T) {
	cfg := model.DefaultAccountPoolRelayConfig()
	cfg.SetQuotaThresholds(10, 2)
	d := newDraft(settings{config: cfg})
	if d.fiveHourThreshold.Peek() != "10" || d.weeklyThreshold.Peek() != "2" || d.dirty() || !sameConfig(d.value(), cfg) {
		t.Fatal("draft did not preserve the saved window thresholds")
	}
	d.cooldown.Set("120")
	if got := d.value(); !d.dirty() || got.QuotaThresholds() != cfg.QuotaThresholds() {
		t.Fatal("an unrelated edit changed quota thresholds")
	}
	d.weeklyThreshold.Set("3")
	if got := d.value(); got.QuotaThresholds().Weekly != 3 || got.QuotaThresholds().FiveHour != 10 || sameConfig(got, cfg) {
		t.Fatal("weekly edit did not remain independent")
	}
	d.fiveHourThreshold.Set("3")
	if got := d.value(); got.CandidateMinPercent != 3 || got.FiveHourMinPercent != 0 || got.WeeklyMinPercent != 0 {
		t.Fatal("identical thresholds should use the legacy uniform setting")
	}
}

func TestSeparateWindowThresholdsAreVisible(t *testing.T) {
	v, tt := testPage(t, false)
	latest := *v.live.Peek()
	latest.revision++
	latest.config.SetQuotaThresholds(10, 2)
	v.accept(&latest)
	v.editor.Set(newDraft(latest.settings))
	tt.Frame()
	if !tt.HasText(v.T("accountsRelayThresholdLabel")) || !tt.HasText(v.T("accountsRelayWeeklyThresholdLabel")) || !tt.HasText("10%") || !tt.HasText("2%") {
		t.Fatal("both window thresholds must be visible in the scheduling draft", tt.Texts())
	}
}
