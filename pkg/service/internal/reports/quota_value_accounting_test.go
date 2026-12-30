package reports

import (
	"fmt"
	"math"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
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
	if got := findActivePrimaryRecord(map[string]*quotaledger.QuotaCapacityWindowRecord{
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

func TestQuotaWeeklyUnitsUseOnlySimultaneousDrops(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "pair", "pair@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	fiveReset, weekReset := f.nowMS/1000+18000, f.nowMS/1000+86400
	commit := func(five, week float64, request bool) {
		t.Helper()
		if request {
			f.insertOfficialLog(t, fmt.Sprint(f.nowMS), id, email, "gemini-3-pro", f.nowMS+1000, 100, 100_000, 0, 0)
		}
		f.nowMS += 5000
		snap := model.AccountQuotaSnapshot{AccountID: id, PaidTierID: "g1-pro-tier", FetchedAt: f.nowMS,
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: "5h", RemainingFraction: five, ResetTimeEpochSeconds: &fiveReset},
				{ID: "gemini-weekly", Window: "weekly", RemainingFraction: week, ResetTimeEpochSeconds: &weekReset},
			}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want float64) {
		t.Helper()
		if got := f.quotaPro(t).FiveHourUnitsPerWeek; math.Abs(got-want) > 1e-8 {
			t.Fatalf("周额度折算为 %v 份，预期 %v", got, want)
		}
	}
	commit(1, .60, false) // 周中才开始观察，之前用掉的 40% 不参与换算。
	commit(.5, .60, true)
	check(0)
	commit(.5, .525, false) // 周额度晚一次更新，50% / 7.5%。
	check(1 / .15)
	commit(0, .45, true)
	check(1 / .15)
	f.nowMS = (fiveReset + 1) * 1000
	fiveReset += 18000
	commit(1, .45, false)
	commit(.5, .325, true) // 第二个窗口只用了一半，按实际扣减合并。
	check(1.5 / .275)
	commit(.4, .30, false) // 重启或外部扣减在同一 5h/周窗口内仍可按上游快照折算（0.1 / 0.025）。
	check(1.6 / .30)
	f.svc.hasInFlightOverride = func(string, string) bool { return true }
	commit(.2, .25, false) // 在途期间刷新也必须累积同期扣减，不能被跳过。
	f.svc.hasInFlightOverride = nil
	check(1.8 / .35)
	weekReset += 604800
	commit(.1, .10, true) // 周重置后余量更低，也不能跨周相减。
	check(1.8 / .35)
	f.reloadQuotaReport(t)
	check(1.8 / .35)
}

func TestQuotaWeeklyUnitsStandbyGapLiveAndLogFallback(t *testing.T) {
	t.Run("standby_over_5h_gap_rejected", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "standby", "standby@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
		weekReset := f.nowMS/1000 + 86400*3
		commit := func(five, week float64, fiveReset *int64) {
			t.Helper()
			snap := model.AccountQuotaSnapshot{AccountID: id, PaidTierID: "g1-pro-tier", FetchedAt: f.nowMS,
				Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Window: "5h", RemainingFraction: five, ResetTimeEpochSeconds: fiveReset},
					{ID: "gemini-weekly", Window: "weekly", RemainingFraction: week, ResetTimeEpochSeconds: &weekReset},
				}}},
			}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}
		commit(1, .90, nil) // StandbyFull，无 5h 重置时间。
		f.nowMS += 6 * 3600 * 1000
		fiveReset := f.nowMS/1000 + 17000
		commit(.80, .60, &fiveReset) // 间隔超过 5 小时，中间可能已完整消耗过一轮 5h，严禁误配。
		if got := f.quotaPro(t).FiveHourUnitsPerWeek; got != 0 {
			t.Fatalf("跨 5h 空档不应产出折算倍数，得到 %v", got)
		}
	})

	t.Run("legacy_active_live_snapshot_and_small_sealed_sum", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "legacy-live", "legacy-live@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
		now := f.nowMS
		fiveReset, weekReset := now/1000+14400, now/1000+86400*3
		if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
			// 两条旧封存小段合计不到 5%，单看不足门槛；活跃窗口有锚点但因在途未落盘。
			l.SealedWindows = append(l.SealedWindows, quotaledger.QuotaCapacityWindowRecord{
				AccountID: id, Family: "gemini", Window: "5h", BucketID: "gemini-5h",
				CapturedPlanTier: model.PlanTierPro, LastCleanTS: now - 7200_000,
				PairedUsage: quotaledger.QuotaPairedUsage{FiveHourDelta: 0.02, WeeklyDelta: 0.005, PreciseWeekly: true},
			})
			key := quotaTrackKey(id, "gemini", "5h", "gemini-5h")
			l.ActiveWindows[key] = &quotaledger.QuotaCapacityWindowRecord{
				TrackKey: key, AccountID: id, Family: "gemini", Window: "5h", BucketID: "gemini-5h",
				CapturedPlanTier: model.PlanTierPro, ResetEpochSec: fiveReset,
				LastCleanTS: now - 600_000, LastObservedTS: now, LastCleanFraction: 0.90, LatestFraction: 0.10,
				PairedUsage: quotaledger.QuotaPairedUsage{
					FiveHourRemaining: 0.90, WeeklyRemaining: 0.50,
					WeeklyResetSec: weekReset, WeeklyBucketID: "gemini-weekly",
				},
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
		snap := model.AccountQuotaSnapshot{AccountID: id, PaidTierID: "g1-pro-tier", FetchedAt: now,
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: "5h", RemainingFraction: 0.10, ResetTimeEpochSeconds: &fiveReset},
				{ID: "gemini-weekly", Window: "weekly", RemainingFraction: 0.30, ResetTimeEpochSeconds: &weekReset},
			}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		if got := f.quotaPro(t).FiveHourUnitsPerWeek; math.Abs(got-4) > 1e-6 {
			t.Fatalf("应补齐活跃窗口未结算同期扣减并得到 4，实际 %v", got)
		}
	})

	t.Run("log_fallback_when_accounts_reset", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "log-only", "log-only@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
		nowSec := f.nowMS / 1000
		h1, w1 := nowSec-1000, nowSec+86400*4
		// 账号当前已满额待机，台账为空，但调用日志里保留了上一轮 5h 周期的同期双快照。
		snap := model.AccountQuotaSnapshot{AccountID: id, PaidTierID: "g1-pro-tier", FetchedAt: f.nowMS,
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: "5h", RemainingFraction: 1},
				{ID: "gemini-weekly", Window: "weekly", RemainingFraction: 0.60, ResetTimeEpochSeconds: &w1},
			}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		points := []struct {
			at   int64
			h, w float64
		}{
			{h1 - 7200, 1.0, 0.80},
			{h1 - 3600, 0.60, 0.70},
			{h1 - 600, 0.20, 0.60},
		}
		for i, pt := range points {
			name := fmt.Sprintf("log-pair-%d", i)
			f.insertOfficialLog(t, name, id, email, "gemini-3-pro", pt.at*1000, 300, 100_000, 0, 0)
			meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_remaining":%.4f,"quota_5h_reset":%d,"quota_weekly_remaining":%.4f,"quota_weekly_reset":%d}`,
				pt.at, pt.h, h1, pt.w, w1)
			if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id=?`, meta, name); err != nil {
				t.Fatal(err)
			}
		}
		if got := f.quotaPro(t).FiveHourUnitsPerWeek; math.Abs(got-4) > 1e-6 {
			t.Fatalf("日志兜底应恢复 4 倍折算，得到 %v", got)
		}
		f.nowMS += 91 * 86400 * 1000
		if got := f.quotaPro(t).FiveHourUnitsPerWeek; got != 0 {
			t.Fatalf("超过 90 天的历史日志不应参与折算，得到 %v", got)
		}
	})
}

func TestQuotaWeeklyUnitsBackfillStartsWithFiveHourSnapshot(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "pair-history", "history@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	now := f.nowMS / 1000
	h, w := now+17900, now+86400
	snap := model.AccountQuotaSnapshot{AccountID: id, PaidTierID: "g1-pro-tier", FetchedAt: f.nowMS,
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Window: "5h", RemainingFraction: .40, ResetTimeEpochSeconds: &h},
			{ID: "gemini-weekly", Window: "weekly", RemainingFraction: .30, ResetTimeEpochSeconds: &w},
		}}},
	}
	if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
		t.Fatal(err)
	}
	for i, offset := range []int64{600, 60} {
		name := fmt.Sprintf("request-%d", i)
		f.insertOfficialLog(t, name, id, email, "gemini-3-pro", (now-offset+10)*1000, 500, 100_000, 0, 0)
		meta := fmt.Sprintf(`{"quota_snapshot_at":%d,"quota_weekly_remaining":%f,"quota_weekly_reset":%d,"quota_5h_remaining":0.90,"quota_5h_reset":%d}`, now-offset, []float64{.8, .425}[i], w, h)
		if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id=?`, meta, name); err != nil {
			t.Fatal(err)
		}
	}
	pro := f.quotaPro(t)
	if got := pro.FiveHourUnitsPerWeek; got != 4 || pro.Weekly.Local.EstimatedCostUSD/pro.FiveHour.Local.EstimatedCostUSD == got {
		t.Fatalf("应使用 50%% / 12.5%%，不能按整周 50%% 或金额换算，得到 %v", got)
	}
	if err := f.actStore.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	f.reloadQuotaReport(t)
	if got := f.quotaPro(t).FiveHourUnitsPerWeek; got != 4 {
		t.Fatalf("重启后丢失配对数据，得到 %v", got)
	}
}

