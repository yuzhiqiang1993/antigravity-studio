package relay

import (
	"testing"

	"github.com/egoist/mygo/ui"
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

func TestRelayThresholdSelectorsAndSharedPreset(t *testing.T) {
	v, tt := testPage(t, false)
	latest := *v.live.Peek()
	latest.revision++
	latest.config.SetQuotaThresholds(10, 2)
	saved := latest.config
	v.accept(&latest)
	v.editor.Set(newDraft(latest.settings))
	tt.Frame()
	check := func(key, want string) {
		t.Helper()
		field, ok := tt.AccessByRole(ui.RolePopUpButton, v.T(key))
		if !ok || field.Offscreen || field.Value != want {
			t.Fatalf("%s selector: got %q, want %q", key, field.Value, want)
		}
	}
	check("accountsRelayThresholdLabel", "10%")
	check("accountsRelayWeeklyThresholdLabel", "2%")
	click(t, tt, v.T("accountsPoolThresholdBoth")+" 3%")
	check("accountsRelayThresholdLabel", "3%")
	check("accountsRelayWeeklyThresholdLabel", "3%")
	want := saved
	want.SetQuotaThresholds(3, 3)
	if !sameConfig(v.editor.Peek().value(), want) || !sameConfig(v.live.Peek().config, saved) {
		t.Fatal("preset should only update the two thresholds in the draft")
	}
}
