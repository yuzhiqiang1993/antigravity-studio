package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestAccountConfigAndQuotaPersistenceIsConsistent(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())

	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	config := configStore.Get()
	config.ProxyPort = 9123
	config.QuotaAutoRefreshEnabled = false
	if err := configStore.Save(config); err != nil {
		t.Fatalf("save config: %v", err)
	}

	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	accounts := []model.AccountInfo{
		{
			ID:      "account-1",
			Profile: model.AccountProfile{Email: "one@example.com"},
			Tokens:  model.OAuthTokens{RefreshToken: "refresh-1"},
			Status:  model.AccountStatusActive,
		},
		{
			ID:      "account-2",
			Profile: model.AccountProfile{Email: "two@example.com"},
			Tokens:  model.OAuthTokens{RefreshToken: "refresh-2"},
			Status:  model.AccountStatusActive,
		},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accountStore.SetCustomTags([]string{"work", "backup"}); err != nil {
		t.Fatalf("save tags: %v", err)
	}
	if err := accountStore.SetActiveAccountID("account-2"); err != nil {
		t.Fatalf("set active account: %v", err)
	}

	snapshots := []model.AccountQuotaSnapshot{
		{AccountID: "account-1", Email: "one@example.com", FetchedAt: 101, Models: []model.ModelQuotaInfo{{ID: "gemini", Percentage: 80}}},
		{AccountID: "account-2", Email: "two@example.com", FetchedAt: 202, Models: []model.ModelQuotaInfo{{ID: "claude", Percentage: 60}}},
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(snapshots))
	for _, snapshot := range snapshots {
		snapshot := snapshot
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- accountStore.SaveQuotaSnapshot(snapshot.AccountID, snapshot)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("save quota snapshot: %v", err)
		}
	}

	for _, path := range []string{paths.ConfigFile(), paths.AccountsFile(), paths.QuotasFile()} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !json.Valid(data) {
			t.Fatalf("%s contains incomplete JSON", path)
		}
	}

	reloadedConfig, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if got := reloadedConfig.Get(); got.ProxyPort != 9123 || got.QuotaAutoRefreshEnabled {
		t.Fatalf("reloaded config = %+v", got)
	}

	reloadedAccounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("reload accounts: %v", err)
	}
	if got := reloadedAccounts.GetActiveAccountID(); got != "account-2" {
		t.Fatalf("active account = %q, want account-2", got)
	}
	if got := reloadedAccounts.GetAccounts(); len(got) != 2 || got[0].IsActive || !got[1].IsActive {
		t.Fatalf("reloaded accounts = %+v", got)
	}
	if got := reloadedAccounts.GetCustomTags(); len(got) != 2 || got[0] != "work" || got[1] != "backup" {
		t.Fatalf("reloaded tags = %v", got)
	}

	all, err := store.NewAccountQuotaStore(reloadedAccounts).GetAllSnapshots(context.Background())
	if err != nil {
		t.Fatalf("reload quotas: %v", err)
	}
	if len(all) != 2 || all["account-1"].FetchedAt != 101 || all["account-2"].FetchedAt != 202 {
		t.Fatalf("reloaded quotas = %+v", all)
	}
}

func TestConfigStoreCopiesAndPublishesUpdatesAtomically(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}

	apiKey := "secret"
	applyToIDE := true
	config := configStore.Get()
	config.CustomHostPaths["cursor"] = "/Applications/Cursor.app"
	config.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"account-1"}
	config.LastSwitchApplyToIDE = &applyToIDE
	config.Providers = []model.Provider{{
		ID:      "provider-1",
		APIKey:  &apiKey,
		Headers: map[string]string{"X-Test": "original"},
	}}
	if err := configStore.Save(config); err != nil {
		t.Fatalf("save config: %v", err)
	}

	config.CustomHostPaths["cursor"] = "mutated"
	config.AccountPoolRelayConfig.ExcludedAccountIDs[0] = "mutated"
	*config.LastSwitchApplyToIDE = false
	*config.Providers[0].APIKey = "mutated"
	config.Providers[0].Headers["X-Test"] = "mutated"

	assertStored := func() {
		t.Helper()
		got := configStore.Get()
		if got.CustomHostPaths["cursor"] != "/Applications/Cursor.app" ||
			got.AccountPoolRelayConfig.ExcludedAccountIDs[0] != "account-1" ||
			got.LastSwitchApplyToIDE == nil || !*got.LastSwitchApplyToIDE ||
			got.Providers[0].APIKey == nil || *got.Providers[0].APIKey != "secret" ||
			got.Providers[0].Headers["X-Test"] != "original" {
			t.Fatalf("stored config leaked a caller reference: %+v", got)
		}
	}
	assertStored()

	copy := configStore.Get()
	copy.CustomHostPaths["cursor"] = "get-mutated"
	copy.AccountPoolRelayConfig.ExcludedAccountIDs[0] = "get-mutated"
	*copy.Providers[0].APIKey = "get-mutated"
	copy.Providers[0].Headers["X-Test"] = "get-mutated"
	assertStored()

	loaded, err := configStore.Load(context.Background())
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	loaded.CustomHostPaths["cursor"] = "load-mutated"
	*loaded.LastSwitchApplyToIDE = false
	assertStored()

	var retainedDraft map[string]string
	if err := configStore.Update(func(draft *model.AppConfig) error {
		draft.ProxyPort = 9222
		draft.CustomHostPaths["zed"] = "/Applications/Zed.app"
		retainedDraft = draft.CustomHostPaths
		return nil
	}); err != nil {
		t.Fatalf("update config: %v", err)
	}
	retainedDraft["zed"] = "mutated-after-update"
	if got := configStore.Get(); got.ProxyPort != 9222 || got.CustomHostPaths["zed"] != "/Applications/Zed.app" {
		t.Fatalf("published config retained update draft references: %+v", got)
	}

	mutatorErr := errors.New("reject update")
	if err := configStore.Update(func(draft *model.AppConfig) error {
		draft.ProxyPort = 9333
		return mutatorErr
	}); !errors.Is(err, mutatorErr) {
		t.Fatalf("mutator error = %v, want %v", err, mutatorErr)
	}
	if got := configStore.Get().ProxyPort; got != 9222 {
		t.Fatalf("failed mutator published proxy port %d", got)
	}

	if err := os.Remove(paths.ConfigFile()); err != nil {
		t.Fatalf("remove config file: %v", err)
	}
	if err := os.Mkdir(paths.ConfigFile(), 0o700); err != nil {
		t.Fatalf("replace config file with directory: %v", err)
	}
	if err := configStore.Update(func(draft *model.AppConfig) error {
		draft.ProxyPort = 9444
		return nil
	}); err == nil {
		t.Fatal("update unexpectedly succeeded when persistence failed")
	}
	if got := configStore.Get().ProxyPort; got != 9222 {
		t.Fatalf("failed persistence published proxy port %d", got)
	}
}

