package store

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func insertUsageActivity(t *testing.T, activity *ActivityStore, id string, ts int64, modelID, source string, tokens int64) {
	t.Helper()
	_, err := activity.db.Exec(`INSERT INTO activity_logs
		(id, timestamp, method, path, status_code, duration_ms, model_id, client_source, total_tokens, input_tokens)
		VALUES (?, ?, 'POST', '/v1/messages', 200, 1, ?, ?, ?, ?)`, id, ts, modelID, source, tokens, tokens)
	if err != nil {
		t.Fatal(err)
	}
}

func TestUsageRepository_IncrementalLogsRespectCustomRange(t *testing.T) {
	start := time.Date(2026, 10, 15, 0, 0, 0, 0, time.Local)
	end := start.Add(24 * time.Hour)
	for _, checkpoint := range []time.Time{start.Add(-24 * time.Hour), start.Add(12 * time.Hour)} {
		t.Run(checkpoint.Format("2006-01-02T15:04"), func(t *testing.T) {
			paths := NewAppDataPaths(t.TempDir())
			activity, err := NewActivityStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = activity.Close() })
			cache := UsageDiskCacheFile{
				Version: 1, UpdatedAt: checkpoint.UnixMilli(),
				Conversations: []RawConversation{{ConversationID: "old", AppSource: "ide", Entries: []RawEntry{
					{EpochMillis: start.Add(-48 * time.Hour).UnixMilli(), Input: 999},
				}}},
			}
			data, err := json.Marshal(cache)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(paths.DeepStatsCacheFile(), data, 0o600); err != nil {
				t.Fatal(err)
			}
			for _, entry := range []struct {
				id string
				ts time.Time
			}{
				{"before-checkpoint", checkpoint.Add(-time.Millisecond)},
				{"at-checkpoint", checkpoint},
				{"before-range", start.Add(-time.Millisecond)},
				{"at-start", start},
				{"in-range", start.Add(18 * time.Hour)},
				{"at-end", end},
				{"after-range", end.Add(time.Millisecond)},
			} {
				insertUsageActivity(t, activity, entry.id, entry.ts.UnixMilli(), "gemini-2.5-pro", "ide", 100)
			}
			repo := NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
			stats, err := repo.GetUsageStats("custom", &model.CustomDateRange{
				StartDate: "2026-10-15", EndDate: end.Format(time.RFC3339Nano),
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			wantCalls := int64(3) // Inclusive range boundaries, exclusive checkpoint.
			if !checkpoint.Before(start) {
				wantCalls = 2
			}
			if stats.TotalCalls != wantCalls || stats.TotalTokens != wantCalls*100 {
				t.Fatalf("calls/tokens = %d/%d, want %d/%d", stats.TotalCalls, stats.TotalTokens, wantCalls, wantCalls*100)
			}
			if len(stats.ModelBuckets) != 1 || stats.ModelBuckets[0].Calls != wantCalls || len(stats.SourceBuckets) != 1 || stats.SourceBuckets[0].Calls != wantCalls {
				t.Fatalf("unexpected model/source buckets: %+v / %+v", stats.ModelBuckets, stats.SourceBuckets)
			}
			var bucketTokens int64
			for _, bucket := range stats.DailyBuckets {
				if bucket.Date < "2026-10-15" || bucket.Date > "2026-10-16" {
					t.Errorf("out-of-range bucket: %+v", bucket)
				}
				bucketTokens += bucket.TotalTokens
			}
			if bucketTokens != stats.TotalTokens {
				t.Errorf("bucket tokens = %d, want %d", bucketTokens, stats.TotalTokens)
			}
		})
	}
}

func TestUsageRepository_SQLiteModelCandidatesIgnoreSelectedModel(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	activity, err := NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	now := time.Now()
	insertUsageActivity(t, activity, "a", now.Add(-time.Hour).UnixMilli(), "model-a", "ide", 200)
	insertUsageActivity(t, activity, "b", now.Add(-time.Hour).UnixMilli(), "model-b", "ide", 100)
	insertUsageActivity(t, activity, "other-source", now.Add(-time.Hour).UnixMilli(), "model-c", "cli", 300)
	insertUsageActivity(t, activity, "old", now.AddDate(0, 0, -10).UnixMilli(), "model-old", "ide", 1000)
	repo := NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
	for _, selected := range []string{"model-a", "missing"} {
		t.Run(selected, func(t *testing.T) {
			stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Sources: []string{"ide"}, Model: selected})
			if err != nil {
				t.Fatal(err)
			}
			if len(stats.AvailableModels) != 2 || stats.AvailableModels[0].ID != "model-a" || stats.AvailableModels[1].ID != "model-b" {
				t.Fatalf("candidates = %+v, want model-a and model-b", stats.AvailableModels)
			}
			if stats.AvailableModels[0].TotalTokens != 200 || stats.AvailableModels[1].CallCount != 1 {
				t.Fatalf("unexpected candidate counts: %+v", stats.AvailableModels)
			}
			wantCalls, wantTokens := int64(1), int64(200)
			if selected == "missing" {
				wantCalls, wantTokens = 0, 0
			}
			if stats.TotalCalls != wantCalls || stats.TotalTokens != wantTokens {
				t.Fatalf("calls/tokens = %d/%d, want %d/%d", stats.TotalCalls, stats.TotalTokens, wantCalls, wantTokens)
			}
			var bucketTokens int64
			for _, bucket := range stats.DailyBuckets {
				bucketTokens += bucket.TotalTokens
			}
			if bucketTokens != wantTokens {
				t.Errorf("daily tokens = %d, want %d", bucketTokens, wantTokens)
			}
		})
	}
}
