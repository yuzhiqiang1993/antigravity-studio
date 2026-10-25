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

func TestGetModelLatencyOverviewMatchesOverallStatistics(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}

	int64Ptr := func(value int64) *int64 { return &value }
	floatPtr := func(value float64) *float64 { return &value }
	strPtr := func(value string) *string { return &value }
	version5 := 5

	now := time.Now()
	m1 := "gemini-3.8-flash-high"
	m2 := "gemini-4-argon-medium"

	// 模型 1：两条成功请求
	l1 := model.ActivityLog{
		ID: "m1-req-1", Timestamp: now.Add(-2 * time.Minute).UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 2000,
		FirstTokenMs: int64Ptr(400), TokensPerSecond: floatPtr(50), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m1),
	}
	l2 := model.ActivityLog{
		ID: "m1-req-2", Timestamp: now.Add(-time.Minute).UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 4000,
		FirstTokenMs: int64Ptr(600), TokensPerSecond: floatPtr(70), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m1),
	}
	// 模型 2：一条成功，一条失败
	l3 := model.ActivityLog{
		ID: "m2-req-1", Timestamp: now.Add(-30 * time.Second).UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 3000,
		FirstTokenMs: int64Ptr(800), TokensPerSecond: floatPtr(30), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m2),
	}
	l4 := model.ActivityLog{
		ID: "m2-req-2", Timestamp: now.UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 500, DurationMs: 5000,
		FirstTokenMs: int64Ptr(5000), TokensPerSecond: floatPtr(10), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m2),
	}

	for _, item := range []*model.ActivityLog{&l1, &l2, &l3, &l4} {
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

	// 1. 先查全局分页指标
	page, err := reader.QueryLogsMulti(1, 20, "", "", 0, nil)
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	kpi := page.Statistics

	// 2. 查全量模型耗时统计
	overview, err := reader.GetModelLatencyOverview(model.ActivityLogFilter{})
	if err != nil {
		t.Fatalf("get model latency overview: %v", err)
	}

	// 3. 验证整体汇总与主界面 KPI 严格对齐
	if overview.ActiveModelCount != 2 {
		t.Errorf("active models = %d, want 2", overview.ActiveModelCount)
	}
	if overview.TotalCompletedRequests != kpi.DurationSamples {
		t.Errorf("completed = %d, want %d", overview.TotalCompletedRequests, kpi.DurationSamples)
	}
	if overview.OverallAvgTtft == nil || float64(*overview.OverallAvgTtft) != kpi.AverageFirstTokenMs {
		t.Errorf("overall avg ttft = %v, want %v", overview.OverallAvgTtft, kpi.AverageFirstTokenMs)
	}
	if overview.OverallAvgTps == nil || math.Abs(*overview.OverallAvgTps-kpi.AverageTps) > 0.001 {
		t.Errorf("overall avg tps = %v, want %v", overview.OverallAvgTps, kpi.AverageTps)
	}
	if overview.OverallAvgDuration != int64(kpi.AverageDuration) {
		t.Errorf("overall avg duration = %d, want %v", overview.OverallAvgDuration, kpi.AverageDuration)
	}

	// 4. 验证模型 1 明细指标
	if len(overview.Models) < 2 {
		t.Fatalf("models count = %d, want 2", len(overview.Models))
	}
	mod1 := overview.Models[0]
	if mod1.ModelID != m1 {
		t.Errorf("first model = %s, want %s", mod1.ModelID, m1)
	}
	if mod1.CompletedCount != 2 || mod1.TotalRequests != 2 {
		t.Errorf("mod1 completed/total = %d/%d, want 2/2", mod1.CompletedCount, mod1.TotalRequests)
	}
	if mod1.AverageFirstTokenMs != 500 { // (400 + 600) / 2
		t.Errorf("mod1 avg ttft = %d, want 500", mod1.AverageFirstTokenMs)
	}
	if mod1.AverageTps == nil || math.Abs(*mod1.AverageTps-60) > 0.001 { // (50 + 70) / 2
		t.Errorf("mod1 avg tps = %v, want 60", mod1.AverageTps)
	}
	if mod1.AverageDurationMs != 3000 { // (2000 + 4000) / 2
		t.Errorf("mod1 avg duration = %d, want 3000", mod1.AverageDurationMs)
	}

	// 5. 验证模型 2 明细指标（失败请求不计入完成数、首字和 TPS）
	mod2 := overview.Models[1]
	if mod2.ModelID != m2 {
		t.Errorf("second model = %s, want %s", mod2.ModelID, m2)
	}
	if mod2.CompletedCount != 1 || mod2.TotalRequests != 2 {
		t.Errorf("mod2 completed/total = %d/%d, want 1/2", mod2.CompletedCount, mod2.TotalRequests)
	}
	if mod2.AverageFirstTokenMs != 800 {
		t.Errorf("mod2 avg ttft = %d, want 800", mod2.AverageFirstTokenMs)
	}
	if mod2.AverageTps == nil || math.Abs(*mod2.AverageTps-30) > 0.001 {
		t.Errorf("mod2 avg tps = %v, want 30", mod2.AverageTps)
	}
	if mod2.AverageDurationMs != 3000 {
		t.Errorf("mod2 avg duration = %d, want 3000", mod2.AverageDurationMs)
	}
}
