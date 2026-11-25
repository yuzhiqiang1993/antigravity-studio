package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newRelayConfigService(t *testing.T) (*StudioService, *store.AppDataPaths) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := as.SaveAccounts([]model.AccountInfo{
		{ID: "account-a", Profile: model.AccountProfile{Email: "alice@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "alice-at", RefreshToken: "alice-rt"}},
		{ID: "account-b", Profile: model.AccountProfile{Email: "bob@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "bob-at", RefreshToken: "bob-rt"}},
	}); err != nil {
		t.Fatal(err)
	}
	return &StudioService{configStore: cs, accountStore: as, accountPool: pool.NewAccountPool(as, pool.WithConfigStore(cs)), paths: paths}, paths
}

func TestRelayConfigNormalizesAndPersists(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	initial := svc.GetConfig()
	input := model.AccountPoolRelayConfig{Enabled: true, ExcludedAccountIDs: []string{" ALICE@EXAMPLE.INVALID ", "account-a", " account-missing ", ""}}
	if err := svc.SetRelayConfig(input, initial.ConfigRevision); err != nil {
		t.Fatal(err)
	}
	got := svc.GetConfig()
	want := model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 5, RateLimitCooldownSeconds: 60, ExcludedAccountIDs: []string{"account-a", "account-missing"}}
	if !reflect.DeepEqual(got.AccountPoolRelayConfig, want) {
		t.Fatalf("got %+v, want %+v", got.AccountPoolRelayConfig, want)
	}
	if got.ConfigRevision != initial.ConfigRevision+1 {
		t.Fatalf("revision=%d, initial=%d", got.ConfigRevision, initial.ConfigRevision)
	}
	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), got) {
		t.Fatal("disk and committed config differ")
	}
	if svc.accountPool.GetStrategy() != want.Strategy {
		t.Fatal("runtime strategy does not match persisted value")
	}
}

func TestRelayConfigRejectsInvalidAndFailedWrites(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	before := svc.GetConfig()
	for _, invalid := range []model.AccountPoolRelayConfig{
		{Strategy: "UNKNOWN"}, {CandidateMinPercent: 101},
	} {
		if err := svc.SetRelayConfig(invalid, before.ConfigRevision); err == nil {
			t.Fatal("invalid config was accepted")
		}
		if !reflect.DeepEqual(svc.GetConfig(), before) {
			t.Fatal("rejected config changed memory or revision")
		}
	}
	if err := os.Remove(paths.ConfigFile()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths.ConfigFile(), 0700); err != nil {
		t.Fatal(err)
	}
	next := before.AccountPoolRelayConfig
	next.Strategy = model.StrategyRoundRobin
	next.Enabled = false
	if err := svc.SetRelayConfig(next, before.ConfigRevision); err == nil {
		t.Fatal("unwritable config unexpectedly saved")
	}
	if !reflect.DeepEqual(svc.GetConfig(), before) || svc.accountPool.GetStrategy() != before.AccountPoolRelayConfig.Strategy {
		t.Fatal("failed disk write changed memory, revision, or running strategy")
	}
}

func TestSaveConfigRejectsStaleSnapshotAfterRelayUpdate(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	staleTheme := svc.GetConfig()
	staleTheme.ThemeMode = "light"
	relay := staleTheme.AccountPoolRelayConfig
	relay.Enabled = false
	relay.ExcludedAccountIDs = []string{"account-a"}
	if err := svc.SetRelayConfig(relay, staleTheme.ConfigRevision); err != nil {
		t.Fatal(err)
	}
	committed := svc.GetConfig()
	if err := svc.SaveConfig(staleTheme); !errors.Is(err, ErrConfigConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
	if !reflect.DeepEqual(svc.GetConfig(), committed) {
		t.Fatal("stale snapshot overwrote relay config or advanced revision")
	}
	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), committed) {
		t.Fatal("conflict changed persisted configuration")
	}
	fresh := svc.GetConfig()
	fresh.ThemeMode = "light"
	if err := svc.SaveConfig(fresh); err != nil {
		t.Fatalf("fresh save: %v", err)
	}
	got := svc.GetConfig()
	if got.ThemeMode != "light" || !reflect.DeepEqual(got.AccountPoolRelayConfig, committed.AccountPoolRelayConfig) {
		t.Fatal("fresh theme save lost relay update")
	}
}

