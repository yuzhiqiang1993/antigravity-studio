package usage

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOfficialIdentityRegistryColdStartAndInvalidation(t *testing.T) {
	repo, _, _, custom, at := usageQueryTestRepository(t)
	reg := store.NewOfficialIdentityRegistry(repo.paths.ModelIdentityCacheFile())
	repo.identities = reg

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

	prevRev := reg.IdentityRevision()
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
	if reg.IdentityRevision() <= prevRev {
		t.Fatalf("identity revision did not advance: prev=%d curr=%d", prevRev, reg.IdentityRevision())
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

func TestUsageMergesGemini4HeliumWithGeminiHeliumAndPrices(t *testing.T) {
	repo, db, _, custom, at := usageQueryTestRepository(t)
	cache := UsageDiskCacheFile{
		Version: usageDiskCacheVersion,
		Conversations: []RawConversation{
			usageScanRawConversation([]ParsedEntry{
				{
					RecordID:        "host:helium-1",
					ResponseID:      "resp-helium-shared",
					ConversationID:  "conv-helium",
					AppSource:       "app",
					ModelID:         "gemini-4-helium",
					RawModelID:      "gemini-4-helium",
					ObservedModelID: "gemini-4-helium",
					EpochMillis:     at,
					Input:           1_000_000,
					Output:          1_000_000,
					TotalTokens:     2_000_000,
				},
				{
					RecordID:        "host:helium-2",
					ResponseID:      "resp-helium-only",
					ConversationID:  "conv-helium",
					AppSource:       "app",
					ModelID:         "gemini-4-helium",
					RawModelID:      "gemini-4-helium-high",
					ObservedModelID: "gemini-4-helium",
					EpochMillis:     at + 1000,
					Input:           1_000_000,
					Output:          0,
					TotalTokens:     1_000_000,
				},
			}),
		},
	}
	rawCache, err := json.Marshal(cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), rawCache, 0o600); err != nil {
		t.Fatal(err)
	}
	// 活动日志中 canonical 为 gemini-helium、response 为 gemini-4-helium，对账同一 resp-helium-shared 不应冲突。
	if _, err := db.Exec(`INSERT INTO activity_logs
		(id,timestamp,method,path,status_code,duration_ms,client_source,session_id,model_id,model_identity_json,extra_metadata_json,
		 input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,unattributed_tokens,total_tokens,is_official_passthrough)
		VALUES ('act-helium-1',?,'POST','/v1/messages',200,100,'app','conv-helium','gemini-helium',
		 '{"canonical_model_id":"gemini-helium","response_model_id":"gemini-4-helium"}',
		 '{"response_id":"resp-helium-shared","usage_complete":true,"usage_semantics_version":1}',
		 1000000,1000000,0,0,0,0,2000000,1)`, at); err != nil {
		t.Fatal(err)
	}

	pricing := store.NewPricingCatalogFromJSON([]byte(`{"google":{"models":{"gemini-helium":{"cost":{"input":1.5,"output":7.5,"cache_read":0.075}}}}}`))
	stats, err := repo.GetUsageStatsWithPricing("custom", custom, nil, pricing)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalCalls != 2 || stats.UnpricedCalls != 0 || stats.UncertainCalls != 0 {
		t.Fatalf("unexpected totals: %+v", stats)
	}
	if len(stats.ModelBuckets) != 1 || stats.ModelBuckets[0].ID != "gemini-helium" || stats.ModelBuckets[0].Calls != 2 {
		t.Fatalf("expected single merged gemini-helium bucket, got %+v", stats.ModelBuckets)
	}
	// call1: $1.5 + $7.5 = $9.0; call2: $1.5 -> total $10.5
	assertPricingAmount(t, stats.EstimatedCostUsd, 10.5)
}
