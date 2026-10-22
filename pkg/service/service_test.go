package service

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestStudioServiceCoreAccountLifecycle(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountPool := pool.NewAccountPool(accountStore)
	accountPool.SetConfigStore(configStore)
	svc := &StudioService{
		configStore:  configStore,
		accountStore: accountStore,
		accountPool:  accountPool,
		eventBus:     NewEventBus(),
		paths:        paths,
	}

	cfg := svc.GetConfig()
	cfg.Language = "zh-CN"
	cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 model.StrategyResetFirst,
		RateLimitCooldownSeconds: 45,
	}
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	accounts := []model.AccountInfo{
		{
			ID:       "primary",
			Profile:  model.AccountProfile{Email: "primary@example.com", Tier: "PRO"},
			Tokens:   model.OAuthTokens{AccessToken: "primary-at", RefreshToken: "primary-rt"},
			Status:   model.AccountStatusActive,
			IsActive: true,
		},
		{
			ID:      "backup",
			Profile: model.AccountProfile{Email: "backup@example.com", Tier: "FREE"},
			Tokens:  model.OAuthTokens{AccessToken: "backup-at", RefreshToken: "backup-rt"},
			Status:  model.AccountStatusStandby,
		},
	}
	for _, account := range accounts {
		if err := svc.SaveAccount(account); err != nil {
			t.Fatalf("SaveAccount(%s): %v", account.ID, err)
		}
	}
	if err := svc.SetPrimaryAccount("backup"); err != nil {
		t.Fatalf("SetPrimaryAccount: %v", err)
	}
	if err := svc.UpdateAccountTags("backup", []string{" work ", "work", "fallback"}, "standby"); err != nil {
		t.Fatalf("UpdateAccountTags: %v", err)
	}
	if err := svc.DeleteAccount("primary"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	got := svc.GetAccounts()
	if len(got) != 1 || got[0].ID != "backup" || !got[0].IsActive || !got[0].IsPinned {
		t.Fatalf("unexpected active account: %+v", got)
	}
	if len(got[0].Tags) != 2 || got[0].CustomNote == nil || *got[0].CustomNote != "standby" {
		t.Fatalf("unexpected account metadata: %+v", got[0])
	}

	reloadedConfig, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if persisted := reloadedConfig.Get(); persisted.Language != "zh-CN" || persisted.AccountPoolRelayConfig.Strategy != model.StrategyResetFirst {
		t.Fatalf("config was not persisted: %+v", persisted)
	}
	reloadedAccounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if persisted := reloadedAccounts.GetAccounts(); len(persisted) != 1 || persisted[0].ID != "backup" || !persisted[0].IsActive {
		t.Fatalf("accounts were not persisted: %+v", persisted)
	}
}
