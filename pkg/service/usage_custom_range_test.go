package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 灵活时刻解析必须与 CMP UsageTimeUtils 语义一致。
func TestParseFlexibleInstant(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)

	// 起始边界补足到 00:00
	start, ok := parseFlexibleInstant("2026-10-01", "", false, loc)
	if !ok {
		t.Fatal("仅日期应可解析")
	}
	if start.Hour() != 0 || start.Minute() != 0 || start.Second() != 0 {
		t.Errorf("起始应补足到 00:00，实际 %v", start)
	}

	// 结束边界补足到 23:59:59.999
	end, ok := parseFlexibleInstant("2026-10-07", "", true, loc)
	if !ok {
		t.Fatal("仅日期应可解析")
	}
	if end.Hour() != 23 || end.Minute() != 59 || end.Second() != 59 {
		t.Errorf("结束应补足到 23:59:59，实际 %v", end)
	}

	// 指定时间
	withClock, ok := parseFlexibleInstant("2026-10-03", "08:30", false, loc)
	if !ok || withClock.Hour() != 8 || withClock.Minute() != 30 {
		t.Errorf("应解析为 08:30，实际 %v (ok=%v)", withClock, ok)
	}

	// 空日期必须失败
	if _, ok := parseFlexibleInstant("", "", false, loc); ok {
		t.Error("空日期应解析失败")
	}
	// 非法日期必须失败
	if _, ok := parseFlexibleInstant("not-a-date", "", false, loc); ok {
		t.Error("非法日期应解析失败")
	}
}

// 自定义区间缺失起始日期时必须返回零值统计而非报错。
func TestGetUsageStatsCustomRangeRequiresStart(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	// 无 customRange
	stats, err := svc.GetUsageStats("custom", nil, nil)
	if err != nil {
		t.Fatalf("custom 无区间不应报错: %v", err)
	}
	if stats == nil || stats.TotalCalls != 0 {
		t.Fatalf("应返回零值统计，实际 %+v", stats)
	}

	// 有 customRange 但起始为空
	stats2, err := svc.GetUsageStats("custom", &model.CustomDateRange{StartDate: "  "}, nil)
	if err != nil {
		t.Fatalf("空起始不应报错: %v", err)
	}
	if stats2 == nil || stats2.TotalCalls != 0 {
		t.Fatalf("空起始应返回零值统计，实际 %+v", stats2)
	}
}

// 结束早于开始的非法区间必须返回零值统计。
func TestGetUsageStatsCustomRangeRejectsInverted(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	stats, err := svc.GetUsageStats("custom", &model.CustomDateRange{
		StartDate: "2026-10-10",
		EndDate:   "2026-10-01",
	}, nil)
	if err != nil {
		t.Fatalf("非法区间不应报错: %v", err)
	}
	if stats == nil || stats.TotalCalls != 0 {
		t.Fatalf("结束早于开始应返回零值统计，实际 %+v", stats)
	}
}

// 预设区间传入 nil 自定义参数必须仍可正常工作（向后兼容）。
func TestGetUsageStatsPresetWithNilCustomRange(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	for _, tr := range []string{"today", "1d", "7d", "14d", "30d", ""} {
		stats, err := svc.GetUsageStats(tr, nil, nil)
		if err != nil {
			t.Fatalf("GetUsageStats(%q) 失败: %v", tr, err)
		}
		if stats == nil {
			t.Fatalf("GetUsageStats(%q) 返回 nil", tr)
		}
	}
}

