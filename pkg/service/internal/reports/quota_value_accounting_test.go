package reports

import (
	"fmt"
	"math"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 首次快照在周期中间。回查范围内可能有已经结束的请求和跨快照的长请求。
func TestQuotaIntervalPairsOnlyNewCompletionsWithUsage(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email, mid = "interval", "interval@example.com", "gemini-3-pro"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	base := f.nowMS
	reset := (base + 3*3600_000) / 1000
	commit := func(offset int64, fraction float64) {
		f.nowMS = base + offset
		snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
				ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: fraction, ResetTimeEpochSeconds: &reset,
			}}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	commit(0, 0.80)
	f.insertOfficialLog(t, "before", id, email, mid, base-60_000, 500, 800_000, 0, 0)
	f.insertOfficialLog(t, "on-cut", id, email, mid, base-20_000, 20_000, 100_000, 0, 0)
	f.insertOfficialLog(t, "crossing", id, email, mid, base-12*60_000, 12*60_000+500, 50_000, 0, 0)
	f.insertOfficialLog(t, "first", id, email, mid, base+1_000, 800, 100_000, 0, 0)
	commit(2_000, 0.70)
	commit(3_000, 0.69) // 本机无调用，下降 1%。
	f.insertOfficialLog(t, "empty", id, email, mid, base+3_100, 500, 0, 0, 0)
	commit(4_000, 0.60) // 请求没有上报用量。
	f.insertOfficialLog(t, "second", id, email, mid, base+4_100, 500, 150_000, 0, 0)
	commit(5_000, 0.50)
	key := quotaTrackKey(id, "gemini", model.QuotaWindowFiveHour, "gemini-5h")
	rec := f.svc.Ledger.Snapshot().ActiveWindows[key]
	if rec.ReqCount != 3 || math.Abs(rec.CleanDeltaFraction-0.20) > 1e-9 || rec.PricedTokens != 300_000 {
		t.Errorf("paired calls=%d delta=%v tokens=%d, want 3, 20%%, 300000", rec.ReqCount, rec.CleanDeltaFraction, rec.PricedTokens)
	}
	if !rec.CountedLogIDs["crossing"] || rec.CountedLogIDs["before"] || rec.CountedLogIDs["on-cut"] {
		t.Errorf("wrong completion interval: %+v", rec.CountedLogIDs)
	}
	commit(3_000, 0.69) // 迟到的旧快照不能切窗。
	if n := len(f.svc.Ledger.Snapshot().SealedWindows); n != 0 {
		t.Errorf("stale update sealed %d windows", n)
	}
}

