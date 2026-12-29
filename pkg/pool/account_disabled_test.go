package pool

import (
	"context"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestDisabledAccountCannotServe(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	accounts := []model.AccountInfo{host, backup}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:   geminiModelTestQuota(host.ID, .9, time.Hour),
		backup.ID: geminiModelTestQuota(backup.ID, .8, time.Hour),
	}
	d := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: testGeminiModel, SessionID: "parent"}
	for _, strategy := range allPoolStrategies {
		t.Run(string(strategy), func(t *testing.T) {
			db := relayTestStore(t, accounts, quotas)
			p := NewAccountPool(db, WithStrategy(strategy))
			disable := func(id string) {
				if err := db.SetAccountDisabled(id, true); err != nil {
					t.Fatal(err)
				}
				p.AccountAvailabilityChanged(id, true)
			}
			disable(host.ID)
			got, err := p.SelectAccountWithContext(context.Background(), d)
			if err != nil || got == nil || got.SelectedAccount.ID != backup.ID {
				t.Fatalf("disabled host should relay: %+v %v", got, err)
			}
			if _, ok := p.AcquireRetryLease(host.ID, d); ok {
				t.Fatal("disabled host allowed to retry")
			}
			disable(backup.ID)
			if len(p.GetActiveRelayAssignments()) != 0 || len(p.GetSessionServingAccounts()) != 0 {
				t.Fatal("serving or sticky assignment survived disable")
			}
			if _, _, ok := p.sessionAccounts.Get(d.SessionID); ok {
				t.Fatal("auxiliary assignment survived disable")
			}
			if got, _ := p.SelectAccountWithContext(context.Background(), d); got != nil {
				t.Fatal("disabled account selected")
			}
			if got, _ := p.SelectNextAfterFailure(context.Background(), host.ID, d); got != nil {
				t.Fatal("disabled backup selected for retry")
			}
			current := db.AccountsSnapshotReadOnly()
			if got := p.lastGaspForTest(&current[0], current, quotas, p.getRelayConfig(), d); got != nil {
				t.Fatal("last gasp admitted disabled account")
			}
			if len(p.GetTopRelayBackupAccounts(host.ID, d.ModelID)) != 0 || p.DiagnosePreflight("gemini", d.ModelID).TotalUsableAccounts != 0 {
				t.Fatal("disabled account included in preview or preflight")
			}
			for range FailuresToTrip {
				p.circuitBreaker.RecordAttemptFailure(backup.ID, "gemini", 502, model.RelayFailureUpstreamTransport)
			}
			if p.SelectBestEffortCircuitBrokenAccount(d) != nil {
				t.Fatal("soft breaker bypass admitted disabled account")
			}
		})
	}
}

func TestDisabledAccountRestartPreservesOnlyHostAndCooldown(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	db, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveAccounts([]model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}); err != nil {
		t.Fatal(err)
	}
	// 模拟禁用后尚未来得及保存运行态便退出，磁盘仍是旧绑定。
	opt := WithRuntimeStatePath(paths.PoolRuntimeStateFile())
	before := NewAccountPool(db, opt)
	before.GetStickySelector().BindSession("old", "gemini", "b")
	state := before.selectors.Get(model.StrategyFailoverRelay).(selectorServingEditor)
	state.SetServingAccount("a", "gemini", "b")
	state.SetServingAccount("b", "claude", "a")
	before.GetCooldownTracker().Record429("b", "quota/gemini", time.Hour, 42)
	before.Close()
	if err := db.SetAccountDisabled("b", true); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	after := NewAccountPool(reloaded, opt)
	defer after.Close()
	if !reloaded.IsAccountDisabled("b") || !after.GetCooldownTracker().HasQuotaExhaustionLock("b", "gemini") || !after.GetCooldownTracker().IsCoolingDown("b", "quota/gemini") {
		t.Fatal("disabled flag or quota lock was lost")
	}
	serving := after.selectors.Get(model.StrategyFailoverRelay).(selectorServingEditor).GetServingMap()
	if len(after.GetSessionServingAccounts()) != 0 || len(serving) != 1 || serving["b:claude"] != "a" {
		t.Fatalf("unexpected restored serving assignments: %v", serving)
	}
}

func TestGlobalCooldownRecoverySkipsDisabledAndPlaceholderModels(t *testing.T) {
	tracker := NewCooldownTracker()
	// 传入 0 时长使冷却窗口已到期，仅剩配额版本锁等待新快照验证恢复。
	tracker.Record429("acc-1", "default", 0, 100)
	if !tracker.IsCoolingDown("acc-1", "default") {
		t.Fatal("expected acc-1 default version lock active")
	}
	snap := model.AccountQuotaSnapshot{
		FetchedAt: 200,
		Groups: []model.QuotaGroup{{
			Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-2.5-pro", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.85, Percentage: 85},
			},
		}},
		Models: []model.ModelQuotaInfo{
			{ID: "disabled-model", Disabled: true, RemainingFraction: 0, Percentage: 0},
			{ID: "no-quota-info-model", Window: model.QuotaWindowUnknown, RemainingFraction: 0, Percentage: 0},
		},
	}
	tracker.CleanRecovered(map[string]model.AccountQuotaSnapshot{"acc-1": snap}, model.QuotaThresholds{FiveHour: 5, Weekly: 5})
	if tracker.IsCoolingDown("acc-1", "default") {
		t.Fatal("expected global lock recovered when active buckets are healthy")
	}
}
