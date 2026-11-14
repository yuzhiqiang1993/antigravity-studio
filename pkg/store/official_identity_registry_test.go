package store

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestOfficialIdentityRegistryColdStartAndInvalidation(t *testing.T) {
	repo, _, _, custom, at := usageQueryTestRepository(t)
	reg := NewOfficialIdentityRegistry(repo.paths.ModelIdentityCacheFile())
	t.Cleanup(SetDefaultOfficialIdentityRegistry(reg))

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

	pricing := NewPricingCatalogFromJSON([]byte(`{"gemini-5-new":{"input":2}}`))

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

	prevRev := UsageIdentityRevision()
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
	if UsageIdentityRevision() <= prevRev {
		t.Fatalf("identity revision did not advance: prev=%d curr=%d", prevRev, UsageIdentityRevision())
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

func TestOfficialIdentityRegistryPersistenceAndArgonContext(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cacheFile := paths.ModelIdentityCacheFile()
	reg := NewOfficialIdentityRegistry(cacheFile)

	argonWin := int64(1048576)
	claudeWin := int64(200000)
	changed := reg.LearnFromCatalogSnapshot(model.OfficialCatalogSnapshot{
		SchemaVersion: 1,
		Models: []model.OfficialCatalogModel{
			{
				CatalogModelID:   "gemini-4-argon-low",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M417",
				CanonicalModelID: "gemini-4-argon-low",
				DisplayName:      "Gemini 4 Argon (Low)",
				ContextWindow:    &argonWin,
			},
			{
				CatalogModelID:   "gemini-4-argon-medium",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M418",
				CanonicalModelID: "gemini-4-argon-medium",
				ContextWindow:    &argonWin,
			},
			{
				CatalogModelID:   "gemini-4-argon-high",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M419",
				CanonicalModelID: "gemini-4-argon-high",
				ContextWindow:    &argonWin,
			},
			{
				CatalogModelID:   "gemini-4-carbon-disabled",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M670",
				CanonicalModelID: "gemini-4-carbon-disabled",
				DisplayName:      "Gemini 4 Carbon",
				IsDeprecated:     true,
				RawExtra:         map[string]any{"disabled": true},
			},
			{
				CatalogModelID:   "claude-opus-5-5-high",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M402",
				CanonicalModelID: "claude-opus-5-5-high",
				DisplayName:      "Claude Opus 5.5 (High)",
				ContextWindow:    &claudeWin,
			},
			{
				CatalogModelID:   "tab_jump_flash_lite_preview",
				RuntimeModelID:   "MODEL_PLACEHOLDER_M28",
				CanonicalModelID: "tab_jump_flash_lite_preview",
				RawExtra:         map[string]any{"isInternal": true},
			},
		},
	})
	if !changed {
		t.Fatal("expected initial catalog snapshot learning to succeed")
	}

	reloaded := NewOfficialIdentityRegistry(cacheFile)

	for ph, want := range map[string]string{
		"MODEL_PLACEHOLDER_M417": "gemini-4-argon",
		"MODEL_PLACEHOLDER_M418": "gemini-4-argon",
		"MODEL_PLACEHOLDER_M419": "gemini-4-argon",
		"MODEL_PLACEHOLDER_M402": "claude-opus-5-5",
		"MODEL_PLACEHOLDER_M670": "gemini-4-carbon",
		"MODEL_PLACEHOLDER_M28":  "tab_jump_flash_lite_preview",
	} {
		got, ok := reloaded.LookupPlaceholder(ph)
		if !ok || got != want {
			t.Fatalf("LookupPlaceholder(%q) = (%q, %v), want (%q, true)", ph, got, ok, want)
		}
	}

	if got := reloaded.ResolveModelContextWindow("MODEL_PLACEHOLDER_M417"); got != argonWin {
		t.Fatalf("ResolveModelContextWindow(M417) = %d, want %d", got, argonWin)
	}
	if got := reloaded.ResolveModelContextWindow("MODEL_PLACEHOLDER_M402"); got != claudeWin {
		t.Fatalf("ResolveModelContextWindow(M402) = %d, want %d", got, claudeWin)
	}
	if got := reloaded.ResolveModelContextWindow("claude-sonnet-4-6[1m]"); got != 1_000_000 {
		t.Fatalf("ResolveModelContextWindow([1m]) = %d, want 1000000", got)
	}
	if got := reloaded.ResolveModelContextWindow("gpt-custom[200k]"); got != 200_000 {
		t.Fatalf("ResolveModelContextWindow([200k]) = %d, want 200000", got)
	}
	if got := reloaded.ResolveModelContextWindow("unknown-future-model"); got != 0 {
		t.Fatalf("ResolveModelContextWindow(unknown) = %d, want 0", got)
	}

	if !reloaded.IsArgonIdentifier("MODEL_PLACEHOLDER_M418") || !reloaded.IsArgonIdentifier("gemini-4-argon-high") {
		t.Fatal("expected argon identifiers to be recognized after reload")
	}
	if reloaded.IsArgonIdentifier("gemini-3.8-flash-high") || reloaded.IsArgonIdentifier("MODEL_PLACEHOLDER_M402") {
		t.Fatal("unexpected non-argon identifier classified as argon")
	}
	wantArgon := []string{"gemini-4-argon-high", "gemini-4-argon-low", "gemini-4-argon-medium"}
	if gotArgon := reloaded.KnownArgonVariants(); !reflect.DeepEqual(gotArgon, wantArgon) {
		t.Fatalf("KnownArgonVariants() = %v, want %v", gotArgon, wantArgon)
	}
}

func TestOfficialIdentityDisplayNameAndDirtyGuard(t *testing.T) {
	for canon, want := range map[string]string{
		"claude-opus-5-5":             "Claude Opus 5.5",
		"gpt-oss-120b":                "GPT-OSS 120B",
		"gemini-3.8-flash":            "Gemini 3.8 Flash",
		"tab_jump_flash_lite_preview": "Tab Jump Flash Lite Preview",
		"chat_20706":                  "Chat 20706",
	} {
		if got := FormatOfficialDisplayName(canon); got != want {
			t.Fatalf("FormatOfficialDisplayName(%q) = %q, want %q", canon, got, want)
		}
	}

	reg := NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{
			CatalogModelID:   "gemini-2.5-flash",
			CanonicalModelID: "gemini-2.5-flash",
			// 上游脏标签：版本号从 2.5 错标为 3.5 且多出 Lite
			DisplayName: "Gemini 3.5 Flash Lite",
		},
		{
			CatalogModelID:   "claude-sonnet-4-6-20260219",
			CanonicalModelID: "claude-sonnet-4-6-20260219",
			// 8 位日期戳应允许被合法省略
			DisplayName: "Claude Sonnet 4.6",
		},
		{
			CatalogModelID:   "gemini-3.8-flash",
			CanonicalModelID: "gemini-3.8-flash",
			DisplayName:      "MODEL_PLACEHOLDER_M318",
		},
		{
			CatalogModelID:   "gemini-3.1-flash-lite",
			CanonicalModelID: "gemini-3.1-flash-lite",
			DisplayName:      "FOO_BAR_BAZ",
		},
	})

	if got := reg.ResolveCanonicalDisplayName("gemini-2.5-flash"); got != "Gemini 2.5 Flash" {
		t.Fatalf("dirty 2.5->3.5 display guard failed: got %q, want %q", got, "Gemini 2.5 Flash")
	}
	if got := reg.ResolveCanonicalDisplayName("claude-sonnet-4-6-20260219"); got != "Claude Sonnet 4.6" {
		t.Fatalf("date-tolerant display failed: got %q, want %q", got, "Claude Sonnet 4.6")
	}
	if got := reg.ResolveCanonicalDisplayName("gemini-3.8-flash"); got != "Gemini 3.8 Flash" {
		t.Fatalf("placeholder display should be rejected, got %q", got)
	}
	if got := reg.ResolveCanonicalDisplayName("gemini-3.1-flash-lite"); got != "Gemini 3.1 Flash Lite" {
		t.Fatalf("upper constant display should be rejected, got %q", got)
	}
}

