package catalog

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func hashedTestRuntimeModelID(seed string) string {
	return fmt.Sprintf("MODEL_PLACEHOLDER_M%d", 800+int(model.FNV1a32(seed)%200))
}

func TestSynchronizeProviderModelsKeepsBindingIdentityAndProviderIsolation(t *testing.T) {
	otherBinding := model.ProviderModelBinding{
		BindingID: "binding-other", ProviderConfigID: "provider-other", ProviderModelID: "other-model", Enabled: true,
	}
	otherBindingID := otherBinding.BindingID
	otherVariant := model.ModelRouteVariant{
		VariantID: "variant-other", BindingID: &otherBindingID,
		CatalogModelID: "catalog-other", RuntimeModelID: "1000", Enabled: true,
	}
	cfg := model.AppConfig{
		ProviderModelBindings: []model.ProviderModelBinding{otherBinding},
		ModelRouteVariants:    []model.ModelRouteVariant{otherVariant},
	}
	provider := model.Provider{ID: "provider-main", Protocol: model.ProtocolGeminiGenerateContent, Enabled: true}
	selected := []model.ProviderModelBinding{{
		BindingID: "binding-main", ProviderConfigID: "stale-provider", ProviderModelID: "gemini-main", Enabled: true,
		Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Levels: map[string]jsonwire.Value{
			"low": jsonwire.Value(`{}`), "high": jsonwire.Value(`{}`),
		}}},
	}}

	first, err := SynchronizeProviderModels(&cfg, provider, selected)
	if err != nil {
		t.Fatalf("SynchronizeProviderModels: %v", err)
	}
	if len(first.ProviderModelBindings) != 2 || len(first.ModelRouteVariants) != 3 {
		t.Fatalf("synchronized bindings/variants = %d/%d", len(first.ProviderModelBindings), len(first.ModelRouteVariants))
	}
	if !reflect.DeepEqual(first.ProviderModelBindings[0], otherBinding) || !reflect.DeepEqual(first.ModelRouteVariants[0], otherVariant) {
		t.Fatal("synchronizing one provider changed another provider's binding or variant")
	}

	mainBinding := first.ProviderModelBindings[1]
	if mainBinding.BindingID != "binding-main" || mainBinding.ProviderConfigID != provider.ID {
		t.Fatalf("main binding identity = %+v", mainBinding)
	}
	seenVariantIDs := map[string]bool{}
	seenCatalogIDs := map[string]bool{}
	seenRuntimeIDs := map[string]bool{otherVariant.RuntimeModelID: true}
	for _, variant := range first.ModelRouteVariants[1:] {
		if variant.BindingID == nil || *variant.BindingID != mainBinding.BindingID {
			t.Fatalf("variant is not bound to %q: %+v", mainBinding.BindingID, variant)
		}
		if seenVariantIDs[variant.VariantID] || seenCatalogIDs[variant.CatalogModelID] || seenRuntimeIDs[variant.RuntimeModelID] {
			t.Fatalf("variant identities are not unique: %+v", variant)
		}
		seenVariantIDs[variant.VariantID] = true
		seenCatalogIDs[variant.CatalogModelID] = true
		seenRuntimeIDs[variant.RuntimeModelID] = true
	}

	cfg.ProviderModelBindings = first.ProviderModelBindings
	cfg.ModelRouteVariants = first.ModelRouteVariants
	second, err := SynchronizeProviderModels(&cfg, provider, []model.ProviderModelBinding{mainBinding})
	if err != nil {
		t.Fatalf("repeat SynchronizeProviderModels: %v", err)
	}
	if !reflect.DeepEqual(second, first) {
		t.Fatalf("repeated synchronization changed stable identities:\nfirst:  %+v\nsecond: %+v", first, second)
	}
}

