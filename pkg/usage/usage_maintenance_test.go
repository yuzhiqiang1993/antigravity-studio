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

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	stats, err := r.QueryUsageStatsContext(ctx, "7d", nil, nil, pricing, model.UsageManualRefresh, func(ctx context.Context) error {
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

func TestUsageHistoryCancellationAndRetry(t *testing.T) {
	r, db, pricing, custom, at := usageQueryTestRepository(t)
	const count = 4097
	_, err := db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < ?)
		INSERT INTO activity_logs (id,timestamp,method,path,status_code,duration_ms,session_id,client_source,model_id,input_tokens,total_tokens)
		SELECT 'batch-' || i, ?, 'POST','/generate',200,1,'log-session','ide','m',1,1 FROM n`, count, at)
	if err != nil {
		t.Fatal(err)
	}
	// 区间查询和内存对账都应能在中途取消，且不能发布不完整的汇总。
	for _, stopAt := range []int{1, 6} {
		ctx, cancel := context.WithCancel(t.Context())
		pauses := 0
		stats, err := r.QueryUsageStatsContext(ctx, "custom", custom, nil, pricing, model.UsageCached, func(ctx context.Context) error {
			pauses++
			if pauses == stopAt {
				cancel()
			}
			return ctx.Err()
		})
		cancel()
		if !errors.Is(err, context.Canceled) || stats != nil || len(r.query.entries) != 0 {
			t.Fatalf("第 %d 次让行取消失败，已让行 %d 次，缓存 %d 项，错误 %v", stopAt, pauses, len(r.query.entries), err)
		}
	}
	usageQueryTestInsert(t, db, "after", at, 9)
	stats, err := r.QueryUsageStatsWithPricing("custom", custom, nil, pricing, false)
	if err != nil || stats.TotalCalls != count+1 || stats.TotalTokens != count+9 {
		t.Fatal("取消后的重查遗漏记录", err)
	}
	if _, err = r.QueryUsageStatsContext(t.Context(), "custom", custom, nil, pricing, model.UsageCached, func(context.Context) error {
		return errors.New("命中历史缓存时重复执行了汇总")
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUsageColdCacheCanStopBeforePublish(t *testing.T) {
	r, _, _, _, _ := usageQueryTestRepository(t)
	var data bytes.Buffer
	data.WriteString(`{"version":13,"conversations":[`)
	for i := range 130 {
		if i > 0 {
			data.WriteByte(',')
		}
		fmt.Fprintf(&data, `{"conversationId":"c%d","entries":[{"input":1}]}`, i)
	}
	data.WriteString(`]}`)
	if err := os.WriteFile(r.paths.DeepStatsCacheFile(), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	entries, err := r.loadDiskCacheEntries(usageWork{ctx: ctx, yield: func(ctx context.Context) error {
		if !r.mu.TryLock() {
			t.Fatal("持有仓储锁等待")
		}
		r.mu.Unlock()
		cancel()
		return ctx.Err()
	}})
	if !errors.Is(err, context.Canceled) || entries != nil || r.cachedEntries != nil || r.diskCacheFileInfo != nil {
		t.Fatal("取消后仍发布冷缓存", err)
	}
	if entries, err := r.loadDiskCacheEntries(usageWork{ctx: t.Context()}); err != nil || len(entries) != 130 {
		t.Fatal("重读冷缓存失败", err)
	}
}

func TestUsageAutomaticRefreshKeepsOtherHistory(t *testing.T) {
	r, db, pricing, custom, at := usageQueryTestRepository(t)
	usageQueryTestInsert(t, db, "old", at, 12)
	check := func(filter *model.UsageFilter, mode model.UsageRefresh, want int64) {
		t.Helper()
		stats, err := r.QueryUsageStatsContext(t.Context(), "custom", custom, filter, pricing, mode, nil)
		if err != nil || stats.TotalTokens != want {
			t.Fatalf("刷新模式 %d 期望 %d，实际 %v，错误 %v", mode, want, stats, err)
		}
	}
	ide := &model.UsageFilter{Sources: []string{"ide"}}
	check(nil, model.UsageCached, 12)
	check(ide, model.UsageCached, 12)
	usageQueryTestInsert(t, db, "new", at, 8)
	check(ide, model.UsageAutoRefresh, 20)
	check(ide, model.UsageCached, 20)
	check(nil, model.UsageCached, 12)
	check(ide, model.UsageManualRefresh, 20)
	check(nil, model.UsageCached, 20)
}