func TestOfficialIdentityConflictAndHistoricalOverride(t *testing.T) {
	reg := NewOfficialIdentityRegistry("")

	// 1. 历史退役映射（disabled）绑定 M50 -> gemini-1.5-flash，之后现役目录条目将其升级为 gemini-3.1-flash-lite
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{
			CatalogModelID:   "gemini-1.5-flash-disabled",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M50",
			CanonicalModelID: "gemini-1.5-flash",
			IsDeprecated:     true,
		},
	})
	if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M50"); !ok || got != "gemini-1.5-flash" {
		t.Fatalf("disabled fallback M50 = (%q, %v), want gemini-1.5-flash", got, ok)
	}
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{
			CatalogModelID:   "gemini-3.1-flash-lite",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M50",
			CanonicalModelID: "gemini-3.1-flash-lite",
			DisplayName:      "Gemini 3.1 Flash Lite",
		},
	})
	if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M50"); !ok || got != "gemini-3.1-flash-lite" {
		t.Fatalf("active catalog override M50 = (%q, %v), want gemini-3.1-flash-lite", got, ok)
	}

	// 2. 同批现役条目对同一占位符存在多个冲突目标时，拒绝盲写覆盖
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-5-seed", RuntimeModelID: "MODEL_PLACEHOLDER_M999", CanonicalModelID: "gemini-5-seed"},
	})
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-5-alpha", RuntimeModelID: "MODEL_PLACEHOLDER_M999", CanonicalModelID: "gemini-5-alpha"},
		{CatalogModelID: "gemini-5-beta", RuntimeModelID: "MODEL_PLACEHOLDER_M999", CanonicalModelID: "gemini-5-beta"},
	})
	if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M999"); !ok || got != "gemini-5-seed" {
		t.Fatalf("ambiguous conflict overwrote M999: got (%q, %v), want gemini-5-seed", got, ok)
	}

	// 3. 配额快照也能学习占位符与分组内的 Argon 变体（并拦截脏展示名）
	fam := model.QuotaGroupGeminiArgon
	reg.LearnFromQuotaSnapshot(model.AccountQuotaSnapshot{
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-low", RuntimeModelID: "MODEL_PLACEHOLDER_M417", DisplayName: "Gemini 3.5 Flash Lite", Family: &fam},
		},
		Groups: []model.QuotaGroup{
			{
				ID:     model.QuotaGroupGeminiArgon,
				Family: model.QuotaGroupGeminiArgon,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-4-argon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M419"},
				},
			},
		},
	})
	if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M417"); !ok || got != "gemini-4-argon" {
		t.Fatalf("quota snapshot lookup M417 = (%q, %v)", got, ok)
	}
	if !reg.IsArgonIdentifier("MODEL_PLACEHOLDER_M419") {
		t.Fatal("expected quota group argon placeholder M419 to be classified as argon")
	}
	if got := reg.ResolveCanonicalDisplayName("gemini-4-argon"); got != "Gemini 4 Argon" {
		t.Fatalf("quota dirty display leaked: got %q, want %q", got, "Gemini 4 Argon")
	}
}

