package store_test

import (
	"math"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 统计口径必须只取成功请求（2xx–3xx 且无终态错误）作为首字/耗时/速率样本；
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
	strPtr := func(value string) *string { return &value }
	version5, version4 := 5, 4

	now := time.Now()
	base := func(id string, status int, duration int64) model.ActivityLog {
		return model.ActivityLog{
			ID: id, Timestamp: now.Add(-time.Minute).UnixMilli(),
			Method: "POST", Path: "/v1/chat/completions", StatusCode: status, DurationMs: duration,
		}
	}

	a := base("stream-success", 200, 2000)
	// 既有辅助任务仍沿用原性能统计口径。
	a.CompressionState = strPtr("title_generation")
	a.FirstTokenMs, a.TokensPerSecond, a.SpeedMetricsVersion = int64Ptr(500), floatPtr(20), &version5
	a.InputTokens, a.OutputTokens = intPtr(100), intPtr(100)
	a.CacheReadTokens, a.CacheWriteTokens = intPtr(400), intPtr(100)
	a.PerformanceOutputTokens, a.GenerationDurationMs = intPtr(90), int64Ptr(1500)

	// 3xx 属于成功；非流式没有首字与生成速率，但有 E2E 吞吐与总耗时。
	b := base("redirect-success", 302, 1000)
	b.InputTokens, b.OutputTokens = intPtr(50), intPtr(50)
	b.CacheReadTokens, b.CacheWriteTokens = intPtr(0), intPtr(0)
	b.ErrorSource, b.ErrorMessage = strPtr(""), strPtr("")

	c := base("failed", 500, 9000)
	c.FirstTokenMs, c.TokensPerSecond, c.SpeedMetricsVersion = int64Ptr(9000), floatPtr(900), &version5
	c.InputTokens, c.OutputTokens = intPtr(300), intPtr(300)
	c.CacheReadTokens, c.CacheWriteTokens = intPtr(0), intPtr(0)

	// 历史版本速率与 0ms 首字都不是有效样本。
	d := base("historical-speed", 200, 3000)
	d.FirstTokenMs, d.TokensPerSecond, d.SpeedMetricsVersion = int64Ptr(0), floatPtr(99), &version4
	d.OutputTokens = intPtr(60)

	// HTTP 200 后读流失败：仅错误来源非空也应排除性能样本，缓存消耗仍保留。
	e := base("stream-read-failed", 200, 100)
	e.IsOfficialPassthrough = true
	e.ErrorSource, e.ErrorMessage = strPtr("UPSTREAM_TRANSPORT"), strPtr("")
	e.FirstTokenMs, e.TokensPerSecond, e.SpeedMetricsVersion = int64Ptr(10), floatPtr(900), &version5
	e.InputTokens, e.OutputTokens = intPtr(25), intPtr(20)
	e.CacheReadTokens, e.CacheWriteTokens = intPtr(50), intPtr(25)

	f := a
	f.ID, f.Path, f.CompressionState = "optimize-success", "/studio/prompt-optimize", strPtr("prompt_optimize")
	g := f
	g.ID, g.Path, g.StatusCode = "optimize-failed", "/v1/chat/completions", 429
	// 无 usage 的失败记录保持 Unknown，不补零。
	g.InputTokens, g.OutputTokens, g.CacheReadTokens, g.CacheWriteTokens = nil, nil, nil, nil
	for _, item := range []*model.ActivityLog{&a, &b, &c, &d, &e, &f, &g} {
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

	if stats.TotalCount != 7 || stats.FailedCount != 3 {
		t.Fatalf("total/failed = %d/%d, want 7/3", stats.TotalCount, stats.FailedCount)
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
	if stats.CacheSamples != 5 || math.Abs(stats.CacheHitRate-850.0/1650.0*100) > 0.01 {
		t.Fatalf("cache samples/rate = %d/%v, want 5/%v", stats.CacheSamples, stats.CacheHitRate, 850.0/1650.0*100)
	}
	for _, tc := range []struct {
		status string
		want   int
	}{
		{"success", 4},
		{"failed", 3},
	} {
		filtered, err := reader.QueryLogsMulti(1, 20, "", "", 0, &model.ActivityLogFilter{Statuses: []string{tc.status}})
		if err != nil {
			t.Fatalf("query %s: %v", tc.status, err)
		}
		if filtered.Total != tc.want {
			t.Fatalf("%s total = %d, want %d", tc.status, filtered.Total, tc.want)
		}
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
		ID: "m1-req-1", Timestamp: now.UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 2000,
		FirstTokenMs: int64Ptr(400), TokensPerSecond: floatPtr(50), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m1),
	}
	l2 := model.ActivityLog{
		ID: "m1-req-2", Timestamp: now.UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 4000,
		FirstTokenMs: int64Ptr(600), TokensPerSecond: floatPtr(70), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m1),
	}
	// 模型 2：一条成功，一条 HTTP 200 但仅错误消息非空的失败请求。
	l3 := model.ActivityLog{
		ID: "m2-req-1", Timestamp: now.UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 3000,
		FirstTokenMs: int64Ptr(800), TokensPerSecond: floatPtr(30), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m2),
	}
	l4 := model.ActivityLog{
		ID: "m2-req-2", Timestamp: now.UnixMilli(),
		Method: "POST", Path: "/v1/chat/completions", StatusCode: 200, DurationMs: 5000,
		FirstTokenMs: int64Ptr(5000), TokensPerSecond: floatPtr(10), SpeedMetricsVersion: &version5,
		ModelID: strPtr(m2), IsOfficialPassthrough: true,
		ErrorMessage: strPtr("unexpected EOF"),
	}

	l5 := l1
	l5.ID, l5.Path, l5.CompressionState = "m1-optimize", "/studio/prompt-optimize", strPtr("prompt_optimize")
	for _, item := range []*model.ActivityLog{&l1, &l2, &l3, &l4, &l5} {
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

	// 今日 Overview 与模型统计使用同一成功耗时口径。
	todayRequests, avgLatencySec, err := reader.GetTodayStats()
	if err != nil {
		t.Fatalf("get today stats: %v", err)
	}
	if todayRequests != 5 || math.Abs(avgLatencySec-3) > 0.001 {
		t.Errorf("today requests/avg = %d/%v, want 5/3s", todayRequests, avgLatencySec)
	}
	tray, err := reader.GetTodayTrayMetrics()
	if err != nil || tray.TodayRequests != 5 || math.Abs(tray.AvgLatencySec-3) > 0.001 || tray.AvgTPS != 50 {
		t.Errorf("tray metrics = %+v, err = %v", tray, err)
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
	if mod1.CompletedCount != 2 || mod1.TotalRequests != 3 {
		t.Errorf("mod1 completed/total = %d/%d, want 2/3", mod1.CompletedCount, mod1.TotalRequests)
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

func TestQuerySessionTokenStats(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("open activity store: %v", err)
	}
	intPtr := func(value int) *int { return &value }
	sid := "sess-ctx-test"
	modelMain := "gemini-4-argon-medium"
	modelAux := "gemini-2.5-flash"
	compNone := "none"
	compTitle := "title_generation"
	compOptimize := "prompt_optimize"

	entries := []*model.ActivityLog{
		{
			ID: "turn-1", Timestamp: 1000, SessionID: &sid,
			Method: "POST", Path: "/v1internal:streamGenerateContent", StatusCode: 200,
			ModelID: &modelMain, CompressionState: &compNone,
			InputTokens: intPtr(1000), CacheReadTokens: intPtr(4000), OutputTokens: intPtr(500),
			ReasoningTokens: intPtr(300), TotalTokens: intPtr(5800),
		},
		{
			ID: "turn-2-main", Timestamp: 2000, SessionID: &sid,
			Method: "POST", Path: "/v1internal:streamGenerateContent", StatusCode: 200,
			ModelID: &modelMain, CompressionState: &compNone,
			InputTokens: intPtr(2000), CacheReadTokens: intPtr(70000), CacheWriteTokens: intPtr(500),
			OutputTokens: intPtr(700), ReasoningTokens: intPtr(1200), TotalTokens: intPtr(74400),
		},
		{
			ID: "turn-3-subagent", Timestamp: 3000, SessionID: &sid,
			Method: "POST", Path: "/v1internal:streamGenerateContent", StatusCode: 200,
			ModelID: &modelAux, IsSubagent: true, CompressionState: &compNone,
			InputTokens: intPtr(500), OutputTokens: intPtr(200), TotalTokens: intPtr(700),
		},
		{
			ID: "turn-4-title", Timestamp: 4000, SessionID: &sid,
			Method: "POST", Path: "/v1internal:generateContent", StatusCode: 200,
			ModelID: &modelAux, CompressionState: &compTitle,
			InputTokens: intPtr(300), OutputTokens: intPtr(20), TotalTokens: intPtr(320),
		},
	}
	entries = append(entries, &model.ActivityLog{
		ID: "turn-5-optimize", Timestamp: 5000, SessionID: &sid,
		Method: "POST", Path: "/studio/prompt-optimize", StatusCode: 200,
		ModelID: &modelAux, CompressionState: &compOptimize,
		InputTokens: intPtr(100), OutputTokens: intPtr(20), TotalTokens: intPtr(120),
	})
	for _, item := range entries {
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

	stats, err := reader.QuerySessionTokenStats()
	if err != nil {
		t.Fatalf("QuerySessionTokenStats: %v", err)
	}
	got, ok := stats[sid]
	if !ok {
		t.Fatalf("missing session stats for %s", sid)
	}
	// TotalTokens 包含优化请求消耗，但不改变主对话次数与上下文。
	if got.TotalTokens != 81340 {
		t.Fatalf("TotalTokens = %d, want 81340", got.TotalTokens)
	}
	// ModelCallCount 仅统计主对话成功请求: turn-1 + turn-2-main = 2
	if got.ModelCallCount != 2 {
		t.Fatalf("ModelCallCount = %d, want 2", got.ModelCallCount)
	}
	// ContextTokens 取最新主对话 turn-2-main 的 input(2000)+cache_read(70000)+cache_write(500)+output(700) = 73200（排除思考 1200、子代理与标题生成）
	if got.ContextTokens != 73200 {
		t.Fatalf("ContextTokens = %d, want 73200", got.ContextTokens)
	}
	if got.LastModelID != modelMain {
		t.Fatalf("LastModelID = %q, want %q", got.LastModelID, modelMain)
	}
}
