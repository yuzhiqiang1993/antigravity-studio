package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 构造带磁盘缓存的临时用量仓库，供筛选行为单测使用。
func newTestUsageRepoWithDiskCache(t *testing.T, now time.Time) *UsageRepository {
	t.Helper()
	root := t.TempDir()
	paths := NewAppDataPaths(root)

	cache := UsageDiskCacheFile{
		Version:  1,
		UpdatedAt: now.UnixMilli() - int64(time.Hour/time.Millisecond),
		Conversations: []RawConversation{
			{
				ConversationID: "conv-ide",
				Title:          "IDE 会话",
				AppSource:      "ide",
				Entries: []RawEntry{
					{
						EpochMillis: now.Add(-2 * time.Hour).UnixMilli(),
						Input:       1000,
						Output:      200,
						CacheRead:   300,
						ModelObservation: &RawObservation{
							CanonicalModelID: strPtr("gemini-2.5-pro"),
							DisplayName:      strPtr("Gemini 2.5 Pro"),
						},
					},
					{
						EpochMillis: now.Add(-1 * time.Hour).UnixMilli(),
						Input:       500,
						Output:      100,
						ModelObservation: &RawObservation{
							CanonicalModelID: strPtr("claude-sonnet-4"),
							DisplayName:      strPtr("Claude Sonnet 4"),
						},
					},
				},
			},
			{
				ConversationID: "conv-app",
				Title:          "App 会话",
				AppSource:      "app",
				Entries: []RawEntry{
					{
						EpochMillis: now.Add(-30 * time.Minute).UnixMilli(),
						Input:       400,
						Output:      800,
						ModelObservation: &RawObservation{
							CanonicalModelID: strPtr("gemini-2.5-pro"),
							DisplayName:      strPtr("Gemini 2.5 Pro"),
						},
					},
				},
			},
			{
				ConversationID: "conv-cli",
				Title:          "CLI 会话",
				AppSource:      "cli",
				Entries: []RawEntry{
					{
						EpochMillis: now.Add(-15 * time.Minute).UnixMilli(),
						Input:       250,
						Output:      250,
						ModelObservation: &RawObservation{
							CanonicalModelID: strPtr("gemini-2.5-pro"),
							DisplayName:      strPtr("Gemini 2.5 Pro"),
						},
					},
				},
			},
		},
	}

	data, err := json.Marshal(cache)
	if err != nil {
		t.Fatalf("marshal disk cache: %v", err)
	}
	cachePath := paths.DeepStatsCacheFile()
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(cachePath, data, 0o644); err != nil {
		t.Fatalf("write disk cache: %v", err)
	}

	return NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
}

func strPtr(s string) *string { return &s }