// 自定义区间必须真实写入真实日志并聚合出对应 token 数。
func TestGetUsageStatsCustomRangeAggregatesRealLogs(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	now := time.Now()
	inRange := now.AddDate(0, 0, -3)
	outOfRange := now.AddDate(0, 0, -20)

	modelID := "gemini-2.5-pro"
	clientSource := "antigravity"
	inTokens, outTokens := 100, 50

	// 区间内：真实写入两条日志
	for i := 0; i < 2; i++ {
		actStore.Enqueue(&model.ActivityLog{
			ID:           "in-range-" + string(rune('a'+i)),
			Timestamp:    inRange.UnixMilli(),
			Method:       "POST",
			Path:         "/v1internal:x:streamGenerateContent",
			StatusCode:   200,
			DurationMs:   1000,
			TotalTokens:  &[]int{150}[0],
			InputTokens:  &inTokens,
			OutputTokens: &outTokens,
			ModelID:      &modelID,
			ClientSource: &clientSource,
		}, nil)
	}
	// 区间外：一条更早的日志
	actStore.Enqueue(&model.ActivityLog{
		ID:           "out-of-range",
		Timestamp:    outOfRange.UnixMilli(),
		Method:       "POST",
		Path:         "/v1internal:x:streamGenerateContent",
		StatusCode:   200,
		DurationMs:   1000,
		TotalTokens:  &[]int{9999}[0],
		ModelID:      &modelID,
		ClientSource: &clientSource,
	}, nil)
	_ = context.Background()

	// 等待异步落库
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := actStore.QueryLogs(1, 50, "", "", 0); len(rows.Items) >= 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	stats, err := svc.GetUsageStats("custom", &model.CustomDateRange{
		StartDate: now.AddDate(0, 0, -5).Format("2006-01-02"),
		EndDate:   now.Format("2006-01-02"),
		FollowNow: false,
	}, nil)
	if err != nil {
		t.Fatalf("自定义区间聚合失败: %v", err)
	}
	if stats == nil {
		t.Fatal("返回 nil")
	}
	if stats.TotalCalls != 2 {
		t.Fatalf("应只统计区间内 2 条日志，实际 %d", stats.TotalCalls)
	}
	if stats.TotalTokens != 300 {
		t.Errorf("区间内 token 应为 300，实际 %d", stats.TotalTokens)
	}
	if stats.TotalInput != 200 {
		t.Errorf("区间内 input 应为 200，实际 %d", stats.TotalInput)
	}
	if stats.TotalOutput != 100 {
		t.Errorf("区间内 output 应为 100，实际 %d", stats.TotalOutput)
	}
}

// 区间内真实出现过的模型必须进入 available_models，并按 token 降序。
func TestGetUsageStatsPopulatesAvailableModels(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	now := time.Now()
	clientSource := "antigravity"

	// 模型 A：token 多
	modelA := "gemini-2.5-pro"
	actStore.Enqueue(&model.ActivityLog{
		ID:           "a-1",
		Timestamp:    now.UnixMilli(),
		Method:       "POST",
		Path:         "/v1internal:x:streamGenerateContent",
		StatusCode:   200,
		DurationMs:   100,
		TotalTokens:  &[]int{900}[0],
		InputTokens:  &[]int{600}[0],
		OutputTokens: &[]int{300}[0],
		ModelID:      &modelA,
		ClientSource: &clientSource,
	}, nil)

	// 模型 B：token 少
	modelB := "claude-3-7-sonnet"
	actStore.Enqueue(&model.ActivityLog{
		ID:           "b-1",
		Timestamp:    now.UnixMilli(),
		Method:       "POST",
		Path:         "/v1internal:y:streamGenerateContent",
		StatusCode:   200,
		DurationMs:   100,
		TotalTokens:  &[]int{100}[0],
		InputTokens:  &[]int{50}[0],
		OutputTokens: &[]int{50}[0],
		ModelID:      &modelB,
		ClientSource: &clientSource,
	}, nil)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := actStore.QueryLogs(1, 50, "", "", 0); len(rows.Items) >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	stats, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 失败: %v", err)
	}
	if len(stats.AvailableModels) != 2 {
		t.Fatalf("应列出 2 个模型，实际 %d: %+v", len(stats.AvailableModels), stats.AvailableModels)
	}
	// 降序：token 多的在前
	if stats.AvailableModels[0].ID != modelA {
		t.Errorf("排序错误，首个应为 %s，实际 %s", modelA, stats.AvailableModels[0].ID)
	}
	if stats.AvailableModels[0].TotalTokens != 900 {
		t.Errorf("TotalTokens = %d, want 900", stats.AvailableModels[0].TotalTokens)
	}
	if stats.AvailableModels[0].CallCount != 1 {
		t.Errorf("CallCount = %d, want 1", stats.AvailableModels[0].CallCount)
	}
	if stats.AvailableModels[0].DisplayName != modelA {
		t.Errorf("DisplayName = %q, want %q", stats.AvailableModels[0].DisplayName, modelA)
	}
}