func TestColdEstimateUsesSameWindowLogBaseline(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "cold-baseline", "cold@example.com"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	reset := (f.nowMS + 3600_000) / 1000
	snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: .30, ResetTimeEpochSeconds: &reset,
		}}}},
	}
	if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
		t.Fatal(err)
	}
	f.insertOfficialLog(t, "valid", id, email, "gemini-3-pro", f.nowMS-30_000, 1000, 100_000, 0, 0)
	meta := fmt.Sprintf(`{"plan_tier":"PRO","quota_family":"gemini","quota_snapshot_at":%d,"quota_5h_remaining":0.40,"quota_5h_reset":%d}`, f.nowMS/1000-50, reset)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='valid'`, meta); err != nil {
		t.Fatal(err)
	}
	report, err := f.svc.BuildReport(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	win := findTierReport(t, report, "gemini", model.PlanTierPro).FiveHour.Local
	if len(win.Samples) != 1 || math.Abs(win.Samples[0].ConsumedPercent-10) > 1e-7 || math.Abs(win.EstimatedCostUSD-2) > 1e-7 {
		t.Fatalf("expected 0.20 / (40%% - 30%%) = 2, got %+v", win)
	}
}

func TestQuotaSamplesStayInOnePoolAndRespectBounds(t *testing.T) {
	reset := int64(1_766_666_666)
	snapshot := &model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
		{ID: "gemini-copy", Window: model.QuotaWindowFiveHour, RemainingFraction: .6},
		{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
	}}}}
	tracks := extractQuotaTracks(snapshot)
	if len(tracks) != 1 || tracks[0].BucketID != "gemini-5h" {
		t.Fatalf("one family must not consume the same logs twice: %+v", tracks)
	}
	if got := findActivePrimaryRecord(map[string]*store.QuotaCapacityWindowRecord{
		"old": {AccountID: "a", Family: "gemini", Window: "5h", BucketID: "old"},
	}, "a", "gemini", "5h", "gemini-5h"); got != nil {
		t.Fatalf("crossed bucket IDs: %+v", got)
	}
	if quotaDelta(.7, .6) != .1 || quotaDelta(.45, .4) != .05 || quotaDelta(1, .8501) >= .15 {
		t.Fatal("incorrect fractional admission at 5%, 10%, 15%")
	}
	rows := []store.OfficialWindowLogRow{
		{ID: "ok", InputTokens: 10, ModelID: "gemini-3-pro"},
		{ID: "wrong-tier", InputTokens: 10, ModelID: "gemini-3-pro", ExtraMetadataJSON: `{"plan_tier":"FREE"}`},
		{ID: "wrong-cycle", InputTokens: 10, ModelID: "gemini-3-pro", ExtraMetadataJSON: `{"quota_5h_reset":1766640000}`},
		{ID: "other-family", InputTokens: 10, ModelID: "claude-sonnet-4-6"},
	}
	if got := filterNewFamilyLogs(rows, tracks[0], "PRO", nil, snapshot, nil); len(got) != 1 || got[0].Row.ID != "ok" {
		t.Fatalf("unexpected logs: %+v", got)
	}
}

func TestQuotaRepricingAndModelShares(t *testing.T) {
	catalog := store.NewPricingCatalogFromJSON([]byte(`{"gemini-a":{"cost":{"input":2,"output":5,"tiers":[{"threshold_tokens":100000,"input":4}]} }}`))
	var rec store.QuotaCapacityWindowRecord
	for i, input := range []int64{50_000, 150_000} {
		accumulateSegmentLogs(&rec, []resolvedSegmentLog{{
			Row:         store.OfficialWindowLogRow{ID: fmt.Sprint(i), InputTokens: input, CacheReadTokens: 10_000},
			CanonicalID: "gemini-a", PricingKeys: []string{"gemini-a"}, UsageComplete: true,
		}}, catalog, nil)
	}
	rec.ModelBuckets["unpriced"] = &store.QuotaModelContextBucket{ModelID: "gemini-b", InputTokens: 20_000}
	m := repriceWindowRecord(rec, catalog, false, nil)
	if math.Abs(m.CostUSD-0.7) > 1e-9 || m.PricedTokens != 200_000 || m.UnpricedTokens != 40_000 || !m.HasLowerBound {
		t.Errorf("only input has a price, expected 0.1 + 0.6 and 200k/240k coverage, got %+v", m)
	}
	window := aggregateLocalWindowSamples([]evaluatedLocalSample{{Metrics: m, CleanDelta: .5, Weight: .5, FullCostUSD: 2 * m.CostUSD, FullTokens: 2 * float64(m.TotalTokens)}}, 1, nil)
	if !window.Samples[0].CostLowerBound || !window.CostLowerBound {
		t.Error("incomplete prices must be marked on the estimate and sample")
	}
	for _, mix := range [][]model.QuotaValueModelShare{window.ModelMix, window.Samples[0].Models} {
		var share float64
		for _, item := range mix {
			share += item.ShareRatio
			if item.ModelID == "gemini-b" && item.EstimatedCostUSD != 0 {
				t.Errorf("unpriced model was assigned money: %+v", item)
			}
		}
		if math.Abs(share-1) > 1e-9 {
			t.Errorf("cost shares sum to %v", share)
		}
	}
}