func TestRelayConfigRejectsStaleRevision(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	stale := svc.GetConfig()
	next := stale.AccountPoolRelayConfig
	next.Strategy = model.StrategyResetFirst
	next.ExcludedAccountIDs = []string{"account-a"}
	if err := svc.SetRelayConfig(next, stale.ConfigRevision); err != nil {
		t.Fatal(err)
	}
	committed := svc.GetConfig()
	before, err := os.ReadFile(paths.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	for _, revision := range []int64{stale.ConfigRevision, 0, -1, committed.ConfigRevision + 1} {
		if err := svc.SetRelayConfig(stale.AccountPoolRelayConfig, revision); !errors.Is(err, ErrConfigConflict) {
			t.Fatalf("revision %d: want conflict, got %v", revision, err)
		}
		if !reflect.DeepEqual(svc.GetConfig(), committed) || svc.accountPool.GetStrategy() != next.Strategy {
			t.Fatal("conflict changed config, revision, or running strategy")
		}
		after, err := os.ReadFile(paths.ConfigFile())
		if err != nil || string(after) != string(before) {
			t.Fatalf("conflict changed config file: %v", err)
		}
	}
}

func TestConcurrentRelayConfigSavesOnlyCommitOneSnapshot(t *testing.T) {
	svc, _ := newRelayConfigService(t)
	snapshot := svc.GetConfig()
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyRoundRobin, model.StrategyResetFirst} {
		go func() {
			draft := snapshot.AccountPoolRelayConfig
			draft.Strategy = strategy
			<-start
			results <- svc.SetRelayConfig(draft, snapshot.ConfigRevision)
		}()
	}
	close(start)
	commits, conflicts := 0, 0
	for range 2 {
		if err := <-results; err == nil {
			commits++
		} else if errors.Is(err, ErrConfigConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	committed := svc.GetConfig()
	if commits != 1 || conflicts != 1 || committed.ConfigRevision != snapshot.ConfigRevision+1 || svc.accountPool.GetStrategy() != committed.AccountPoolRelayConfig.Strategy {
		t.Fatalf("commits=%d conflicts=%d config=%+v", commits, conflicts, committed)
	}
}

func TestConcurrentFullConfigSavesOnlyCommitOneSnapshot(t *testing.T) {
	svc, _ := newRelayConfigService(t)
	snapshot := svc.GetConfig()
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, theme := range []string{"light", "dark"} {
		wg.Add(1)
		go func(theme string) {
			defer wg.Done()
			draft := snapshot
			draft.ThemeMode = theme
			<-start
			results <- svc.SaveConfig(draft)
		}(theme)
	}
	close(start)
	wg.Wait()
	close(results)
	commits, conflicts := 0, 0
	for err := range results {
		if err == nil {
			commits++
		} else if errors.Is(err, ErrConfigConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if commits != 1 || conflicts != 1 || svc.GetConfig().ConfigRevision != snapshot.ConfigRevision+1 {
		t.Fatalf("commits=%d conflicts=%d config=%+v", commits, conflicts, svc.GetConfig())
	}
}

func TestDelayedStrategyApplicationCannotOverwriteNewerCommit(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	first := svc.GetConfig()
	first.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
	if err := svc.SaveConfig(first); err != nil {
		t.Fatal(err)
	}
	staleStrategy := svc.GetConfig().AccountPoolRelayConfig.Strategy
	next := svc.GetConfig().AccountPoolRelayConfig
	next.Strategy = model.StrategyResetFirst
	if err := svc.SetRelayConfig(next, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatal(err)
	}
	committed := svc.GetConfig()
	// 模拟前一次提交的 apply 被挂起，直到较新的提交已经落盘并应用。
	svc.accountPool.SetStrategy(staleStrategy)
	if !reflect.DeepEqual(svc.GetConfig(), committed) || svc.accountPool.GetStrategy() != model.StrategyResetFirst {
		t.Fatal("delayed apply rewrote the committed revision, strategy, or runtime")
	}
	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), committed) {
		t.Fatal("delayed apply changed disk configuration")
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc.accountPool.SetStrategy(staleStrategy)
		}()
	}
	wg.Wait()
	if !reflect.DeepEqual(svc.GetConfig(), committed) || svc.accountPool.GetStrategy() != model.StrategyResetFirst {
		t.Fatal("concurrent stale applies changed the committed strategy")
	}
}

func TestFullConfigSaveUsesRelayNormalizationAndValidation(t *testing.T) {
	svc, _ := newRelayConfigService(t)
	cfg := svc.GetConfig()
	cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: true, Strategy: " reset_first ", ExcludedAccountIDs: []string{" Alice@Example.invalid ", "account-a"}}
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := svc.GetConfig()
	if got.AccountPoolRelayConfig.Strategy != model.StrategyResetFirst || got.AccountPoolRelayConfig.CandidateMinPercent != 5 || got.AccountPoolRelayConfig.RateLimitCooldownSeconds != 60 || !reflect.DeepEqual(got.AccountPoolRelayConfig.ExcludedAccountIDs, []string{"account-a"}) {
		t.Fatalf("full save bypassed normalization: %+v", got.AccountPoolRelayConfig)
	}
	if svc.accountPool.GetStrategy() != model.StrategyResetFirst {
		t.Fatal("full save did not apply committed strategy")
	}
	if got.ConfigRevision != cfg.ConfigRevision+1 {
		t.Fatalf("full save must advance exactly one revision: before=%d after=%d", cfg.ConfigRevision, got.ConfigRevision)
	}
	invalid := got
	invalid.AccountPoolRelayConfig.Strategy = "UNKNOWN"
	if err := svc.SaveConfig(invalid); err == nil {
		t.Fatal("invalid full save accepted")
	}
	if !reflect.DeepEqual(svc.GetConfig(), got) {
		t.Fatal("invalid full save changed committed config")
	}
}

