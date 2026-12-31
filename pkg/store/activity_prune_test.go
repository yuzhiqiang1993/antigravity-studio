package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func seedPruneLogs(t *testing.T, s *ActivityStore, prefix string, stamp int64, count int) {
	t.Helper()
	if _, err := s.writerHandle().Exec(`WITH RECURSIVE ids(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM ids WHERE i<?)
		INSERT INTO activity_logs(id,timestamp,method,path,status_code,duration_ms,has_payload)
		SELECT ?||i,?,'POST','/test',200,100,1 FROM ids`, count, prefix, stamp); err != nil {
		t.Fatal(err)
	}
	if _, err := s.writerHandle().Exec(`INSERT INTO activity_payloads (log_id) SELECT id FROM activity_logs WHERE id LIKE ?`, prefix+"%"); err != nil {
		t.Fatal(err)
	}
}

func pruneCount(t *testing.T, s *ActivityStore, query string, want int) {
	t.Helper()
	var got int
	if err := s.DB().QueryRow(query).Scan(&got); err != nil || got != want {
		t.Fatalf("%s: got %d want %d err %v", query, got, want, err)
	}
}

func TestPruneYieldsWriterAndResumesAfterCancellation(t *testing.T) {
	s, err := NewActivityStore(NewAppDataPaths(t.TempDir()), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const expired = 2*activityPruneBatch + 7
	seedPruneLogs(t, s, "expired-", time.Now().Add(-8*24*time.Hour).UnixMilli(), expired)
	initial, epoch := s.Version(), s.PurgeEpoch()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	removed, err := s.PruneLogsBatched(ctx, 7, func(ctx context.Context) error {
		if s.Version() <= initial || s.PurgeEpoch() <= epoch {
			t.Fatal("stale caches after a committed batch")
		}
		pruneCount(t, s, "SELECT COUNT(*) FROM activity_payloads", expired-activityPruneBatch)
		if !s.writeMu.TryLock() {
			t.Fatal("write lock held during pause")
		}
		s.writeMu.Unlock()
		s.Enqueue(&model.ActivityLog{ID: "fresh", Method: "POST", Path: "/fresh", Timestamp: time.Now().UnixMilli()}, nil)
		wait, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		s.Flush(wait)
		pruneCount(t, s, "SELECT COUNT(*) FROM activity_logs WHERE id='fresh'", 1)
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || removed != activityPruneBatch {
		t.Fatal(removed, err)
	}
	if removed, err = s.PruneLogs(t.Context(), 7); err != nil || removed != expired-activityPruneBatch {
		t.Fatal(removed, err)
	}
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_logs", 1)
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_payloads", 0)
	version := s.Version()
	if removed, err = s.PruneLogs(t.Context(), 7); err != nil || removed != 0 || version != s.Version() {
		t.Fatal("empty round", removed, err)
	}
}

func TestPruneKeepsNewestPayloadsAndAtomicFlags(t *testing.T) {
	s, err := NewActivityStore(NewAppDataPaths(t.TempDir()), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const over = 2*activityPruneBatch + 3
	now := time.Now().UnixMilli()
	// 相同时间戳以 rowid 较新的优先，稍后插入的旧时间戳排在最末。
	seedPruneLogs(t, s, "entry-", now, maxRetainedActivityPayloads+over-1)
	seedPruneLogs(t, s, "older-", now-1, 1)
	if _, err := s.writerHandle().Exec(`PRAGMA foreign_keys=OFF; INSERT INTO activity_payloads(log_id) VALUES ('orphan'); PRAGMA foreign_keys=ON;`); err != nil {
		t.Fatal(err)
	}
	checkFlags := func() {
		pruneCount(t, s, "SELECT COUNT(*) FROM activity_logs l WHERE l.has_payload != EXISTS(SELECT 1 FROM activity_payloads p WHERE p.log_id=l.id)", 0)
	}
	rounds := 0
	removed, err := s.PruneLogsBatched(t.Context(), 7, func(ctx context.Context) error { rounds++; checkFlags(); return ctx.Err() })
	if err != nil || removed != over || rounds != 2 {
		t.Fatal(removed, rounds, err)
	}
	checkFlags()
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_logs", maxRetainedActivityPayloads+over)
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_payloads", maxRetainedActivityPayloads)
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_payloads WHERE log_id IN ('older-1','orphan','entry-1','entry-258')", 0)
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_payloads WHERE log_id='entry-259'", 1)
}

// 清空可能让 SQLite 重新使用 rowid。旧分界不能继续作用于清空之后的行。
func TestPruneRechecksPayloadBoundaryAfterClear(t *testing.T) {
	s, err := NewActivityStore(NewAppDataPaths(t.TempDir()), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UnixMilli()
	seedPruneLogs(t, s, "capture-", now, maxRetainedActivityPayloads+2*activityPruneBatch)
	paused := false
	n, err := s.PruneLogsBatched(t.Context(), 7, func(ctx context.Context) error {
		if paused {
			t.Fatal("new captures unexpectedly need trimming")
		}
		paused = true
		if err := s.ClearLogs(); err != nil {
			return err
		}
		seedPruneLogs(t, s, "new-", now-100, 5)
		return nil
	})
	if err != nil || n != activityPruneBatch || !paused {
		t.Fatal(n, err)
	}
	pruneCount(t, s, "SELECT COUNT(*) FROM activity_payloads", 5)
}