func TestUsageRepository_CustomDateRangeAggregation(t *testing.T) {
	tempDir := t.TempDir()
	paths := NewAppDataPaths(tempDir)
	repo := NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))

	now := time.Date(2026, 10, 19, 15, 0, 0, 0, time.Local)
	entryTime1 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.Local).UnixMilli()
	entryTime2 := time.Date(2026, 10, 15, 18, 0, 0, 0, time.Local).UnixMilli()
	entryTime3 := time.Date(2026, 10, 17, 12, 0, 0, 0, time.Local).UnixMilli()

	repo.cachedEntries = []ParsedEntry{
		{
			ConversationID: "c1",
			AppSource:      "ide",
			ModelID:        "gemini-2.5-pro",
			DisplayName:    "Gemini 2.5 Pro",
			EpochMillis:    entryTime1,
			Input:          100,
			Output:         50,
			TotalTokens:    150,
		},
		{
			ConversationID: "c1",
			AppSource:      "ide",
			ModelID:        "gemini-2.5-pro",
			DisplayName:    "Gemini 2.5 Pro",
			EpochMillis:    entryTime2,
			Input:          200,
			Output:         100,
			TotalTokens:    300,
		},
		{
			ConversationID: "c2",
			AppSource:      "vscode",
			ModelID:        "gemini-2.5-flash",
			DisplayName:    "Gemini 2.5 Flash",
			EpochMillis:    entryTime3,
			Input:          400,
			Output:         200,
			TotalTokens:    600,
		},
	}
	repo.cachedConvoCount = 2

	// 1. 测试单日自定义区间：2026-10-15
	customSingleDay := &model.CustomDateRange{
		StartDate: "2026-10-15",
		EndDate:   "2026-10-15",
		StartTime: "00:00",
		EndTime:   "23:59",
		FollowNow: false,
	}
	statsSingle, err := repo.GetUsageStats("custom", customSingleDay, nil)
	if err != nil {
		t.Fatalf("GetUsageStats custom single day failed: %v", err)
	}
	if statsSingle.TotalTokens != 450 {
		t.Errorf("statsSingle TotalTokens = %d, want 450", statsSingle.TotalTokens)
	}
	if len(statsSingle.DailyBuckets) != 1 {
		t.Errorf("statsSingle DailyBuckets len = %d, want 1", len(statsSingle.DailyBuckets))
	} else if statsSingle.DailyBuckets[0].Date != "2026-10-15" {
		t.Errorf("statsSingle bucket date = %s, want 2026-10-15", statsSingle.DailyBuckets[0].Date)
	}

	// 2. 测试多日自定义区间：2026-10-14 ~ 2026-10-17（应连续填充 4 天）
	customMultiDay := &model.CustomDateRange{
		StartDate: "2026-10-14",
		EndDate:   "2026-10-17",
		FollowNow: false,
	}
	statsMulti, err := repo.GetUsageStats("custom", customMultiDay, nil)
	if err != nil {
		t.Fatalf("GetUsageStats custom multi day failed: %v", err)
	}
	if statsMulti.TotalTokens != 1050 {
		t.Errorf("statsMulti TotalTokens = %d, want 1050", statsMulti.TotalTokens)
	}
	if len(statsMulti.DailyBuckets) != 4 {
		t.Errorf("statsMulti DailyBuckets len = %d, want 4 (2026-10-14 to 2026-10-17)", len(statsMulti.DailyBuckets))
	}
	expectedDates := []string{"2026-10-14", "2026-10-15", "2026-10-16", "2026-10-17"}
	for i, exp := range expectedDates {
		if i < len(statsMulti.DailyBuckets) && statsMulti.DailyBuckets[i].Date != exp {
			t.Errorf("statsMulti bucket[%d].Date = %s, want %s", i, statsMulti.DailyBuckets[i].Date, exp)
		}
	}
	_ = now
}

// 无筛选时聚合全部来源（app 归一化为 standalone）。
func TestUsageFilter_NoFilterAggregatesAll(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	if stats == nil {
		t.Fatal("expected stats, got nil")
	}
	// 4 条 entry：1500 + 600 + 1200 + 500
	if stats.TotalTokens != 3800 {
		t.Fatalf("TotalTokens = %d, want 3800", stats.TotalTokens)
	}
	if stats.TotalCalls != 4 {
		t.Fatalf("TotalCalls = %d, want 4", stats.TotalCalls)
	}
	sources := map[string]int64{}
	for _, sb := range stats.SourceBuckets {
		sources[sb.ID] = sb.TotalTokens
	}
	// app 归一化为 standalone；三种来源齐备
	if sources["ide"] != 2100 || sources["standalone"] != 1200 || sources["cli"] != 500 {
		t.Fatalf("source buckets = %v, want ide=2100 standalone=1200 cli=500", sources)
	}
	if len(stats.AvailableModels) != 2 {
		t.Fatalf("AvailableModels = %d, want 2 (gemini-2.5-pro, claude-sonnet-4)", len(stats.AvailableModels))
	}
}