func TestSingleAccountRelayGuardAutoDisablesAndBlocksEnable(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 model.StrategyRoundRobin,
		CandidateMinPercent:      10,
		RateLimitCooldownSeconds: 45,
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("enable with 2 accounts: %v", err)
	}

	// 删除至仅剩 1 个账号时应自动关闭调度并持久化，同时保留原有策略参数。
	if err := svc.DeleteAccount("account-b"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	got := svc.GetConfig()
	if got.AccountPoolRelayConfig.Enabled {
		t.Fatal("relay should auto-disable when only 1 account remains")
	}
	if got.AccountPoolRelayConfig.Strategy != model.StrategyRoundRobin || got.AccountPoolRelayConfig.CandidateMinPercent != 10 {
		t.Fatalf("guard unexpectedly reset relay parameters: %+v", got.AccountPoolRelayConfig)
	}

	// 单账号下禁止通过 SetRelayConfig 或 SaveConfig 打开调度。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyResetFirst}, got.ConfigRevision); !errors.Is(err, ErrRelayRequiresMultipleAccounts) {
		t.Fatalf("SetRelayConfig enabled=true error=%v, want ErrRelayRequiresMultipleAccounts", err)
	}
	fullCfg := svc.GetConfig()
	fullCfg.AccountPoolRelayConfig.Enabled = true
	if err := svc.SaveConfig(fullCfg); !errors.Is(err, ErrRelayRequiresMultipleAccounts) {
		t.Fatalf("SaveConfig enabled=true error=%v, want ErrRelayRequiresMultipleAccounts", err)
	}

	// 单账号下保持 enabled=false 时仍允许保存策略默认值及其他配置项。
	fullCfg = svc.GetConfig()
	fullCfg.ThemeMode = "light"
	fullCfg.AccountPoolRelayConfig.Enabled = false
	fullCfg.AccountPoolRelayConfig.Strategy = model.StrategyResetFirst
	if err := svc.SaveConfig(fullCfg); err != nil {
		t.Fatalf("SaveConfig with enabled=false: %v", err)
	}
	if svc.GetConfig().ThemeMode != "light" || svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatalf("unexpected config after disabled save: %+v", svc.GetConfig())
	}

	// 新增第 2 个账号时保持关闭（不自动打开），但允许用户手动开启。
	if err := svc.SaveAccount(model.AccountInfo{
		ID:      "account-c",
		Profile: model.AccountProfile{Email: "carol@example.invalid"},
		Tokens:  model.OAuthTokens{AccessToken: "carol-at", RefreshToken: "carol-rt"},
	}); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}
	if svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("adding 2nd account must not auto-enable relay")
	}
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyResetFirst}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("enable after adding 2nd account: %v", err)
	}
	if !svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("relay should be enabled with 2 accounts")
	}

	// 即使磁盘旧配置在单账号下为 enabled=true，重启装配时也会自动关闭并落盘。
	if err := svc.DeleteAccount("account-c"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	cs2, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs2.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	as2, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	isolateCloudCodeHosts(t)
	restarted := NewStudioService(cs2, as2, nil, pool.NewAccountPool(as2, pool.WithConfigStore(cs2)), nil, paths)
	t.Cleanup(func() { CloseStudioService(restarted) })
	if restarted.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("NewStudioService must auto-disable single-account relay on startup")
	}
}

