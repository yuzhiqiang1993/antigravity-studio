package usage

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestOfficialIdentityRegistryColdStartAndInvalidation(t *testing.T) {
	repo, _, _, custom, at := usageQueryTestRepository(t)
	reg := store.NewOfficialIdentityRegistry(repo.paths.ModelIdentityCacheFile())
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	unresolved := ParsedEntry{
		RecordID:          "host:m500",
		ResponseID:        "resp-m500",
		ConversationID:    "conv-m500",
		AppSource:         "ide",
		ModelID:           "MODEL_PLACEHOLDER_M500",
		RawModelID:        "MODEL_PLACEHOLDER_M500",
		IdentityUncertain: true,
		EpochMillis:       at,
		Input:             1_000_000,
		TotalTokens:       1_000_000,
	}
	conflicted := ParsedEntry{
		RecordID:          "host:m500-conflict",
		ResponseID:        "resp-m500-conflict",
		ConversationID:    "conv-m500-conflict",
		AppSource:         "ide",
		ModelID:           "MODEL_PLACEHOLDER_M500",
		RawModelID:        "MODEL_PLACEHOLDER_M500",
		IdentityUncertain: true,
		IdentityConflict:  true,
		EpochMillis:       at + 1000,
		Input:             500_000,
		TotalTokens:       500_000,
	}
	cache := UsageDiskCacheFile{
		Version: usageDiskCacheVersion,
		Conversations: []RawConversation{
			usageScanRawConversation([]ParsedEntry{unresolved, conflicted}),
		},
	}
	rawCache, err := json.Marshal(cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), rawCache, 0600); err != nil {
		t.Fatal(err)
	}

	pricing := store.NewPricingCatalogFromJSON([]byte(`{"gemini-5-new":{"input":2}}`))

	// 冷启动阶段无学习数据：M500 必须保持 uncertain 且不计入定价。
	coldStats, err := repo.GetUsageStatsWithPricing("custom", custom, nil, pricing)
	if err != nil {
		t.Fatal(err)
	}
	if coldStats.UncertainCalls != 2 || coldStats.UnpricedCalls != 2 || coldStats.EstimatedCostUsd != 0 {
		t.Fatalf("cold stats = %+v", coldStats)
	}
	if len(coldStats.ModelBuckets) != 1 || coldStats.ModelBuckets[0].ID != "MODEL_PLACEHOLDER_M500" {
		t.Fatalf("cold buckets = %+v", coldStats.ModelBuckets)
	}

	prevRev := store.UsageIdentityRevision()
	changed := reg.LearnFromCatalogSnapshot(model.OfficialCatalogSnapshot{
		SchemaVersion: 1,
		Models: []model.OfficialCatalogModel{
			{
				CatalogModelID:   "MODEL_PLACEHOLDER_M500",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M500",
				CanonicalModelID: "gemini-5-new-high",
				DisplayName:      "Gemini 5 New (High)",
			},
		},
	})
	if !changed {
		t.Fatal("expected catalog snapshot learning to change registry")
	}
	if store.UsageIdentityRevision() <= prevRev {
		t.Fatalf("identity revision did not advance: prev=%d curr=%d", prevRev, store.UsageIdentityRevision())
	}
	if _, err := os.Stat(repo.paths.ModelIdentityCacheFile()); err != nil {
		t.Fatalf("expected persisted identity cache file: %v", err)
	}

	// 未传 force，依赖 identityVersion 联动自动使 UsageQueryCache 与 UsageRepository 失效重算。
	warmStats, err := repo.GetUsageStatsWithPricing("custom", custom, nil, pricing)
	if err != nil {
		t.Fatal(err)
	}
	if warmStats.UncertainCalls != 1 || warmStats.UnpricedCalls != 1 {
		t.Fatalf("expected only identity conflict entry to remain uncertain/unpriced, got %+v", warmStats)
	}
	assertPricingAmount(t, warmStats.EstimatedCostUsd, 2.0)

	var foundNew bool
	for _, b := range warmStats.ModelBuckets {
		if b.ID == "gemini-5-new" {
			foundNew = true
			if b.DisplayName != "Gemini 5 New" {
				t.Fatalf("bucket display name = %q, want %q", b.DisplayName, "Gemini 5 New")
			}
		}
	}
	if !foundNew {
		t.Fatalf("expected M500 to resolve to gemini-5-new, got buckets=%+v", warmStats.ModelBuckets)
	}
}
