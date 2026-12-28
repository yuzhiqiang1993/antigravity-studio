package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestConfigRevisionCommitsOnlyWithSuccessfulPersistence(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	first := cs.Get()
	if first.ConfigRevision != 1 {
		t.Fatalf("initial revision=%d", first.ConfigRevision)
	}
	if !reflect.DeepEqual(cs.GetRelayConfig(), first.AccountPoolRelayConfig) {
		t.Fatal("initial relay snapshot does not match committed config")
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.Language = "en-US"
		cfg.AccountPoolRelayConfig.Strategy = model.StrategyStickySession
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"account-a"}
		cfg.ComposerHUD = model.ComposerHUDConfig{AutoInject: true, OptimizeModel: "custom-model"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	committed := cs.Get()
	if committed.ConfigRevision != first.ConfigRevision+1 {
		t.Fatalf("revision=%d", committed.ConfigRevision)
	}
	relay := cs.GetRelayConfig()
	if !reflect.DeepEqual(relay, committed.AccountPoolRelayConfig) {
		t.Fatal("successful update did not publish relay snapshot")
	}
	if !reflect.DeepEqual(cs.GetComposerConfig(), committed.ComposerHUD) {
		t.Fatal("successful update did not publish composer config")
	}
	relay.ExcludedAccountIDs[0] = "caller-mutated"
	if !reflect.DeepEqual(cs.GetRelayConfig(), committed.AccountPoolRelayConfig) || !reflect.DeepEqual(cs.Get(), committed) {
		t.Fatal("relay snapshot retained a caller slice reference")
	}
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), committed) {
		t.Fatal("revision or data changed on reload")
	}
	if !reflect.DeepEqual(reloaded.GetRelayConfig(), committed.AccountPoolRelayConfig) {
		t.Fatal("load did not publish relay snapshot")
	}
	if !reflect.DeepEqual(reloaded.GetComposerConfig(), committed.ComposerHUD) {
		t.Fatal("load did not publish composer config")
	}
	if err := os.Remove(paths.ConfigFile()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths.ConfigFile(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.Language = "zh-CN"
		cfg.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs[0] = "failed-write"
		cfg.ComposerHUD.OptimizeModel = "failed-write"
		return nil
	}); err == nil {
		t.Fatal("write unexpectedly succeeded")
	}
	if !reflect.DeepEqual(cs.Get(), committed) {
		t.Fatal("failed write advanced revision or published data")
	}
	if !reflect.DeepEqual(cs.GetRelayConfig(), committed.AccountPoolRelayConfig) {
		t.Fatal("failed write published relay snapshot")
	}
	if !reflect.DeepEqual(cs.GetComposerConfig(), committed.ComposerHUD) {
		t.Fatal("failed write published composer config")
	}
}

func TestGetRelayConfigReadsCommittedSnapshotWhileUpdateBlocked(t *testing.T) {
	cs, err := NewConfigStore(NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	committed := cs.GetRelayConfig()
	committedComposer := cs.GetComposerConfig()
	mutating := make(chan struct{})
	resume := make(chan struct{})
	updated := make(chan error, 1)
	go func() {
		updated <- cs.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
			cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"account-a"}
			cfg.ComposerHUD.OptimizeModel = "custom-model"
			close(mutating)
			<-resume
			return nil
		})
	}()
	<-mutating
	read := make(chan model.AccountPoolRelayConfig, 1)
	composerRead := make(chan model.ComposerHUDConfig, 1)
	go func() { read <- cs.GetRelayConfig() }()
	go func() { composerRead <- cs.GetComposerConfig() }()
	select {
	case got := <-read:
		if !reflect.DeepEqual(got, committed) {
			t.Errorf("uncommitted relay snapshot: %+v, want %+v", got, committed)
		}
	case <-time.After(5 * time.Second):
		t.Error("relay snapshot read blocked on config update")
	}
	select {
	case got := <-composerRead:
		if !reflect.DeepEqual(got, committedComposer) {
			t.Errorf("uncommitted composer config: %+v, want %+v", got, committedComposer)
		}
	case <-time.After(5 * time.Second):
		t.Error("composer config read blocked on config update")
	}
	close(resume)
	if err := <-updated; err != nil {
		t.Fatal(err)
	}
	if got := cs.GetRelayConfig(); got.Strategy != model.StrategyRoundRobin || !reflect.DeepEqual(got.ExcludedAccountIDs, []string{"account-a"}) {
		t.Fatalf("successful update did not publish relay snapshot: %+v", got)
	}
	if got := cs.GetComposerConfig(); got.OptimizeModel != "custom-model" {
		t.Fatalf("successful update did not publish composer config: %+v", got)
	}
}