func TestSynchronizeProviderModelsReservesSelectedBindingBeforeAddingAnother(t *testing.T) {
	provider := model.Provider{ID: "provider"}
	added := model.ProviderModelBinding{BindingID: "new", ProviderModelID: "new-model"}
	kept := model.ProviderModelBinding{BindingID: "saved", ProviderConfigID: provider.ID, ProviderModelID: "kept-model"}
	removed := model.ProviderModelBinding{BindingID: "removed", ProviderConfigID: provider.ID, ProviderModelID: "removed-model"}
	// 新模型的首选槽位已属于稍后才处理的存量绑定。
	reserved := hashedTestRuntimeModelID(provider.ID + "\x00" + added.ProviderModelID)
	cfg := model.AppConfig{
		ProviderModelBindings: []model.ProviderModelBinding{removed, kept},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "removed-route", BindingID: &removed.BindingID},
			{VariantID: "kept-route", BindingID: &kept.BindingID, RuntimeModelID: reserved},
		},
	}
	selected := []model.ProviderModelBinding{
		added,
		{BindingID: "replacement", ProviderModelID: kept.ProviderModelID},
		{BindingID: "duplicate", ProviderModelID: added.ProviderModelID},
	}
	got, err := SynchronizeProviderModels(&cfg, provider, selected)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ProviderModelBindings) != 2 || got.ProviderModelBindings[0].BindingID != added.BindingID || got.ProviderModelBindings[1].BindingID != kept.BindingID {
		t.Fatalf("unexpected bindings: %+v", got.ProviderModelBindings)
	}
	variants := got.ModelRouteVariants
	if len(variants) != 2 || variants[0].RuntimeModelID == reserved || variants[1].RuntimeModelID != reserved || variants[1].VariantID != "kept-route" {
		t.Fatalf("unexpected routes: %+v", variants)
	}
}

func TestSynchronizeProviderModelsPreservesRemovedReasoningSlots(t *testing.T) {
	provider := model.Provider{ID: "provider", Protocol: model.ProtocolOpenAIChatCompletions}
	binding := model.ProviderModelBinding{BindingID: "binding", ProviderConfigID: provider.ID, ProviderModelID: "reasoning", Enabled: true}
	cfg := model.AppConfig{}
	syncLevels := func(levels ...string) map[string]string {
		t.Helper()
		binding.Capabilities.Reasoning.Levels = make(map[string]jsonwire.Value)
		for _, level := range levels {
			binding.Capabilities.Reasoning.Levels[level] = jsonwire.Value(`{}`)
		}
		res, err := SynchronizeProviderModels(&cfg, provider, []model.ProviderModelBinding{binding})
		if err != nil {
			t.Fatal(err)
		}
		cfg.ProviderModelBindings = res.ProviderModelBindings
		cfg.ModelRouteVariants = res.ModelRouteVariants
		cfg.CustomRuntimeModelSlots = res.CustomRuntimeModelSlots
		ids := make(map[string]string)
		for _, variant := range cfg.ModelRouteVariants {
			ids[*variant.ReasoningProfile.Level] = variant.RuntimeModelID
		}
		return ids
	}
	original := syncLevels("low", "high")
	changed := syncLevels("medium", "high")
	if changed["high"] != original["high"] || slices.Contains([]string{original["low"], original["high"]}, changed["medium"]) {
		t.Fatalf("reasoning variants reused another variant's slot: from %v to %v", original, changed)
	}
	if restored := syncLevels("low", "high"); !reflect.DeepEqual(restored, original) {
		t.Fatalf("restored reasoning variants have slots %v, want %v", restored, original)
	}
}

func TestSynchronizeProviderModelsFailsWhenActiveSlotsFillThePool(t *testing.T) {
	provider := model.Provider{ID: "provider"}
	binding := model.ProviderModelBinding{BindingID: "new", ProviderModelID: "new"}
	cfg := model.AppConfig{
		Providers:               []model.Provider{provider},
		CustomRuntimeModelSlots: make(map[string]model.CustomRuntimeModelSlot),
	}
	for i := 51; i <= 1650; i++ {
		cfg.CustomRuntimeModelSlots[fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)] = model.CustomRuntimeModelSlot{
			ProviderConfigID: provider.ID, ProviderModelID: fmt.Sprintf("active-%d", i),
		}
	}
	if _, err := SynchronizeProviderModels(&cfg, provider, []model.ProviderModelBinding{binding}); err == nil || !strings.Contains(err.Error(), "槽位已耗尽") {
		t.Fatalf("expected exhaustion, got %v", err)
	}
	if len(cfg.CustomRuntimeModelSlots) != 1600 || len(cfg.ModelRouteVariants) != 0 || len(cfg.ProviderModelBindings) != 0 {
		t.Fatal("allocation modified the input during exhaustion")
	}
}

