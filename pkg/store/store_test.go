package store_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/usage"
)

func TestRecordListenerUnregisterWaitsForCallback(t *testing.T) {
	activity, err := store.NewActivityStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	activity.SetRecordListener(func(*model.ActivityLog) {
		close(entered)
		<-release
	})
	activity.Enqueue(&model.ActivityLog{ID: "listener-pending"}, nil)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("record listener did not start")
	}

	unregistered := make(chan struct{})
	go func() {
		activity.SetRecordListener(nil)
		close(unregistered)
	}()
	select {
	case <-unregistered:
		t.Fatal("listener was unregistered before its running callback finished")
	case <-time.After(30 * time.Millisecond):
	}
	unblock()
	select {
	case <-unregistered:
	case <-time.After(2 * time.Second):
		t.Fatal("listener unregister did not finish")
	}
	activity.Enqueue(&model.ActivityLog{ID: "listener-removed"}, nil)
}

func TestRecentCompletedLogsExcludePendingBeforeLimit(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []int{200, 500, 499} {
		writer.Enqueue(&model.ActivityLog{
			ID: fmt.Sprintf("completed-%d", i), Timestamp: int64(1000 + i), StatusCode: status,
		}, nil)
	}
	for i := 0; i < 12; i++ {
		writer.Enqueue(&model.ActivityLog{
			ID: fmt.Sprintf("pending-%d", i), Timestamp: int64(2000 + i), StatusCode: 0,
		}, nil)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	completed, err := reader.ListRecentCompleted(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(completed) != 2 || completed[0].ID != "completed-2" || completed[1].ID != "completed-1" {
		t.Fatalf("recent completed logs = %+v, want latest two terminal records", completed)
	}
	recent, err := reader.ListRecent(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 10 || recent[0].ID != "pending-11" {
		t.Fatalf("general recent query changed: %+v", recent)
	}
}

func TestActivityLogsFeedAttributedUsageAggregation(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	activity, err := store.NewActivityStore(paths)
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

	reader, err := store.NewActivityStore(paths)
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

	repository := usage.NewUsageRepository(paths, store.NewPricingCatalogFromJSON([]byte(`{}`)))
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