func TestLoadMigratesLegacyGatewayPortButKeepsExplicitChoice(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	if err := os.WriteFile(paths.ConfigFile(), []byte(`{"go_proxy_port":8345}`), 0600); err != nil {
		t.Fatal(err)
	}
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if port := cs.Get().GoProxyPort; port != model.DefaultGoProxyPort {
		t.Fatalf("unversioned default not migrated: %d", port)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.GoProxyPort = previousDefaultGoProxyPort
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := cs.Get()
	reopened, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Get(); got.GoProxyPort != before.GoProxyPort || got.ConfigRevision != before.ConfigRevision {
		t.Fatalf("explicit port migrated again: port=%d revision=%d", got.GoProxyPort, got.ConfigRevision)
	}
}

func TestLoadMigratesLegacyRelayDefaultsWithoutChangingEnablement(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	if err := os.MkdirAll(paths.RootDir(), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := DefaultAppConfig()
	legacy.ConfigRevision = 17
	legacy.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: false, ExcludedAccountIDs: []string{"  account-a  ", "account-a", ""}}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), data, 0600); err != nil {
		t.Fatal(err)
	}
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := cs.Get()
	if got.ConfigRevision != 18 || got.AccountPoolRelayConfig.Enabled || got.AccountPoolRelayConfig.Strategy != model.StrategyFailoverRelay || got.AccountPoolRelayConfig.CandidateMinPercent != 5 || got.AccountPoolRelayConfig.RateLimitCooldownSeconds != 60 || !reflect.DeepEqual(got.AccountPoolRelayConfig.ExcludedAccountIDs, []string{"account-a"}) {
		t.Fatalf("legacy config not normalized: %+v", got)
	}
	if !reflect.DeepEqual(cs.GetRelayConfig(), got.AccountPoolRelayConfig) {
		t.Fatal("migration did not publish normalized relay snapshot")
	}
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), got) {
		t.Fatal("migration was not persisted or repeated on reload")
	}
}