func TestSynchronizeProviderModelsPreservesRetiredSlotsWhenPoolFull(t *testing.T) {
	provider := model.Provider{ID: "provider"}
	binding := model.ProviderModelBinding{BindingID: "new", ProviderModelID: "new"}
	cfg := model.AppConfig{
		Providers:               []model.Provider{provider},
		CustomRuntimeModelSlots: make(map[string]model.CustomRuntimeModelSlot),
	}
	for i := 51; i <= 1650; i++ {
		retiredAt := int64(2000 + i)
		if i == 888 {
			retiredAt = 100
		}
		cfg.CustomRuntimeModelSlots[fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)] = model.CustomRuntimeModelSlot{
			ProviderConfigID: provider.ID, ProviderModelID: fmt.Sprintf("removed-%d", i), Retired: true, RetiredAt: retiredAt,
		}
	}
	oldest := cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M888"]
	res, err := SynchronizeProviderModels(&cfg, provider, []model.ProviderModelBinding{binding})
	if err == nil || !strings.Contains(err.Error(), "槽位已耗尽") {
		t.Fatalf("expected exhaustion despite retired slots, got %v", err)
	}
	if !reflect.DeepEqual(res, ProviderSyncResult{}) || cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M888"] != oldest {
		t.Fatal("failed sync returned a partial result or replaced the oldest retired slot")
	}
}

func TestCustomRuntimeModelIDHighRangeDescendingAndDynamicAvoidance(t *testing.T) {
	provider := model.Provider{ID: "provider-ds", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}
	selected := []model.ProviderModelBinding{{
		BindingID: "binding-ds", ProviderConfigID: provider.ID, ProviderModelID: "deepseek-v4.1-flash", Enabled: true,
		Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Levels: map[string]jsonwire.Value{
			"low": jsonwire.Value(`{}`), "medium": jsonwire.Value(`{}`), "high": jsonwire.Value(`{}`),
		}}},
	}}
	officialOccupied := map[string]bool{
		"MODEL_PLACEHOLDER_M403": true,
		"MODEL_PLACEHOLDER_M999": true,
	}
	primarySeed := provider.ID + "\x00" + selected[0].ProviderModelID
	officialOccupied[hashedTestRuntimeModelID(primarySeed)] = true

	cfg := model.AppConfig{}
	res, err := SynchronizeProviderModels(&cfg, provider, selected, officialOccupied)
	if err != nil {
		t.Fatalf("SynchronizeProviderModels: %v", err)
	}
	if len(res.ModelRouteVariants) != 3 {
		t.Fatalf("variants len = %d, want 3", len(res.ModelRouteVariants))
	}

	seen := map[string]bool{}
	for _, v := range res.ModelRouteVariants {
		if officialOccupied[v.RuntimeModelID] {
			t.Fatalf("variant collided with official runtime id: %s", v.RuntimeModelID)
		}
		rawSlot, ok := strings.CutPrefix(v.RuntimeModelID, "MODEL_PLACEHOLDER_M")
		slot, convErr := strconv.Atoi(rawSlot)
		if !ok || convErr != nil || slot < 800 || slot >= 1000 {
			t.Fatalf("runtime id %q outside preferred high range [800, 1000)", v.RuntimeModelID)
		}
		if seen[v.RuntimeModelID] {
			t.Fatalf("duplicate runtime id %q", v.RuntimeModelID)
		}
		seen[v.RuntimeModelID] = true
	}
	// 首选散列槽位与 M999 均被官方占用后，倒序分配应依次命中 M998, M997, M996
	wantDescending := []string{"MODEL_PLACEHOLDER_M998", "MODEL_PLACEHOLDER_M997", "MODEL_PLACEHOLDER_M996"}
	for i, want := range wantDescending {
		if res.ModelRouteVariants[i].RuntimeModelID != want {
			t.Fatalf("variant[%d].RuntimeModelID = %q, want %q", i, res.ModelRouteVariants[i].RuntimeModelID, want)
		}
	}

	// 验证未来官方新增占用 M997 时，MigrateCustomRuntimeModelIDs 仅迁移冲突项且二次调用幂等
	cfg.ProviderModelBindings = res.ProviderModelBindings
	cfg.ModelRouteVariants = res.ModelRouteVariants
	officialOccupied["MODEL_PLACEHOLDER_M997"] = true
	effective := model.ResolveEffectiveRuntimeModelIDs(&cfg, officialOccupied)
	if cfg.ModelRouteVariants[1].RuntimeModelID != "MODEL_PLACEHOLDER_M997" {
		t.Fatal("read-only runtime ID resolution changed the configuration")
	}
	if changed, err := model.MigrateCustomRuntimeModelIDs(&cfg, officialOccupied); err != nil || !changed {
		t.Fatalf("expected migration when official catalog occupies M997: changed=%t err=%v", changed, err)
	}
	if cfg.ModelRouteVariants[0].RuntimeModelID != "MODEL_PLACEHOLDER_M998" ||
		cfg.ModelRouteVariants[2].RuntimeModelID != "MODEL_PLACEHOLDER_M996" ||
		officialOccupied[cfg.ModelRouteVariants[1].RuntimeModelID] {
		t.Fatalf("unexpected post-migration runtime ids: %+v", cfg.ModelRouteVariants)
	}
	for _, variant := range cfg.ModelRouteVariants {
		if effective[variant.VariantID] != variant.RuntimeModelID {
			t.Fatalf("resolved and migrated IDs differ for %q", variant.VariantID)
		}
	}
	if changed, err := model.MigrateCustomRuntimeModelIDs(&cfg, officialOccupied); err != nil || changed {
		t.Fatalf("expected idempotent migration: changed=%t err=%v", changed, err)
	}
}