func TestRelayPoolEmptyOrHostOnlyAutoDisablesAndBlocksEnable(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	host := model.AccountInfo{
		ID:       "host-acc",
		IsActive: true,
		Status:   model.AccountStatusActive,
		Profile:  model.AccountProfile{Email: "host@example.invalid"},
		Tokens:   model.OAuthTokens{AccessToken: "host-at", RefreshToken: "host-rt"},
	}
	backup := model.AccountInfo{
		ID:      "backup-acc",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "backup@example.invalid"},
		Tokens:  model.OAuthTokens{AccessToken: "backup-at", RefreshToken: "backup-rt"},
	}
	if err := as.SaveAccounts([]model.AccountInfo{host, backup}); err != nil {
		t.Fatal(err)
	}

	bus := NewEventBus()
	ap := pool.NewAccountPool(as, pool.WithConfigStore(cs))
	svc := &StudioService{configStore: cs, accountStore: as, accountPool: ap, eventBus: bus, paths: paths}
	svc.hostAccountSync = account.NewHostAccountSyncService(as, nil, nil, func(_, _ string) {
		svc.enforceRelayAccountCountGuard()
	})
	svc.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, host.Profile.Email)
	qs := NewQuotaService(nil, as, nil, ap, bus)
	qs.onRelayEligibilityChanged = svc.enforceRelayAccountCountGuard
	svc.quotaService = qs

	// 1. 两个账号都在池中：允许开启调度。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:  true,
		Strategy: model.StrategyStickySession,
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("enable with 2 pool members: %v", err)
	}

	// 2. 排除全部账号（账号池 0 个）且仍提交 Enabled=true 时必须被 ErrRelayPoolEmpty 拒绝。
	rev := svc.GetConfig().ConfigRevision
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:            true,
		Strategy:           model.StrategyStickySession,
		ExcludedAccountIDs: []string{host.ID, backup.ID},
	}, rev); !errors.Is(err, ErrRelayPoolEmpty) {
		t.Fatalf("empty pool SetRelayConfig enabled=true err=%v, want ErrRelayPoolEmpty", err)
	}
	// 但提交 Enabled=false 保存排除列表时必须成功，并在 GetSummary 中反映 0 成员和 empty_pool。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:            false,
		Strategy:           model.StrategyStickySession,
		ExcludedAccountIDs: []string{host.ID, backup.ID},
	}, rev); err != nil {
		t.Fatalf("empty pool SetRelayConfig enabled=false: %v", err)
	}
	summary := svc.GetSummary()
	if summary.RelayPoolCount != 0 || summary.RelayPoolDisabledReason != relayDisableReasonEmptyPool {
		t.Fatalf("GetSummary relay pool = (%d, %q), want (0, %q)", summary.RelayPoolCount, summary.RelayPoolDisabledReason, relayDisableReasonEmptyPool)
	}

	// 3. 只排除备用号，仅剩当前宿主自己（host-acc）：禁止开启（ErrRelayHostOnlyPool）。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:            true,
		Strategy:           model.StrategyStickySession,
		ExcludedAccountIDs: []string{backup.ID},
	}, svc.GetConfig().ConfigRevision); !errors.Is(err, ErrRelayHostOnlyPool) {
		t.Fatalf("host-only pool SetRelayConfig enabled=true err=%v, want ErrRelayHostOnlyPool", err)
	}

	// 4. 反例验证：排除当前宿主自己，仅保留非宿主备用号 backup-acc 替宿主代跑，应允许开启。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:            true,
		Strategy:           model.StrategyStickySession,
		ExcludedAccountIDs: []string{host.ID},
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("backup-only relay should stay allowed: %v", err)
	}

	// 5. 当仅剩的池成员成为当前真实运行宿主时，应自动关闭调度。
	svc.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, backup.Profile.Email)
	if svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("relay must auto-disable when the sole pool member becomes active host")
	}

	// 6. 恢复两账号入池并开启调度；随后通过配额快照将非宿主号标记为 IsForbidden，仅剩当前真实宿主自己时应自动关闭。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:  true,
		Strategy: model.StrategyStickySession,
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("re-enable with 2 pool members: %v", err)
	}
	if err := as.SaveQuotaSnapshot(host.ID, model.AccountQuotaSnapshot{AccountID: host.ID, IsForbidden: true}); err != nil {
		t.Fatal(err)
	}
	qs.EmitQuotaUpdated(model.QuotaUpdateEvent{AccountID: host.ID})
	if svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("relay must auto-disable when quota failure leaves only active host in pool")
	}

	// 7. 磁盘遗留全排除 + Enabled=true 时，NewStudioService 启动守卫也必须自动关闭并落盘。
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
			Enabled:            true,
			Strategy:           model.StrategyStickySession,
			ExcludedAccountIDs: []string{host.ID, backup.ID},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reloadedCS, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	reloadedAS, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	isolateCloudCodeHosts(t)
	restarted := NewStudioService(reloadedCS, reloadedAS, nil, pool.NewAccountPool(reloadedAS, pool.WithConfigStore(reloadedCS)), nil, paths)
	t.Cleanup(func() { CloseStudioService(restarted) })
	if restarted.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("NewStudioService must auto-disable empty-pool relay on startup")
	}
}