func TestLoadMigratesLegacyModelDispatchFallbackStrategy(t *testing.T) {
	t.Run("preserves valid fallback strategy", func(t *testing.T) {
		paths := NewAppDataPaths(t.TempDir())
		if err := os.MkdirAll(paths.RootDir(), 0700); err != nil {
			t.Fatal(err)
		}
		raw := `{"config_revision":3,"go_proxy_port":8321,"quota_background_interval_seconds":1800,"account_pool_relay_config":{"enabled":true,"strategy":"MODEL_DISPATCH","model_dispatch_fallback_strategy":"ROUND_ROBIN","candidate_min_percent":5,"rate_limit_cooldown_seconds":60}}`
		if err := os.WriteFile(paths.ConfigFile(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		cs, err := NewConfigStore(paths)
		if err != nil {
			t.Fatal(err)
		}
		if got := cs.Get().AccountPoolRelayConfig.Strategy; got != model.StrategyRoundRobin {
			t.Fatalf("migrated strategy = %q, want %q", got, model.StrategyRoundRobin)
		}
		reloaded, err := NewConfigStore(paths)
		if err != nil {
			t.Fatal(err)
		}
		if got := reloaded.Get().AccountPoolRelayConfig.Strategy; got != model.StrategyRoundRobin {
			t.Fatalf("reloaded strategy = %q, want %q", got, model.StrategyRoundRobin)
		}
	})

	t.Run("falls back to default when legacy fallback invalid", func(t *testing.T) {
		paths := NewAppDataPaths(t.TempDir())
		if err := os.MkdirAll(paths.RootDir(), 0700); err != nil {
			t.Fatal(err)
		}
		raw := `{"config_revision":3,"go_proxy_port":8321,"quota_background_interval_seconds":1800,"account_pool_relay_config":{"enabled":true,"strategy":"MODEL_DISPATCH","model_dispatch_fallback_strategy":"UNKNOWN","candidate_min_percent":5,"rate_limit_cooldown_seconds":60}}`
		if err := os.WriteFile(paths.ConfigFile(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		cs, err := NewConfigStore(paths)
		if err != nil {
			t.Fatal(err)
		}
		if got := cs.Get().AccountPoolRelayConfig.Strategy; got != model.StrategyFailoverRelay {
			t.Fatalf("migrated strategy = %q, want %q", got, model.StrategyFailoverRelay)
		}
	})
}

func TestLoadMigratesLegacyPlaceholderRuntimeModelIDs(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	if err := os.MkdirAll(paths.RootDir(), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := DefaultAppConfig()
	legacy.ConfigRevision = 5
	b1, b2 := "b-hy3", "b-ds"
	legacy.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: b1, ProviderConfigID: "p-hy3", ProviderModelID: "hy3"}}
	legacy.ModelRouteVariants = []model.ModelRouteVariant{
		{VariantID: "v-hy3", BindingID: &b1, CatalogModelID: "byok-hy3", RuntimeModelID: "MODEL_PLACEHOLDER_M400", Kind: model.ModelVariantDirect, Enabled: true},
		{VariantID: "v-ds-low", BindingID: &b2, CatalogModelID: "byok-ds-low", RuntimeModelID: "MODEL_PLACEHOLDER_M403", Kind: model.ModelVariantReasoningVariant, Enabled: true},
		{VariantID: "v-explicit", BindingID: &b2, CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model", Kind: model.ModelVariantDirect, Enabled: true},
	}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), data, 0600); err != nil {
		t.Fatal(err)
	}

	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := cs.Get()
	if got.ConfigRevision != 6 {
		t.Fatalf("ConfigRevision = %d, want 6", got.ConfigRevision)
	}
	if got.ModelRouteVariants[0].RuntimeModelID == "MODEL_PLACEHOLDER_M400" ||
		got.ModelRouteVariants[1].RuntimeModelID == "MODEL_PLACEHOLDER_M403" ||
		got.ModelRouteVariants[0].RuntimeModelID == got.ModelRouteVariants[1].RuntimeModelID {
		t.Fatalf("legacy 400..599 slots were not migrated: %+v", got.ModelRouteVariants)
	}
	if got.ModelRouteVariants[2].RuntimeModelID != "studio-custom-model" {
		t.Fatalf("non-placeholder explicit runtime id changed: %q", got.ModelRouteVariants[2].RuntimeModelID)
	}
	if old := got.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M400"]; !old.Retired || old.ProviderModelID != "hy3" {
		t.Fatalf("legacy slot ownership was not retained: %+v", old)
	}
	if len(got.CustomRuntimeModelSlots) != 2 || got.CustomRuntimeModelSlots[got.ModelRouteVariants[0].RuntimeModelID].ProviderModelID != "hy3" {
		t.Fatalf("unexpected inferred ownership: %+v", got.CustomRuntimeModelSlots)
	}

	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), got) {
		t.Fatal("runtime id migration was not persisted or not idempotent on reload")
	}
}