// 来源筛选：仅保留 ide，app/app归一化standalone、cli 均被剔除。
func TestUsageFilter_SourceFilter(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Sources: []string{"ide"}})
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	if stats.TotalTokens != 2100 {
		t.Fatalf("TotalTokens = %d, want 2100 (仅 ide 会话)", stats.TotalTokens)
	}
	if stats.TotalCalls != 2 {
		t.Fatalf("TotalCalls = %d, want 2", stats.TotalCalls)
	}
	if len(stats.SourceBuckets) != 1 || stats.SourceBuckets[0].ID != "ide" {
		t.Fatalf("SourceBuckets = %+v, want 仅 ide", stats.SourceBuckets)
	}
	// 候选模型列表不受来源筛选裁剪语义以外的过滤影响：ide 下有 gemini 与 claude
	if len(stats.AvailableModels) != 2 {
		t.Fatalf("AvailableModels = %d, want 2", len(stats.AvailableModels))
	}
}

// 来源筛选：app 应归一化为 standalone 命中。
func TestUsageFilter_SourceFilterAppNormalized(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Sources: []string{"app"}})
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	if stats.TotalTokens != 1200 {
		t.Fatalf("TotalTokens = %d, want 1200 (app→standalone)", stats.TotalTokens)
	}
}

// 全部来源等价于无筛选。
func TestUsageFilter_SourceAll(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Sources: []string{"all"}})
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	if stats.TotalTokens != 3800 {
		t.Fatalf("TotalTokens = %d, want 3800", stats.TotalTokens)
	}
}

// 模型筛选：仅聚合命中模型，AvailableModels 保持全量。
func TestUsageFilter_ModelFilter(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Model: "gemini-2.5-pro"})
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	// gemini-2.5-pro 出现 3 次：1500(含cacheRead) + 1200 + 500
	if stats.TotalTokens != 3200 {
		t.Fatalf("TotalTokens = %d, want 3200", stats.TotalTokens)
	}
	if stats.TotalCalls != 3 {
		t.Fatalf("TotalCalls = %d, want 3", stats.TotalCalls)
	}
	if len(stats.ModelBuckets) != 1 || stats.ModelBuckets[0].ID != "gemini-2.5-pro" {
		t.Fatalf("ModelBuckets = %+v, want 仅 gemini-2.5-pro", stats.ModelBuckets)
	}
	// 候选列表保持全量（对齐 Kotlin scopedModelCounts 先于过滤收集）
	if len(stats.AvailableModels) != 2 {
		t.Fatalf("AvailableModels = %d, want 2（全量候选）", len(stats.AvailableModels))
	}
	// 来源桶仍跨全部来源统计（模型筛选不限制来源，但仅含命中模型的条目）
	sources := map[string]int64{}
	for _, sb := range stats.SourceBuckets {
		sources[sb.ID] = sb.TotalTokens
	}
	if sources["ide"] != 1500 || sources["standalone"] != 1200 || sources["cli"] != 500 {
		t.Fatalf("source buckets = %v, want ide=2100 standalone=1200 cli=500", sources)
	}
}

// 模型筛选未命中时返回零值统计而非全量。
func TestUsageFilter_ModelFilterNoMatch(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Model: "nonexistent-model"})
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	if stats.TotalTokens != 0 || stats.TotalCalls != 0 {
		t.Fatalf("TotalTokens = %d, TotalCalls = %d, want 0/0", stats.TotalTokens, stats.TotalCalls)
	}
	// 候选列表仍是全量，保证前端下拉可继续切换
	if len(stats.AvailableModels) != 2 {
		t.Fatalf("AvailableModels = %d, want 2", len(stats.AvailableModels))
	}
}

// 复合筛选：来源 + 模型交叉过滤。
func TestUsageFilter_SourceAndModel(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	stats, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{
		Sources: []string{"ide"},
		Model:   "claude-sonnet-4",
	})
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}
	// ide 下仅 conv-ide 的 claude 600
	if stats.TotalTokens != 600 || stats.TotalCalls != 1 {
		t.Fatalf("TotalTokens = %d, TotalCalls = %d, want 600/1", stats.TotalTokens, stats.TotalCalls)
	}
}