func TestRelayConfig_ModelDispatchValidation(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accUltra := model.AccountInfo{
		ID:       "ultra-acc",
		IsActive: true,
		Status:   model.AccountStatusActive,
		Profile:  model.AccountProfile{Email: "ultra@example.invalid", Tier: model.TierUltra},
		Tokens:   model.OAuthTokens{AccessToken: "at-1", RefreshToken: "rt-1"},
	}
	accPro := model.AccountInfo{
		ID:      "pro-acc",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "pro@example.invalid", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "at-2", RefreshToken: "rt-2"},
	}
	if err := as.SaveAccounts([]model.AccountInfo{accUltra, accPro}); err != nil {
		t.Fatal(err)
	}

	ap := pool.NewAccountPool(as, pool.WithConfigStore(cs))
	svc := &StudioService{configStore: cs, accountStore: as, accountPool: ap, eventBus: NewEventBus(), paths: paths}

	// 默认状态尚未配置任何模型的优先账号，HasModelDispatchRules 与 ModelDispatchEnabled 均为 false。
	if summary := svc.GetSummary(); summary.HasModelDispatchRules || summary.ModelDispatchEnabled {
		t.Fatalf("expected initial summary (HasRules=false, ModelDispatchEnabled=false), got (%v, %v)", summary.HasModelDispatchRules, summary.ModelDispatchEnabled)
	}

	fallbackFalse := false
	// 1. 无任何模型优先账号规则时，开启独立模型优先账号开关必须返回 ErrModelDispatchRequiresRules；
	//    若开关为关闭状态，允许仅保存全局借用开关等偏好设置。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:               true,
		ModelDispatchEnabled:  true,
		Strategy:              model.StrategyFailoverRelay,
		ModelPriorityFallback: &fallbackFalse,
	}, svc.GetConfig().ConfigRevision); !errors.Is(err, ErrModelDispatchRequiresRules) {
		t.Fatalf("empty model dispatch err = %v, want ErrModelDispatchRequiresRules", err)
	}
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:               true,
		ModelDispatchEnabled:  false,
		Strategy:              model.StrategyFailoverRelay,
		ModelPriorityFallback: &fallbackFalse,
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("disabled model dispatch with empty rules should save cleanly, err = %v", err)
	}
	if summary := svc.GetSummary(); summary.HasModelDispatchRules || summary.ModelDispatchEnabled {
		t.Fatalf("expected empty summary after save, got (%v, %v)", summary.HasModelDispatchRules, summary.ModelDispatchEnabled)
	}

	// 2. 开启模型优先账号独立开关并与 4 选 1 策略（RESET_FIRST）正交组合，同时规范化邮箱和模型系列键。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:               true,
		ModelDispatchEnabled:  true,
		Strategy:              model.StrategyResetFirst,
		ModelPriorityFallback: &fallbackFalse,
		ModelPreferredAccounts: map[string][]string{
			"models/gemini-4-carbon-high": {"ultra@example.invalid"},
		},
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("valid model dispatch SetRelayConfig err = %v", err)
	}

	summary := svc.GetSummary()
	if !summary.ModelDispatchEnabled || !summary.HasModelDispatchRules || summary.Strategy != "重置优先" {
		t.Fatalf("summary = (enabled=%v, rules=%v, strategy=%q), want (true, true, 重置优先)", summary.ModelDispatchEnabled, summary.HasModelDispatchRules, summary.Strategy)
	}

	// 3. 关闭开关或切换调度策略时保留已配置的模型优先账号规则，不破坏用户之前设好的规则。
	cur := svc.GetConfig()
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:                true,
		ModelDispatchEnabled:   false,
		Strategy:               model.StrategyFailoverRelay,
		ModelPriorityFallback:  cur.AccountPoolRelayConfig.ModelPriorityFallback,
		ModelPreferredAccounts: cur.AccountPoolRelayConfig.ModelPreferredAccounts,
	}, cur.ConfigRevision); err != nil {
		t.Fatalf("switch strategy preserving rules err = %v", err)
	}
	after := svc.GetConfig().AccountPoolRelayConfig
	if after.ModelDispatchEnabled || !after.HasModelDispatchRules() || after.Strategy != model.StrategyFailoverRelay || after.AllowModelPriorityFallback() {
		t.Fatalf("expected preserved rules after disabling toggle, got %+v", after)
	}

	// 4. 兼容旧版 payload（strategy=MODEL_DISPATCH + fallback）：有规则时自动开启独立开关，无规则时自动关闭开关并迁移基础策略。
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:                       true,
		Strategy:                      model.StrategyModelDispatch,
		ModelDispatchFallbackStrategy: model.StrategyRoundRobin,
		ModelPreferredAccounts: map[string][]string{
			"gemini-4-carbon": {"ultra-acc"},
		},
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("legacy MODEL_DISPATCH migration err = %v", err)
	}
	migrated := svc.GetConfig().AccountPoolRelayConfig
	if !migrated.ModelDispatchEnabled || migrated.Strategy != model.StrategyRoundRobin || migrated.ModelDispatchFallbackStrategy != "" {
		t.Fatalf("expected legacy migration (enabled=true, strategy=ROUND_ROBIN, empty fallback), got %+v", migrated)
	}

	// 5. 运行时 429 冷却作用域通过 StudioService RPC 准确暴露给前端
	if scopes := svc.GetAccountPoolCooldownScopes(); len(scopes) != 0 {
		t.Fatalf("expected initial cooldown scopes empty, got %+v", scopes)
	}
	svc.accountPool.MarkCooldown("acc-rate-limited", time.Minute, "gemini")
	scopes := svc.GetAccountPoolCooldownScopes()
	if got := scopes["acc-rate-limited"]; len(got) != 1 || got[0] != "gemini" {
		t.Fatalf("GetAccountPoolCooldownScopes = %+v, want acc-rate-limited=[gemini]", scopes)
	}
}