func TestQuotaWeeklyUnitsRequireMatchingLegacyIntervals(t *testing.T) {
	const end = int64(1760000000000)
	record := func(window string, delta float64) quotaledger.QuotaCapacityWindowRecord {
		return quotaledger.QuotaCapacityWindowRecord{
			AccountID: "same", Family: "gemini", CapturedPlanTier: model.PlanTierPro, Window: window,
			LastCleanTS: end, LastCleanFraction: 1 - delta,
			LocalBackfill: &quotaledger.QuotaLocalBackfill{
				StartMS: end - 60000, ObservedAtMS: end, StartFraction: 1, DeltaFraction: delta, ReqCount: 1,
				ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{"m": {InputTokens: 1000}},
			},
		}
	}
	h := record("5h", .4)
	check := func(w quotaledger.QuotaCapacityWindowRecord, want float64) {
		t.Helper()
		families := []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{{TierKey: "PRO", FiveHourSupported: true}}}}
		ledger := quotaledger.QuotaCapacityLedgerFile{SealedWindows: []quotaledger.QuotaCapacityWindowRecord{h, w}}
		applyWeeklyQuotaRatios(families, ledger, nil, nil, end)
		if got := families[0].Tiers[0].FiveHourUnitsPerWeek; got != want {
			t.Fatalf("旧台账换算为 %v 份，预期 %v", got, want)
		}
	}
	w := record("weekly", .1)
	check(w, 4)
	w.AccountID = "other"
	check(w, 0)
	w = record("weekly", .1)
	w.Family = "claude"
	check(w, 0)
	w = record("weekly", .1)
	w.LocalBackfill.StartMS -= 1000
	check(w, 0)
}

