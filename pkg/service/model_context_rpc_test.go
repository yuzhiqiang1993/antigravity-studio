package service

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestGetOfficialCatalogAndResolveModelContextProfiles(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	probe := catalog.NewProbe(network.NewRegistry())

	rawCatalog := `{
		"models": {
			"gemini-4-argon-medium": {
				"displayName": "Gemini 4 Argon (Medium)",
				"recommended": true,
				"maxTokens": 1048576,
				"maxOutputTokens": 65536,
				"model": "MODEL_PLACEHOLDER_M418",
				"modelExperiments": {
					"experiments": {
						"CASCADE_USE_EXPERIMENT_CHECKPOINTER": {
							"stringValue": "{\"enabled\":true,\"max_token_limit\":\"256000\",\"token_threshold\":\"50000\",\"max_output_tokens\":\"32768\"}"
						}
					}
				}
			}
		}
	}`
	if err := probe.SetRawCatalog(rawCatalog, nil); err != nil {
		t.Fatalf("SetRawCatalog failed: %v", err)
	}

	// 写入自定义 BYOK 模型（200K 物理上限）+ 官方模型自定义压缩策略（400K 工作线）。
	byokWindow := int64(200_000)
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{
			{ID: "p-custom", Name: "Custom", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true},
		}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{
			{
				BindingID:        "b-custom-200k",
				ProviderConfigID: "p-custom",
				ProviderModelID:  "custom-200k",
				DisplayName:      "Custom 200K",
				Source:           "byok",
				Enabled:          true,
				TokenLimits: model.ModelTokenLimits{
					ContextWindow: &byokWindow,
				},
			},
		}
		cfg.CompressionPolicyAssignments = []model.ModelCompressionPolicyAssignment{
			{
				TargetType: model.CompressionTargetOfficialCatalog,
				TargetID:   "gemini-4-argon-high",
				Policy: model.ModelCompressionPolicy{
					Enabled:         true,
					MaxTokenLimit:   400_000,
					TokenThreshold:  320_000,
					MaxOutputTokens: 32_768,
				},
			},
		}
		return nil
	}); err != nil {
		t.Fatalf("update config failed: %v", err)
	}

	svc := &StudioService{
		configStore:  cfgStore,
		catalogProbe: probe,
	}

	snap := svc.GetOfficialCatalog()
	if len(snap.Models) != 1 {
		t.Fatalf("expected 1 catalog model, got %d", len(snap.Models))
	}
	prof := snap.Models[0].EffectiveContextProfile
	if prof == nil {
		t.Fatalf("expected EffectiveContextProfile to be populated on catalog model")
	}
	if prof.WorkingLimit != 400_000 || prof.PhysicalLimit != 1_048_576 || prof.CompressionThreshold != 320_000 || prof.LimitKind != "custom_compression" {
		t.Fatalf("unexpected official catalog EffectiveContextProfile: %+v", *prof)
	}

	profiles := svc.ResolveModelContextProfiles([]string{"gemini-4-argon-medium", "custom-200k", "unknown-model[1m]"})
	if got := profiles["custom-200k"]; got.WorkingLimit != 200_000 || got.PhysicalLimit != 200_000 || got.LimitKind != "physical" {
		t.Fatalf("unexpected BYOK profile: %+v", got)
	}
	if got := profiles["gemini-4-argon-medium"]; got.WorkingLimit != 400_000 || got.LimitKind != "custom_compression" {
		t.Fatalf("unexpected official resolved profile: %+v", got)
	}
	if got := profiles["unknown-model[1m]"]; got.WorkingLimit != 1_000_000 || got.LimitKind != "physical" {
		t.Fatalf("unexpected bracket-suffix fallback profile: %+v", got)
	}
}
