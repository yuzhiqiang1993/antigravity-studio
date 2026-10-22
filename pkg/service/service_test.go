package service

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestNewStudioServiceConstructionIsInert(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountPool := pool.NewAccountPool(
		accountStore,
		pool.WithConfigStore(configStore),
		pool.WithQuotaStore(store.NewAccountQuotaStore(accountStore)),
	)
	bus := NewEventBus()
	pricing := store.NewPricingCatalogFromJSON(nil)

	svc := NewStudioServiceWithDependencies(
		configStore,
		accountStore,
		nil,
		accountPool,
		nil,
		StudioServiceDependencies{Paths: paths, EventBus: bus, PricingCatalog: pricing},
	)
	if svc.started || svc.closed || svc.lifecycleCtx != nil || svc.lifecycleCancel != nil {
		t.Fatalf("constructor changed lifecycle state: started=%v closed=%v ctx=%v", svc.started, svc.closed, svc.lifecycleCtx)
	}
	if svc.hostWatcher != nil || svc.hostReconcilerStop != nil {
		t.Fatal("constructor started host background work")
	}
	if svc.prunerStopCh == nil {
		t.Fatal("constructor did not initialize pruner stop channel")
	}
	select {
	case <-svc.prunerStopCh:
		t.Fatal("constructor closed pruner stop channel")
	default:
	}
	if svc.paths != paths || svc.eventBus != bus || svc.pricingCatalog != pricing {
		t.Fatal("constructor did not retain injected process dependencies")
	}
	if svc.quotaService == nil || svc.quotaService.refresher == nil || svc.quotaPoller == nil {
		t.Fatal("constructor did not assemble the shared quota refresh pipeline")
	}

	svc.Close()

	legacy := NewStudioService(configStore, nil, nil, nil, nil, paths)
	if legacy.paths != paths || legacy.usageRepo != nil {
		t.Fatal("legacy constructor compatibility or inert construction regressed")
	}
	legacy.Close()
}

func TestStudioServiceStartCloseIdempotent(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewStudioServiceWithDependencies(
		configStore,
		nil,
		nil,
		nil,
		nil,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       NewEventBus(),
			PricingCatalog: store.NewPricingCatalogFromJSON(nil),
		},
	)

	StartStudioService(svc)
	firstCtx := svc.lifecycleCtx
	if !svc.started || firstCtx == nil {
		t.Fatal("Start did not initialize lifecycle")
	}
	StartStudioService(svc)
	if svc.lifecycleCtx != firstCtx {
		t.Fatal("second Start replaced lifecycle context")
	}

	closed := make(chan struct{}, 2)
	for range 2 {
		go func() {
			svc.Close()
			closed <- struct{}{}
		}()
	}
	for range 2 {
		select {
		case <-closed:
		case <-time.After(2 * time.Second):
			t.Fatal("Close did not complete")
		}
	}
	select {
	case <-firstCtx.Done():
	default:
		t.Fatal("Close did not cancel lifecycle context")
	}
	select {
	case <-svc.prunerStopCh:
	default:
		t.Fatal("Close did not close pruner stop channel")
	}

	StartStudioService(svc)
	if svc.lifecycleCtx != firstCtx {
		t.Fatal("Start after Close restarted service")
	}
}

func TestSessionBroadcasterLifecycleIsIdempotent(t *testing.T) {
	broadcaster := NewSessionBroadcaster(proxy.NewInFlightRegistry(), NewEventBus())
	broadcaster.Stop()
	broadcaster.Start()
	broadcaster.Start()
	broadcaster.Stop()
	broadcaster.Stop()
	broadcaster.Start()
	broadcaster.Stop()

	broadcaster.mu.Lock()
	defer broadcaster.mu.Unlock()
	if broadcaster.stopCh != nil || broadcaster.doneCh != nil || broadcaster.stopping {
		t.Fatalf("broadcaster did not fully stop: %+v", broadcaster)
	}
}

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
