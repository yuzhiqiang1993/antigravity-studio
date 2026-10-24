package store_test

import (
	"math"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 统计口径必须只取成功请求（2xx–3xx）作为首字/耗时/速率样本；
// 生成速率要求 Version 5 且无不可测原因；缓存命中率分母包含缓存写入。
func TestQueryLogsStatisticsUseSuccessfulSamples(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}

	intPtr := func(value int) *int { return &value }
	int64Ptr := func(value int64) *int64 { return &value }
	floatPtr := func(value float64) *float64 { return &value }
	version5, version4 := 5, 4

	now := time.Now()
	base := func(id string, status int, duration int64) model.ActivityLog {
		return model.ActivityLog{
			ID: id, Timestamp: now.Add(-time.Minute).UnixMilli(),
			Method: "POST", Path: "/v1/chat/completions", StatusCode: status, DurationMs: duration,
		}
	}

	a := base("stream-success", 200, 2000)
	a.FirstTokenMs, a.TokensPerSecond, a.SpeedMetricsVersion = int64Ptr(500), floatPtr(20), &version5
	a.InputTokens, a.OutputTokens = intPtr(100), intPtr(100)
	a.CacheReadTokens, a.CacheWriteTokens = intPtr(400), intPtr(100)
	a.PerformanceOutputTokens, a.GenerationDurationMs = intPtr(90), int64Ptr(1500)

	// 3xx 属于成功；非流式没有首字与生成速率，但有 E2E 吞吐与总耗时。
	b := base("redirect-success", 302, 1000)
	b.InputTokens, b.OutputTokens = intPtr(50), intPtr(50)
	b.CacheReadTokens, b.CacheWriteTokens = intPtr(0), intPtr(0)

	c := base("failed", 500, 9000)
	c.FirstTokenMs, c.TokensPerSecond, c.SpeedMetricsVersion = int64Ptr(9000), floatPtr(900), &version5
	c.InputTokens, c.OutputTokens = intPtr(300), intPtr(300)
	c.CacheReadTokens, c.CacheWriteTokens = intPtr(0), intPtr(0)

	// 历史版本速率与 0ms 首字都不是有效样本。
	d := base("historical-speed", 200, 3000)
	d.FirstTokenMs, d.TokensPerSecond, d.SpeedMetricsVersion = int64Ptr(0), floatPtr(99), &version4
	d.OutputTokens = intPtr(60)

	for _, item := range []*model.ActivityLog{&a, &b, &c, &d} {
		writer.Enqueue(item, nil)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("flush activity store: %v", err)
	}

	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("reopen activity store: %v", err)
	}
	defer reader.Close()

	page, err := reader.QueryLogsMulti(1, 20, "", "", 0, nil)
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	stats := page.Statistics

	if stats.TotalCount != 4 || stats.FailedCount != 1 {
		t.Fatalf("total/failed = %d/%d, want 4/1", stats.TotalCount, stats.FailedCount)
	}
	if stats.FirstTokenSamples != 1 || stats.AverageFirstTokenMs != 500 {
		t.Fatalf("ttft samples/avg = %d/%v, want 1/500", stats.FirstTokenSamples, stats.AverageFirstTokenMs)
	}
	if stats.TpsSamples != 1 || stats.AverageTps != 20 {
		t.Fatalf("tps samples/avg = %d/%v, want 1/20", stats.TpsSamples, stats.AverageTps)
	}
	if stats.E2eTpsSamples != 3 || math.Abs(stats.AverageE2eTps-40) > 0.001 {
		t.Fatalf("e2e samples/avg = %d/%v, want 3/40", stats.E2eTpsSamples, stats.AverageE2eTps)
	}
	if stats.DurationSamples != 3 || math.Abs(stats.AverageDuration-2000) > 0.001 {
		t.Fatalf("duration samples/avg = %d/%v, want 3/2000", stats.DurationSamples, stats.AverageDuration)
	}
	if stats.CacheSamples != 3 || math.Abs(stats.CacheHitRate-400.0/950.0*100) > 0.01 {
		t.Fatalf("cache samples/rate = %d/%v, want 3/%v", stats.CacheSamples, stats.CacheHitRate, 400.0/950.0*100)
	}
}
