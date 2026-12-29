package quotaledger

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestPricingContextBucketRepricingDoesNotDoubleStdAggregate(t *testing.T) {
	rawCatalog := []byte(`{
		"anthropic": {
			"models": {
				"claude-sonnet-4-6": {
					"cost": {
						"input": 3.0,
						"output": 15.0,
						"cache_read": 0.3,
						"cache_write": 3.75,
						"context_over_200k": {
							"input": 6.0,
							"output": 22.5,
							"cache_read": 0.6,
							"cache_write": 7.5
						}
					}
				}
			}
		}
	}`)
	pc := store.NewPricingCatalogFromJSON(rawCatalog)
	zero := 0.0
	if err := pc.ConfigureWithOverrides("", nil, map[string]model.ModelPricingOverride{
		"claude-sonnet-4-6": {Mode: "custom", Input: &zero, Output: &zero, CacheRead: &zero, CacheWrite: &zero},
	}, nil); err != nil {
		t.Fatalf("ConfigureWithOverrides: %v", err)
	}

	keys := []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"}
	// 50 条各 10k 的普通请求聚合为 500k：std 桶必须严格按基础价 $3/M 计算，绝不能触发 >200k 的 $6/M 阶梯。
	stdEst := pc.EstimateCostWithKeysForContextBucket(keys, store.PricingContextBucketStd, true, 500_000, 100_000, 0, 0, 0)
	if !stdEst.Matched || !stdEst.Complete {
		t.Fatalf("expected matched complete std estimate, got %+v", stdEst)
	}
	wantStd := 0.5*3.0 + 0.1*15.0
	if diff := stdEst.CostUSD - wantStd; diff < -1e-6 || diff > 1e-6 {
		t.Fatalf("std aggregate cost = %.6f, want %.6f (must not apply >200k tier)", stdEst.CostUSD, wantStd)
	}

	// over_200k 分桶按 >200k 阶梯（$6/M 输入, $22.5/M 输出）计算。
	longEst := pc.EstimateCostWithKeysForContextBucket(keys, store.PricingContextBucketOver200k, true, 250_000, 100_000, 0, 0, 0)
	wantLong := 0.25*6.0 + 0.1*22.5
	if diff := longEst.CostUSD - wantLong; diff < -1e-6 || diff > 1e-6 {
		t.Fatalf("over_200k cost = %.6f, want %.6f", longEst.CostUSD, wantLong)
	}

	// 非 ignoreOverrides 模式应尊重用户的 $0 覆盖价。
	ovEst := pc.EstimateCostWithKeysForContextBucket(keys, store.PricingContextBucketStd, false, 500_000, 100_000, 0, 0, 0)
	if !ovEst.FromOverride || ovEst.CostUSD != 0 {
		t.Fatalf("expected override estimate $0, got %+v", ovEst)
	}
}

func TestActivityOfficialWindowLogsIndexAndQuery(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	act, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("NewActivityStore: %v", err)
	}
	defer act.Close()

	// 验证部分索引已创建。
	var idxName string
	if err := act.DB().QueryRow(`SELECT name FROM sqlite_master WHERE type='index' AND name='index_activity_logs_official_acc_ts'`).Scan(&idxName); err != nil {
		t.Fatalf("expected official partial index to exist: %v", err)
	}

	baseMS := int64(1_700_000_000_000)
	insertSQL := `
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, total_tokens,
			model_id, is_official_passthrough, routed_account_id, host_account_email
		) VALUES (?, ?, 'POST', '/v1/generateContent', ?, ?, ?, ?, 0, 0, 0, ?, ?, ?, ?, ?)`

	seedRows := []struct {
		id        string
		ts, dur   int64
		status    int
		inTok     int64
		outTok    int64
		modelID   string
		official  int
		routedAcc string
		hostEmail string
	}{
		{"log-direct-acc", baseMS + 10_000, 180_000, 200, 1000, 200, "claude-sonnet-4-6", 1, "acc-1", "a@example.com"},
		{"log-fallback-email", baseMS + 20_000, 5_000, 200, 800, 100, "claude-sonnet-4-6", 1, "", "A@Example.com"},
		{"log-still-unfinished-after-cut", baseMS + 30_000, 300_000, 200, 500, 50, "claude-sonnet-4-6", 1, "acc-1", "a@example.com"},
		{"log-byok-ignored", baseMS + 15_000, 2_000, 200, 9999, 999, "claude-sonnet-4-6", 0, "acc-1", "a@example.com"},
		{"log-429-ignored", baseMS + 15_000, 2_000, 429, 9999, 999, "claude-sonnet-4-6", 1, "acc-1", "a@example.com"},
		{"log-other-acc", baseMS + 15_000, 2_000, 200, 9999, 999, "claude-sonnet-4-6", 1, "acc-2", "a@example.com"},
	}
	for _, r := range seedRows {
		if _, err := act.DB().Exec(insertSQL, r.id, r.ts, r.status, r.dur, r.inTok, r.outTok, r.inTok+r.outTok, r.modelID, r.official, r.routedAcc, r.hostEmail); err != nil {
			t.Fatalf("seed %s: %v", r.id, err)
		}
	}

	got, err := act.QueryOfficialWindowLogs(context.Background(), "acc-1", "a@example.com", baseMS, baseMS+200_000)
	if err != nil {
		t.Fatalf("QueryOfficialWindowLogs: %v", err)
	}
	if len(got) != 2 || got[0].ID != "log-direct-acc" || got[1].ID != "log-fallback-email" {
		t.Fatalf("unexpected rows: %+v", got)
	}

	// 不传 fallbackHostEmail 时不捞取 routed_account_id 为空的行。
	strictRows, err := act.QueryOfficialWindowLogs(context.Background(), "acc-1", "", baseMS, baseMS+200_000)
	if err != nil {
		t.Fatalf("strict QueryOfficialWindowLogs: %v", err)
	}
	if len(strictRows) != 1 || strictRows[0].ID != "log-direct-acc" {
		t.Fatalf("unexpected strict rows: %+v", strictRows)
	}
}

