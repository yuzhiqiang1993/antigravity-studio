package service

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestDesktopPreviewDraftBeforeSave(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	records := []model.AccountInfo{}
	family := "gemini"
	for _, id := range []string{"host", "standby"} {
		records = append(records, model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: id + "@example.test"}, Status: model.AccountStatusActive, Tokens: model.OAuthTokens{AccessToken: "fixture", RefreshToken: "fixture", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, GeminiStatus: model.ProviderStatusAvailable})
	}
	if err := accounts.SaveAccounts(records); err != nil {
		t.Fatal(err)
	}
	for _, acc := range records {
		snap := model.AccountQuotaSnapshot{AccountID: acc.ID, Models: []model.ModelQuotaInfo{
			{ID: "gemini-2.5-pro", Family: &family, Window: model.QuotaWindowUnknown},
			{ID: "gemini-5h", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: .75},
		}}
		if err := accounts.SaveQuotaSnapshot(acc.ID, snap); err != nil {
			t.Fatal(err)
		}
	}
	engine := pool.NewAccountPool(accounts)
	t.Cleanup(engine.Close)
	s := &StudioService{accountPool: engine}
	req := model.SelectionPreviewRequest{ModelID: "gemini-2.5-pro", HostAccountID: "host", Config: model.DefaultAccountPoolRelayConfig()}
	req.Config.ExcludedAccountIDs = []string{"host"}
	got, err := DesktopPreviewSelection(s, t.Context(), req)
	if err != nil || got.SelectedID != "standby" {
		t.Fatalf("preview %+v: %v", got, err)
	}
	real, err := engine.SelectAccountWithContext(t.Context(), model.AccountDecisionContext{HostAccountID: "host", ModelID: req.ModelID})
	if err != nil || real == nil || real.SelectedAccount.ID != "host" {
		t.Fatal("draft affected the actual selection")
	}
}
