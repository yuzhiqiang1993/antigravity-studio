package requestctx

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestWorkingLimitConfirmationAfterCatalogRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identity.json")
	physical := int64(1_000_000)
	item := model.OfficialCatalogModel{CatalogModelID: "sample-model", ContextWindow: &physical}
	store.NewOfficialIdentityRegistry(file).LearnFromCatalogModels([]model.OfficialCatalogModel{item})
	reg := store.NewOfficialIdentityRegistry(file)
	ids := []string{item.CatalogModelID}
	cold := ResolveModelContextProfile(reg, ids, nil, nil)
	if cold.WorkingLimitConfirmed || cold.PhysicalLimit != physical || cold.WorkingLimit != physical {
		t.Fatalf("identity only: %+v", cold)
	}
	binding := model.ProviderModelBinding{Source: "official", ProviderModelID: item.CatalogModelID, TokenLimits: model.ModelTokenLimits{ContextWindow: &physical}}
	bindingOnly := ResolveModelContextProfile(reg, ids, &model.AppConfig{ProviderModelBindings: []model.ProviderModelBinding{binding}}, nil)
	if bindingOnly.WorkingLimitConfirmed || bindingOnly.PhysicalLimit != physical {
		t.Fatalf("official binding only: %+v", bindingOnly)
	}
	warm := ResolveModelContextProfileWithCatalogModels(reg, ids, nil, []model.OfficialCatalogModel{item}, nil)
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
	custom := ResolveModelContextProfile(reg, ids, cfg, nil)
	if !custom.WorkingLimitConfirmed || custom.WorkingLimit != 200000 || custom.CompressionThreshold != 50000 {
		t.Fatalf("configured compression: %+v", custom)
	}
	cfg.CompressionPolicyAssignments[0].Policy.Enabled = false
	disabled := ResolveModelContextProfile(reg, ids, cfg, nil)
	if !disabled.WorkingLimitConfirmed || disabled.WorkingLimit != physical {
		t.Fatalf("disabled compression: %+v", disabled)
	}
}

// 模拟一份包含多种模型变体的已发布目录。建立索引与探针不计入单次查询。
func BenchmarkResolveCatalogContext(b *testing.B) {
	var body strings.Builder
	body.WriteString(`{"models":{`)
	for i := range 96 {
		if i > 0 {
			body.WriteByte(',')
		}
		fmt.Fprintf(&body, `"model-%03d":{"displayName":"Model %03d","maxTokens":1048576,"maxOutputTokens":65536}`, i, i)
	}
	body.WriteString("}}")
	probe := new(catalog.Probe)
	if err := probe.SetRawCatalog(body.String(), nil); err != nil {
		b.Fatal(err)
	}
	reg := store.NewOfficialIdentityRegistry("")
	ids := []string{"model-076"}
	if got := ResolveModelContextProfile(reg, ids, nil, probe); got.PhysicalLimit != 1048576 {
		b.Fatalf("catalog profile: %+v", got)
	}
	b.ReportAllocs()
	for b.Loop() {
		ResolveModelContextProfile(reg, ids, nil, probe)
	}
}