// 滚动 24h 窗口：仅覆盖最近 24 小时；"1d" 与 "24h" 语义一致。
func TestUsageFilter_Rolling24h(t *testing.T) {
	now := time.Now()
	repo := newTestUsageRepoWithDiskCache(t, now)

	// 注入一条 30 小时前的旧记录所在范围外缓存
	statsToday, err := repo.GetUsageStats("today", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats today: %v", err)
	}

	stats1d, err := repo.GetUsageStats("1d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 1d: %v", err)
	}
	stats24h, err := repo.GetUsageStats("24h", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats 24h: %v", err)
	}
	if stats1d.TotalTokens != stats24h.TotalTokens {
		t.Fatalf("1d = %d, 24h = %d, 两者应一致（均为滚动 24h）", stats1d.TotalTokens, stats24h.TotalTokens)
	}
	// 夹具全部条目都在 2 小时内，滚动 24h 应覆盖全部
	if stats1d.TotalTokens != 3800 {
		t.Fatalf("1d TotalTokens = %d, want 3800", stats1d.TotalTokens)
	}
	// 今天（日历日）可能因构造时间跨日少于 3800，不能大于滚动窗口
	if statsToday.TotalTokens > 3800 {
		t.Fatalf("today TotalTokens = %d, 不应大于 3800", statsToday.TotalTokens)
	}
	// 滚动 24h 走小时桶序列
	for _, b := range stats1d.DailyBuckets {
		if len(b.Date) != 5 || b.Date[2] != ':' {
			t.Fatalf("1d 应使用小时桶 (HH:00)，得到 %q", b.Date)
		}
	}
}

// normalizeSource 空来源回退为 ide（1:1 对齐 Kotlin UsageAggregator.normalizeSource）。
func TestUsageFilter_NormalizeSourceBlankFallback(t *testing.T) {
	if got := normalizeSource(""); got != "ide" {
		t.Fatalf("normalizeSource(\"\") = %q, want ide", got)
	}
	if got := normalizeSource("app"); got != "standalone" {
		t.Fatalf("normalizeSource(app) = %q, want standalone", got)
	}
	if got := normalizeSource("VSCode"); got != "vscode" {
		t.Fatalf("normalizeSource(VSCode) = %q, want vscode", got)
	}
}

// 计费必须覆盖 cacheWrite 与 reasoning 两维（1:1 对齐 Kotlin 5 维计价）。
func TestPricing_FiveDimensionCost(t *testing.T) {
	catalog := NewPricingCatalogFromJSON([]byte(`{
		"gemini": {
			"models": {
				"gemini-2.5-pro": {
					"cost": {
						"input": 1.25,
						"output": 10.0,
						"cache_read": 0.3125,
						"cache_write": 1.625,
						"reasoning": 10.0
					}
				}
			}
		}
	}`))

	// 旧口径只计 3 维：0.5*1.25 + 0.25*10 + 0.2*0.3125 = 0.625 + 2.5 + 0.0625 = 3.1875
	// 5 维应再加：0.1*1.625 + 0.3*10 = 0.1625 + 3.0 = 3.1625 → 合计 6.35
	cost, _ := catalog.CalculateCostAndSavings("gemini-2.5-pro", 500_000, 250_000, 200_000, 100_000, 300_000)
	want := 3.1875 + 0.1625 + 3.0
	if cost < want-0.0001 || cost > want+0.0001 {
		t.Fatalf("cost = %f, want %f (5 维计价)", cost, want)
	}
}

