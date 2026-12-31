package reports

import (
	"math"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

func TestComputeFamilyPoolForecastAndBurnETA(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	nowMS := now.UnixMilli()

	accA := model.AccountInfo{
		ID:      "a",
		Profile: model.AccountProfile{Email: "a@example.org", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{RefreshToken: "rt-a"},
	}
	accB := model.AccountInfo{
		ID:      "b",
		Profile: model.AccountProfile{Email: "b@example.org", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{RefreshToken: "rt-b"},
	}
	accExcluded := model.AccountInfo{
		ID:      "excluded",
		Profile: model.AccountProfile{Email: "ex@example.org", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{RefreshToken: "rt-x"},
	}
	snapA := &model.AccountQuotaSnapshot{
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Family: new("gemini"), RemainingFraction: 0.5, Window: model.QuotaWindowFiveHour},
			{ID: "gemini-weekly", Family: new("gemini"), RemainingFraction: 0.8, Window: model.QuotaWindowWeekly},
		},
	}
	// accB 周额度已耗尽，其 5h 余量不应虚增池内剩余算力
	snapB := &model.AccountQuotaSnapshot{
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Family: new("gemini"), RemainingFraction: 1.0, Window: model.QuotaWindowFiveHour},
			{ID: "gemini-weekly", Family: new("gemini"), RemainingFraction: 0.0, IsExhausted: true, Window: model.QuotaWindowWeekly},
		},
	}
	snapEx := &model.AccountQuotaSnapshot{
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Family: new("gemini"), RemainingFraction: 1.0, Window: model.QuotaWindowFiveHour},
			{ID: "gemini-weekly", Family: new("gemini"), RemainingFraction: 1.0, Window: model.QuotaWindowWeekly},
		},
	}

	accIndex := map[string]accountTierSnapshot{
		"a":        {Account: accA, Snapshot: snapA, PlanTier: model.PlanTierPro},
		"b":        {Account: accB, Snapshot: snapB, PlanTier: model.PlanTierPro},
		"excluded": {Account: accExcluded, Snapshot: snapEx, PlanTier: model.PlanTierPro},
	}
	report := &model.QuotaValueFamilyReport{
		Family: "gemini",
		Tiers: []model.QuotaTierValueEstimate{
			{
				TierKey: model.PlanTierPro,
				FiveHour: model.QuotaWindowDualEstimate{
					Local: &model.QuotaWindowValueEstimate{EstimatedCostUSD: 20},
				},
				Weekly: model.QuotaWindowDualEstimate{
					Local: &model.QuotaWindowValueEstimate{EstimatedCostUSD: 100},
				},
			},
		},
	}
	ledger := quotaledger.QuotaCapacityLedgerFile{
		ActiveWindows: map[string]*quotaledger.QuotaCapacityWindowRecord{
			"a|gemini|5h": {
				AccountID:      "a",
				Family:         "gemini",
				Window:         model.QuotaWindowFiveHour,
				WindowStartTS:  now.Add(-2 * time.Hour).UnixMilli(),
				LastObservedTS: nowMS,
				PricedCostUSD:  10, // $5/h
			},
		},
	}
	excluded := map[string]bool{"excluded": true}

	fc := computeFamilyPoolForecast(report, []model.AccountInfo{accA, accB, accExcluded}, accIndex, excluded, ledger, nowMS)
	if fc == nil {
		t.Fatal("expected non-nil PoolForecast")
	}
	if fc.TotalPoolAccounts != 2 || fc.CoveredAccounts != 2 {
		t.Fatalf("unexpected coverage: %+v", fc)
	}
	if fc.RemainingFiveHourUSD == nil || math.Abs(*fc.RemainingFiveHourUSD-10) > 1e-6 {
		t.Fatalf("expected 5h remaining $10 (accB capped by weekly=0), got %+v", fc.RemainingFiveHourUSD)
	}
	if fc.RemainingWeeklyUSD == nil || math.Abs(*fc.RemainingWeeklyUSD-80) > 1e-6 {
		t.Fatalf("expected weekly remaining $80, got %+v", fc.RemainingWeeklyUSD)
	}
	if fc.BurnRateUSDPerHour == nil || math.Abs(*fc.BurnRateUSDPerHour-5) > 1e-6 {
		t.Fatalf("expected burn rate $5/h, got %+v", fc.BurnRateUSDPerHour)
	}
	if fc.FiveHourETASeconds == nil || *fc.FiveHourETASeconds != 7200 {
		t.Fatalf("expected 5h ETA 7200s, got %+v", fc.FiveHourETASeconds)
	}
	if fc.WeeklyETASeconds == nil || *fc.WeeklyETASeconds != 57600 {
		t.Fatalf("expected weekly ETA 57600s, got %+v", fc.WeeklyETASeconds)
	}

	// 无估值基准时应返回 nil，不伪造数字
	emptyReport := &model.QuotaValueFamilyReport{Family: "gemini"}
	if got := computeFamilyPoolForecast(emptyReport, []model.AccountInfo{accA}, accIndex, nil, ledger, nowMS); got != nil {
		t.Fatalf("expected nil forecast when no benchmark exists, got %+v", got)
	}
}