func TestLoadMigratesLegacyXHighCatalogIDsAndReferences(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	if err := os.MkdirAll(paths.RootDir(), 0700); err != nil {
		t.Fatal(err)
	}
	lvXHigh := model.ReasoningLevelXHigh
	lvHigh := model.ReasoningLevelHigh
	bNeon, bConflict := "b-neon", "b-conflict"
	oldID := "byok-ai-studio-gemini-4-neon-668a7c76-x-high"
	newID := "byok-ai-studio-gemini-4-neon-668a7c76-xhigh"
	oldFastID := "byok-gpt-6-2-sol-8fd78ebf-fast-x-high"
	newFastID := "byok-gpt-6-2-sol-8fd78ebf-fast-xhigh"
	conflictOld := "byok-dup-12345678-x-high"
	conflictExisting := "byok-dup-12345678-xhigh"

	legacy := DefaultAppConfig()
	legacy.ConfigRevision = 9
	legacy.Providers = []model.Provider{{ID: "prov-magpie", Enabled: true}}
	legacy.ProviderModelBindings = []model.ProviderModelBinding{
		{BindingID: bNeon, ProviderConfigID: "prov-magpie", ProviderModelID: "ai-studio/gemini-4-neon", Enabled: true},
		{BindingID: bConflict, ProviderConfigID: "prov-magpie", ProviderModelID: "dup", Enabled: true},
	}
	legacy.ModelRouteVariants = []model.ModelRouteVariant{
		{VariantID: "v-neon-high", BindingID: &bNeon, CatalogModelID: "byok-ai-studio-gemini-4-neon-668a7c76-high", RuntimeModelID: "MODEL_PLACEHOLDER_M901", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvHigh}, Enabled: true},
		{VariantID: "v-neon-x-high", BindingID: &bNeon, CatalogModelID: oldID, RuntimeModelID: "MODEL_PLACEHOLDER_M902", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvXHigh}, Enabled: true},
		{VariantID: "v-fast-x-high", BindingID: &bNeon, CatalogModelID: oldFastID, RuntimeModelID: "MODEL_PLACEHOLDER_M903", Fast: true, Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvXHigh}, Enabled: true},
		{VariantID: "v-conflict-old", BindingID: &bConflict, CatalogModelID: conflictOld, RuntimeModelID: "MODEL_PLACEHOLDER_M904", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvXHigh}, Enabled: true},
		{VariantID: "v-conflict-new", BindingID: &bConflict, CatalogModelID: conflictExisting, RuntimeModelID: "MODEL_PLACEHOLDER_M905", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvHigh}, Enabled: true},
	}
	legacy.AITitleModel = oldID
	legacy.ComposerHUD.OptimizeModel = oldFastID
	legacy.SubagentModelPolicy = model.SubagentModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: new(oldID),
		RoleRules: []model.SubagentRoleRule{
			{ID: "r1", Match: "research", Mode: model.SubagentModelModeCustom, ModelID: new(oldFastID), Enabled: true},
		},
	}
	legacy.PolicyGuardianModelPolicy = model.PolicyGuardianModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: new(oldID),
	}
	legacy.CompressionPolicyAssignments = []model.ModelCompressionPolicyAssignment{{
		TargetType: model.CompressionTargetModelRoute,
		TargetID:   "v-neon-x-high",
		Policy:     model.ModelCompressionPolicy{Enabled: true, CheckpointModel: oldID},
	}}

	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), data, 0600); err != nil {
		t.Fatal(err)
	}

	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := cs.Get()
	if got.ConfigRevision != 10 {
		t.Fatalf("ConfigRevision = %d, want 10", got.ConfigRevision)
	}
	if got.ModelRouteVariants[1].CatalogModelID != newID ||
		got.ModelRouteVariants[1].VariantID != "v-neon-x-high" ||
		got.ModelRouteVariants[1].RuntimeModelID != "MODEL_PLACEHOLDER_M902" {
		t.Fatalf("unexpected migrated neon variant: %+v", got.ModelRouteVariants[1])
	}
	if got.ModelRouteVariants[2].CatalogModelID != newFastID ||
		got.ModelRouteVariants[2].RuntimeModelID != "MODEL_PLACEHOLDER_M903" {
		t.Fatalf("unexpected migrated fast variant: %+v", got.ModelRouteVariants[2])
	}
	if got.ModelRouteVariants[3].CatalogModelID != conflictOld {
		t.Fatalf("conflicting variant should remain unchanged, got %+v", got.ModelRouteVariants[3])
	}
	if got.AITitleModel != newID ||
		got.ComposerHUD.OptimizeModel != newFastID ||
		*got.SubagentModelPolicy.ModelID != newID ||
		*got.SubagentModelPolicy.RoleRules[0].ModelID != newFastID ||
		*got.PolicyGuardianModelPolicy.ModelID != newID ||
		got.CompressionPolicyAssignments[0].Policy.CheckpointModel != newID {
		t.Fatalf("references were not updated: title=%q opt=%q sub=%q rule=%q guard=%q cp=%q",
			got.AITitleModel, got.ComposerHUD.OptimizeModel,
			*got.SubagentModelPolicy.ModelID, *got.SubagentModelPolicy.RoleRules[0].ModelID,
			*got.PolicyGuardianModelPolicy.ModelID, got.CompressionPolicyAssignments[0].Policy.CheckpointModel)
	}

	// 二次加载幂等，不重复写盘推进 revision。
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), got) {
		t.Fatal("legacy x-high catalog migration was not persisted or not idempotent on reload")
	}
}