func TestQuotaLocalBackfillAtomicUpdateAndSnapshotIsolation(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	path := paths.QuotaCapacityLedgerPath()
	ledger := NewQuotaCapacityLedgerStore(path)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	add := func(file *QuotaCapacityLedgerFile) bool {
		file.ActiveWindows["key"] = &QuotaCapacityWindowRecord{LocalBackfill: &QuotaLocalBackfill{ReqCount: 1, ModelBuckets: map[string]*QuotaModelContextBucket{
			"model": {InputTokens: 100_000, PricingKeys: []string{"price"}},
		}}}
		return true
	}
	if err := ledger.Update(add); err == nil || len(ledger.Snapshot().ActiveWindows) != 0 {
		t.Fatal("failed write published an uncommitted record")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Update(add); err != nil {
		t.Fatal(err)
	}
	p := ledger.Snapshot().ActiveWindows["key"].LocalBackfill
	p.ReqCount = 2
	p.ModelBuckets["model"].InputTokens = 0
	p.ModelBuckets["model"].PricingKeys[0] = "changed"
	for _, l := range []*QuotaCapacityLedgerStore{ledger, NewQuotaCapacityLedgerStore(path)} {
		stored := l.Snapshot().ActiveWindows["key"].LocalBackfill
		if stored.ReqCount != 1 || stored.ModelBuckets["model"].InputTokens != 100_000 || stored.ModelBuckets["model"].PricingKeys[0] != "price" {
			t.Fatal("report modified the persisted backfill")
		}
	}
}

func TestQuotaLedgerPersistenceLimitsSaltAndBenchmarkCache(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	salt1 := LoadOrCreateQuotaBenchmarkSalt(paths)
	salt2 := LoadOrCreateQuotaBenchmarkSalt(paths)
	if len(salt1) != 64 || salt1 != salt2 {
		t.Fatalf("expected stable 64-hex salt, got %q vs %q", salt1, salt2)
	}
	fi, err := os.Stat(paths.QuotaBenchmarkSaltFile())
	if err != nil {
		t.Fatalf("stat salt file: %v", err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Fatalf("expected 0600 salt file perms, got %o", fi.Mode().Perm())
	}

	ledger := NewQuotaCapacityLedgerStore(paths.QuotaCapacityLedgerPath())
	nowMS := time.Now().UnixMilli()
	oldMS := nowMS - int64(15*24*time.Hour/time.Millisecond)
	if err := ledger.Update(func(f *QuotaCapacityLedgerFile) bool {
		for i := 0; i < MaxSealedQuotaWindows+20; i++ {
			f.SealedWindows = append(f.SealedWindows, QuotaCapacityWindowRecord{
				TrackKey:   fmt.Sprintf("track-%d", i),
				SealedAtMS: nowMS + int64(i),
			})
		}
		f.PendingCommunitySamples = append(f.PendingCommunitySamples, QuotaCommunityUploadSample{
			SampleHash:   "expired-sample",
			EnqueuedAtMS: oldMS,
		})
		for i := 0; i < MaxPendingCommunitySamples+5; i++ {
			f.PendingCommunitySamples = append(f.PendingCommunitySamples, QuotaCommunityUploadSample{
				SampleHash:   fmt.Sprintf("hash-%02d", i),
				EnqueuedAtMS: nowMS,
			})
		}
		return true
	}); err != nil {
		t.Fatalf("ledger.Update: %v", err)
	}

	reloaded := NewQuotaCapacityLedgerStore(paths.QuotaCapacityLedgerPath()).Snapshot()
	if len(reloaded.SealedWindows) != MaxSealedQuotaWindows {
		t.Fatalf("sealed windows = %d, want %d", len(reloaded.SealedWindows), MaxSealedQuotaWindows)
	}
	if len(reloaded.PendingCommunitySamples) != MaxPendingCommunitySamples {
		t.Fatalf("pending samples = %d, want %d", len(reloaded.PendingCommunitySamples), MaxPendingCommunitySamples)
	}
	if reloaded.PendingCommunitySamples[0].SampleHash == "expired-sample" {
		t.Fatal("expired pending sample should have been pruned")
	}

	cache := &QuotaCommunityBenchmarkCache{
		ETag:        `"v1-test"`,
		FetchedAtMs: nowMS,
		Summary: &QuotaBenchmarkSummaryPayload{
			SchemaVersion:   1,
			GeneratedAt:     nowMS / 1000,
			WindowDays:      60,
			MinContributors: 5,
		},
	}
	if err := SaveQuotaCommunityBenchmarkCache(paths.QuotaCommunityBenchmarkPath(), cache); err != nil {
		t.Fatalf("SaveQuotaCommunityBenchmarkCache: %v", err)
	}
	loadedCache, err := LoadQuotaCommunityBenchmarkCache(paths.QuotaCommunityBenchmarkPath())
	if err != nil || loadedCache == nil || loadedCache.ETag != `"v1-test"` || loadedCache.Summary == nil {
		t.Fatalf("LoadQuotaCommunityBenchmarkCache = (%+v, %v)", loadedCache, err)
	}
}