func TestRelayGuardIgnoresTransientErrorSnapshotWithRefreshToken(t *testing.T) {
	svc, _ := newRelayConfigService(t)
	svc.hostAccountSync = account.NewHostAccountSyncService(svc.accountStore, nil, nil)
	svc.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, "alice@example.invalid")
	if err := svc.SetRelayConfig(model.AccountPoolRelayConfig{
		Enabled:  true,
		Strategy: model.StrategyFailoverRelay,
	}, svc.GetConfig().ConfigRevision); err != nil {
		t.Fatalf("enable relay: %v", err)
	}

	transientMsg := "Access Token 续签暂不可用: context deadline exceeded"
	if err := svc.accountStore.SaveQuotaSnapshot("account-b", model.AccountQuotaSnapshot{
		AccountID:    "account-b",
		IsError:      true,
		ErrorMessage: &transientMsg,
	}); err != nil {
		t.Fatal(err)
	}
	svc.enforceRelayAccountCountGuard()
	if !svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("transient error snapshot on refreshable account must not auto-disable global relay")
	}

	revokedMsg := "Refresh Token 无效或已失效 (HTTP 400): {\"error\":\"invalid_grant\"}"
	if err := svc.accountStore.SaveQuotaSnapshot("account-b", model.AccountQuotaSnapshot{
		AccountID:    "account-b",
		IsError:      true,
		ErrorMessage: &revokedMsg,
	}); err != nil {
		t.Fatal(err)
	}
	svc.enforceRelayAccountCountGuard()
	if svc.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("confirmed invalid_grant snapshot leaving only host should auto-disable relay")
	}
}

