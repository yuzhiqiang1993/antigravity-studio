package service

import (
	"reflect"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestArgonDashboardBackupPreview(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-4-argon-high", CanonicalModelID: "gemini-4-argon-high"},
		{CatalogModelID: "gemini-4-argon-medium", CanonicalModelID: "gemini-4-argon-medium"},
		{CatalogModelID: "gemini-4-argon-low", CanonicalModelID: "gemini-4-argon-low"},
	})
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	svc, _ := newRelayConfigService(t)
	accounts := []model.AccountInfo{}
	for _, id := range []string{"host", "backup"} {
		accounts = append(accounts, model.AccountInfo{ID: id, IsActive: id == "host", Status: model.AccountStatusActive, Tokens: model.OAuthTokens{AccessToken: "fixture-" + id, ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}})
	}
	if err := svc.accountStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	family, reset := "gemini", time.Now().Add(time.Hour).Unix()
	weekly := model.ModelQuotaInfo{ID: "gemini-argon-weekly", Family: &family, Window: model.QuotaWindowWeekly, RemainingFraction: .8, Percentage: 80, ResetTimeEpochSeconds: &reset}
	snap := model.AccountQuotaSnapshot{AccountID: "backup", FetchedAt: 100, Groups: []model.QuotaGroup{{ID: model.QuotaGroupGeminiArgon, Family: family, Buckets: []model.ModelQuotaInfo{weekly}}}}
	for _, id := range []string{"gemini-4-argon-high", "gemini-4-argon-medium", "gemini-4-argon-low"} {
		q := weekly
		q.ID = id
		snap.Models = append(snap.Models, q)
	}
	if err := svc.accountStore.SaveQuotaSnapshot("backup", snap); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 5}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatal(err)
	}
	// Recovery may already assign the backup; reset only runtime assignments so
	// this preview proves group recognition without mutating serving state.
	svc.accountPool.ResetToHostActive()
	before := svc.GetConfig()
	accountsBefore := svc.accountStore.GetAccounts()
	for _, requested := range []string{model.QuotaGroupGeminiArgon, "gemini-4-argon-high"} {
		got := svc.GetTopRelayBackupAccounts("host", requested)
		if len(got) != 1 || got[0].ID != "backup" {
			t.Fatalf("%s preview=%v", requested, got)
		}
		if !got[0].HasUsableCredential || got[0].Tokens != (model.OAuthTokens{}) {
			t.Fatal("access-only backup must expose usable status without tokens")
		}
	}
	if !reflect.DeepEqual(accountsBefore, svc.accountStore.GetAccounts()) {
		t.Fatal("dashboard projection mutated stored accounts")
	}
	if !reflect.DeepEqual(before, svc.GetConfig()) || len(svc.GetActiveRelayAssignments()) != 0 {
		t.Fatal("dashboard query mutated global config or serving assignments")
	}
	snap.Models = snap.Models[:1]
	if err := svc.accountStore.SaveQuotaSnapshot("backup", snap); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetTopRelayBackupAccounts("host", model.QuotaGroupGeminiArgon); len(got) != 0 {
		t.Fatal("group-only preview guessed permissions")
	}
	if got := svc.GetTopRelayBackupAccounts("host", "gemini-4-argon-high"); len(got) != 1 {
		t.Fatal("exact variant preview lost known permission")
	}
}