func TestConfigStoreRepairsZeroedCompressionPolicyOnLoad(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	legacy := DefaultAppConfig()
	legacy.ConfigRevision = 5
	legacy.CompressionPolicyAssignments = []model.ModelCompressionPolicyAssignment{{
		TargetType: model.CompressionTargetProviderBinding,
		TargetID:   "binding-1",
		Policy: model.ModelCompressionPolicy{
			Enabled:          true,
			MaxOverheadRatio: "0.0",
			MovingWindowSize: "0.0",
			RetryConfig:      model.CustomModelCheckpointRetryConfig{ExponentialMultiplier: 1},
			MaxTokenLimit:    280000,
			TokenThreshold:   252000,
			MaxOutputTokens:  16384,
		},
	}}
	raw, err := json.MarshalIndent(legacy, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomically(paths.ConfigFile(), raw, true); err != nil {
		t.Fatal(err)
	}
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := cs.Get()
	p := got.CompressionPolicyAssignments[0].Policy
	if got.ConfigRevision != 6 || p.MaxOverheadRatio != "0.30" || p.MovingWindowSize != "1" || p.MaxUserRequests != 10 ||
		!p.IncludeConversationLog || !p.IncludeArtifactSnapshots || p.RetryConfig.InitialSleepDurationMs != 1000 || p.RetryConfig.ExponentialMultiplier != 2 ||
		p.MaxTokenLimit != 280000 || p.TokenThreshold != 252000 {
		t.Fatalf("unexpected repaired config policy on load: rev=%d policy=%+v", got.ConfigRevision, p)
	}
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Get().ConfigRevision != 6 {
		t.Fatalf("expected idempotent reload without revision bump, got %d", reloaded.Get().ConfigRevision)
	}
}

func TestSaveRejectsExhaustedRuntimeSlotsWithoutCommitting(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	before := cs.Get()
	diskBefore, err := os.ReadFile(paths.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	draft := cs.Get()
	draft.Providers = []model.Provider{{ID: "p-active", Enabled: true}}
	draft.CustomRuntimeModelSlots = make(map[string]model.CustomRuntimeModelSlot)
	for i := 51; i <= 1650; i++ {
		draft.CustomRuntimeModelSlots[fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)] = model.CustomRuntimeModelSlot{
			ProviderConfigID: "p-active",
			ProviderModelID:  fmt.Sprintf("model-%d", i),
		}
	}
	// 先分配一个有效别名，再遇到缺槽的变体，防止发布一部分配置。
	draft.ModelRouteVariants = []model.ModelRouteVariant{
		{VariantID: "named", RuntimeModelID: "named-model"},
		{VariantID: "missing"},
	}
	if err := cs.Save(draft); err == nil {
		t.Fatal("save succeeded despite exhausted runtime slots")
	}
	diskAfter, err := os.ReadFile(paths.ConfigFile())
	if err != nil || !bytes.Equal(diskBefore, diskAfter) || !reflect.DeepEqual(cs.Get(), before) {
		t.Fatalf("failed slot allocation changed committed configuration: %v", err)
	}
}

func TestSaveNeverReassignsIssuedRuntimeSlotToAnotherOwner(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	const issued, free = "MODEL_PLACEHOLDER_M800", "MODEL_PLACEHOLDER_M1650"
	cfg := cs.Get()
	cfg.CustomRuntimeModelSlots = make(map[string]model.CustomRuntimeModelSlot)
	for i := 51; i < 1650; i++ {
		cfg.CustomRuntimeModelSlots[fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)] = model.CustomRuntimeModelSlot{
			ProviderConfigID: "old", ProviderModelID: fmt.Sprint(i), Retired: true, RetiredAt: int64(i),
		}
	}
	if err := cs.Save(cfg); err != nil {
		t.Fatal(err)
	}

	// 草稿的路由和槽位表同时声明 M800 属于新模型，保存时必须改用唯一的空槽。
	binding := model.ProviderModelBinding{BindingID: "b", ProviderConfigID: "new", ProviderModelID: "m"}
	owner := model.CustomRuntimeModelSlot{ProviderConfigID: binding.ProviderConfigID, ProviderModelID: binding.ProviderModelID}
	draft := cs.Get()
	draft.Providers = []model.Provider{{ID: binding.ProviderConfigID}}
	draft.ProviderModelBindings = []model.ProviderModelBinding{binding}
	draft.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "v", BindingID: &binding.BindingID, RuntimeModelID: issued}}
	draft.CustomRuntimeModelSlots[issued] = owner
	if err := cs.Save(draft); err != nil {
		t.Fatal(err)
	}
	before := cs.Get()
	if before.CustomRuntimeModelSlots[issued] != cfg.CustomRuntimeModelSlots[issued] ||
		before.ModelRouteVariants[0].RuntimeModelID != free || before.CustomRuntimeModelSlots[free] != owner {
		t.Fatalf("unexpected slots: M800=%+v M1650=%+v", before.CustomRuntimeModelSlots[issued], before.CustomRuntimeModelSlots[free])
	}

	// 只把现用槽标记为退役，也需要先分配替代槽，耗尽时不能写盘。
	diskBefore, err := os.ReadFile(paths.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	draft = cs.Get()
	owner.Retired = true
	draft.CustomRuntimeModelSlots[free] = owner
	if err := cs.Save(draft); err == nil || !strings.Contains(err.Error(), "槽位已耗尽") {
		t.Fatalf("expected exhaustion when retiring active slot on full pool, got %v", err)
	}
	diskAfter, err := os.ReadFile(paths.ConfigFile())
	if err != nil || !bytes.Equal(diskBefore, diskAfter) || !reflect.DeepEqual(cs.Get(), before) {
		t.Fatalf("failed slot-only save changed committed configuration: %v", err)
	}
}

