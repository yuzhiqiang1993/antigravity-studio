package model

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

func TestCustomRuntimeModelAllocatorProtectsIssuedSlots(t *testing.T) {
	t.Run("uses free low slots before any retired high slot", func(t *testing.T) {
		cfg := AppConfig{
			Providers:               []Provider{{ID: "p-alive", Enabled: true}},
			CustomRuntimeModelSlots: make(map[string]CustomRuntimeModelSlot),
		}
		// 占满整个高位段 [800, 1650]。
		for i := 800; i <= 1650; i++ {
			cfg.CustomRuntimeModelSlots[fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)] = CustomRuntimeModelSlot{
				ProviderConfigID: "p-alive",
				ProviderModelID:  fmt.Sprintf("alive-%d", i),
			}
		}
		// 删除时间不同的两个历史槽位都要保留。
		cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M920"] = CustomRuntimeModelSlot{
			ProviderConfigID: "p-deleted", ProviderModelID: "old-2", Retired: true, RetiredAt: 200,
		}
		cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M910"] = CustomRuntimeModelSlot{
			ProviderConfigID: "p-deleted", ProviderModelID: "old-1", Retired: true, RetiredAt: 100,
		}

		a := NewCustomRuntimeModelAllocator(&cfg, map[string]bool{"models/MODEL_PLACEHOLDER_M799": true})
		binding := ProviderModelBinding{BindingID: "b-new", ProviderConfigID: "p-alive", ProviderModelID: "new-model"}
		variant := ModelRouteVariant{VariantID: "v-new", BindingID: &binding.BindingID, Kind: ModelVariantDirect}

		got, err := a.Assign(binding, variant, "")
		if err != nil {
			t.Fatalf("Assign failed: %v", err)
		}
		if got != "MODEL_PLACEHOLDER_M798" {
			t.Fatalf("Assign = %q, want first free low slot M798", got)
		}
		if slot := a.Slots[got]; slot.Retired || slot.ProviderConfigID != "p-alive" || slot.ProviderModelID != "new-model" {
			t.Fatalf("unexpected new slot ownership: %+v", slot)
		}
		for id, old := range cfg.CustomRuntimeModelSlots {
			if a.Slots[id] != old {
				t.Fatalf("slot %s changed from %+v to %+v", id, old, a.Slots[id])
			}
		}
	})

	t.Run("exhaustion preserves all slots and still allows the same owner", func(t *testing.T) {
		cfg := AppConfig{
			Providers: []Provider{{ID: "p-alive", Enabled: true}},
			ProviderModelBindings: []ProviderModelBinding{
				{BindingID: "b-active", ProviderConfigID: "p-alive", ProviderModelID: "active-m"},
			},
			ModelRouteVariants: []ModelRouteVariant{
				{VariantID: "v-active", BindingID: strPtr("b-active"), RuntimeModelID: "MODEL_PLACEHOLDER_M801", Kind: ModelVariantDirect},
			},
			CustomRuntimeModelSlots: make(map[string]CustomRuntimeModelSlot),
		}
		for i := 51; i <= 1650; i++ {
			id := fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)
			cfg.CustomRuntimeModelSlots[id] = CustomRuntimeModelSlot{
				ProviderConfigID: "p-alive",
				ProviderModelID:  fmt.Sprintf("retired-%d", i),
				Retired:          true,
				RetiredAt:        int64(1000 + i),
			}
		}
		// M801 为活跃变体，M800 与官方冲突，M802 是其余槽位中最早退役的。
		cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M801"] = CustomRuntimeModelSlot{
			ProviderConfigID: "p-alive", ProviderModelID: "active-m", Retired: false,
		}
		cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M800"] = CustomRuntimeModelSlot{
			ProviderConfigID: "p-alive", ProviderModelID: "official-clash", Retired: true, RetiredAt: 1,
		}
		cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M802"] = CustomRuntimeModelSlot{
			ProviderConfigID: "p-alive", ProviderModelID: "oldest-retired", Retired: true, RetiredAt: 50,
		}

		official := map[string]bool{"MODEL_PLACEHOLDER_M800": true}
		a := NewCustomRuntimeModelAllocator(&cfg, official)
		binding := ProviderModelBinding{BindingID: "b-new", ProviderConfigID: "p-alive", ProviderModelID: "brand-new"}
		variant := ModelRouteVariant{VariantID: "v-new", BindingID: &binding.BindingID, Kind: ModelVariantDirect}

		if got, err := a.Assign(binding, variant, ""); got != "" || err == nil || !strings.Contains(err.Error(), "槽位已耗尽") {
			t.Fatalf("Assign = %q, %v, want exhaustion", got, err)
		}
		if !maps.Equal(a.Slots, cfg.CustomRuntimeModelSlots) {
			t.Fatal("exhaustion changed slot ownership or retirement history")
		}
		if got, err := a.Assign(cfg.ProviderModelBindings[0], cfg.ModelRouteVariants[0], ""); err != nil || got != "MODEL_PLACEHOLDER_M801" {
			t.Fatalf("same owner got %q, %v, want M801", got, err)
		}
	})

	t.Run("marks deleted provider slots retired with timestamp idempotently", func(t *testing.T) {
		cfg := AppConfig{
			Providers: []Provider{{ID: "p-keep", Enabled: true}},
			CustomRuntimeModelSlots: map[string]CustomRuntimeModelSlot{
				"MODEL_PLACEHOLDER_M900": {ProviderConfigID: "p-gone", ProviderModelID: "m-gone"},
			},
		}
		changed, err := MigrateCustomRuntimeModelIDs(&cfg)
		if err != nil || !changed {
			t.Fatalf("MigrateCustomRuntimeModelIDs = (%v, %v), want (true, nil)", changed, err)
		}
		slot := cfg.CustomRuntimeModelSlots["MODEL_PLACEHOLDER_M900"]
		if !slot.Retired || slot.RetiredAt == 0 {
			t.Fatalf("deleted provider slot not retired with timestamp: %+v", slot)
		}
		changed2, err := MigrateCustomRuntimeModelIDs(&cfg)
		if err != nil || changed2 {
			t.Fatalf("second MigrateCustomRuntimeModelIDs = (%v, %v), want (false, nil)", changed2, err)
		}
	})

	t.Run("incomplete reasoning variant records assigned slot to avoid duplicates", func(t *testing.T) {
		bID := "b-1"
		cfg := AppConfig{
			Providers:             []Provider{{ID: "p-1", Enabled: true}},
			ProviderModelBindings: []ProviderModelBinding{{BindingID: bID, ProviderConfigID: "p-1", ProviderModelID: "m-1"}},
		}
		a := NewCustomRuntimeModelAllocator(&cfg)
		v1 := ModelRouteVariant{VariantID: "v-broken-1", BindingID: &bID, Kind: ModelVariantReasoningVariant}
		v2 := ModelRouteVariant{VariantID: "v-broken-2", BindingID: &bID, Kind: ModelVariantReasoningVariant}
		id1, err := a.Assign(cfg.ProviderModelBindings[0], v1, "same-seed")
		if err != nil {
			t.Fatalf("first Assign failed: %v", err)
		}
		if !a.assigned[id1] {
			t.Fatalf("assigned did not record %q for incomplete reasoning variant", id1)
		}
		id2, err := a.Assign(cfg.ProviderModelBindings[0], v2, "same-seed")
		if err != nil {
			t.Fatalf("second Assign failed: %v", err)
		}
		if id1 == id2 {
			t.Fatalf("duplicate slot %q assigned to incomplete reasoning variants", id1)
		}
	})
}

func strPtr(s string) *string { return &s }
