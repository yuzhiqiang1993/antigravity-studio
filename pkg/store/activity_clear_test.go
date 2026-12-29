package store

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 清空日志必须落地为真实磁盘回收：否则前端显示的库体积不会下降，
// 用户会怀疑数据没有被删除。
func TestClearLogsReclaimsDatabaseSize(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	store, err := NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer store.Close()

	payload := make([]byte, 64*1024)
	for i := range payload {
		payload[i] = 'a'
	}
	body := string(payload)
	store.Enqueue(&model.ActivityLog{
		ID:        "log-1",
		Timestamp: time.Now().UnixMilli(),
		Method:    "POST",
		Path:      "/v1/chat/completions",
	}, &model.ActivityPayload{RequestBody: &body})

	// 等待批量写入落地：WAL 出现记录即代表 payload 已入库。
	deadline := time.Now().Add(5 * time.Second)
	var before int64
	for {
		if size, err := store.DatabaseSizeBytes(); err == nil {
			before = size
		}
		if before > int64(len(payload)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("log payload never landed, size=%d", before)
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := store.ClearLogs(); err != nil {
		t.Fatalf("clear logs: %v", err)
	}
	after, err := store.DatabaseSizeBytes()
	if err != nil {
		t.Fatalf("database size after clear: %v", err)
	}
	if after >= before-int64(len(payload)/2) {
		t.Fatalf("database size after clear = %d, before = %d: disk space was not reclaimed", after, before)
	}
}

func TestActivityStoreSessionVersionIsolation(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	s, err := NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer s.Close()

	waitVersion := func(want uint64) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for s.Version() < want {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for global version >= %d (got %d)", want, s.Version())
			}
			time.Sleep(15 * time.Millisecond)
		}
	}

	convA := "conv-a"
	convB := "conv-b"
	childOfA := "child-of-a"
	parentMeta := `{"parent_session_id":"conv-a"}`

	baseA := s.SessionVersion(convA)
	baseB := s.SessionVersion(convB)

	s.Enqueue(&model.ActivityLog{
		ID:        "log-b-1",
		Timestamp: time.Now().UnixMilli(),
		Method:    "POST",
		Path:      "/v1/chat",
		SessionID: &convB,
	}, nil)
	waitVersion(1)

	if s.SessionVersion(convB) == baseB {
		t.Fatalf("expected convB session version to advance")
	}
	if s.SessionVersion(convA) != baseA {
		t.Fatalf("unrelated write to convB must not invalidate convA session version")
	}

	// 子代理写入（带 parent_session_id）必须同时递增父会话版本
	s.Enqueue(&model.ActivityLog{
		ID:                "log-sub-a-1",
		Timestamp:         time.Now().UnixMilli(),
		Method:            "POST",
		Path:              "/v1/chat",
		SessionID:         &childOfA,
		ExtraMetadataJSON: &parentMeta,
	}, nil)
	waitVersion(2)

	afterSubA := s.SessionVersion(convA)
	if afterSubA == baseA {
		t.Fatalf("expected subagent write with parent_session_id to bump convA session version")
	}

	// 清空日志必须递增全局 epoch，令所有会话版本失效
	if err := s.ClearLogs(); err != nil {
		t.Fatalf("clear logs: %v", err)
	}
	if s.SessionVersion(convA) == afterSubA {
		t.Fatalf("expected ClearLogs to bump session version epoch for convA")
	}
}

func TestActivityQueryVersionCacheAndFlushCheckpoint(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	s, err := NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer s.Close()

	now := time.Now().UnixMilli()
	for i := range 3 {
		s.Enqueue(&model.ActivityLog{
			ID:         "log-cache-" + string(rune('a'+i)),
			Timestamp:  now + int64(i),
			Method:     "POST",
			Path:       "/v1/chat/completions",
			StatusCode: 200,
			DurationMs: 120,
		}, nil)
	}
	s.Flush(t.Context())

	page1, err := s.QueryLogsMulti(1, 2, "", "", 0, nil)
	if err != nil || page1.Total != 3 || page1.Statistics.TotalCount != 3 {
		t.Fatalf("page1 mismatch: err=%v total=%d stats=%+v", err, page1.Total, page1.Statistics)
	}
	// 翻页命中同一版本缓存
	page2, err := s.QueryLogsMulti(2, 2, "", "", 0, nil)
	if err != nil || len(page2.Items) != 1 || page2.Statistics.TotalCount != 3 {
		t.Fatalf("page2 mismatch: err=%v len=%d stats=%+v", err, len(page2.Items), page2.Statistics)
	}
	facets1, err := s.ActivityFilterFacets(10)
	if err != nil || len(facets1.Endpoints) != 1 {
		t.Fatalf("facets1 mismatch: err=%v facets=%+v", err, facets1)
	}
	// 修改返回切片不应污染内部缓存
	facets1.Endpoints[0].Count = 999
	facets2, err := s.ActivityFilterFacets(10)
	if err != nil || facets2.Endpoints[0].Count != 3 {
		t.Fatalf("facets cache mutated or wrong count: err=%v facets=%+v", err, facets2)
	}

	// 新写入推进 Version() 后缓存必须自动失效
	s.Enqueue(&model.ActivityLog{
		ID:         "log-cache-d",
		Timestamp:  now + 10,
		Method:     "POST",
		Path:       "/v1/messages",
		StatusCode: 500,
	}, nil)
	s.Flush(t.Context())

	pageAfter, err := s.QueryLogsMulti(1, 10, "", "", 0, nil)
	if err != nil || pageAfter.Total != 4 || pageAfter.Statistics.FailedCount != 1 {
		t.Fatalf("cache failed to invalidate after write: err=%v page=%+v", err, pageAfter)
	}
	if err := s.CheckpointWAL(t.Context()); err != nil {
		t.Fatalf("CheckpointWAL failed: %v", err)
	}
}
