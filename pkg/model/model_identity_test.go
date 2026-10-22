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
