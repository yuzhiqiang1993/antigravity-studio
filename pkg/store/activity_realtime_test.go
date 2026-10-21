package store

import (
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 落库监听器必须在每条日志写入成功后触发（实时事件链的数据源）。
func TestActivityStore_RecordListenerFires(t *testing.T) {
	dir := t.TempDir()
	paths := NewAppDataPaths(dir)
	store, err := NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer store.Close()

	var mu sync.Mutex
	var seen []string
	store.SetRecordListener(func(l *model.ActivityLog) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, l.ID)
	})

	store.Enqueue(&model.ActivityLog{
		ID:        "pending-1",
		Timestamp: time.Now().UnixMilli(),
		Method:    "POST",
		Path:      "/v1internal:x:streamGenerateContent",
		StatusCode: 0,
	}, nil)

	waitFor(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(seen) == 1
	})

	mu.Lock()
	got := append([]string{}, seen...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "pending-1" {
		t.Fatalf("record listener fired = %v, want [pending-1]", got)
	}
}

// pending（status=0）落库后由同一 id 的终态覆盖写回，前端据此做 upsert。
func TestActivityStore_PendingOverwrittenByFinal(t *testing.T) {
	dir := t.TempDir()
	paths := NewAppDataPaths(dir)
	store, err := NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer store.Close()

	now := time.Now()
	store.Enqueue(&model.ActivityLog{
		ID:         "req-upsert-1",
		Timestamp:  now.UnixMilli(),
		Method:     "POST",
		Path:       "/v1internal/x:streamGenerateContent",
		StatusCode: 0,
		DurationMs: 0,
	}, nil)
	waitFor(t, 2*time.Second, func() bool {
		logs, err := store.ListRecent(10)
		return err == nil && len(logs) == 1 && logs[0].StatusCode == 0
	})

	// 终态覆盖写（INSERT OR REPLACE）
	sessionID := "sess-abc"
	modelID := "gemini-2.5-pro"
	client := "Antigravity IDE"
	strategy := "STICKY_SESSION"
	total, input, output := 1200, 800, 100
	store.Enqueue(&model.ActivityLog{
		ID:               "req-upsert-1",
		Timestamp:        now.UnixMilli(),
		Method:           "POST",
		Path:             "/v1internal/x:streamGenerateContent",
		StatusCode:       200,
		DurationMs:       4200,
		FirstTokenMs:     ptr64(1600),
		TotalTokens:      &total,
		InputTokens:      &input,
		OutputTokens:     &output,
		ModelID:          &modelID,
		ClientSource:     &client,
		SessionID:        &sessionID,
		RoutingStrategy:  &strategy,
		IsOfficialPassthrough: true,
		IsSubagent:       false,
	}, nil)

	waitFor(t, 2*time.Second, func() bool {
		logs, err := store.ListRecent(10)
		return err == nil && len(logs) == 1 && logs[0].StatusCode == 200
	})

	logs, err := store.ListRecent(10)
	if err != nil {
		t.Fatalf("list recent: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 record after upsert, got %d", len(logs))
	}
	final := logs[0]
	if final.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", final.StatusCode)
	}
	if final.DurationMs != 4200 {
		t.Fatalf("duration = %d, want 4200", final.DurationMs)
	}
	if final.SessionID == nil || *final.SessionID != sessionID {
		t.Fatalf("session_id = %v, want %s", final.SessionID, sessionID)
	}
	if final.RoutingStrategy == nil || *final.RoutingStrategy != strategy {
		t.Fatalf("routing_strategy = %v, want %s", final.RoutingStrategy, strategy)
	}
	if final.ModelID == nil || *final.ModelID != modelID {
		t.Fatalf("model_id = %v, want %s", final.ModelID, modelID)
	}
	if final.TotalTokens == nil || *final.TotalTokens != total {
		t.Fatalf("total_tokens = %v, want %d", final.TotalTokens, total)
	}
	if final.FirstTokenMs == nil || *final.FirstTokenMs != 1600 {
		t.Fatalf("first_token_ms = %v, want 1600", final.FirstTokenMs)
	}
	if !final.IsOfficialPassthrough {
		t.Fatal("is_official should survive the upsert")
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}

func ptr64(v int64) *int64 { return &v }
