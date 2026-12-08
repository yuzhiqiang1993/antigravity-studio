package requestctx

import (
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestWorkingLimitConfirmationAfterCatalogRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identity.json")
	physical := int64(1_000_000)
	item := model.OfficialCatalogModel{CatalogModelID: "sample-model", ContextWindow: &physical}
	store.NewOfficialIdentityRegistry(file).LearnFromCatalogModels([]model.OfficialCatalogModel{item})
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(store.NewOfficialIdentityRegistry(file)))
	ids := []string{item.CatalogModelID}
	cold := ResolveModelContextProfile(ids, nil, nil)
	if cold.WorkingLimitConfirmed || cold.PhysicalLimit != physical || cold.WorkingLimit != physical {
		t.Fatalf("identity only: %+v", cold)
	}
	binding := model.ProviderModelBinding{Source: "official", ProviderModelID: item.CatalogModelID, TokenLimits: model.ModelTokenLimits{ContextWindow: &physical}}
	bindingOnly := ResolveModelContextProfile(ids, &model.AppConfig{ProviderModelBindings: []model.ProviderModelBinding{binding}}, nil)
	if bindingOnly.WorkingLimitConfirmed || bindingOnly.PhysicalLimit != physical {
		t.Fatalf("official binding only: %+v", bindingOnly)
	}
	warm := ResolveModelContextProfileWithCatalogModels(ids, nil, []model.OfficialCatalogModel{item}, nil)
	if !warm.WorkingLimitConfirmed || warm.WorkingLimit != physical {
		t.Fatalf("full catalog: %+v", warm)
	}
	cfg := &model.AppConfig{CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{{
		TargetType: model.CompressionTargetOfficialCatalog,
		TargetID:   item.CatalogModelID,
		Policy: model.ModelCompressionPolicy{
			Enabled:         true,
			MaxTokenLimit:   200_000,
			TokenThreshold:  50_000,
			MaxOutputTokens: 8192,
		},
	}}}
	custom := ResolveModelContextProfile(ids, cfg, nil)
	if !custom.WorkingLimitConfirmed || custom.WorkingLimit != 200000 || custom.CompressionThreshold != 50000 {
		t.Fatalf("configured compression: %+v", custom)
	}
	cfg.CompressionPolicyAssignments[0].Policy.Enabled = false
	disabled := ResolveModelContextProfile(ids, cfg, nil)
	if !disabled.WorkingLimitConfirmed || disabled.WorkingLimit != physical {
		t.Fatalf("disabled compression: %+v", disabled)
	}
}
