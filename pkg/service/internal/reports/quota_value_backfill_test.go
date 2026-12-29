package reports

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

// 重建服务及仓储，关闭旧连接，避免误读上一个进程的内存状态。
func (f *quotaValueTestFixture) reloadQuotaReport(t *testing.T) {
	t.Helper()
	if err := f.actStore.Close(); err != nil {
		t.Fatal(err)
	}
	logs, err := store.NewActivityStore(f.paths, f.identities)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logs.Close() })
	accounts, err := store.NewAccountStore(f.paths)
	if err != nil {
		t.Fatal(err)
	}
	f.accStore, f.actStore = accounts, logs
	f.svc = NewQuotaValueService(QuotaValueDeps{
		Accounts: accounts, Activity: logs, Config: f.cfgStore, Prices: f.pricing, Identities: f.identities, Paths: f.paths,
		nowFunc: func() time.Time { return time.UnixMilli(f.nowMS) }, APIBaseURL: func() string { return "" },
	})
}

func (f *quotaValueTestFixture) quotaPro(t *testing.T) *model.QuotaTierValueEstimate {
	t.Helper()
	report, err := f.svc.BuildReport(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	return findTierReport(t, report, "gemini", model.PlanTierPro)
}

func TestQuotaSavedBackfillAfterPruneAndReprice(t *testing.T) {
	for _, trigger := range []string{"collector", "report", "past_snapshots"} {
		t.Run(trigger, func(t *testing.T) {
			f := newQuotaValueFixture(t)
			const id, email = "saved", "private@example.org"
			saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
			end := f.nowMS
			h, w := end/1000+3600, end/1000+86400
			snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: end, PaidTierID: "g1-pro-tier", Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: "5h", RemainingFraction: .35, ResetTimeEpochSeconds: &h},
				{ID: "gemini-weekly", Window: "weekly", RemainingFraction: .801, ResetTimeEpochSeconds: &w},
			}}}}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			f.insertOfficialLog(t, "private-call", id, email, "gemini-3-pro", end-30_000, 500, 100_000, 1000, 10_000)
			meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","reasoning_level":"high","quota_snapshot_at":%d,"quota_5h_reset":%d,"quota_5h_remaining":0.55,"quota_weekly_reset":%d,"quota_weekly_remaining":0.826}`, end/1000-60, h, w)
			if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='private-call'`, meta); err != nil {
				t.Fatal(err)
			}
			if trigger == "past_snapshots" {
				f.nowMS += 5000
				f.reloadQuotaReport(t)
				f.quotaPro(t)
			} else if trigger == "collector" {
				if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
					t.Fatal(err)
				}
			} else {
				// 同时打开多个入口，初次查询时价格不可用。没有原始日志后仍应能按新价格计算。
				catalog := f.pricing.Catalog
				f.pricing.Catalog = store.NewPricingCatalogFromJSON(nil)
				var readers sync.WaitGroup
				for range 4 {
					readers.Go(func() {
						report, err := f.svc.BuildReport(t.Context(), false)
						if err != nil || report == nil {
							t.Errorf("concurrent report: %v", err)
						}
					})
				}
				readers.Wait()
				if win := f.quotaPro(t).Weekly.Local; len(win.Samples) != 0 {
					t.Fatal("unpriced requests yielded an estimate")
				}
				f.pricing.Catalog = catalog
			}
			raw, err := os.ReadFile(f.paths.QuotaCapacityLedgerPath())
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), email) || strings.Contains(string(raw), "private-call") {
				t.Fatal("backfill leaked an address or a raw log identifier")
			}
			if err := f.actStore.ClearLogs(); err != nil {
				t.Fatal(err)
			}
			f.nowMS += 1_000
			f.reloadQuotaReport(t)
			check := func(cost float64) {
				t.Helper()
				pro := f.quotaPro(t)
				if got := pro.FiveHourUnitsPerWeek; math.Abs(got-8) > 1e-6 {
					t.Fatalf("重载后同期 20%% / 2.5%% 应折合 8 份，得到 %v", got)
				}
				for _, tc := range []struct {
					win   *model.QuotaWindowValueEstimate
					delta float64
				}{{pro.FiveHour.Local, .2}, {pro.Weekly.Local, .025}} {
					win := tc.win
					if len(win.Samples) != 1 || math.Abs(win.EstimatedCostUSD-cost/tc.delta) > 1e-6 || win.Confidence != "low" {
						t.Fatalf("unexpected reloaded sample: %+v", win)
					}
					sp := win.Samples[0]
					if sp.Source != "cold" || sp.ObservedTokens != 111_000 || sp.RequestCount != 1 || sp.ObservedAtMs != end || len(sp.Models) != 1 || sp.Models[0].ReasoningLevel != "high" {
						t.Fatalf("evidence changed: %+v", sp)
					}
				}
			}
			check(.214)
			f.pricing.Catalog = store.NewPricingCatalogFromJSON([]byte(`{"google":{"models":{"gemini-3-pro":{"cost":{"input":4,"output":24,"cache_read":0.4}}}}}`))
			check(.428)
			if f.svc.Ledger.PendingCommunityCount() != 0 {
				t.Fatal("a local estimate was enqueued")
			}
			f.nowMS = (w + 1) * 1000
			// 到期但还没刷新时已有样本也能作为历史初估，不能冒充当前窗口。
			check(.428)
			if f.quotaPro(t).Weekly.Local.IncludesLiveWindow {
				t.Fatal("expired sample is still live")
			}
			h += 24 * 3600
			w += 604800
			snap.FetchedAt = f.nowMS
			for i := range snap.Groups[0].Buckets {
				snap.Groups[0].Buckets[i].RemainingFraction = 1
			}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			f.reloadQuotaReport(t)
			check(.428)
			l := f.svc.Ledger.Snapshot()
			if len(l.SealedWindows) != 2 || len(l.PendingCommunitySamples) != 0 {
				t.Fatal("backfill was lost or uploaded on rollover")
			}
			f.nowMS = end + 91*86400_000
			if pro := f.quotaPro(t); len(pro.Weekly.Local.Samples) != 0 || pro.FiveHourUnitsPerWeek != 0 {
				t.Fatalf("expired history: %+v", pro)
			}
		})
	}
}

func TestQuotaLocalBackfillDoesNotEnterCommunity(t *testing.T) {
	f := newQuotaValueFixture(t)
	const id, email = "local", "local@example.org"
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	reset := f.nowMS/1000 + 3600
	commit := func(remaining float64) {
		t.Helper()
		snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
				ID: "gemini-5h", Window: "5h", RemainingFraction: remaining, ResetTimeEpochSeconds: &reset,
			}}}},
		}
		if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	// 先补回 30 万长上下文输入，消耗 10%，本机记录 1.20 美元。
	f.insertOfficialLog(t, "prior", id, email, "gemini-3-pro", f.nowMS-30_000, 100, 300_000, 0, 0)
	meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_5h_remaining":0.9,"quota_5h_reset":%d}`, f.nowMS/1000-60, reset)
	if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='prior'`, meta); err != nil {
		t.Fatal(err)
	}
	commit(.8)
	if err := f.actStore.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	// 之后 5 笔共 50 万普通输入，消耗 20%，实测 1 美元。只有这段可用于社区。
	for i := range 5 {
		f.insertOfficialLog(t, fmt.Sprintf("live-%d", i), id, email, "gemini-3-pro", f.nowMS+int64(i+1)*1000, 100, 100_000, 0, 0)
	}
	f.nowMS += 10_000
	commit(.6)
	check := func() {
		t.Helper()
		win := f.quotaPro(t).FiveHour.Local
		if len(win.Samples) != 1 || win.Samples[0].ObservedTokens != 800_000 || win.Samples[0].RequestCount != 6 || math.Abs(win.EstimatedCostUSD-2.2/.3) > 1e-6 {
			t.Fatalf("local estimate counted the wrong interval: %+v", win)
		}
	}
	check()
	f.nowMS += 1000
	f.reloadQuotaReport(t)
	check()
	f.nowMS += 10_000
	commit(.55) // 退出期间的 5% 不能进入分母，也不能导致已保存样本失效。
	check()
	f.nowMS = (reset + 1) * 1000
	reset += 18000
	commit(1)
	check()
	l := f.svc.Ledger.Snapshot()
	if len(l.SealedWindows) != 1 || l.SealedWindows[0].LocalBackfill == nil || len(l.PendingCommunitySamples) != 1 {
		t.Fatalf("wrong sealed or queue count: %+v", l)
	}
	sp := l.PendingCommunitySamples[0]
	if sp.RequestCount != 5 || sp.CleanDeltaFraction != .2 || sp.FullTotalTokens != 2_500_000 || math.Abs(sp.FullCostUSD-5) > 1e-6 {
		t.Fatalf("local backfill entered community: %+v", sp)
	}
}

func TestQuotaStaleReportNeverOverwritesNewCycle(t *testing.T) {
	ledger := quotaledger.NewQuotaCapacityLedgerStore("")
	key := quotaTrackKey("id", "gemini", "weekly", "gemini-weekly")
	initial := &quotaledger.QuotaCapacityWindowRecord{TrackKey: key, LastCleanTS: 10_000, LastObservedTS: 10_000, ResetEpochSec: 1000}
	if err := ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[key] = initial
		return true
	}); err != nil {
		t.Fatal(err)
	}
	prior := ledger.Snapshot().ActiveWindows
	next := *prior[key]
	next.LocalBackfill = &quotaledger.QuotaLocalBackfill{ReqCount: 1}
	pending := map[string]*quotaledger.QuotaCapacityWindowRecord{key: &next}
	if err := ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[key].ResetEpochSec += 604800
		l.ActiveWindows[key].LastObservedTS += 1000
		return true
	}); err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range []map[string]*quotaledger.QuotaCapacityWindowRecord{prior, nil} {
		w := quotaReportWindows{active: snapshot, pending: pending}
		if err := w.save(ledger); err != nil {
			t.Fatal(err)
		}
		if got := ledger.Snapshot().ActiveWindows[key]; got.LocalBackfill != nil || got.ResetEpochSec != 605800 {
			t.Fatalf("stale report rewrote an active cycle: %+v", got)
		}
	}
}

func TestQuotaBackfillLegacyAndUnsettledRemainTemporary(t *testing.T) {
	for _, mode := range []string{"legacy", "last_only", "in_flight", "disabled", "restart_gap"} {
		t.Run(mode, func(t *testing.T) {
			f := newQuotaValueFixture(t)
			const id, email = "temporary", "temporary@example.org"
			saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
			reset := f.nowMS/1000 + 3600
			snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier", Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-weekly", Window: "weekly", RemainingFraction: .7, ResetTimeEpochSeconds: &reset}}}}}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			f.insertOfficialLog(t, "temp", id, email, "gemini-3-pro", f.nowMS-30_000, 500, 100_000, 0, 0)
			if mode != "legacy" {
				start := f.nowMS/1000 - 60
				if mode == "last_only" {
					start = f.nowMS / 1000
				}
				meta := fmt.Sprintf(`{"quota_family":"gemini","plan_tier":"PRO","quota_snapshot_at":%d,"quota_weekly_reset":%d,"quota_weekly_remaining":0.8}`, start, reset)
				if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json=? WHERE id='temp'`, meta); err != nil {
					t.Fatal(err)
				}
			}
			f.inFlight[id] = mode == "in_flight"
			if mode == "restart_gap" {
				f.svc.processStartedAtMS = f.nowMS - 10_000
			}
			if mode == "disabled" {
				if err := f.cfgStore.Update(func(c *model.AppConfig) error { c.ActivityPersistenceEnabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			if win := f.quotaPro(t).Weekly.Local; mode == "legacy" && len(win.Samples) != 1 {
				t.Fatalf("legacy estimate unavailable: %+v", win)
			}
			if mode == "disabled" {
				if err := f.cfgStore.Update(func(c *model.AppConfig) error { c.ActivityPersistenceEnabled = true; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			// 再次启动后，前一次的中断区间不能被重新认定为可信数据。
			f.nowMS += 5_000
			f.reloadQuotaReport(t)
			f.quotaPro(t)
			if err := f.actStore.ClearLogs(); err != nil {
				t.Fatal(err)
			}
			f.reloadQuotaReport(t)
			if win := f.quotaPro(t).Weekly.Local; len(win.Samples) != 0 {
				t.Fatalf("provisional usage persisted: %+v", win)
			}
		})
	}
}