func TestOfficialIdentityLearnFromActivityHistory(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())

	// 预置一个现役已学习的 M704 -> gemini-5-live，历史脏记录不得反向覆盖它
	seedReg := NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	seedReg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-5-live", RuntimeModelID: "MODEL_PLACEHOLDER_M704", CanonicalModelID: "gemini-5-live"},
	})

	writer, err := NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	insertLog := func(id, modelID, identityJSON string, isOfficial bool) {
		m := modelID
		j := identityJSON
		writer.Enqueue(&model.ActivityLog{
			ID:                    id,
			Timestamp:             now,
			Method:                "POST",
			Path:                  "/v1internal:generateContent",
			StatusCode:            200,
			DurationMs:            800,
			ModelID:               &m,
			ModelIdentityJSON:     &j,
			IsOfficialPassthrough: isOfficial,
		}, nil)
	}

	insertLog("good", "MODEL_PLACEHOLDER_M700", `{"canonical_model_id":"gemini-5-pro-high","identity_uncertain":false}`, true)
	insertLog("uncertain", "MODEL_PLACEHOLDER_M701", `{"canonical_model_id":"gemini-5-pro","identity_uncertain":true}`, true)
	insertLog("truncated", "MODEL_PLACEHOLDER_M702", `{"response_model_id":"gemini-3.8-flash-h"}`, true)
	insertLog("byok", "MODEL_PLACEHOLDER_M703", `{"canonical_model_id":"byok-group/foo"}`, false)
	insertLog("stale-override", "MODEL_PLACEHOLDER_M704", `{"canonical_model_id":"gemini-4-old"}`, true)

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	// 验证 NewActivityStore 重新打开时自动触发第 4 路历史自愈学习，并写盘保留
	freshDefault := NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	t.Cleanup(SetDefaultOfficialIdentityRegistry(freshDefault))

	reader, err := NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	if got, ok := freshDefault.LookupPlaceholder("MODEL_PLACEHOLDER_M700"); !ok || got != "gemini-5-pro" {
		t.Fatalf("activity history healing M700 = (%q, %v), want gemini-5-pro", got, ok)
	}
	for _, skipped := range []string{"MODEL_PLACEHOLDER_M701", "MODEL_PLACEHOLDER_M702", "MODEL_PLACEHOLDER_M703"} {
		if got, ok := freshDefault.LookupPlaceholder(skipped); ok {
			t.Fatalf("unexpected learning for %s: %q", skipped, got)
		}
	}
	if got, ok := freshDefault.LookupPlaceholder("MODEL_PLACEHOLDER_M704"); !ok || got != "gemini-5-live" {
		t.Fatalf("activity history overwrote existing live entry M704: (%q, %v), want gemini-5-live", got, ok)
	}
	if _, err := os.Stat(paths.ModelIdentityCacheFile()); err != nil || strings.Contains(paths.ModelIdentityCacheFile(), "tmp") {
		if err != nil {
			t.Fatalf("expected persisted cache after history healing: %v", err)
		}
	}
}

