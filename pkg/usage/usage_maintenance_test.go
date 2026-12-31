package usage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageCancellationDoesNotPublishPartialCheckpoints(t *testing.T) {
	r, _, pricing, _, _ := usageQueryTestRepository(t)
	tokens := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
	path := usageTestDB(t, [][]byte{usageTestGen(tokens, "m", "m")}, nil)
	dir := filepath.Dir(path)
	r.conversationRoots = []conversationScanRoot{{dir, "cli"}}
	if _, err := r.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	cache := r.paths.DeepStatsCacheFile()
	initial, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	checkpoints := maps.Clone(r.scannedMtimes)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 * usageScanBatch {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("copy-%02d.db", i)), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func() {
		t.Helper()
		now, err := os.ReadFile(cache)
		if err != nil || !bytes.Equal(now, initial) || !maps.Equal(r.scannedMtimes, checkpoints) || len(r.query.entries) != 0 || !r.query.lastScan.IsZero() {
			t.Fatalf("cancel published an incomplete snapshot: error=%v checkpoints=%d", err, len(r.scannedMtimes))
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stats, err := r.QueryUsageStatsContext(ctx, "7d", nil, nil, pricing, true, func(ctx context.Context) error {
		if !r.sessions.Files.TryLock() {
			t.Fatal("paused with a conversation file lock")
		}
		r.sessions.Files.Unlock()
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || stats != nil {
		t.Fatalf("cancellation: %v", err)
	}
	check()
	// 原子替换之前中止编码也必须留下旧缓存。
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	work := usageWork{ctx: ctx, yield: func(ctx context.Context) error { stop(); return ctx.Err() }}
	next := map[string][]ParsedEntry{}
	for i := range 100 {
		next[fmt.Sprint(i)] = []ParsedEntry{{ConversationID: fmt.Sprint(i), AppSource: "cli"}}
	}
	if _, _, err := r.commitUsageSnapshot(work, next, nil, false, len(next), time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatal("encoding not canceled", err)
	}
	check()
	stats, err = r.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false)
	if err != nil || stats.TotalCalls != 1+2*usageScanBatch || len(r.scannedMtimes) != 1+2*usageScanBatch {
		t.Fatal("failed to retry complete scan", err)
	}
}