// 数据库目录 RPC 必须返回真实存在路径的父目录。
func TestGetActivityDbDirectory(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	dir, err := svc.GetActivityDbDirectory()
	if err != nil {
		t.Fatalf("GetActivityDbDirectory 失败: %v", err)
	}
	if dir == "" {
		t.Fatal("目录不应为空")
	}
	// 必须返回父目录，而非数据库文件本身
	wantDir := filepath.Dir(paths.ActivityDBPath())
	if dir != wantDir {
		t.Fatalf("目录 = %q, want %q", dir, wantDir)
	}
}

// 提示词缓存命中率必须按 cacheRead / (input + cacheRead) 计算。
func TestComputePromptCacheHitRatio(t *testing.T) {
	// 无任何数据时必须返回 nil（前端展示 "—"）
	if got := computePromptCacheHitRatio(0, 0); got != nil {
		t.Errorf("分母为 0 应返回 nil，实际 %v", *got)
	}
	// 有输入无缓存：命中率 0
	if got := computePromptCacheHitRatio(1000, 0); got == nil || *got != 0.0 {
		t.Errorf("无缓存应为 0，实际 %v", got)
	}
	// 各占一半：0.5
	if got := computePromptCacheHitRatio(500, 500); got == nil || *got != 0.5 {
		t.Errorf("应等于 0.5，实际 %v", got)
	}
	// 缓存占 3/4
	if got := computePromptCacheHitRatio(250, 750); got == nil || *got != 0.75 {
		t.Errorf("应等于 0.75，实际 %v", got)
	}
}

// 未匹配到价格但确有调用的模型必须触发 CostLowerBound（诚实的成本下界语义）。
func TestGetUsageStatsCostLowerBoundWhenPricingMissing(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	clientSource := "antigravity"
	inTok, outTok, cacheTok := 1000, 500, 2000

	// 一个计价目录中不存在的模型 ID，必然未匹配到价格
	unknownModel := "totally-unknown-model-xyz"
	actStore.Enqueue(&model.ActivityLog{
		ID:              "unpriced-1",
		Timestamp:       time.Now().UnixMilli(),
		Method:          "POST",
		Path:            "/v1internal:x:streamGenerateContent",
		StatusCode:      200,
		DurationMs:      100,
		TotalTokens:     &[]int{1500}[0],
		InputTokens:     &inTok,
		OutputTokens:    &outTok,
		CacheReadTokens: &cacheTok,
		ModelID:         &unknownModel,
		ClientSource:    &clientSource,
	}, nil)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := actStore.QueryLogs(1, 50, "", "", 0); len(rows.Items) >= 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)
	stats, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 失败: %v", err)
	}
	if !stats.CostLowerBound {
		t.Error("存在未计价模型的调用时，CostLowerBound 必须为真")
	}
	if stats.EstimatedCostUsd != 0 {
		t.Errorf("未计价模型成本应为 0，实际 %v", stats.EstimatedCostUsd)
	}
	if stats.CnyRate != defaultCnyRate {
		t.Errorf("CnyRate = %v, want %v", stats.CnyRate, defaultCnyRate)
	}
	// 命中率 = 2000 / (1000 + 2000)
	if stats.PromptCacheHitRatio == nil {
		t.Fatal("有缓存数据时应返回命中率")
	}
	want := 2000.0 / 3000.0
	if diff := *stats.PromptCacheHitRatio - want; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("命中率 = %v, want %v", *stats.PromptCacheHitRatio, want)
	}
}

// 无日志时命中率必须为 nil 且不触发成本下界。
func TestGetUsageStatsNoLogsNoCostLowerBound(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)
	stats, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 失败: %v", err)
	}
	if stats.CostLowerBound {
		t.Error("无调用时不应标记成本下界")
	}
	if stats.PromptCacheHitRatio != nil {
		t.Errorf("无缓存数据时命中率应为 nil，实际 %v", *stats.PromptCacheHitRatio)
	}
}

