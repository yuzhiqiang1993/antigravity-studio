package pool

import (
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func previewPool(t *testing.T, strategy model.AccountSelectionStrategy) *AccountPool {
	t.Helper()
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false), relayTestAccount("c", false)}
	quotas := map[string]model.AccountQuotaSnapshot{"a": geminiModelTestQuota("a", .8, 96*time.Hour), "b": geminiModelTestQuota("b", .8, 24*time.Hour), "c": geminiModelTestQuota("c", .7, 48*time.Hour)}
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
	t.Cleanup(p.Close)
	return p
}

func TestPreviewMatchesRealElectionAndPreservesState(t *testing.T) {
	for _, strategy := range allPoolStrategies {
		t.Run(string(strategy), func(t *testing.T) {
			p := previewPool(t, strategy)
			d := model.AccountDecisionContext{ModelID: testGeminiModel, HostAccountID: "a", SessionID: "first"}
			req := model.SelectionPreviewRequest{ModelID: d.ModelID, HostAccountID: "a", Config: p.getRelayConfig()}
			rr := p.selectors.Get(model.StrategyRoundRobin).(*SWRRAccountSelector)
			sticky := p.GetStickySelector()
			for _, sid := range []string{"first", "second", "first", "third", "first"} {
				d.SessionID, req.SessionID = sid, sid
				before, weights, clock := p.ExportRuntimeState(), maps.Clone(rr.currentWeights), p.circuitBreaker.nextGeneration.Load()
				var updated time.Time
				if elem := sticky.evictMap[sticky.makeKey(sid, "gemini")]; elem != nil {
					updated = elem.Value.(*lruItem).updatedAt
				}
				got, err := p.PreviewSelection(t.Context(), req)
				if err != nil || got.SelectedID == "" {
					t.Fatalf("preview %+v: %v", got, err)
				}
				again, err := p.PreviewSelection(t.Context(), req)
				if err != nil || !reflect.DeepEqual(got, again) {
					t.Fatalf("preview advanced %+v => %+v", got, again)
				}
				after := p.ExportRuntimeState()
				before.SavedAt = after.SavedAt // 导出时间由调用时钟生成，不属于选择器状态。
				if !reflect.DeepEqual(before, after) || !maps.Equal(weights, rr.currentWeights) || p.circuitBreaker.nextGeneration.Load() != clock {
					t.Fatal("preview changed live pool")
				}
				if elem := sticky.evictMap[sticky.makeKey(sid, "gemini")]; elem != nil && elem.Value.(*lruItem).updatedAt != updated {
					t.Fatal("preview touched sticky LRU")
				}
				real, err := p.SelectAccountWithContext(t.Context(), d)
				if err != nil || real == nil || real.SelectedAccount.ID != got.SelectedID || real.ReasonCode != got.ReasonCode {
					t.Fatalf("preview %s/%s diverged: %v", got.SelectedID, got.ReasonCode, err)
				}
				p.circuitBreaker.ReleaseLease(real.SelectedAccount.ID, got.Family, real.Reservation.Generation)
			}
		})
	}
}

func TestPreviewAdmissionAndProbeIsolation(t *testing.T) {
	p := previewPool(t, model.StrategyFailoverRelay)
	req := model.SelectionPreviewRequest{ModelID: testGeminiModel, HostAccountID: "a", Config: p.getRelayConfig()}
	p.SetActiveHostIDsProvider(func() []string { return []string{"c"} })
	entry := p.circuitBreaker.getEntry("a", "gemini")
	entry.state, entry.nextRetryTime = model.CircuitBreakerOpen, time.Now().Add(-time.Second)
	p.cooldownTracker.MarkCooldown("b", time.Minute, "gemini")
	got, err := p.PreviewSelection(t.Context(), req)
	if err != nil || got.SelectedID != "a" || got.Entries[1].Blocked != model.PreviewCooling || got.Entries[1].Until <= time.Now().Unix() || got.Entries[2].Blocked != model.PreviewActiveHost {
		t.Fatalf("preview %+v: %v", got, err)
	}
	if entry.state != model.CircuitBreakerOpen || entry.halfOpenProbeLeased {
		t.Fatal("real probe leased")
	}
	if _, ok := p.circuitBreaker.AcquireLease("a", "gemini"); !ok {
		t.Fatal("expected real probe")
	}
	got, err = p.PreviewSelection(t.Context(), req)
	if err != nil || got.SelectedID != "" || got.Entries[0].Blocked != model.PreviewBreaker || !entry.halfOpenProbeLeased {
		t.Fatalf("in-flight probe bypass: %+v", got)
	}
	req.Config.Strategy = model.StrategyResetFirst
	got, err = p.PreviewSelection(t.Context(), req)
	if err != nil || got.SelectedID != "c" || p.GetStrategy() != model.StrategyFailoverRelay {
		t.Fatal("draft changed strategy or ignored reset-first exception")
	}
	req.Config.Enabled = false
	got, err = p.PreviewSelection(t.Context(), req)
	if err != nil || got.SelectedID != "a" || got.Entries[1].Blocked != model.PreviewDirect {
		t.Fatal("disabled pool must use host")
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "fictional-") || strings.Contains(string(raw), "example.invalid") {
		t.Fatal("account details leaked")
	}
}

func TestPreviewConcurrentSelection(t *testing.T) {
	p := previewPool(t, model.StrategyRoundRobin)
	req := model.SelectionPreviewRequest{ModelID: testGeminiModel, HostAccountID: "a", Config: p.getRelayConfig()}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 50 {
			p.telemetryTracker.RecordObservation("b", 300, true, "gemini")
			_, _ = p.SelectAccountWithContext(t.Context(), model.AccountDecisionContext{ModelID: testGeminiModel, HostAccountID: "a", SessionID: "s"})
		}
	})
	for range 50 {
		if _, err := p.PreviewSelection(t.Context(), req); err != nil {
			t.Error(err)
		}
	}
	wg.Wait()
}

func TestPreviewExplainsDraftWithoutPersistingIt(t *testing.T) {
	p := previewPool(t, model.StrategyStickySession)
	req := model.SelectionPreviewRequest{ModelID: testGeminiModel, HostAccountID: "a", Config: p.getRelayConfig()}
	req.Config.Strategy = model.StrategyResetFirst
	req.Config.FiveHourMinPercent = 70
	req.Config.ExcludedAccountIDs = []string{"a"}
	if err := p.accountStore.SaveQuotaSnapshot("b", geminiModelTestQuota("b", .8, time.Hour, "gemini-4-argon-low")); err != nil {
		t.Fatal(err)
	}
	got, err := p.PreviewSelection(t.Context(), req)
	if err != nil || got.SelectedID != "" || got.Entries[0].Blocked != model.PreviewExcluded || got.Entries[1].Blocked != model.PreviewModel || got.Entries[2].Blocked != model.PreviewThreshold {
		t.Fatalf("draft reasons %+v: %v", got, err)
	}
	if p.GetStrategy() != model.StrategyStickySession || p.getRelayConfig().FiveHourMinPercent != 0 {
		t.Fatal("draft persisted")
	}
	req.Config.Strategy = model.StrategyStickySession
	got, err = p.PreviewSelection(t.Context(), req)
	if err != nil || got.SelectedID != "c" || !got.Entries[2].Relaxed || got.Entries[2].Blocked != "" {
		t.Fatalf("fallback eligibility %+v: %v", got, err)
	}
}
