package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestDisabledAccountGuardAndHostPassthrough(t *testing.T) {
	s, _ := newRelayConfigService(t)
	s.hostAccountSync = account.NewHostAccountSyncService(nil, s.accountStore, nil, nil, nil)
	s.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, "alice@example.invalid")
	toggle := func(id string, disabled bool) {
		t.Helper()
		if err := s.SetAccountDisabled(id, disabled); err != nil {
			t.Fatal(err)
		}
	}
	configure := func(excluded ...string) {
		t.Helper()
		cfg := s.GetConfig()
		next := cfg.AccountPoolRelayConfig
		next.Enabled, next.ExcludedAccountIDs = true, excluded
		if err := s.SetRelayConfig(next, cfg.ConfigRevision); err != nil {
			t.Fatal(err)
		}
	}
	configure("account-a")
	before := s.accountStore.GetAccounts()
	toggle("account-a", true)
	if !s.GetConfig().AccountPoolRelayConfig.Enabled || s.GetSummary().RelayPoolCount != 1 {
		t.Fatal("a non-host backup may still serve")
	}
	list := BuildControlAccounts(s)
	if !list[0].Disabled || !list[0].ExcludedFromPool || !list[0].HasUsableCredential {
		t.Fatal("control summary conflated health, exclusion and disabled state")
	}
	toggle("account-a", false)
	if !reflect.DeepEqual(s.accountStore.GetAccounts(), before) || s.GetSummary().RelayPoolCount != 1 ||
		!reflect.DeepEqual(s.GetConfig().AccountPoolRelayConfig.ExcludedAccountIDs, []string{"account-a"}) {
		t.Fatal("toggle changed account metadata, health, or manual exclusion")
	}
	configure()
	toggle("account-b", true)
	if list := BuildControlAccounts(s); !list[0].PoolMember || list[1].PoolMember || list[1].ExcludedFromPool {
		t.Fatal("disabling an account should remove it from the pool without a manual exclusion")
	}
	if s.GetConfig().AccountPoolRelayConfig.Enabled || s.GetSummary().RelayPoolDisabledReason != relay.DisabledHostOnlyPool {
		t.Fatal("only the current host remains, scheduling must be off")
	}
	toggle("account-a", true)
	if s.GetSummary().RelayPoolCount != 0 || s.GetSummary().RelayPoolDisabledReason != relay.DisabledEmptyPool {
		t.Fatal("all disabled accounts counted as pool members")
	}
	d := model.AccountDecisionContext{HostAccountID: "account-a", ModelID: "gemini"}
	got, err := s.accountPool.SelectAccountWithContext(context.Background(), d)
	if err != nil || got == nil || got.SelectedAccount.ID != d.HostAccountID || got.Reservation != nil || got.ReasonCode != model.ReasonPoolDisabledUseHost {
		t.Fatal("disabled host must retain direct access when scheduling is off")
	}
	if lease, ok := s.accountPool.AcquireRetryLease(d.HostAccountID, d); !ok || lease != nil {
		t.Fatal("direct host retry must not need a pool lease")
	}
	toggle("account-b", false)
	if s.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("restoring a member must not enable scheduling")
	}
}

func TestBatchDisableAndUndoKeepRelayOff(t *testing.T) {
	s, _ := newRelayConfigService(t)
	cfg := s.GetConfig()
	cfg.AccountPoolRelayConfig.Enabled = true
	if err := s.SetRelayConfig(cfg.AccountPoolRelayConfig, cfg.ConfigRevision); err != nil {
		t.Fatal(err)
	}
	var targets []store.AccountTarget
	for _, a := range s.GetAccounts() {
		targets = append(targets, store.TargetForAccount(a))
	}
	change, err := SetConfirmedAccountsDisabled(s, targets, true)
	if err != nil || len(change.IDs()) != 2 || s.GetConfig().AccountPoolRelayConfig.Enabled || s.GetSummary().RelayPoolCount != 0 {
		t.Fatalf("batch disable failed: %v", err)
	}
	if count, err := UndoAccountDisable(s, change); err != nil || count != 2 {
		t.Fatal("undo did not restore both accounts", err)
	}
	if s.GetConfig().AccountPoolRelayConfig.Enabled || s.GetSummary().RelayPoolCount != 2 {
		t.Fatal("undo should restore eligibility without switching on routing")
	}
}