func TestLoadDoesNotPolluteReloadedConfigWithStaleMemorySlots(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{{ID: "p-mem", Enabled: true}}
		cfg.CustomRuntimeModelSlots = map[string]model.CustomRuntimeModelSlot{
			"MODEL_PLACEHOLDER_M955": {ProviderConfigID: "p-mem", ProviderModelID: "stale-in-memory"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 用一份需要迁移写盘的新磁盘配置覆盖文件（不含 M955）。
	fresh := DefaultAppConfig()
	fresh.ConfigRevision = 2
	fresh.QuotaBackgroundIntervalSeconds = 0
	raw, err := json.Marshal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), raw, 0600); err != nil {
		t.Fatal(err)
	}

	loaded, err := cs.Load(t.Context())
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if _, polluted := loaded.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M955"]; polluted {
		t.Fatalf("load polluted reloaded config with stale memory slot: %+v", loaded.CustomRuntimeModelSlots)
	}
	reopened, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if _, polluted := reopened.Get().CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M955"]; polluted {
		t.Fatalf("load persisted stale memory slot to disk: %+v", reopened.Get().CustomRuntimeModelSlots)
	}
}

func BenchmarkComposerConfigRead(b *testing.B) {
	cs, err := NewConfigStore(NewAppDataPaths(b.TempDir()))
	if err != nil {
		b.Fatal(err)
	}
	cfg := DefaultAppConfig()
	cfg.ComposerHUD.OptimizeModel = "custom-model"
	cfg.ProviderModelBindings = make([]model.ProviderModelBinding, 1000)
	for i := range cfg.ProviderModelBindings {
		cfg.ProviderModelBindings[i].Capabilities.InputModalities = []string{"text", "image"}
		cfg.ProviderModelBindings[i].Capabilities.OutputModalities = []string{"text"}
	}
	if err := cs.Save(cfg); err != nil {
		b.Fatal(err)
	}
	b.Run("full_config", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if got := model.NormalizeComposerHUDConfig(cs.Get().ComposerHUD); got.OptimizeModel != "custom-model" {
				b.Fatal(got)
			}
		}
	})
	b.Run("composer_value", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if got := model.NormalizeComposerHUDConfig(cs.GetComposerConfig()); got.OptimizeModel != "custom-model" {
				b.Fatal(got)
			}
		}
	})
}