// aggregateFromSQLiteOnly 当某些天无数据时，必须填充连续完整的每日桶（TotalTokens=0），且日期升序排列。
func TestUsage_SQLiteOnly_ContinuousDateFilling(t *testing.T) {
	dir := t.TempDir()
	paths := NewAppDataPaths(dir)
	actStore, err := NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer actStore.Close()

	now := time.Now()
	// 仅写入昨天的一条数据
	yesterday := now.AddDate(0, 0, -1)
	mTotal, mIn, mOut := 1000, 800, 200
	mID := "gemini-2.5-pro"
	actStore.Enqueue(&model.ActivityLog{
		ID:           "test-log-1",
		Timestamp:    yesterday.UnixMilli(),
		Method:       "POST",
		Path:         "/v1internal:streamGenerateContent",
		StatusCode:   200,
		TotalTokens:  &mTotal,
		InputTokens:  &mIn,
		OutputTokens: &mOut,
		ModelID:      &mID,
	}, nil)

	// 等待落库
	waitFor(t, 2*time.Second, func() bool {
		logs, _ := actStore.ListRecent(10)
		return len(logs) == 1
	})

	repo := NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
	// 查询 7 天范围
	stats, err := repo.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}

	// 7 天范围应生成至少 7 个连续桶（7 天前到今天，约 8 个日期）
	if len(stats.DailyBuckets) < 7 {
		t.Fatalf("DailyBuckets 数量 = %d，期望至少 7 个连续桶", len(stats.DailyBuckets))
	}

	// 桶必须日期升序
	for i := 1; i < len(stats.DailyBuckets); i++ {
		if stats.DailyBuckets[i-1].Date >= stats.DailyBuckets[i].Date {
			t.Fatalf("DailyBuckets 必须严格升序，实际: %s >= %s", stats.DailyBuckets[i-1].Date, stats.DailyBuckets[i].Date)
		}
	}

	// 检查昨天的桶有 1000 tokens，而其他天为 0
	yesterdayStr := yesterday.Format("2006-01-02")
	foundYesterday := false
	for _, b := range stats.DailyBuckets {
		if b.Date == yesterdayStr {
			foundYesterday = true
			if b.TotalTokens != 1000 {
				t.Errorf("昨天 (%s) 的 Token = %d，期望 1000", b.Date, b.TotalTokens)
			}
		} else {
			if b.TotalTokens != 0 {
				t.Errorf("其他日期 (%s) 的 Token = %d，期望 0（补零）", b.Date, b.TotalTokens)
			}
		}
	}
	if !foundYesterday {
		t.Errorf("未在 DailyBuckets 中找到昨天 (%s)", yesterdayStr)
	}
}

// aggregateFromSQLiteOnly 应能从 model_identity_json 中提取优雅的 display_name。
func TestUsage_SQLiteOnly_DisplayNameFromIdentity(t *testing.T) {
	dir := t.TempDir()
	paths := NewAppDataPaths(dir)
	actStore, err := NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer actStore.Close()

	now := time.Now()
	mTotal, mIn, mOut := 500, 400, 100
	mID := "byok-google-vertex-gemini-4-argon-db498837"
	rawIdentity := `{"display_name":"Gemini 4 Argon","provider_model_id":"google-vertex/gemini-4-argon"}`
	actStore.Enqueue(&model.ActivityLog{
		ID:                "test-log-2",
		Timestamp:         now.UnixMilli(),
		Method:            "POST",
		Path:              "/v1internal:streamGenerateContent",
		StatusCode:        200,
		TotalTokens:       &mTotal,
		InputTokens:       &mIn,
		OutputTokens:      &mOut,
		ModelID:           &mID,
		ModelIdentityJSON: &rawIdentity,
	}, nil)

	waitFor(t, 2*time.Second, func() bool {
		logs, _ := actStore.ListRecent(10)
		return len(logs) == 1
	})

	repo := NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
	stats, err := repo.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats: %v", err)
	}

	if len(stats.ModelBuckets) != 1 {
		t.Fatalf("ModelBuckets 数量 = %d，期望 1", len(stats.ModelBuckets))
	}
	mb := stats.ModelBuckets[0]
	if mb.DisplayName != "Gemini 4 Argon" {
		t.Fatalf("DisplayName = %q，期望从 identity 解析为 'Gemini 4 Argon'", mb.DisplayName)
	}
}
