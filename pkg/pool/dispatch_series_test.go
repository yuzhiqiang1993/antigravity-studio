package pool

import (
	"slices"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestDispatchSeriesCatalogEnrichesButDoesNotGrantSupport(t *testing.T) {
	quotaOrder, catalogOrder := 5, int64(1)
	quotas := map[string]model.AccountQuotaSnapshot{
		"account": {Models: []model.ModelQuotaInfo{
			{ID: "gemini-example-high", RuntimeModelID: "MODEL_PLACEHOLDER_42", AgentSortOrder: &quotaOrder},
			{ID: "claude-saved", Disabled: true, AgentSortOrder: &quotaOrder},
		}},
	}
	catalog := []model.OfficialCatalogModel{
		{CatalogModelID: "official-key", RuntimeModelID: "MODEL_PLACEHOLDER_42", Roles: []string{"agent"}, IsRecommended: true, AgentSortOrder: &catalogOrder},
		{CatalogModelID: "catalog-only", Roles: []string{"agent"}, IsRecommended: true},
	}
	got := buildDispatchSeriesOptions(catalog, quotas, []string{"claude-saved"})
	if len(got) != 2 || got[0].SeriesKey != "gemini-example" || got[1].SeriesKey != "claude-saved" {
		t.Fatalf("unexpected series or order: %+v", got)
	}
	if !got[0].HasActiveAccountSupport || got[0].SortOrder == nil || *got[0].SortOrder != catalogOrder || !slices.Contains(got[0].Aliases, "official-key") {
		t.Errorf("matched runtime alias should enrich the supported series: %+v", got[0])
	}
	if got[1].HasActiveAccountSupport || !got[1].OnlyInDisabledSnapshots {
		t.Errorf("saved disabled series should remain visible but unsupported: %+v", got[1])
	}
}
