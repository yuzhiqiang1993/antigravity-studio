package reports

import (
	"fmt"
	"math"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

// 同一个账号在周中开始采样。两次调用均在当前 5h 和周周期内，台账只记录了第二次。
func TestQuotaPartialWeekReplaysSameCycleOnce(t *testing.T) {
	for _, tc := range []struct {
		legacy, mixed bool
		partial       float64
	}{{false, false, .015}, {true, false, .015}, {false, false, .025}, {true, false, .025}, {true, true, .015}, {true, true, .025}} {
		legacy, partial := tc.legacy, tc.partial
		t.Run(fmt.Sprintf("legacy=%t/mixed=%t/delta=%.3f", legacy, tc.mixed, partial), func(t *testing.T) {
			f := newQuotaValueFixture(t)
			const id, email = "weekly", "weekly@example.org"
			saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
			end := f.nowMS
			f.svc.processStartedAtMS = end - 2*3600_000 // 早于第一笔调用及其起始快照。
			h, w := end/1000+3*3600, end/1000+36*3600
			const remaining = 0.77578765
			snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: end, PaidTierID: "g1-pro-tier",
				Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Window: "5h", RemainingFraction: .5973292, ResetTimeEpochSeconds: &h},
					{ID: "gemini-weekly", Window: "weekly", RemainingFraction: remaining, ResetTimeEpochSeconds: &w},
				}}},
			}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			add := func(name string, offset, input, reset int64, start float64) {
				f.insertOfficialLog(t, name, id, email, "gemini-3-pro", end-offset, 500, input, 0, 0)
				if !legacy || reset != w || (tc.mixed && name == "recent") {
					meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_weekly_reset":%d,"quota_weekly_remaining":%.8f}`, (end-offset)/1000-5, reset, start)
					if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id=?`, meta, name); err != nil {
						t.Fatal(err)
					}
				}
			}
			add("recent", 60_000, 875_000, w, remaining+partial) // 3.50 USD
			add("different-reset", 5*3600_000, 1_000_000, w-604800, .99)
			add("before-week", weeklyWindowMS, 1_000_000, w, 1)
			add("after-snapshot", -60_000, 1_000_000, w, remaining)
			key := quotaTrackKey(id, "gemini", "weekly", "gemini-weekly")
			if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
				l.ActiveWindows[key] = &quotaledger.QuotaCapacityWindowRecord{TrackKey: key, AccountID: id, Family: "gemini", Window: "weekly", BucketID: "gemini-weekly",
					CapturedPlanTier: "PRO", BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", ResetEpochSec: w, LatestFraction: remaining,
					LastObservedTS: end, LastCleanTS: end, LastCleanFraction: remaining, CleanDeltaFraction: partial, IsHighPrecisionFraction: true,
					ReqCount: 1, CountedLogIDs: map[string]bool{"recent": true},
					ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{"recent": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 875_000, ContextBucket: store.PricingContextBucketOver200k}},
				}
				return true
			}); err != nil {
				t.Fatal(err)
			}
			read := func() *model.QuotaTierValueEstimate {
				rep, err := f.svc.BuildReport(t.Context(), false)
				if err != nil {
					t.Fatal(err)
				}
				return findTierReport(t, rep, "gemini", "PRO")
			}
			// 同一条日志不能借用整周已耗比例把 1.5% 变为 22.42%。
			before := read()
			live := before.Accounts[0].CurrentWeekly
			if partial < .02 {
				if live.Pending == nil || live.Pending.Reason != "matched_usage" || live.Pending.Percent != 1.5 || live.Pending.RequiredPercent != 2 || len(before.Weekly.Local.Samples) != 0 {
					t.Fatalf("wrong progress before replay: %+v", live)
				}
			} else if len(before.Weekly.Local.Samples) != 1 || math.Abs(before.Weekly.Local.EstimatedCostUSD-3.5/partial) > 1e-5 {
				t.Fatalf("precise partial week should qualify: %+v", before.Weekly.Local)
			}
			add("earlier", 3600_000, 1_875_000, w, remaining+.08) // 7.50 USD
			delta, cost, count, tokens := .08, 11.0, 2, int64(2_750_000)
			if legacy && partial >= .02 {
				// 已有可用的精细样本时，不能退回猜测起点的旧日志。
				delta, cost, count, tokens = partial, 3.5, 1, 875_000
			} else if legacy {
				delta = 1 - remaining
			}
			for range 2 {
				pro := read()
				week := pro.Weekly.Local
				if len(week.Samples) != 1 || math.Abs(week.EstimatedCostUSD-cost/delta) > 1e-5 || week.Confidence != "low" {
					t.Fatalf("want one estimate from %.2f USD at %.4f, got %+v", cost, delta, week)
				}
				sp := week.Samples[0]
				if sp.RequestCount != count || sp.ObservedTokens != tokens || math.Abs(sp.ConsumedPercent-100*delta) > 1e-5 || sp.ObservedCostUSD != cost || pro.Accounts[0].CurrentWeekly.ObservedCostUSD != cost {
					t.Fatalf("inconsistent evidence: %+v", sp)
				}
				if len(pro.FiveHour.Local.Samples) != 1 || math.Abs(pro.FiveHour.Local.Samples[0].ConsumedPercent-40.26708) > 1e-5 {
					t.Fatalf("5h window changed: %+v", pro.FiveHour.Local)
				}
			}
			if !legacy {
				if err := f.actStore.ClearLogs(); err != nil {
					t.Fatal(err)
				}
				f.reloadQuotaReport(t)
				if win := read().Weekly.Local; len(win.Samples) != 1 || win.Samples[0].ObservedTokens != 2_750_000 || win.Samples[0].RequestCount != 2 || math.Abs(win.EstimatedCostUSD-137.5) > 1e-6 {
					t.Fatalf("reloaded partial week lost or duplicated calls: %+v", win)
				}
			}
			if !legacy && partial >= .02 {
				// 扩大区间不能使原先达标的账号从多账号统计中消失。
				other := *f.svc.Ledger.Snapshot().ActiveWindows[key]
				other.AccountID, other.CleanDeltaFraction = "second", .08
				other.TrackKey = quotaTrackKey(other.AccountID, other.Family, other.Window, other.BucketID)
				saveTestAccount(t, f.accStore, other.AccountID, "second@example.org", model.TierPro, "")
				if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
					l.ActiveWindows[other.TrackKey] = &other
					return true
				}); err != nil {
					t.Fatal(err)
				}
				if samples := read().Weekly.Local.Samples; len(samples) != 2 {
					t.Fatalf("lost eligible account after extending its observation: %+v", samples)
				}
			}
			l := f.svc.Ledger.Snapshot()
			if l.ActiveWindows[key].ReqCount != 1 || len(l.PendingCommunitySamples) != 0 || len(l.SealedWindows) != 0 {
				t.Fatal("report must not advance live counters, seal or upload provisional samples")
			}
			if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
				l.ActiveWindows[key].DirtyDeltaFraction = .06
				l.ActiveWindows[key].DirtyReasons = []string{dirtyReasonExternalConsumption}
				return true
			}); err != nil {
				t.Fatal(err)
			}
			for _, acc := range read().Accounts {
				if acc.AccountID == id && (acc.CurrentWeekly.ObservedCostUSD != 3.5 || acc.CurrentWeekly.CleanConsumedPercent != partial*100) {
					t.Fatalf("replay included excluded usage: %+v", acc.CurrentWeekly)
				}
			}
		})
	}
}

func TestQuotaLiveProgressThresholds(t *testing.T) {
	for _, tc := range []struct {
		name, window       string
		fraction, coverage float64
		precise, legacy    bool
		reason             string
		required           float64
	}{
		{"precise below", "weekly", .0199, 1, true, false, "matched_usage", 2},
		{"precise exact", "weekly", quotaDelta(.821, .801), .8, true, false, "", 0},
		{"integer only", "weekly", .03, 1, false, false, "matched_usage", 5},
		{"integer exact", "weekly", .05, 1, false, false, "", 0},
		{"no baseline", "weekly", .025, 1, true, true, "window_usage", 5},
		{"five hour", "5h", .025, 1, true, false, "matched_usage", 5},
		{"pricing below", "weekly", .025, .79999, true, false, "pricing_coverage", 80},
		{"same snapshot", "weekly", 0, 1, true, false, "quota_change", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &quotaledger.QuotaCapacityWindowRecord{Window: tc.window, ReqCount: 1, HasPreciseCleanSegment: tc.precise, CleanDeltaFraction: tc.fraction}
			metrics := repricedWindowMetrics{TotalTokens: 100_000, CostUSD: 1, CoverageRatio: tc.coverage}
			pending := liveEstimatePending(rec, metrics, tc.legacy)
			if tc.reason == "" {
				if pending != nil {
					t.Fatalf("unexpected pending: %+v", pending)
				}
				return
			}
			progress := tc.fraction
			if tc.reason == "pricing_coverage" {
				progress = tc.coverage
			}
			if pending == nil || pending.Reason != tc.reason || pending.RequiredPercent != tc.required || pending.Percent != progress*100 {
				t.Fatalf("wrong pending: %+v", pending)
			}
		})
	}
}

func TestQuotaInFlightPrecisionDoesNotChangeSettledWeek(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "flight", "flight@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	reset := f.nowMS/1000 + 36*3600
	commit := func(remaining float64) *model.QuotaTierValueEstimate {
		f.nowMS += 10_000
		snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
				ID: "gemini-weekly", Window: "weekly", RemainingFraction: remaining, ResetTimeEpochSeconds: &reset,
			}}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		rep, err := f.svc.BuildReport(t.Context(), false)
		if err != nil {
			t.Fatal(err)
		}
		return findTierReport(t, rep, "gemini", "PRO")
	}
	commit(.85)
	f.insertOfficialLog(t, "integer", id, email, "gemini-3-pro", f.nowMS+1000, 500, 100_000, 0, 0)
	commit(.82)
	f.inFlight[id] = true
	if win := commit(.815).Weekly.Local; len(win.Samples) != 0 {
		t.Fatalf("unsettled snapshot changed integer admission: %+v", win)
	}
	f.inFlight[id] = false
	// 外部消耗带来的精细余量也不能改变前面那段整数消耗的入样资格。
	if win := commit(.815).Weekly.Local; len(win.Samples) != 0 {
		t.Fatalf("unmatched drop changed integer admission: %+v", win)
	}
	f.insertOfficialLog(t, "precise", id, email, "gemini-3-pro", f.nowMS+1000, 500, 100_000, 0, 0)
	if win := commit(.805).Weekly.Local; len(win.Samples) != 1 || win.Samples[0].RequestCount != 2 || math.Abs(win.EstimatedCostUSD-.4/.04) > 1e-5 {
		t.Fatalf("settled precise sample not counted once: %+v", win)
	}
	if win := commit(.80).Weekly.Local; len(win.Samples) != 1 || math.Abs(win.EstimatedCostUSD-.4/.04) > 1e-5 {
		t.Fatalf("unmatched drop invalidated a settled precise sample: %+v", win)
	}
	if win := commit(.90).Weekly.Local; len(win.Samples) != 0 {
		t.Fatalf("same reset rebound included previous calls: %+v", win)
	}
}

func TestQuotaReplaySnapshotBounds(t *testing.T) {
	log := func(ts int64, remaining float64) resolvedSegmentLog {
		return resolvedSegmentLog{SnapshotMS: ts, Remaining: &remaining, Row: store.OfficialWindowLogRow{Timestamp: ts + 100}}
	}
	if _, delta, baseline := coldObservation([]resolvedSegmentLog{log(5000, .88)}, 0, 5999, .8, "weekly"); delta != 0 || baseline != 0 {
		t.Fatal("a snapshot in the last second cannot be a baseline")
	}
	logs := []resolvedSegmentLog{log(3000, .855), log(1000, .95), log(2000, .20)}
	matched, delta, baseline := coldObservation(logs, 0, 5000, .835, "weekly")
	if baseline != 3000 || delta != .02 || len(matched) != 1 || matched[0].SnapshotMS != 3000 {
		t.Fatalf("replay crossed a quota rebound: %+v at %v", matched, delta)
	}
	standby := log(1000, 1)
	standby.Row.Timestamp = 3200
	if _, delta, _ := coldObservation([]resolvedSegmentLog{standby}, 3000, 5000, .6, "5h"); delta != .4 {
		t.Fatal("a full standby snapshot before the window must not hide valid 5h usage")
	}
	old := resolvedSegmentLog{Row: store.OfficialWindowLogRow{Timestamp: 100}}
	if _, delta, baseline := coldObservation([]resolvedSegmentLog{old, log(2000, .85)}, 0, 5000, .80, "weekly"); delta != .05 || baseline != 2000 {
		t.Fatal("legacy prefix should never dilute a usable paired observation")
	}
	if _, delta, baseline := coldObservation([]resolvedSegmentLog{old, log(1000, .4), log(2000, .815)}, 0, 5000, .8, "weekly"); delta != .015 || baseline != 2000 {
		t.Fatal("legacy prefix must not cross a rebound")
	}
	prevCycle := log(1000, .04)
	prevCycle.Row.Timestamp = 3200
	if _, delta, baseline := coldObservation([]resolvedSegmentLog{prevCycle}, 3000, 5000, .6, "5h"); delta != .4 || baseline != 0 {
		t.Fatalf("stale pre-window snapshot must not block legacy estimate: delta=%v baseline=%v", delta, baseline)
	}
	lastOnly := log(5000, .80)
	if _, delta, baseline := coldObservation([]resolvedSegmentLog{old, lastOnly}, 0, 5999, .80, "weekly"); delta != .2 || baseline != 0 {
		t.Fatalf("legacy logs with only final snapshot should fall back to window estimate: delta=%v baseline=%v", delta, baseline)
	}
}

func TestQuotaRestartGapAllowsTemporaryLogReplayWithoutPersisting(t *testing.T) {
	for _, fromFull := range []bool{false, true} {
		t.Run(fmt.Sprintf("from_full=%t", fromFull), func(t *testing.T) {
			f := newQuotaValueFixture(t)
			const id, email = "restart", "restart@example.org"
			saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
			base := f.nowMS
			h, w := base/1000+4*3600, base/1000+48*3600
			commit := func(ts int64, rem5h, remW float64) {
				t.Helper()
				f.nowMS = ts
				snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: ts, PaidTierID: "g1-pro-tier",
					Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
						{ID: "gemini-5h", Window: "5h", RemainingFraction: rem5h, ResetTimeEpochSeconds: &h},
						{ID: "gemini-weekly", Window: "weekly", RemainingFraction: remW, ResetTimeEpochSeconds: &w},
					}}},
				}
				if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
					t.Fatal(err)
				}
				if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
					t.Fatal(err)
				}
			}
			init5h, initW := 0.90, 0.90
			if fromFull {
				init5h, initW = 1.0, 1.0
			}
			commit(base, init5h, initW)

			// 本周期内发生本机调用，带同周期起始快照；期间应用重启，导致下一次刷新记为 process_restart_gap。
			f.insertOfficialLog(t, "call-1", id, email, "gemini-3-pro", base+60_000, 500, 100_000, 0, 0)
			meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_reset":%d,"quota_5h_remaining":%.4f,"quota_weekly_reset":%d,"quota_weekly_remaining":%.4f}`,
				base/1000+30, h, init5h, w, initW)
			if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='call-1'`, meta); err != nil {
				t.Fatal(err)
			}

			f.nowMS = base + 120_000
			f.reloadQuotaReport(t) // 重启进程，processStartedAtMS = base + 120_000 > LastCleanTS(base)
			commit(base+180_000, init5h-0.20, initW-0.05)

			const loggedCostUSD = 0.20 // 测试定价为每百万输入 token 2 美元，本次输入 10 万。
			pro := f.quotaPro(t)
			if len(pro.FiveHour.Local.Samples) != 1 || math.Abs(pro.FiveHour.Local.EstimatedCostUSD-loggedCostUSD/0.20) > 1e-6 {
				t.Fatalf("5h should replay after restart gap: %+v", pro.FiveHour.Local)
			}
			if len(pro.Weekly.Local.Samples) != 1 || math.Abs(pro.Weekly.Local.EstimatedCostUSD-loggedCostUSD/0.05) > 1e-6 {
				t.Fatalf("weekly should replay after restart gap: %+v", pro.Weekly.Local)
			}
			if f.svc.Ledger.PendingCommunityCount() != 0 {
				t.Fatal("restart replay must not enqueue community sample")
			}

			// 跨重启的回查结果仅作临时展示，清空日志后不得误留作持久化样本。
			if err := f.actStore.ClearLogs(); err != nil {
				t.Fatal(err)
			}
			f.nowMS += 5_000
			f.reloadQuotaReport(t)
			proAfterClear := f.quotaPro(t)
			if len(proAfterClear.FiveHour.Local.Samples) != 0 || len(proAfterClear.Weekly.Local.Samples) != 0 {
				t.Fatalf("restart-gap replay should not persist after clear logs: 5h=%+v weekly=%+v", proAfterClear.FiveHour.Local, proAfterClear.Weekly.Local)
			}
		})
	}
}

func TestQuotaRescuesPriorCleanBackfillBeforeDirtySegment(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "rescue", "rescue@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	base := f.nowMS
	w := base/1000 + 48*3600
	key := quotaTrackKey(id, "gemini", "weekly", "gemini-weekly")
	// 模拟老版本已建窗但尚未写入 LocalBackfill 的干净台账。
	if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[key] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey: key, AccountID: id, Family: "gemini", Window: "weekly", BucketID: "gemini-weekly",
			ResetEpochSec: w, WindowStartTS: w*1000 - weeklyWindowMS,
			LastObservedTS: base, LastCleanTS: base, LastCleanFraction: 0.70, LatestFraction: 0.70,
			BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: "PRO",
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	f.insertOfficialLog(t, "prior-clean", id, email, "gemini-3-pro", base-30_000, 500, 100_000, 0, 0)
	meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_weekly_reset":%d,"quota_weekly_remaining":0.80}`, base/1000-60, w)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='prior-clean'`, meta); err != nil {
		t.Fatal(err)
	}

	// 重启后发生无匹配日志的外部微扣，写入脏段前应先抢救 0.80 -> 0.70 这段干净历史。
	f.nowMS = base + 60_000
	f.reloadQuotaReport(t)
	snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: base + 120_000, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-weekly", Window: "weekly", RemainingFraction: 0.68, ResetTimeEpochSeconds: &w,
		}}}},
	}
	if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := f.actStore.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	f.nowMS += 5_000
	f.reloadQuotaReport(t)
	win := f.quotaPro(t).Weekly.Local
	if len(win.Samples) != 1 || math.Abs(win.EstimatedCostUSD-0.2/0.10) > 1e-6 || math.Abs(win.Samples[0].ConsumedPercent-10.0) > 1e-5 {
		t.Fatalf("expected rescued 10%% clean backfill excluding 2%% dirty drop, got %+v", win)
	}
}

func TestQuotaInFlightFromFullShowsTemporaryReplayWithoutPersisting(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "active-flight", "active-flight@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	base := f.nowMS
	h := base/1000 + 4*3600
	commit := func(ts int64, rem float64, inFlight bool) {
		t.Helper()
		f.nowMS = ts
		f.inFlight[id] = inFlight
		snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: ts, PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
				ID: "gemini-5h", Window: "5h", RemainingFraction: rem, ResetTimeEpochSeconds: &h,
			}}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	commit(base, 1.0, false) // 满额建窗 (HasCleanOrigin = true)
	f.insertOfficialLog(t, "flight-1", id, email, "gemini-3-pro", base+20_000, 500, 100_000, 0, 0)
	meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_reset":%d,"quota_5h_remaining":1.0}`, base/1000+5, h)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='flight-1'`, meta); err != nil {
		t.Fatal(err)
	}
	// 持续在途，LastCleanFraction 停在 1.0，但当前快照已降至 0.60。
	commit(base+60_000, 0.60, true)

	win := f.quotaPro(t).FiveHour.Local
	if len(win.Samples) != 1 || math.Abs(win.EstimatedCostUSD-0.2/0.4) > 1e-6 {
		t.Fatalf("expected temporary replay while in-flight from full origin, got %+v", win)
	}
	if err := f.actStore.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	f.inFlight[id] = false
	f.nowMS += 5_000
	f.reloadQuotaReport(t)
	if len(f.quotaPro(t).FiveHour.Local.Samples) != 0 {
		t.Fatal("unsettled in-flight replay must not persist")
	}
}

func TestQuotaConcurrentOverlappingLogsReplayWithoutPersistingOverlap(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "overlap", "overlap@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	end := f.nowMS
	f.svc.processStartedAtMS = end - 3600_000
	w := end/1000 + 48*3600
	snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: end, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-weekly", Window: "weekly", RemainingFraction: 0.70, ResetTimeEpochSeconds: &w,
		}}}},
	}
	if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
		t.Fatal(err)
	}
	// earlier 在 T-120s 完成；long-overlap 在 T-70s 启动但耗时 40s（完成于 T-30s），交错跨越已计数的 fast（完成于 T-50s）。
	f.insertOfficialLog(t, "earlier", id, email, "gemini-3-pro", end-120_000, 500, 100_000, 0, 0)
	f.insertOfficialLog(t, "long-overlap", id, email, "gemini-3-pro", end-70_000, 40_000, 100_000, 0, 0)
	f.insertOfficialLog(t, "fast", id, email, "gemini-3-pro", end-51_000, 1_000, 100_000, 0, 0)
	meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_weekly_reset":%d,"quota_weekly_remaining":0.80}`, end/1000-130, w)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=?`, meta); err != nil {
		t.Fatal(err)
	}
	key := quotaTrackKey(id, "gemini", "weekly", "gemini-weekly")
	if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[key] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey: key, AccountID: id, Family: "gemini", Window: "weekly", BucketID: "gemini-weekly",
			ResetEpochSec: w, WindowStartTS: w*1000 - weeklyWindowMS,
			LastObservedTS: end, LastCleanTS: end, LastCleanFraction: 0.70, LatestFraction: 0.70,
			CleanDeltaFraction: 0.015, HasPreciseCleanSegment: true,
			BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: "PRO",
			ReqCount: 1, CountedLogIDs: map[string]bool{"fast": true},
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{"fast": {
				ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 100_000, ContextBucket: store.PricingContextBucketStd,
			}},
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	win := f.quotaPro(t).Weekly.Local
	if len(win.Samples) != 1 || win.Samples[0].RequestCount != 3 || math.Abs(win.EstimatedCostUSD-0.6/0.10) > 1e-6 {
		t.Fatalf("overlapping concurrent calls should still replay for display: %+v", win)
	}
	if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; rec.LocalBackfill != nil {
		t.Fatalf("overlapping concurrent calls must not persist split backfill: %+v", rec.LocalBackfill)
	}
}

func TestQuotaSavedBackfillAndPairedColdSurviveOtherAccountActive(t *testing.T) {
	f := newQuotaValueFixture(t)
	end := f.nowMS
	f.svc.processStartedAtMS = end - 2*3600_000
	h := end/1000 + 3*3600

	// 账号 A：已持久化 LocalBackfill（仅依赖起止快照配对，实时尾段 ReqCount=0）。
	// 账号 B：已封存的历史 LocalBackfill（实时尾段 ReqCount=0）。
	// 账号 C：刚产生 1 条实时 active 样本。
	// 账号 D：无起始快照的 legacy 兜底样本（应被精确样本让位）。
	for _, acc := range []struct{ id, email string }{
		{"acc-a", "a@example.org"}, {"acc-b", "b@example.org"},
		{"acc-c", "c@example.org"}, {"acc-d", "d@example.org"},
	} {
		saveTestAccount(t, f.accStore, acc.id, acc.email, model.TierPro, "")
	}
	saveSnap := func(id string, rem float64) {
		t.Helper()
		snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: end, PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
				ID: "gemini-5h", Window: "5h", RemainingFraction: rem, ResetTimeEpochSeconds: &h,
			}}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
	}
	saveSnap("acc-a", 0.50)
	saveSnap("acc-c", 0.60)
	saveSnap("acc-d", 0.70)

	// 账号 A 带精确起止快照（0.90 -> 0.50，消耗 40%，$0.80 -> 满额 $2.00）。
	f.insertOfficialLog(t, "a-1", "acc-a", "a@example.org", "gemini-3-pro", end-60_000, 500, 400_000, 0, 0)
	metaA := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_reset":%d,"quota_5h_remaining":0.90}`, end/1000-120, h)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='a-1'`, metaA); err != nil {
		t.Fatal(err)
	}
	// 账号 D 仅旧日志（无 quota_5h_remaining，属 legacy 猜测样本）。
	f.insertOfficialLog(t, "d-1", "acc-d", "d@example.org", "gemini-3-pro", end-60_000, 500, 100_000, 0, 0)

	keyC := quotaTrackKey("acc-c", "gemini", "5h", "gemini-5h")
	if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[keyC] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey: keyC, AccountID: "acc-c", Family: "gemini", Window: "5h", BucketID: "gemini-5h",
			ResetEpochSec: h, LastObservedTS: end, LastCleanTS: end, LastCleanFraction: 0.60, LatestFraction: 0.60,
			CleanDeltaFraction: 0.20, BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: "PRO",
			ReqCount: 1, ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"c": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 200_000, ContextBucket: store.PricingContextBucketStd},
			},
		}
		l.SealedWindows = append(l.SealedWindows, quotaledger.QuotaCapacityWindowRecord{
			TrackKey: quotaTrackKey("acc-b", "gemini", "5h", "gemini-5h"), AccountID: "acc-b", Family: "gemini", Window: "5h", BucketID: "gemini-5h",
			ResetEpochSec: h - 18000, WindowStartTS: (h-18000)*1000 - fiveHourWindowMS,
			LastObservedTS: end - 3600_000, LastCleanTS: end - 3600_000, LastCleanFraction: 0.50, LatestFraction: 0.50,
			BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: "PRO", SealedAtMS: end - 3600_000,
			LocalBackfill: &quotaledger.QuotaLocalBackfill{
				StartMS: end - 4000_000, ObservedAtMS: end - 3600_000, StartFraction: 0.90, DeltaFraction: 0.40, ReqCount: 1,
				ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
					"b": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 400_000, ContextBucket: store.PricingContextBucketStd},
				},
			},
		})
		return true
	}); err != nil {
		t.Fatal(err)
	}

	win := f.quotaPro(t).FiveHour.Local
	if win.SampleWindowCount != 3 || len(win.Samples) != 3 {
		t.Fatalf("expected acc-a (paired backfill), acc-b (sealed backfill), acc-c (active) to coexist while legacy acc-d yields, got %+v", win)
	}
	for _, sp := range win.Samples {
		if sp.AccountID == "acc-d" {
			t.Fatalf("legacy guess sample acc-d should yield to paired/active samples: %+v", win.Samples)
		}
	}
}

func TestQuotaStalePreWindowResetMetadataDoesNotDropNewCycleLogs(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "stale-reset", "stale@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	base := f.nowMS
	oldReset := base/1000 - 600 // 上一周期 10 分钟前已重置
	newReset := base/1000 + 4*3600

	// 满额待机建窗。
	_ = f.accStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
		AccountID: id, FetchedAt: base, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-5h", Window: "5h", RemainingFraction: 1.0,
		}}}},
	})
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	// 新周期第一批请求发出时，内存配额快照仍是上一个周期的旧缓存（snapshotSec < oldReset <= reqTS）。
	f.insertOfficialLog(t, "early-stale", id, email, "gemini-3-pro", base+10_000, 500, 500_000, 0, 0)
	staleMeta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_reset":%d,"quota_5h_remaining":0.05}`,
		oldReset-1200, oldReset)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='early-stale'`, staleMeta); err != nil {
		t.Fatal(err)
	}
	// 随后新快照刷新后的请求带有新 reset。
	f.insertOfficialLog(t, "later-fresh", id, email, "gemini-3-pro", base+40_000, 500, 500_000, 0, 0)
	freshMeta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_reset":%d,"quota_5h_remaining":0.80}`,
		base/1000+30, newReset)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='later-fresh'`, freshMeta); err != nil {
		t.Fatal(err)
	}

	// 刷新额度至 0.60（两笔各 500k 输入均 >200k 触发 $4/M，合计 $4.00 -> 满额 $10.00）。
	f.nowMS = base + 60_000
	_ = f.accStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
		AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-5h", Window: "5h", RemainingFraction: 0.60, ResetTimeEpochSeconds: &newReset,
		}}}},
	})
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	win := f.quotaPro(t).FiveHour.Local
	if len(win.Samples) != 1 || win.Samples[0].RequestCount != 2 || math.Abs(win.EstimatedCostUSD-4.0/0.40) > 1e-5 {
		t.Fatalf("stale pre-window reset metadata dropped early cycle calls: %+v", win)
	}
}

func TestQuotaCommitFlushesAsyncLogsAndRespectsCommitTimeInFlight(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "flush-race", "flush@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	base := f.nowMS
	h := base/1000 + 4*3600

	save := func(ts int64, rem float64) {
		_ = f.accStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id, FetchedAt: ts, PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
				ID: "gemini-5h", Window: "5h", RemainingFraction: rem, ResetTimeEpochSeconds: &h,
			}}}},
		})
	}
	save(base, 1.0)
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	// 1. 通过异步队列 Enqueue 写入日志（未等待 150ms flushInterval），紧接着结算必须经 Flush 立即捞到。
	modelID, accID, accEmail := "gemini-3-pro", id, email
	inTok, totalTok := 250_000, 250_000
	f.actStore.Enqueue(&model.ActivityLog{
		ID: "queued-1", Timestamp: base + 10_000, Method: "POST", Path: "/v1/generateContent",
		StatusCode: 200, DurationMs: 500, ModelID: &modelID, IsOfficialPassthrough: true,
		RoutedAccountID: &accID, HostAccountEmail: &accEmail, InputTokens: &inTok, TotalTokens: &totalTok,
	}, nil)
	f.nowMS = base + 20_000
	save(f.nowMS, 0.80)
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	key := quotaTrackKey(id, "gemini", "5h", "gemini-5h")
	if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; rec == nil || rec.ReqCount != 1 || math.Abs(rec.CleanDeltaFraction-0.20) > 1e-6 {
		t.Fatalf("expected Flush to capture asynchronously queued log immediately, got %+v", rec)
	}

	// 2. 提交瞬间在途、消费时已结束的快照不得提前切刀结算。
	f.nowMS = base + 40_000
	save(f.nowMS, 0.50)
	if err := f.svc.processAccountQuotaCommit(t.Context(), id, true); err != nil {
		t.Fatal(err)
	}
	if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; math.Abs(rec.CleanDeltaFraction-0.20) > 1e-6 || math.Abs(rec.LastCleanFraction-0.80) > 1e-6 {
		t.Fatalf("commit-time in-flight snapshot must not advance clean cursor, got %+v", rec)
	}
}