func TestSynchronizeGPTFastPreservesOrdinaryRoutes(t *testing.T) {
	provider := model.Provider{ID: "provider", Name: "OpenAI", Protocol: model.ProtocolOpenAIResponses, Enabled: true}
	cfg := model.AppConfig{Providers: []model.Provider{provider}}
	binding := model.ProviderModelBinding{
		BindingID: "bind", ProviderModelID: "openai/gpt-6.2-sol", DisplayName: "Sol", Enabled: true,
		Capabilities: model.ModelCapabilities{
			Roles:     []string{model.ModelRoleAgent},
			Reasoning: model.ReasoningCapability{Levels: map[string]jsonwire.Value{"high": "", "low": ""}},
		},
	}
	save := func(showFast bool, count int) []model.ModelRouteVariant {
		t.Helper()
		binding.ShowFast = showFast
		result, err := SynchronizeProviderModels(&cfg, provider, []model.ProviderModelBinding{binding})
		if err != nil {
			t.Fatal(err)
		}
		cfg.ProviderModelBindings, cfg.ModelRouteVariants = result.ProviderModelBindings, result.ModelRouteVariants
		cfg.CustomRuntimeModelSlots = result.CustomRuntimeModelSlots
		if len(cfg.ProviderModelBindings) != 1 || len(cfg.ModelRouteVariants) != count ||
			len(model.ResolveEffectiveRuntimeModelIDs(&cfg)) != count {
			t.Fatalf("unexpected routes: %+v", result)
		}
		if changed, err := model.MigrateCustomRuntimeModelIDs(&cfg); changed || err != nil {
			t.Fatalf("unexpected migration: changed=%v err=%v", changed, err)
		}
		return cfg.ModelRouteVariants
	}

	original := save(false, 2)
	both := save(true, 4)
	if !reflect.DeepEqual(both[:2], original) || !both[2].Fast || !strings.HasSuffix(both[2].CatalogModelID, "-fast-high") ||
		both[2].DisplayName != "Sol Fast (HIGH)" || both[2].RuntimeModelID == original[0].RuntimeModelID {
		t.Fatalf("unexpected Fast routes: %+v", both)
	}
	_, groups := buildLocalCatalogEntriesForContainer(&cfg, catalogDocument{}, nil, false)
	if len(groups) != 2 || groups[0].DisplayName != "Sol · OpenAI" || groups[1].DisplayName != "Sol Fast · OpenAI" ||
		groups[1].GroupKey != groups[0].GroupKey+"-fast" || !reflect.DeepEqual(groups[1].Levels, groups[0].Levels) {
		t.Fatalf("unexpected picker groups: %+v", groups)
	}
	if !reflect.DeepEqual(save(true, 4), both) || !reflect.DeepEqual(save(false, 2), original) ||
		!reflect.DeepEqual(save(true, 4), both) {
		t.Fatal("toggling Fast changed saved route identities")
	}
	for _, invalid := range []struct{ protocol, id string }{
		{model.ProtocolAnthropicMessages, "gpt-5.4"}, {model.ProtocolOpenAIChatCompletions, "claude-opus-5-5"},
		{model.ProtocolOpenAIResponses, "gpt-image-1"}, {model.ProtocolOpenAIChatCompletions, "gpt-4o-realtime-preview"},
	} {
		provider.Protocol, binding.ProviderModelID = invalid.protocol, invalid.id
		if _, err := SynchronizeProviderModels(&cfg, provider, []model.ProviderModelBinding{binding}); err == nil {
			t.Fatalf("accepted Fast for %+v", invalid)
		}
	}
}

