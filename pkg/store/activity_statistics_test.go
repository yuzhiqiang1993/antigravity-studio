package store_test

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 统计口径必须只取成功请求（2xx–3xx 且无终态错误）作为首字/耗时/速率样本；
// 生成速率要求 Version 5 且无不可测原因；缓存命中率分母包含缓存写入。
func TestQueryLogsStatisticsUseSuccessfulSamples(t *testing.T) {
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
	reader := persistedActivityLogs(t, &a, &b, &c, &d, &e, &f, &g)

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

func latencyLog(id, modelID string, ts, duration, firstToken int64, tps float64) *model.ActivityLog {
	version := 5
	return &model.ActivityLog{
		ID: id, ModelID: &modelID, Timestamp: ts, Method: "POST", Path: "/v1/chat/completions",
		StatusCode: 200, DurationMs: duration, FirstTokenMs: &firstToken,
		TokensPerSecond: &tps, SpeedMetricsVersion: &version,
	}
}

// 历史日志的扩展字段可能截断。普通调用和宿主标题仍计入耗时，Studio 的标题请求由路径识别。
func TestActivityPerformanceWithMalformedMetadata(t *testing.T) {
	row := func(id, path, state string, ms int64) *model.ActivityLog {
		return &model.ActivityLog{
			ID: id, Method: "POST", Path: path, StatusCode: 200, DurationMs: ms, ModelID: new("chat"),
			CompressionState: new(state), OutputTokens: new(90), ExtraMetadataJSON: new(`{"purpose_subtype":`),
		}
	}
	s := persistedActivityLogs(t,
		row("normal", "/v1/messages", "none", 1000),
		row("host", "/v1/messages", "title_generation", 2000),
		row("studio", "/studio/session-title", "TITLE_GENERATION", 9000),
	)
	page, err := s.QueryLogsFilter(model.ActivityLogFilter{})
	if err != nil || page.Total != 3 || page.Statistics.DurationSamples != 2 || page.Statistics.AverageDuration != 1500 || page.Statistics.E2eTpsSamples != 2 {
		t.Fatalf("statistics=%+v err=%v", page.Statistics, err)
	}
	overview, err := s.GetModelLatencyOverview(model.ActivityLogFilter{})
	if err != nil || overview.TotalCompletedRequests != 2 || overview.OverallAvgDuration != 1500 {
		t.Fatalf("overview=%+v err=%v", overview, err)
	}
}

func TestGetModelLatencyOverviewMatchesOverallStatistics(t *testing.T) {
	const m1, m2 = "gemini-3.8-flash-high", "gemini-4-argon-medium"
	ts := time.Now().UnixMilli()
	l1 := latencyLog("m1-req-1", m1, ts, 2000, 400, 50)
	l2 := latencyLog("m1-req-2", m1, ts, 4000, 600, 70)
	nameHigh := `{"primary_model_id":"gemini-3.8-flash-high","display_name":"Gemini Flash (High)","reasoning_profile":{"level":"high"}}`
	nameMax := `{"primaryModelId":"gemini-3.8-flash-high","detailedDisplayName":"Gemini Flash (Max)"}`
	l1.ModelIdentityJSON, l2.ModelIdentityJSON = &nameHigh, &nameMax
	l3 := latencyLog("m2-req-1", m2, ts, 3000, 800, 30)
	l4 := latencyLog("m2-req-2", m2, ts, 5000, 5000, 10)
	errorMessage := "unexpected EOF"
	l4.IsOfficialPassthrough, l4.ErrorMessage = true, &errorMessage
	l5 := *l1
	state := "prompt_optimize"
	l5.ID, l5.Path, l5.CompressionState = "m1-optimize", "/studio/prompt-optimize", &state
	reader := persistedActivityLogs(t, l1, l2, l3, l4, &l5)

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
	if mod1.DisplayName == nil || *mod1.DisplayName != "Gemini Flash" {
		t.Errorf("mixed reasoning levels have aggregate label %v, want Gemini Flash", mod1.DisplayName)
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
	entries = append(entries, &model.ActivityLog{
		ID: "turn-6-prediction", Timestamp: 6000, SessionID: &sid,
		Method: "POST", Path: "/studio/prompt-prediction", StatusCode: 200,
		ModelID: &modelAux, CompressionState: new("prompt_prediction"),
		InputTokens: intPtr(40), OutputTokens: intPtr(10), TotalTokens: intPtr(50),
	})
	reader := persistedActivityLogs(t, entries...)

	stats, err := reader.QuerySessionTokenStats()
	if err != nil {
		t.Fatalf("QuerySessionTokenStats: %v", err)
	}
	got, ok := stats[sid]
	if !ok {
		t.Fatalf("missing session stats for %s", sid)
	}
	// TotalTokens 沿用既有优化请求口径，自动预测消耗只计入独立记录和全局用量。
	if got.TotalTokens != 81340 {
		t.Fatalf("TotalTokens = %d, want 81340", got.TotalTokens)
	}
	if _, all, err := reader.GetSummary(); err != nil || all != got.TotalTokens+50 {
		t.Fatalf("全局用量应包含预测的 50 个 Token，实际总量 %d，错误 %v", all, err)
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

func TestSessionContextTiesAndMissingSamples(t *testing.T) {
	reader := persistedActivityLogs(t)
	_, err := reader.DB().Exec(`INSERT INTO activity_logs
		(id,timestamp,method,path,status_code,duration_ms,session_id,model_id,input_tokens,total_tokens,extra_metadata_json,compression_state) VALUES
		('a',2,'POST','/',200,1,'tie','first',10,10,NULL,NULL),
		('b',2,'POST','/',302,1,'tie','last',20,20,'{"context_breakdown":{"messages_tokens":19}}',NULL),
		('c',1,'POST','/',200,1,'tie','older',30,30,NULL,NULL),
		('d',3,'POST','/',200,1,'tie','zero',0,0,NULL,NULL),
		('e',4,'POST','/',500,1,'tie','failed',40,40,NULL,NULL),
		('f',1,'POST','/',200,1,'empty','aux',50,50,NULL,'TITLE_GENERATION'),
		('g',1,'POST','/',200,1,'prediction','aux',60,60,NULL,'PROMPT_PREDICTION')`)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := reader.QuerySessionTokenStats()
	if err != nil || len(stats) != 2 {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
	got := stats["tie"]
	if got.TotalTokens != 100 || got.ModelCallCount != 4 || got.ContextTokens != 20 || got.LastModelID != "last" ||
		got.ContextBreakdown == nil || got.ContextBreakdown.MessagesTokens != 19 {
		t.Fatalf("tie=%+v", got)
	}
	if got := stats["empty"]; got.TotalTokens != 50 || got.ModelCallCount != 0 || got.ContextTokens != 0 || got.LastModelID != "" || got.ContextBreakdown != nil {
		t.Fatalf("empty=%+v", got)
	}
}

func TestGenerationCacheCoverageAndMalformedFallback(t *testing.T) {
	reader := persistedActivityLogs(t,
		&model.ActivityLog{ID: "partial", ModelIdentityJSON: new(`{"generations":[{"input":10,"cache_read":30,"cache_reported":true},{"input":500}]}`)},
		&model.ActivityLog{ID: "invalid", ModelIdentityJSON: new(`{"generations":`), InputTokens: new(50), CacheReadTokens: new(10)},
	)
	page, err := reader.QueryLogsMulti(1, 20, "", "", 0, nil)
	if err != nil || page.Statistics.CacheSamples != 2 || page.Statistics.CacheHitRate != 40 {
		t.Fatalf("stats=%+v err=%v", page.Statistics, err)
	}
}

func TestSplitP50SpeedAndEndToEndEffectiveRateWithReasoning(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	int64Ptr := func(v int64) *int64 { return &v }
	floatPtr := func(v float64) *float64 { return &v }
	strPtr := func(v string) *string { return &v }
	ver5 := 5
	modelID := "gemini-4-neon"
	ts := time.Now().UnixMilli()

	mkLog := func(id string, tps float64, durMs int64, outTok, reasonTok int, extra string) *model.ActivityLog {
		return &model.ActivityLog{
			ID: id, ModelID: &modelID, Timestamp: ts, Method: "POST", Path: "/v1internal:streamGenerateContent",
			StatusCode: 200, DurationMs: durMs, FirstTokenMs: int64Ptr(6010), GenerationDurationMs: int64Ptr(580),
			TokensPerSecond: floatPtr(tps), SpeedMetricsVersion: &ver5,
			InputTokens: intPtr(1000), OutputTokens: intPtr(outTok), ReasoningTokens: intPtr(reasonTok),
			IsOfficialPassthrough: true, ExtraMetadataJSON: strPtr(extra),
		}
	}

	// 精确桶 [40, 60, 80] -> P50 = 60 (3 条)
	ex1 := mkLog("ex-1", 40, 2000, 80, 0, `{"speed_precision":"exact","usage_complete":true}`)
	ex2 := mkLog("ex-2", 60, 2000, 120, 0, `{"speed_precision":"exact","usage_complete":true}`)
	ex3 := mkLog("ex-3", 80, 2000, 160, 0, `{"speed_precision":"exact","usage_complete":true}`)

	// 估算桶 [100, 200, 403, 900] -> P50 = (200+403)/2 = 301.5 (4 条)，含 125 output + 120 reasoning @ 6900ms (E2E=35.507 tok/s)
	es1 := mkLog("es-1", 100, 10000, 500, 500, `{"speed_precision":"estimated","usage_complete":true}`)
	es2 := mkLog("es-2", 200, 5000, 300, 200, `{"speed_precision":"estimated","usage_complete":true}`)
	es3 := mkLog("es-3", 403, 6900, 125, 120, `{"speed_precision":"estimated","usage_complete":true}`)
	es4 := mkLog("es-4", 900, 4000, 200, 0, `{"speed_precision":"estimated","usage_complete":false}`)

	reader := persistedActivityLogs(t, ex1, ex2, ex3, es1, es2, es3, es4)

	page, err := reader.QueryLogsMulti(1, 20, "", "", 0, nil)
	if err != nil {
		t.Fatalf("QueryLogsMulti: %v", err)
	}
	st := page.Statistics
	if st.ExactTpsSamples != 3 || math.Abs(st.ExactP50Tps-60) > 0.001 {
		t.Fatalf("Exact samples/P50 = %d/%v, want 3/60", st.ExactTpsSamples, st.ExactP50Tps)
	}
	if st.EstimatedTpsSamples != 4 || math.Abs(st.EstimatedP50Tps-301.5) > 0.001 {
		t.Fatalf("Estimated samples/P50 = %d/%v, want 4/301.5", st.EstimatedTpsSamples, st.EstimatedP50Tps)
	}
	// usage_complete=false 的 es4 排除出 E2E 统计，共 6 条有效 E2E（含 reasoning_tokens）
	if st.E2eTpsSamples != 6 || st.P50E2eTps != 70 {
		t.Fatalf("E2E samples/P50 = %d/%v, want 6/70 (excluding usage_complete=false)", st.E2eTpsSamples, st.P50E2eTps)
	}

	overview, err := reader.GetModelLatencyOverview(model.ActivityLogFilter{})
	if err != nil {
		t.Fatalf("GetModelLatencyOverview: %v", err)
	}
	if overview.OverallExactTpsSamples != 3 || overview.OverallExactP50Tps == nil || math.Abs(*overview.OverallExactP50Tps-60) > 0.001 {
		t.Fatalf("OverallExact = %d/%v, want 3/60", overview.OverallExactTpsSamples, overview.OverallExactP50Tps)
	}
	if overview.OverallEstimatedTpsSamples != 4 || overview.OverallEstimatedP50Tps == nil || math.Abs(*overview.OverallEstimatedP50Tps-301.5) > 0.001 {
		t.Fatalf("OverallEstimated = %d/%v, want 4/301.5", overview.OverallEstimatedTpsSamples, overview.OverallEstimatedP50Tps)
	}
	if len(overview.Models) != 1 || overview.Models[0].ExactSampleCount != 3 || overview.Models[0].EstimatedSampleCount != 4 {
		t.Fatalf("unexpected model split stats: %+v", overview.Models)
	}
}

func TestListSubagentActivitiesQueryPlanUsesIndexes(t *testing.T) {
	strPtr := func(v string) *string { return &v }
	intPtr := func(v int) *int { return &v }
	parent := "conv-parent-plan"
	auxComp := "title_generation"
	noneComp := "none"

	reader := persistedActivityLogs(t,
		&model.ActivityLog{
			ID: "sub-json-only", Timestamp: 1000, Method: "POST", Path: "/v1internal:streamGenerateContent",
			StatusCode: 200, DurationMs: 500, SessionID: strPtr("child-a"), IsSubagent: true,
			CompressionState: &noneComp, InputTokens: intPtr(10),
			ExtraMetadataJSON: strPtr(`{"parent_session_id":"conv-parent-plan"}`),
		},
		&model.ActivityLog{
			ID: "sub-prefix-nocase", Timestamp: 2000, Method: "POST", Path: "/v1internal:streamGenerateContent",
			StatusCode: 200, DurationMs: 500, SessionID: strPtr("CONV-PARENT-PLAN::child-b"), IsSubagent: true,
			CompressionState: &noneComp, InputTokens: intPtr(20),
			ExtraMetadataJSON: strPtr(`not-json`),
		},
		&model.ActivityLog{
			ID: "sub-both-dedup", Timestamp: 3000, Method: "POST", Path: "/v1internal:streamGenerateContent",
			StatusCode: 200, DurationMs: 500, SessionID: strPtr("conv-parent-plan::child-c"), IsSubagent: true,
			CompressionState: &noneComp, InputTokens: intPtr(30),
			ExtraMetadataJSON: strPtr(`{"parent_session_id":"conv-parent-plan"}`),
		},
		&model.ActivityLog{
			ID: "sub-aux-excluded", Timestamp: 4000, Method: "POST", Path: "/v1internal:generateContent",
			StatusCode: 200, DurationMs: 200, SessionID: strPtr("conv-parent-plan::child-aux"), IsSubagent: true,
			CompressionState: &auxComp, InputTokens: intPtr(5),
			ExtraMetadataJSON: strPtr(`{"parent_session_id":"conv-parent-plan"}`),
		},
		&model.ActivityLog{
			ID: "unrelated", Timestamp: 5000, Method: "POST", Path: "/v1internal:streamGenerateContent",
			StatusCode: 200, DurationMs: 500, SessionID: strPtr("other-conv::child"), IsSubagent: true,
			CompressionState: &noneComp, InputTokens: intPtr(99),
			ExtraMetadataJSON: strPtr(`{"parent_session_id":"other-conv"}`),
		},
	)

	got, err := reader.ListSubagentActivities(context.Background(), parent, "")
	if err != nil {
		t.Fatalf("ListSubagentActivities: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("ListSubagentActivities returned %d rows, want 3: %+v", len(got), got)
	}
	wantIDs := []string{"child-a", "CONV-PARENT-PLAN::child-b", "conv-parent-plan::child-c"}
	for i, want := range wantIDs {
		if got[i].SessionID != want {
			t.Fatalf("row[%d].SessionID = %q, want %q", i, got[i].SessionID, want)
		}
	}

	// 回归门禁：断言 CTE UNION 执行计划命中两个部分索引，禁止退化为全表扫描 SCAN activity_logs。
	planRows, err := reader.DB().Query(`
		EXPLAIN QUERY PLAN
		WITH matched AS (
			SELECT rowid FROM activity_logs
			WHERE json_valid(extra_metadata_json)
			  AND json_extract(extra_metadata_json, '$.parent_session_id') = ?
			UNION
			SELECT rowid FROM activity_logs
			WHERE is_subagent = 1
			  AND session_id >= ? COLLATE NOCASE
			  AND session_id < ? COLLATE NOCASE
		)
		SELECT activity_logs.rowid FROM matched
		JOIN activity_logs ON activity_logs.rowid = matched.rowid
		ORDER BY activity_logs.timestamp ASC, activity_logs.rowid ASC
	`, parent, parent+"::", parent+":;")
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
	}
	defer planRows.Close()
	var details []string
	for planRows.Next() {
		var id, pid, notused int
		var detail string
		if err := planRows.Scan(&id, &pid, &notused, &detail); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		details = append(details, detail)
	}
	joined := strings.Join(details, "\n")
	if strings.Contains(joined, "SCAN activity_logs") {
		t.Fatalf("ListSubagentActivities regressed to full table scan:\n%s", joined)
	}
	if !strings.Contains(joined, "index_activity_logs_parent_session") || !strings.Contains(joined, "index_activity_logs_subagent_session") {
		t.Fatalf("expected both partial indexes in query plan, got:\n%s", joined)
	}
}