func TestOfficialIdentityConcurrentPersistKeepsAllUpdates(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	reg := NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())

	const workers = 16
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ph := fmt.Sprintf("MODEL_PLACEHOLDER_M8%02d", i)
			canon := fmt.Sprintf("gemini-5-concur-%d", i)
			reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
				{CatalogModelID: canon, RuntimeModelID: ph, CanonicalModelID: canon},
			})
		}()
	}
	close(start)
	wg.Wait()

	reloaded := NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	for i := 0; i < workers; i++ {
		ph := fmt.Sprintf("MODEL_PLACEHOLDER_M8%02d", i)
		want := fmt.Sprintf("gemini-5-concur-%d", i)
		if got, ok := reloaded.LookupPlaceholder(ph); !ok || got != want {
			t.Fatalf("persisted snapshot lost concurrent update %s: got (%q, %v), want %q", ph, got, ok, want)
		}
	}
}

func TestOfficialIdentityPreservesProductVariantsAndSkipsSummaryBuckets(t *testing.T) {
	reg := NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "orch-synth-argon", CanonicalModelID: "orch-synth-argon", DisplayName: "Orchestrator (Argon)"},
		{CatalogModelID: "orch-synth-carbon", CanonicalModelID: "orch-synth-carbon", DisplayName: "Orchestrator (Carbon)"},
	})
	if got := reg.ResolveCanonicalDisplayName("orch-synth-argon"); got != "Orchestrator (Argon)" {
		t.Fatalf("Argon display rejected: %q", got)
	}
	if got := reg.ResolveCanonicalDisplayName("orch-synth-carbon"); got != "Orchestrator (Carbon)" {
		t.Fatalf("Carbon display rejected: %q", got)
	}

	reg.LearnFromQuotaSnapshot(model.AccountQuotaSnapshot{
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-weekly", RuntimeModelID: "MODEL_PLACEHOLDER_M950"},
			{ID: "claude-5h", RuntimeModelID: "MODEL_PLACEHOLDER_M951"},
			{ID: "gemini-5-real", RuntimeModelID: "MODEL_PLACEHOLDER_M952"},
		},
	})
	for _, ph := range []string{"MODEL_PLACEHOLDER_M950", "MODEL_PLACEHOLDER_M951"} {
		if got, ok := reg.LookupPlaceholder(ph); ok {
			t.Fatalf("summary bucket %s should be ignored, got %q", ph, got)
		}
	}
	if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M952"); !ok || got != "gemini-5-real" {
		t.Fatalf("real model lookup M952 = (%q, %v), want gemini-5-real", got, ok)
	}
}

func TestOfficialIdentityRegistryPersistsCloudCodeHostBuild(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cacheFile := paths.ModelIdentityCacheFile()

	reg := NewOfficialIdentityRegistry(cacheFile)
	if !reg.RecordCloudCodeHostBuild("2.32.1", "900123456") {
		t.Fatal("expected initial RecordCloudCodeHostBuild to report changed=true")
	}
	if reg.RecordCloudCodeHostBuild("2.32.1", "900123456") {
		t.Fatal("duplicate RecordCloudCodeHostBuild should return changed=false")
	}
	if !reg.RecordCloudCodeHostBuildForHost("cli", "cli", "1.5.9", "900333444") {
		t.Fatal("expected CLI RecordCloudCodeHostBuildForHost to report changed=true")
	}

	reloaded := NewOfficialIdentityRegistry(cacheFile)
	gotVer, gotCL := reloaded.CloudCodeHostBuild()
	if gotVer != "2.32.1" || gotCL != "900123456" {
		t.Fatalf("reloaded CloudCodeHostBuild = (%q, %q), want (2.32.1, 900123456)", gotVer, gotCL)
	}
	builds := reloaded.CloudCodeHostBuilds()
	if got := builds["cli"]; got.Subclient != "cli" || got.Version != "1.5.9" || got.BuildCL != "900333444" {
		t.Fatalf("reloaded CLI build = %+v, want cli/1.5.9/900333444", got)
	}
}