func TestAccountQuotaStoreSharesStateAndRollsBackFailedWrites(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	quotaStore := store.NewAccountQuotaStore(accountStore)
	ctx := context.Background()

	first := model.AccountQuotaSnapshot{
		AccountID: "account-1",
		FetchedAt: 101,
		Models:    []model.ModelQuotaInfo{{ID: "gemini", Percentage: 80}},
	}
	if err := accountStore.SaveQuotaSnapshot(first.AccountID, first); err != nil {
		t.Fatalf("save first snapshot: %v", err)
	}
	if got, err := quotaStore.GetSnapshot(ctx, first.AccountID); err != nil || got.FetchedAt != first.FetchedAt {
		t.Fatalf("adapter did not observe account store state: snapshot=%+v err=%v", got, err)
	}

	second := model.AccountQuotaSnapshot{AccountID: "account-2", FetchedAt: 202}
	if err := quotaStore.UpsertSnapshot(ctx, second); err != nil {
		t.Fatalf("upsert through adapter: %v", err)
	}
	if got, ok := accountStore.GetQuotaSnapshot(second.AccountID); !ok || got.FetchedAt != second.FetchedAt {
		t.Fatalf("account store did not observe adapter state: snapshot=%+v found=%v", got, ok)
	}

	replacement := &model.QuotaSnapshotStoreFile{
		Version: 7,
		Snapshots: map[string]model.AccountQuotaSnapshot{
			"account-3": {AccountID: "account-3", FetchedAt: 303, Models: []model.ModelQuotaInfo{{Percentage: 70}}},
		},
	}
	if err := quotaStore.Save(ctx, replacement); err != nil {
		t.Fatalf("replace snapshots through adapter: %v", err)
	}
	replacement.Snapshots["account-3"] = model.AccountQuotaSnapshot{FetchedAt: 999}
	if _, ok := accountStore.GetQuotaSnapshot(first.AccountID); ok {
		t.Fatal("adapter Save did not replace old snapshots")
	}
	before, ok := accountStore.GetQuotaSnapshot("account-3")
	if !ok || before.FetchedAt != 303 || len(before.Models) != 1 || before.Models[0].Percentage != 70 {
		t.Fatalf("replacement snapshot = %+v, found=%v", before, ok)
	}
	loaded, err := quotaStore.Load(ctx)
	if err != nil || loaded.Version != 7 {
		t.Fatalf("adapter load = %+v, err=%v", loaded, err)
	}

	if err := os.Remove(paths.QuotasFile()); err != nil {
		t.Fatalf("remove quotas file: %v", err)
	}
	if err := os.Mkdir(paths.QuotasFile(), 0o700); err != nil {
		t.Fatalf("replace quotas file with directory: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot("account-3", model.AccountQuotaSnapshot{AccountID: "account-3", FetchedAt: 404}); err == nil {
		t.Fatal("quota save unexpectedly succeeded when persistence failed")
	}
	after, ok := accountStore.GetQuotaSnapshot("account-3")
	if !ok || after.FetchedAt != before.FetchedAt || after.Models[0].Percentage != before.Models[0].Percentage {
		t.Fatalf("failed quota write changed memory: before=%+v after=%+v found=%v", before, after, ok)
	}
}
