package usage_test

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/usage"
)

func TestActivityLogsFeedAttributedUsageAggregation(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}

	now := time.Now()
	geminiModel, vscodeSource := "gemini-2.5-pro", "vscode"
	claudeModel, cliSource := "claude-sonnet-4", "cli"
	hostEmail, routedID, routedEmail := "host@example.com", "relay-account", "relay@example.com"
	geminiInput, geminiOutput, geminiCache, geminiTotal := 100, 50, 25, 175
	claudeInput, claudeOutput, claudeTotal := 40, 60, 100
	requestBody := `{"messages":[{"role":"user","content":"hello"}]}`

	activity.Enqueue(&model.ActivityLog{
		ID:                 "gemini-request",
		Timestamp:          now.Add(-time.Minute).UnixMilli(),
		Method:             "POST",
		Path:               "/v1/chat/completions",
		StatusCode:         200,
		DurationMs:         120,
		InputTokens:        &geminiInput,
		OutputTokens:       &geminiOutput,
		CacheReadTokens:    &geminiCache,
		TotalTokens:        &geminiTotal,
		ModelID:            &geminiModel,
		ClientSource:       &vscodeSource,
		HostAccountEmail:   &hostEmail,
		RoutedAccountID:    &routedID,
		RoutedAccountEmail: &routedEmail,
		IsRelayed:          true,
	}, &model.ActivityPayload{
		LogID:       "gemini-request",
		RequestBody: &requestBody,
	})
	activity.Enqueue(&model.ActivityLog{
		ID:           "claude-request",
		Timestamp:    now.Add(-30 * time.Second).UnixMilli(),
		Method:       "POST",
		Path:         "/v1/messages",
		StatusCode:   200,
		DurationMs:   80,
		InputTokens:  &claudeInput,
		OutputTokens: &claudeOutput,
		TotalTokens:  &claudeTotal,
		ModelID:      &claudeModel,
		ClientSource: &cliSource,
	}, nil)
	if err := activity.Close(); err != nil {
		t.Fatalf("flush activity store: %v", err)
	}

	reader, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("reopen activity store: %v", err)
	}
	defer reader.Close()

	logs, err := reader.ListRecent(10)
	if err != nil {
		t.Fatalf("list activity logs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("activity log count = %d, want 2", len(logs))
	}
	byID := make(map[string]model.ActivityLog, len(logs))
	for _, log := range logs {
		byID[log.ID] = log
	}
	persisted := byID["gemini-request"]
	if persisted.ModelID == nil || *persisted.ModelID != geminiModel ||
		persisted.ClientSource == nil || *persisted.ClientSource != vscodeSource ||
		persisted.RoutedAccountID == nil || *persisted.RoutedAccountID != routedID ||
		persisted.HostAccountEmail == nil || *persisted.HostAccountEmail != hostEmail ||
		!persisted.IsRelayed || !persisted.HasPayload {
		t.Fatalf("persisted attribution = %+v", persisted)
	}
	payload, err := reader.GetPayload("gemini-request")
	if err != nil || payload == nil || payload.RequestBody == nil || *payload.RequestBody != requestBody {
		t.Fatalf("persisted payload = %+v, err=%v", payload, err)
	}

	repository := usage.NewUsageRepository(session.NewReader(), paths, store.NewPricingCatalogFromJSON([]byte(`{}`)), nil)
	defer repository.Close()
	stats, err := repository.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("aggregate usage: %v", err)
	}
	if stats.TotalTokens != 275 || stats.TotalInput != 140 || stats.TotalOutput != 110 || stats.TotalCacheRead != 25 || stats.TotalCalls != 2 {
		t.Fatalf("usage totals = %+v", stats)
	}

	models := make(map[string]int64, len(stats.ModelBuckets))
	for _, bucket := range stats.ModelBuckets {
		models[bucket.ID] = bucket.TotalTokens
	}
	if models[geminiModel] != 175 || models[claudeModel] != 100 {
		t.Fatalf("model attribution = %v", models)
	}
	sources := make(map[string]int64, len(stats.SourceBuckets))
	for _, bucket := range stats.SourceBuckets {
		sources[bucket.ID] = bucket.TotalTokens
	}
	if sources[vscodeSource] != 175 || sources[cliSource] != 100 {
		t.Fatalf("source attribution = %v", sources)
	}
}
