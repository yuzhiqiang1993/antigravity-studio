package model

import (
	"reflect"
	"testing"
)

func TestAcceptedIDsPreserveAllModelIdentities(t *testing.T) {
	variant := ModelRouteVariant{
		VariantID:      "route",
		RuntimeModelID: "models/gpt-4o[128k]",
		CatalogModelID: "models/catalog-gpt-4o",
	}
	want := []string{"route", "gpt-4o[128k]", "gpt-4o", "catalog-gpt-4o"}
	if got := AcceptedIDs(variant); !reflect.DeepEqual(got, want) {
		t.Fatalf("AcceptedIDs() = %v, want %v", got, want)
	}
}

func TestSynchronizeProviderModelsKeepsBindingIdentityAndProviderIsolation(t *testing.T) {
	otherBinding := ProviderModelBinding{
		BindingID: "binding-other", ProviderConfigID: "provider-other", ProviderModelID: "other-model", Enabled: true,
	}
	otherBindingID := otherBinding.BindingID
	otherVariant := ModelRouteVariant{
		VariantID: "variant-other", BindingID: &otherBindingID,
		CatalogModelID: "catalog-other", RuntimeModelID: "1000", Enabled: true,
	}
	cfg := AppConfig{
		ProviderModelBindings: []ProviderModelBinding{otherBinding},
		ModelRouteVariants:    []ModelRouteVariant{otherVariant},
	}
	provider := Provider{ID: "provider-main", Protocol: ProtocolGeminiGenerateContent, Enabled: true}
	selected := []ProviderModelBinding{{
		BindingID: "binding-main", ProviderConfigID: "stale-provider", ProviderModelID: "gemini-main", Enabled: true,
		Capabilities: ModelCapabilities{Reasoning: ReasoningCapability{Levels: map[string]any{
			"low": map[string]any{}, "high": map[string]any{},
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
	second, err := SynchronizeProviderModels(&cfg, provider, []ProviderModelBinding{mainBinding})
	if err != nil {
		t.Fatalf("repeat SynchronizeProviderModels: %v", err)
	}
	if !reflect.DeepEqual(second, first) {
		t.Fatalf("repeated synchronization changed stable identities:\nfirst:  %+v\nsecond: %+v", first, second)
	}
}

func TestSynchronizeProviderModelsReservesSelectedBindingBeforeAddingAnother(t *testing.T) {
	provider := Provider{ID: "provider"}
	added := ProviderModelBinding{BindingID: "new", ProviderModelID: "new-model"}
	kept := ProviderModelBinding{BindingID: "saved", ProviderConfigID: provider.ID, ProviderModelID: "kept-model"}
	removed := ProviderModelBinding{BindingID: "removed", ProviderConfigID: provider.ID, ProviderModelID: "removed-model"}
	// 新模型的首选槽位已属于稍后才处理的存量绑定。
	reserved := hashedRuntimeModelID(provider.ID + "\x00" + added.ProviderModelID)
	cfg := AppConfig{
		ProviderModelBindings: []ProviderModelBinding{removed, kept},
		ModelRouteVariants: []ModelRouteVariant{
			{VariantID: "removed-route", BindingID: &removed.BindingID},
			{VariantID: "kept-route", BindingID: &kept.BindingID, RuntimeModelID: reserved},
		},
	}
	selected := []ProviderModelBinding{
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

func TestCustomRuntimeModelIDHighRangeDescendingAndDynamicAvoidance(t *testing.T) {
	provider := Provider{ID: "provider-ds", Protocol: ProtocolOpenAIChatCompletions, Enabled: true}
	selected := []ProviderModelBinding{{
		BindingID: "binding-ds", ProviderConfigID: provider.ID, ProviderModelID: "deepseek-v4.1-flash", Enabled: true,
		Capabilities: ModelCapabilities{Reasoning: ReasoningCapability{Levels: map[string]any{
			"low": map[string]any{}, "medium": map[string]any{}, "high": map[string]any{},
		}}},
	}}
	officialOccupied := map[string]bool{
		"MODEL_PLACEHOLDER_M403": true,
		"MODEL_PLACEHOLDER_M999": true,
	}
	primarySeed := provider.ID + "\x00" + selected[0].ProviderModelID
	officialOccupied[hashedRuntimeModelID(primarySeed)] = true

	cfg := AppConfig{}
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
		slot, ok := parsePlaceholderSlot(v.RuntimeModelID)
		if !ok || slot < customRuntimeIDPreferredStart || slot >= customRuntimeIDPreferredEnd {
			t.Fatalf("runtime id %q outside preferred high range [%d, %d)", v.RuntimeModelID, customRuntimeIDPreferredStart, customRuntimeIDPreferredEnd)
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
	effective := ResolveEffectiveRuntimeModelIDs(cfg.ModelRouteVariants, officialOccupied)
	if cfg.ModelRouteVariants[1].RuntimeModelID != "MODEL_PLACEHOLDER_M997" {
		t.Fatal("read-only runtime ID resolution changed the configuration")
	}
	if !MigrateCustomRuntimeModelIDs(&cfg, officialOccupied) {
		t.Fatal("expected migration when official catalog occupies M997")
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
	if MigrateCustomRuntimeModelIDs(&cfg, officialOccupied) {
		t.Fatal("MigrateCustomRuntimeModelIDs must be idempotent")
	}
}