// 模型聚合桶必须包含完整的输入/输出/缓存/推理拆分与计价命中标记。
func TestGetUsageStatsModelBucketsBreakdown(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	clientSource := "antigravity"
	inTok, outTok, cacheRead, cacheWrite, reasoning := 1000, 500, 200, 100, 50
	known := "gemini-2.5-pro"
	actStore.Enqueue(&model.ActivityLog{
		ID:               "mb-1",
		Timestamp:        time.Now().UnixMilli(),
		Method:           "POST",
		Path:             "/v1internal:x:streamGenerateContent",
		StatusCode:       200,
		DurationMs:       100,
		TotalTokens:      &[]int{1500}[0],
		InputTokens:      &inTok,
		OutputTokens:     &outTok,
		CacheReadTokens:  &cacheRead,
		CacheWriteTokens: &cacheWrite,
		ReasoningTokens:  &reasoning,
		ModelID:          &known,
		ClientSource:     &clientSource,
	}, nil)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := actStore.QueryLogs(1, 50, "", "", 0); len(rows.Items) >= 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)
	stats, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 失败: %v", err)
	}
	if len(stats.ModelBuckets) != 1 {
		t.Fatalf("应有 1 个模型桶，实际 %d", len(stats.ModelBuckets))
	}
	b := stats.ModelBuckets[0]
	if b.ID != known {
		t.Errorf("ID = %q, want %q", b.ID, known)
	}
	if b.Input != 1000 || b.Output != 500 || b.CacheRead != 200 || b.CacheWrite != 100 || b.Reasoning != 50 {
		t.Errorf("token 拆分错误: %+v", b)
	}
	if b.TotalTokens != 1500 {
		t.Errorf("TotalTokens = %d, want 1500", b.TotalTokens)
	}
	if b.Calls != 1 {
		t.Errorf("Calls = %d, want 1", b.Calls)
	}
	// 计价完整性语义必须自洽：未命中价格时既不能谎报成本，也必须标记为下界。
	// （沙箱数据目录不含计价字典文件，这里校验的是不变式而非具体命中结果。）
	if b.PricingMatched && b.CostLowerBound {
		t.Error("命中计价时不得再标记成本下界")
	}
	if !b.PricingMatched {
		if b.CostUsd != 0 {
			t.Errorf("未命中计价时成本必须为 0，实际 %v", b.CostUsd)
		}
		if !b.CostLowerBound {
			t.Error("未命中计价时必须标记成本下界")
		}
	}
}

// 计价字典可用时，命中价格的模型不得被标记为成本下界。
func TestGetUsageStatsPricedModelNotLowerBound(t *testing.T) {
	rates := `{"gemini-2.5-pro":{"input":1.25,"output":10.0,"cache_read":0.31}}`
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	// 将真实计价字典写入沙箱数据目录
	if err := os.WriteFile(filepath.Join(paths.RootDir(), "pricing_catalog.json"), []byte(rates), 0o644); err != nil {
		t.Fatalf("写入计价字典失败: %v", err)
	}

	clientSource := "antigravity"
	inTok, outTok := 1000, 500
	actStore.Enqueue(&model.ActivityLog{
		ID:           "priced-1",
		Timestamp:    time.Now().UnixMilli(),
		Method:       "POST",
		Path:         "/v1internal:x:streamGenerateContent",
		StatusCode:   200,
		DurationMs:   100,
		TotalTokens:  &[]int{1500}[0],
		InputTokens:  &inTok,
		OutputTokens: &outTok,
		ModelID:      strPtrLocal("gemini-2.5-pro"),
		ClientSource: &clientSource,
	}, nil)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := actStore.QueryLogs(1, 50, "", "", 0); len(rows.Items) >= 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)
	stats, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 失败: %v", err)
	}
	if len(stats.ModelBuckets) != 1 {
		t.Fatalf("应有 1 个模型桶，实际 %d", len(stats.ModelBuckets))
	}
	b := stats.ModelBuckets[0]
	if !b.PricingMatched {
		t.Fatal("已提供计价字典，gemini-2.5-pro 应命中")
	}
	if b.CostLowerBound {
		t.Error("命中计价时不得标记成本下界")
	}
	if b.CostUsd <= 0 {
		t.Errorf("命中计价时应算出正成本，实际 %v", b.CostUsd)
	}
	// 1000 input * 1.25/M + 500 output * 10.0/M = 0.00625
	want := (float64(inTok)*1.25 + float64(outTok)*10.0) / 1_000_000.0
	if diff := b.CostUsd - want; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("成本 = %v, want %v", b.CostUsd, want)
	}
	if stats.CostLowerBound {
		t.Error("全部命中计价时整体不应标记成本下界")
	}
}