func TestRelayGuardDoesNotFallbackToStaleIsActiveOnRestartOrHostExit(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "ANTIGRAVITY_DATA_DIR", "GEMINI_DATA_DIR"} {
		t.Setenv(key, home)
	}
	paths := store.NewAppDataPaths(filepath.Join(home, "studio"))
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	// 复现 Issue #40：账号 B 曾通过 Studio 切号被持久化为 is_active=true，
	// 客户端实际登录账号 A，账号池仅保留非宿主账号 B 进行单号代跑。
	accA := model.AccountInfo{
		ID:      "account-a",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "host-a@example.invalid"},
		Tokens:  model.OAuthTokens{AccessToken: "at-a", RefreshToken: "rt-a"},
	}
	accB := model.AccountInfo{
		ID:       "account-b",
		IsActive: true,
		Status:   model.AccountStatusActive,
		Profile:  model.AccountProfile{Email: "backup-b@example.invalid"},
		Tokens:   model.OAuthTokens{AccessToken: "at-b", RefreshToken: "rt-b"},
	}
	if err := as.SaveAccounts([]model.AccountInfo{accA, accB}); err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
			Enabled:            true,
			Strategy:           model.StrategyFailoverRelay,
			ExcludedAccountIDs: []string{accA.ID},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 1. 冷启动重建 StudioService（尚未探测宿主、内存中无活跃宿主邮箱）时，
	// 绝不能回退到过期的 is_active（账号 B）而误关用户的单号代跑配置。
	isolateCloudCodeHosts(t)
	restarted := NewStudioService(cs, as, nil, pool.NewAccountPool(as, pool.WithConfigStore(cs)), nil, paths)
	t.Cleanup(func() { CloseStudioService(restarted) })

	if !restarted.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("startup guard unexpectedly disabled backup-only relay due to stale is_active")
	}
	if summary := restarted.GetSummary(); summary.RelayPoolDisabledReason != "" {
		t.Fatalf("unexpected disable reason before host observation: %q", summary.RelayPoolDisabledReason)
	}
	// 无运行宿主时用户手动保存开启单号代跑也必须被允许。
	cfg := restarted.GetConfig()
	if err := restarted.SetRelayConfig(cfg.AccountPoolRelayConfig, cfg.ConfigRevision); err != nil {
		t.Fatalf("SetRelayConfig failed with stale is_active and no active host: %v", err)
	}

	// 2. 写入 Antigravity App 原生 app_storage.json（账号 A），并模拟 App 2.34+ 运行中但 LS 缺 --csrf_token。
	appStoragePath, err := statedb.ResolveAppStoragePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(appStoragePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appStoragePath, []byte(`{"agy.onboarding.lastLoginUsername":"host-a@example.invalid"}`), 0600); err != nil {
		t.Fatal(err)
	}
	restarted.hostManager.SeedDetectCacheForTest(
		0,
		[]model.HostDetailedStatus{{Type: model.HostTypeApp, IsRunning: true}},
		host.NewHostAccountProbeError(errors.New("LS user status token unavailable")),
	)
	if err := restarted.hostAccountSync.SyncContext(context.Background()); err != nil {
		t.Fatalf("SyncContext with running App 2.34+ and app_storage.json: %v", err)
	}
	if got := restarted.GetHostActiveEmails()[model.HostTypeApp]; got != accA.Profile.Email {
		t.Fatalf("app active email = %q, want %q", got, accA.Profile.Email)
	}
	if !restarted.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("backup-only relay should stay enabled when running host is confirmed as account A")
	}
	// 宿主观测与原生读取绝不得改写 accounts.v1.json 的 Studio 主账号（is_active）。
	if restarted.accountStore.GetActiveAccountID() != accB.ID {
		t.Fatalf("host sync unexpectedly mutated Studio primary account to %q", restarted.accountStore.GetActiveAccountID())
	}

	// 3. 当真实运行宿主变为账号 B（与池内唯一成员相同）时，单宿主保护仍应精准触发并自动关闭调度。
	restarted.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, accB.Profile.Email)
	if restarted.GetConfig().AccountPoolRelayConfig.Enabled {
		t.Fatal("relay must auto-disable when confirmed running host matches the sole pool member")
	}
	if summary := restarted.GetSummary(); summary.RelayPoolDisabledReason != relayDisableReasonHostOnlyPool {
		t.Fatalf("RelayPoolDisabledReason = %q, want %q", summary.RelayPoolDisabledReason, relayDisableReasonHostOnlyPool)
	}
}