func TestOnboardingFlagFreshInstallVsLegacyConfig(t *testing.T) {
	// 1. 全新安装：config.v2.json 不存在时，默认尚未完成首次欢迎引导。
	freshPaths := NewAppDataPaths(t.TempDir())
	fresh, err := NewConfigStore(freshPaths)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Get().HasCompletedOnboarding {
		t.Fatalf("expected HasCompletedOnboarding=false on fresh install")
	}

	// 2. 老版本配置升级：磁盘已有 config.v2.json 但缺省该字段时，不重复弹窗打扰老用户。
	legacyPaths := NewAppDataPaths(t.TempDir())
	if err := os.WriteFile(legacyPaths.ConfigFile(), []byte(`{"schema_version":2,"go_proxy_port":8321}`), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy, err := NewConfigStore(legacyPaths)
	if err != nil {
		t.Fatal(err)
	}
	if !legacy.Get().HasCompletedOnboarding {
		t.Fatalf("expected HasCompletedOnboarding=true when upgrading legacy config without field")
	}
}

func TestModelConfigRetainsOpenJSONAcrossDrafts(t *testing.T) {
	raw := []byte(`{"binding_id":"b","tokenizer":{"future":[0.5,true,null],"encoding":"cl100k_base"},"capabilities":{"reasoning":{"levels":{"high":{"value":8192.0,"kind":"budget_tokens"},"off":null}}}}`)
	var binding model.ProviderModelBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		t.Fatal(err)
	}
	clear(raw)
	draft := cloneProviderModelBindings([]model.ProviderModelBinding{binding})
	delete(draft[0].Capabilities.Reasoning.Levels, "high")
	saved, err := json.Marshal(binding)
	if err != nil || !bytes.Contains(saved, []byte(`"levels":{"high":{"kind":"budget_tokens","value":8192},"off":null}`)) ||
		!bytes.Contains(saved, []byte(`"tokenizer":{"encoding":"cl100k_base","future":[0.5,true,null]}`)) {
		t.Fatalf("model config changed after editing draft: %s %v", saved, err)
	}
}

func BenchmarkCloneProviderModelConfig(b *testing.B) {
	const binding = `{"tokenizer":{"encoding":"cl100k_base","extensions":["v1",12]},"capabilities":{"reasoning":{"levels":{"low":{"kind":"effort","value":"low"},"high":{"kind":"effort","value":"high"}}}}}`
	const variant = `{"reasoning_profile":{"mapping":{"kind":"effort","value":"high"},"level":"high"}}`
	var cfg model.AppConfig
	for range 64 {
		var provider model.ProviderModelBinding
		var route model.ModelRouteVariant
		if err := json.Unmarshal([]byte(binding), &provider); err != nil {
			b.Fatal(err)
		}
		if err := json.Unmarshal([]byte(variant), &route); err != nil {
			b.Fatal(err)
		}
		cfg.ProviderModelBindings = append(cfg.ProviderModelBindings, provider)
		cfg.ModelRouteVariants = append(cfg.ModelRouteVariants, route)
	}
	b.ReportAllocs()
	for b.Loop() {
		draft := cloneAppConfigStruct(cfg)
		if len(draft.ProviderModelBindings[0].Capabilities.Reasoning.Levels) != 2 || len(draft.ModelRouteVariants) != 64 {
			b.Fatal("incomplete config clone")
		}
	}
}
