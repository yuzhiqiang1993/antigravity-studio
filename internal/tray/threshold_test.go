package tray

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestTrayDisplaysBothWindowThresholds(t *testing.T) {
	tt, v := newTestPanel(t, &Controller{}, false)
	d := *v.data.Peek()
	d.relay.SetQuotaThresholds(10, 2)
	v.data.Set(&d)
	tt.Frame()
	if !tt.HasText(v.T("accountsPoolThresholdPair", "five", "10", "weekly", "2")) {
		t.Fatal("tray did not display the separate 5-hour and weekly thresholds", tt.Texts())
	}
}

func TestTrayAvailabilityUsesBothWindowThresholds(t *testing.T) {
	cfg := model.DefaultAccountPoolRelayConfig()
	cfg.SetQuotaThresholds(10, 2)
	accounts := []model.AccountInfo{
		{ID: "a", Tokens: model.OAuthTokens{RefreshToken: "fixture-a"}, Status: model.AccountStatusActive},
		{ID: "b", Tokens: model.OAuthTokens{RefreshToken: "fixture-b"}, Status: model.AccountStatusActive},
	}
	q := model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
		{ID: "short", Window: model.QuotaWindowFiveHour, RemainingFraction: .12},
		{ID: "week", Window: model.QuotaWindowWeekly, RemainingFraction: .08},
	}}}}
	quotas := map[string]model.AccountQuotaSnapshot{"a": q, "b": q}
	if !hasSchedulableCandidateForFamily(cfg, accounts, quotas, "", "gemini", nil, nil) {
		t.Fatal("tray reported no candidate above both window thresholds")
	}
	cfg.SetQuotaThresholds(10, 8)
	if hasSchedulableCandidateForFamily(cfg, accounts, quotas, "", "gemini", nil, nil) {
		t.Fatal("tray must reject a weekly balance equal to its threshold")
	}
}