func TestQuotaRepricingAndModelShares(t *testing.T) {
	catalog := store.NewPricingCatalogFromJSON([]byte(`{"gemini-a":{"cost":{"input":2,"output":5,"tiers":[{"threshold_tokens":100000,"input":4}]} }}`))
	var rec quotaledger.QuotaCapacityWindowRecord
	for i, input := range []int64{50_000, 150_000} {
		accumulateSegmentLogs(&rec, []resolvedSegmentLog{{
			Row:         store.OfficialWindowLogRow{ID: fmt.Sprint(i), InputTokens: input, CacheReadTokens: 10_000},
			CanonicalID: "gemini-a", PricingKeys: []string{"gemini-a"}, UsageComplete: true,
		}}, catalog, nil)
	}
	rec.ModelBuckets["unpriced"] = &quotaledger.QuotaModelContextBucket{ModelID: "gemini-b", InputTokens: 20_000}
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

func TestQuotaWeeklyUnitsNetSpanCancelsReboundsAndDedupesSharedPool(t *testing.T) {
	t.Run("mid_window_weekly_refund_cancels_out_instead_of_double_counting", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "rebound", "rebound@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
		fiveReset, weekReset := f.nowMS/1000+18000, f.nowMS/1000+86400*4
		commit := func(five, week float64) {
			t.Helper()
			f.nowMS += 5000
			snap := model.AccountQuotaSnapshot{AccountID: id, PaidTierID: "g1-pro-tier", FetchedAt: f.nowMS,
				Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Window: "5h", RemainingFraction: five, ResetTimeEpochSeconds: &fiveReset},
					{ID: "gemini-weekly", Window: "weekly", RemainingFraction: week, ResetTimeEpochSeconds: &weekReset},
				}}},
			}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}

		commit(1.00, 0.800)
		// 5h 未动但周桶先落账上个周期尾款：重锚起点到 (1.00, 0.790)，不能算到本周期头上。
		commit(1.00, 0.790)
		// 并发期间上游多预扣周额度 0.0075（应耗 0.075，实际扣成 0.0825）。
		commit(0.70, 0.7075)
		// 请求结算退还预扣：周额度微升 0.0055，同时 5h 继续下降 0.02。
		commit(0.68, 0.7130)
		// 后续恢复平稳结算：净耗 5h=0.40、wk=0.10（精确 4.0 倍）。
		commit(0.60, 0.690)

		key := quotaTrackKey(id, "gemini", model.QuotaWindowFiveHour, "gemini-5h")
		rec := f.svc.Ledger.Snapshot().ActiveWindows[key]
		if math.Abs(rec.PairedUsage.FiveHourDelta-0.40) > 1e-9 || math.Abs(rec.PairedUsage.WeeklyDelta-0.10) > 1e-9 {
			t.Fatalf("expected net span (0.40, 0.10), got (%v, %v)", rec.PairedUsage.FiveHourDelta, rec.PairedUsage.WeeklyDelta)
		}
		if got := f.quotaPro(t).FiveHourUnitsPerWeek; math.Abs(got-4.0) > 1e-6 {
			t.Fatalf("expected exact 4.0 after rebound cancellation, got %v", got)
		}
	})

	t.Run("shared_pool_dedup_and_weighted_median_resist_inflight_tail", func(t *testing.T) {
		const now = int64(1798637000000)
		r1, r2, r3, r4 := now/1000-72000, now/1000-54000, now/1000-36000, now/1000-18000
		wReset := now/1000 + 86400*4
		mkRec := func(acc string, reset, wr int64, h, w float64, shared bool) quotaledger.QuotaCapacityWindowRecord {
			var reasons []string
			if shared {
				reasons = []string{dirtyReasonSharedQuotaPool}
			}
			return quotaledger.QuotaCapacityWindowRecord{
				AccountID: acc, Family: "gemini", Window: "5h", BucketID: "gemini-5h",
				CapturedPlanTier: model.PlanTierPro, ResetEpochSec: reset, LastCleanTS: now - 3600_000,
				DirtyReasons: reasons,
				PairedUsage: quotaledger.QuotaPairedUsage{
					FiveHourDelta: h, WeeklyDelta: w, WeeklyResetSec: wr, PreciseWeekly: true,
				},
			}
		}
		// 同一共享池在 r4 周期被两个账号各记了一条带偏低预扣尾差的记录（3.5 倍）；去重后仅占 1 条，
		// 与其余 3 条平稳 4.0 倍周期合并后，加权中位数应保持精确 4.0。
		ledger := quotaledger.QuotaCapacityLedgerFile{
			SealedWindows: []quotaledger.QuotaCapacityWindowRecord{
				mkRec("solo-1", r1, wReset, 0.80, 0.20, false),
				mkRec("solo-2", r2, wReset, 0.60, 0.15, false),
				mkRec("solo-3", r3, wReset, 0.50, 0.125, false),
				mkRec("shared-a", r4, wReset, 0.70, 0.20, true),
				mkRec("shared-b", r4+1, wReset+1, 0.65, 0.185, true),
			},
		}
		families := []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{{TierKey: "PRO", FiveHourSupported: true}}}}
		applyWeeklyQuotaRatios(families, ledger, nil, nil, now)
		if got := families[0].Tiers[0].FiveHourUnitsPerWeek; math.Abs(got-4.0) > 1e-6 {
			t.Fatalf("expected 4.0 after shared-pool dedup & weighted median, got %v", got)
		}
	})
}