func TestSynchronizeProviderModelsUsesOfficialXHighSuffixAndMigratesLegacy(t *testing.T) {
	provider := model.Provider{ID: "prov-magpie", Name: "Magpie", Protocol: model.ProtocolOpenAIResponses, Enabled: true}
	supported := true
	binding := model.ProviderModelBinding{
		BindingID: "bind-neon", ProviderConfigID: provider.ID, ProviderModelID: "ai-studio/gemini-4-neon",
		DisplayName: "Gemini 4 Neon", Enabled: true,
		Capabilities: model.ModelCapabilities{
			Roles: []model.ModelRole{model.ModelRoleAgent},
			Reasoning: model.ReasoningCapability{
				Supported: &supported,
				Levels: map[string]jsonwire.Value{
					"low":    jsonwire.Value(`{"kind":"effort","value":"low"}`),
					"medium": jsonwire.Value(`{"kind":"effort","value":"medium"}`),
					"high":   jsonwire.Value(`{"kind":"effort","value":"high"}`),
					"x_high": jsonwire.Value(`{"kind":"effort","value":"xhigh"}`),
				},
			},
		},
	}

	// 1. 新建变体使用官方一致的 -xhigh 后缀，groupedModels 输出 thinkingSuffix="xhigh"。
	freshCfg := model.AppConfig{Providers: []model.Provider{provider}}
	fresh, err := SynchronizeProviderModels(&freshCfg, provider, []model.ProviderModelBinding{binding})
	if err != nil {
		t.Fatalf("SynchronizeProviderModels fresh: %v", err)
	}
	var xhighVariant model.ModelRouteVariant
	for _, v := range fresh.ModelRouteVariants {
		if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil && *v.ReasoningProfile.Level == model.ReasoningLevelXHigh {
			xhighVariant = v
		}
	}
	if !strings.HasSuffix(xhighVariant.CatalogModelID, "-xhigh") || strings.HasSuffix(xhighVariant.CatalogModelID, "-x-high") {
		t.Fatalf("fresh x_high CatalogModelID = %q, want suffix -xhigh", xhighVariant.CatalogModelID)
	}
	freshCfg.ProviderModelBindings = fresh.ProviderModelBindings
	freshCfg.ModelRouteVariants = fresh.ModelRouteVariants
	_, groups := buildLocalCatalogEntriesForContainer(&freshCfg, catalogDocument{}, nil, false)
	if len(groups) != 1 || len(groups[0].Levels) != 4 || groups[0].Levels[3].Suffix != "xhigh" {
		t.Fatalf("unexpected grouped thinking suffixes: %+v", groups)
	}

	// 2. 存量 -x-high 变体同步时迁为 -xhigh，同时保持原 VariantID 和 RuntimeModelID 不变。
	lvXHigh := model.ReasoningLevelXHigh
	legacyCatalogID := strings.TrimSuffix(xhighVariant.CatalogModelID, "-xhigh") + "-x-high"
	legacyCfg := model.AppConfig{
		Providers:             []model.Provider{provider},
		ProviderModelBindings: []model.ProviderModelBinding{binding},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID:        "variant-legacy-x-high",
			BindingID:        &binding.BindingID,
			CatalogModelID:   legacyCatalogID,
			RuntimeModelID:   "MODEL_PLACEHOLDER_M912",
			DisplayName:      "Gemini 4 Neon (Extra High)",
			Kind:             model.ModelVariantReasoningVariant,
			ReasoningProfile: &model.ReasoningProfile{Level: &lvXHigh},
			Enabled:          true,
		}},
	}
	migrated, err := SynchronizeProviderModels(&legacyCfg, provider, []model.ProviderModelBinding{binding})
	if err != nil {
		t.Fatalf("SynchronizeProviderModels legacy: %v", err)
	}
	var gotLegacy model.ModelRouteVariant
	for _, v := range migrated.ModelRouteVariants {
		if v.VariantID == "variant-legacy-x-high" {
			gotLegacy = v
		}
	}
	if gotLegacy.CatalogModelID != xhighVariant.CatalogModelID || gotLegacy.RuntimeModelID != "MODEL_PLACEHOLDER_M912" {
		t.Fatalf("legacy x_high variant after sync = %+v, want catalog=%q runtime=MODEL_PLACEHOLDER_M912", gotLegacy, xhighVariant.CatalogModelID)
	}
}