// 来源聚合桶必须按 token 降序并带上可读展示名。
func TestGetUsageStatsSourceBuckets(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	modelID := "gemini-2.5-pro"
	nowMs := time.Now().UnixMilli()
	seeds := []struct {
		id     string
		source string
		tokens int
	}{
		{"sb-1", "ide", 3000},
		{"sb-2", "standalone", 100},
		{"sb-3", "cli", 900},
	}
	for _, seed := range seeds {
		actStore.Enqueue(&model.ActivityLog{
			ID:           seed.id,
			Timestamp:    nowMs,
			Method:       "POST",
			Path:         "/v1internal:x:streamGenerateContent",
			StatusCode:   200,
			DurationMs:   10,
			TotalTokens:  &seed.tokens,
			ModelID:      &modelID,
			ClientSource: &seed.source,
		}, nil)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := actStore.QueryLogs(1, 50, "", "", 0); len(rows.Items) >= len(seeds) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)
	stats, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 失败: %v", err)
	}
	if len(stats.SourceBuckets) != 3 {
		t.Fatalf("应有 3 个来源桶，实际 %d: %+v", len(stats.SourceBuckets), stats.SourceBuckets)
	}
	// 降序校验
	for i := 1; i < len(stats.SourceBuckets); i++ {
		if stats.SourceBuckets[i-1].TotalTokens < stats.SourceBuckets[i].TotalTokens {
			t.Errorf("来源桶未按 token 降序: %+v", stats.SourceBuckets)
		}
	}
	if stats.SourceBuckets[0].ID != "ide" || stats.SourceBuckets[0].TotalTokens != 3000 {
		t.Errorf("首个应为 ide/3000，实际 %+v", stats.SourceBuckets[0])
	}
	if stats.SourceBuckets[0].DisplayName != "Antigravity IDE" {
		t.Errorf("展示名应为 Antigravity IDE，实际 %q", stats.SourceBuckets[0].DisplayName)
	}
}

// 来源展示名映射必须覆盖全部宿主类型。
func TestUsageSourceDisplayName(t *testing.T) {
	cases := map[string]string{
		"standalone": "Antigravity App",
		"ide":        "Antigravity IDE",
		"cli":        "Antigravity CLI",
		"vscode":     "VS Code",
		"cursor":     "Cursor",
		"windsurf":   "Windsurf",
	}
	for id, want := range cases {
		got, ok := usageSourceDisplayName(id)
		if !ok || got != want {
			t.Errorf("usageSourceDisplayName(%q) = %q,%v, want %q", id, got, ok, want)
		}
	}
	// 未知来源原样返回且不标记为已映射
	if got, ok := usageSourceDisplayName("mystery"); ok || got != "mystery" {
		t.Errorf("未知来源应原样返回，实际 %q,%v", got, ok)
	}
}

func strPtrLocal(v string) *string { return &v }

// SetActivityAutoScroll 持久化日志页自动滚动开关。
func TestSetActivityAutoScroll_Persists(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer actStore.Close()

	svc := NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)

	if err := svc.SetActivityAutoScroll(false); err != nil {
		t.Fatalf("SetActivityAutoScroll(false): %v", err)
	}
	if cfgStore.Get().ActivityAutoScroll {
		t.Fatal("auto scroll 应持久化为 false")
	}
	if err := svc.SetActivityAutoScroll(true); err != nil {
		t.Fatalf("SetActivityAutoScroll(true): %v", err)
	}
	if !cfgStore.Get().ActivityAutoScroll {
		t.Fatal("auto scroll 应持久化为 true")
	}
}
