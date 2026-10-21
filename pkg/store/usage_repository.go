package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// UsageSummaryCacheFile 对应 .deep_stats_summary.json
type UsageSummaryCacheFile struct {
	Version   int               `json:"version"`
	UpdatedAt int64             `json:"updatedAt"`
	Stats     UsageSummaryStats `json:"stats"`
}

type UsageSummaryStats struct {
	TotalInput          int64                    `json:"totalInput"`
	TotalOutput         int64                    `json:"totalOutput"`
	TotalCacheRead      int64                    `json:"totalCacheRead"`
	TotalCacheWrite     int64                    `json:"totalCacheWrite"`
	TotalReasoning      int64                    `json:"totalReasoning"`
	TotalUnattributed   int64                    `json:"totalUnattributed"`
	TotalCalls          int64                    `json:"totalCalls"`
	TotalConversations  int64                    `json:"totalConversations"`
	DaysActive          int                      `json:"daysActive"`
	EstimatedCostUsd    float64                  `json:"estimatedCostUsd"`
	EstimatedSavingsUsd float64                  `json:"estimatedSavingsUsd"`
	CostLowerBound      bool                     `json:"costLowerBound"`
	CnyRate             float64                  `json:"cnyRate"`
	TodayDate           string                   `json:"todayDate"`
	TodayInput          int64                    `json:"todayInput"`
	TodayOutput         int64                    `json:"todayOutput"`
	TodayCacheRead      int64                    `json:"todayCacheRead"`
	TodayCacheWrite     int64                    `json:"todayCacheWrite"`
	TodayReasoning      int64                    `json:"todayReasoning"`
	TodayUnattributed   int64                    `json:"todayUnattributed"`
	TodayCalls          int64                    `json:"todayCalls"`
	TodayConversations  int64                    `json:"todayConversations"`
	TodayActiveModels   int64                    `json:"todayActiveModels"`
	TodayCostUsd        float64                  `json:"todayCostUsd"`
	TodaySavingsUsd     float64                  `json:"todaySavingsUsd"`
	TodayPricingMatched bool                     `json:"todayPricingMatched"`
	TodayCostLowerBound bool                     `json:"todayCostLowerBound"`
	DateRangeFrom       string                   `json:"dateRangeFrom"`
	DateRangeTo         string                   `json:"dateRangeTo"`
	DailyBuckets        []SummaryDailyBucket     `json:"dailyBuckets"`
	HourlyBuckets       []SummaryHourlyBucket    `json:"hourlyBuckets"`
	ModelBuckets        []SummaryModelBucket     `json:"modelBuckets"`
	SourceBuckets       []SummarySourceBucket    `json:"sourceBuckets"`
	AvailableModels     []SummaryModelOption     `json:"availableModels"`
	TimeRange           string                   `json:"timeRange"`
	GeneratedAt         int64                    `json:"generatedAt"`
}

type SummaryHourlyBucket struct {
	Hour           int     `json:"hour"`
	Input          int64   `json:"input"`
	Output         int64   `json:"output"`
	CacheRead      int64   `json:"cacheRead"`
	CacheWrite     int64   `json:"cacheWrite"`
	Reasoning      int64   `json:"reasoning"`
	Unattributed   int64   `json:"unattributed"`
	Calls          int64   `json:"calls"`
	CostUsd        float64 `json:"costUsd"`
	PricingMatched bool    `json:"pricingMatched"`
	CostLowerBound bool    `json:"costLowerBound"`
}

type SummaryDailyBucket struct {
	Date           string  `json:"date"`
	Input          int64   `json:"input"`
	Output         int64   `json:"output"`
	CacheRead      int64   `json:"cacheRead"`
	CacheWrite     int64   `json:"cacheWrite"`
	Reasoning      int64   `json:"reasoning"`
	Unattributed   int64   `json:"unattributed"`
	Calls          int64   `json:"calls"`
	CostUsd        float64 `json:"costUsd"`
	SavingsUsd     float64 `json:"savingsUsd"`
	PricingMatched bool    `json:"pricingMatched"`
	CostLowerBound bool    `json:"costLowerBound"`
}

type SummaryModelBucket struct {
	GroupingKey    string  `json:"groupingKey"`
	DisplayName    string  `json:"displayName"`
	CanonicalModel string  `json:"canonicalModelId"`
	Input          int64   `json:"input"`
	Output         int64   `json:"output"`
	CacheRead      int64   `json:"cacheRead"`
	CacheWrite     int64   `json:"cacheWrite"`
	Reasoning      int64   `json:"reasoning"`
	Unattributed   int64   `json:"unattributed"`
	Calls          int64   `json:"calls"`
	CostUsd        float64 `json:"costUsd"`
	SavingsUsd     float64 `json:"savingsUsd"`
	PricingMatched bool    `json:"pricingMatched"`
	CostLowerBound bool    `json:"costLowerBound"`
}

type SummarySourceBucket struct {
	AppSource      string  `json:"appSource"`
	DisplayName    string  `json:"displayName"`
	Input          int64   `json:"input"`
	Output         int64   `json:"output"`
	CacheRead      int64   `json:"cacheRead"`
	CacheWrite     int64   `json:"cacheWrite"`
	Reasoning      int64   `json:"reasoning"`
	Unattributed   int64   `json:"unattributed"`
	Calls          int64   `json:"calls"`
	CostUsd        float64 `json:"costUsd"`
	PricingMatched bool    `json:"pricingMatched"`
	CostLowerBound bool    `json:"costLowerBound"`
}

type SummaryModelOption struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	CallCount   int64  `json:"callCount"`
	TotalTokens int64  `json:"totalTokens"`
}

// UsageDiskCacheFile 对应 .deep_stats_cache.json
type UsageDiskCacheFile struct {
	Version       int               `json:"version"`
	UpdatedAt     int64             `json:"updatedAt"`
	Conversations []RawConversation `json:"conversations"`
}

type RawConversation struct {
	ConversationID string     `json:"conversationId"`
	Title          string     `json:"title"`
	AppSource      string     `json:"appSource"`
	Entries        []RawEntry `json:"entries"`
}

type RawEntry struct {
	ResponseID       string            `json:"responseId"`
	Input            int64             `json:"input"`
	Output           int64             `json:"output"`
	CacheRead        int64             `json:"cacheRead"`
	CacheWrite       int64             `json:"cacheWrite"`
	Reasoning        int64             `json:"reasoning"`
	Unattributed     int64             `json:"unattributed"`
	Timestamp        string            `json:"timestamp"`
	EpochMillis      int64             `json:"epochMillis"`
	AppSource        string            `json:"appSource"`
	ModelObservation *RawObservation   `json:"modelObservation"`
}

type RawObservation struct {
	RequestedModelID *string `json:"requested_model_id"`
	RuntimeModelID   *string `json:"runtime_model_id"`
	ResponseModelID  *string `json:"response_model_id"`
	DisplayName      *string `json:"display_name"`
	CanonicalModelID *string `json:"canonical_model_id"`
}

// ParsedEntry 内部结构化条目（预解析时间与模型）
type ParsedEntry struct {
	ResponseID     string
	ConversationID string
	AppSource      string
	ModelID        string
	DisplayName    string
	EpochMillis    int64
	Timestamp      string
	Input          int64
	Output         int64
	CacheRead      int64
	CacheWrite     int64
	Reasoning      int64
	Unattributed   int64
	TotalTokens    int64

	conversationTitle string
}

// ExchangeRateCache 对应 exchange_rate_cache.json
type ExchangeRateCache struct {
	UsdToCny  float64 `json:"usdToCny"`
	UpdatedAt int64   `json:"updatedAt"`
}

// UsageRepository 聚合用量数据仓储引擎
type UsageRepository struct {
	mu             sync.RWMutex
	paths          *AppDataPaths
	pricingCatalog *PricingCatalog
	sharedDB       *sql.DB
	roDB           *sql.DB

	// Summary 缓存
	summaryFileModTime time.Time
	cachedSummary      *UsageSummaryCacheFile

	// DiskCache 缓存（避免频繁解析 36MB JSON）
	diskCacheFileModTime time.Time
	diskCacheUpdatedAt   int64
	cachedEntries        []ParsedEntry
	cachedConvoCount     int

	// 扫描根目录仅在使用前注入；nil 使用真实宿主目录（测试中禁用）。
	conversationRoots []conversationScanRoot
	// 由 scanGlobalMutex 保护，检查点必须与本实例的条目缓存对应。
	scannedMtimes map[string]int64
}

// NewUsageRepository 创建用量数据仓储实例
func NewUsageRepository(paths *AppDataPaths, pricing *PricingCatalog) *UsageRepository {
	if paths == nil {
		paths = NewAppDataPaths()
	}
	if pricing == nil {
		pricing = NewPricingCatalog(paths)
	}
	return &UsageRepository{
		paths:          paths,
		pricingCatalog: pricing,
	}
}

// SetDB 注入共享数据库连接句柄（如与 ActivityStore 共享连接池），消除重复连接
func (r *UsageRepository) SetDB(db *sql.DB) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sharedDB = db
}

// Close 释放持有的只读持久数据库连接
func (r *UsageRepository) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.roDB != nil {
		err := r.roDB.Close()
		r.roDB = nil
		return err
	}
	return nil
}

// getDB 获取可复用的数据库连接池句柄（优先使用 sharedDB，其次单例复用 roDB；库文件不存在时返回 nil, nil）
func (r *UsageRepository) getDB() (*sql.DB, error) {
	r.mu.RLock()
	if r.sharedDB != nil {
		db := r.sharedDB
		r.mu.RUnlock()
		return db, nil
	}
	if r.roDB != nil {
		db := r.roDB
		r.mu.RUnlock()
		return db, nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sharedDB != nil {
		return r.sharedDB, nil
	}
	if r.roDB != nil {
		return r.roDB, nil
	}

	dbPath := r.paths.ActivityDBPath()
	if strings.TrimSpace(dbPath) == "" {
		return nil, nil
	}
	fi, err := os.Stat(dbPath)
	if err != nil || fi.Size() == 0 {
		return nil, nil
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(3000)&_pragma=mode=ro&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open activity_logs.db: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(time.Hour)
	r.roDB = db
	return db, nil
}

// GetExchangeRate 获取最新汇率
func (r *UsageRepository) GetExchangeRate() float64 {
	ratePath := r.paths.ExchangeRateCacheFile()
	if data, err := os.ReadFile(ratePath); err == nil {
		var rate ExchangeRateCache
		if err := json.Unmarshal(data, &rate); err == nil && rate.UsdToCny > 0 {
			return rate.UsdToCny
		}
	}
	return 7.25
}

// GetUsageStats 根据时间范围获取聚合用量数据
func (r *UsageRepository) GetUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	// 包括 today 在内，每轮都检查宿主变化；mtime 未变时扫描器不解析、不重写缓存。
	if _, _, err := r.ScanHostConversations(); err != nil {
		return nil, fmt.Errorf("refresh usage cache: %w", err)
	}
	now := time.Now()
	cnyRate := r.GetExchangeRate()
	matcher := newUsageFilterMatcher(filters)

	// 1. 仅复用不早于实际缓存检查点的今日 Summary；筛选态仍需全量聚合。
	if timeRange == "today" && matcher.isZero() {
		stats, updatedAt := r.aggregateTodayFromSummary(now, cnyRate)
		if stats != nil && stats.TotalTokens > 0 {
			// 无宿主目标也可能有持久化或内存缓存；不能用本次调用时间或文件 mtime 代替 UpdatedAt。
			_, _, cacheUpdatedAt := r.loadDiskCacheEntries()
			if updatedAt >= cacheUpdatedAt {
				// 仅增量融合快照生成之后的实时日志，绝不把 00:00 重复累加全天
				if updatedAt > 0 && updatedAt < now.UnixMilli() {
					r.mergeActivityLogs(stats, updatedAt, r.todayStartMs(now), now.UnixMilli(), matcher)
				}
				return stats, nil
			}
		}
	}

	// 2. 解析时间跨度
	var startMs, endMs int64
	endMs = now.UnixMilli()

	if timeRange == "custom" {
		if customRange == nil || strings.TrimSpace(customRange.StartDate) == "" {
			return &model.UsageStats{DailyBuckets: []model.DailyUsageBucket{}, CnyRate: cnyRate}, nil
		}
		start, okStart := parseFlexibleInstant(customRange.StartDate, customRange.StartTime, false, now.Location())
		end := now
		okEnd := true
		if !customRange.FollowNow && strings.TrimSpace(customRange.EndDate) != "" {
			end, okEnd = parseFlexibleInstant(customRange.EndDate, customRange.EndTime, true, now.Location())
		}
		if !okStart || !okEnd || !start.Before(end) {
			return &model.UsageStats{DailyBuckets: []model.DailyUsageBucket{}, CnyRate: cnyRate}, nil
		}
		startMs = start.UnixMilli()
		endMs = end.UnixMilli()
	} else {
		switch timeRange {
		case "today":
			startMs = r.todayStartMs(now)
		// "1d" 与 "24h" 均为滚动 24 小时窗口（1:1 对齐 Kotlin UsageTimeRange.ROLLING_24H），
		// 顶部"1 天"与日期选择器"近 24 小时"共用同一语义。
		case "1d", "24h":
			startMs = now.Add(-24 * time.Hour).UnixMilli()
		case "7d":
			startMs = now.AddDate(0, 0, -7).UnixMilli()
		case "14d":
			startMs = now.AddDate(0, 0, -14).UnixMilli()
		case "30d":
			startMs = now.AddDate(0, 0, -30).UnixMilli()
		default:
			startMs = now.AddDate(0, 0, -7).UnixMilli()
		}
	}

	// 3. 从全量磁盘缓存 .deep_stats_cache.json 中聚合
	stats, cacheUpdatedAt := r.aggregateFromDiskCache(startMs, endMs, now, cnyRate, timeRange, matcher)
	if stats != nil {
		// 仅增量融合在磁盘缓存生成之后的实时日志，避免全区间重复累加
		if cacheUpdatedAt > 0 && cacheUpdatedAt < endMs {
			r.mergeActivityLogs(stats, cacheUpdatedAt, startMs, endMs, matcher)
		}
		return stats, nil
	}

	// 4. 若无缓存文件，降级至单纯 activity_logs.db 查询
	return r.aggregateFromSQLiteOnly(startMs, endMs, cnyRate, timeRange, matcher)
}

func (r *UsageRepository) todayStartMs(now time.Time) int64 {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
}

// aggregateTodayFromSummary 从 .deep_stats_summary.json 获取今日快照及生成时间戳
func (r *UsageRepository) aggregateTodayFromSummary(now time.Time, cnyRate float64) (*model.UsageStats, int64) {
	summary := r.loadSummaryFile()
	if summary == nil {
		return nil, 0
	}
	s := &summary.Stats
	todayStr := now.Format("2006-01-02")

	// 校验 summary 快照是否为今日生成
	if s.TodayDate != "" && s.TodayDate != todayStr {
		return nil, 0
	}

	todayTotal := s.TodayInput + s.TodayOutput + s.TodayCacheRead + s.TodayCacheWrite + s.TodayReasoning + s.TodayUnattributed
	if todayTotal <= 0 && s.TodayCalls <= 0 {
		return nil, 0
	}

	// 组装 HourlyBuckets 供前端折线图作为 DailyBuckets 渲染
	dailyBuckets := make([]model.DailyUsageBucket, 0, 24)
	for h := 0; h < 24; h++ {
		dateLabel := fmt.Sprintf("%02d:00", h)
		var hb *SummaryHourlyBucket
		for i := range s.HourlyBuckets {
			if s.HourlyBuckets[i].Hour == h {
				hb = &s.HourlyBuckets[i]
				break
			}
		}
		if hb != nil {
			dailyBuckets = append(dailyBuckets, model.DailyUsageBucket{
				Date:            dateLabel,
				TotalTokens:     hb.Input + hb.Output + hb.CacheRead + hb.CacheWrite + hb.Reasoning + hb.Unattributed,
				InputTokens:     hb.Input,
				OutputTokens:    hb.Output,
				CacheTokens:     hb.CacheRead,
				ReasoningTokens: hb.Reasoning,
				CallCount:       hb.Calls,
				CostUsd:         hb.CostUsd,
			})
		} else {
			dailyBuckets = append(dailyBuckets, model.DailyUsageBucket{
				Date: dateLabel,
			})
		}
	}

	// 模型明细
	modelBuckets := make([]model.UsageModelBucket, 0, len(s.ModelBuckets))
	for _, mb := range s.ModelBuckets {
		mTokens := mb.Input + mb.Output + mb.CacheRead + mb.CacheWrite + mb.Reasoning + mb.Unattributed
		disp := mb.DisplayName
		if disp == "" {
			disp = mb.CanonicalModel
		}
		if disp == "" {
			disp = mb.GroupingKey
		}
		modelBuckets = append(modelBuckets, model.UsageModelBucket{
			ID:             mb.GroupingKey,
			DisplayName:    disp,
			TotalTokens:    mTokens,
			Input:          mb.Input,
			Output:         mb.Output,
			CacheRead:      mb.CacheRead,
			CacheWrite:     mb.CacheWrite,
			Reasoning:      mb.Reasoning,
			Calls:          mb.Calls,
			CostUsd:        mb.CostUsd,
			SavingsUsd:     mb.SavingsUsd,
			PricingMatched: mb.PricingMatched,
			CostLowerBound: mb.CostLowerBound,
		})
	}

	// 来源客户端明细
	sourceBuckets := make([]model.UsageSourceBucket, 0, len(s.SourceBuckets))
	for _, sb := range s.SourceBuckets {
		sTokens := sb.Input + sb.Output + sb.CacheRead + sb.CacheWrite + sb.Reasoning + sb.Unattributed
		sourceBuckets = append(sourceBuckets, model.UsageSourceBucket{
			ID:          sb.AppSource,
			DisplayName: sb.DisplayName,
			TotalTokens: sTokens,
			Calls:       sb.Calls,
			CostUsd:     sb.CostUsd,
		})
	}

	// 可选模型
	availableModels := make([]model.UsageModelFilterOption, 0, len(s.AvailableModels))
	for _, am := range s.AvailableModels {
		availableModels = append(availableModels, model.UsageModelFilterOption{
			ID:          am.ID,
			DisplayName: am.DisplayName,
			CallCount:   am.CallCount,
			TotalTokens: am.TotalTokens,
		})
	}

	// 缓存命中率
	var hitRatio *float64
	denom := s.TodayCacheRead + s.TodayInput + s.TodayCacheWrite
	if denom > 0 {
		rVal := float64(s.TodayCacheRead) / float64(denom)
		hitRatio = &rVal
	}

	rate := cnyRate
	if s.CnyRate > 0 {
		rate = s.CnyRate
	}

	updatedAt := summary.UpdatedAt
	if updatedAt <= 0 {
		updatedAt = s.GeneratedAt
	}

	return &model.UsageStats{
		TotalTokens:            todayTotal,
		TotalInput:             s.TodayInput,
		TotalOutput:            s.TodayOutput,
		TotalCacheRead:         s.TodayCacheRead,
		TotalCacheWrite:        s.TodayCacheWrite,
		TotalReasoning:         s.TodayReasoning,
		TotalCalls:             s.TodayCalls,
		TotalConversations:     s.TodayConversations,
		EstimatedCostUsd:       s.TodayCostUsd,
		EstimatedSavingsUsd:    s.TodaySavingsUsd,
		DailyBuckets:           dailyBuckets,
		AvailableModels:        availableModels,
		CostLowerBound:         s.TodayCostLowerBound,
		PromptCacheHitRatio:    hitRatio,
		CacheHitRateIncomplete: s.TodayUnattributed > 0,
		CnyRate:                rate,
		ModelBuckets:           modelBuckets,
		SourceBuckets:          sourceBuckets,
	}, updatedAt
}

func (r *UsageRepository) loadSummaryFile() *UsageSummaryCacheFile {
	summaryPath := r.paths.DeepStatsSummaryFile()
	fi, err := os.Stat(summaryPath)
	if err != nil {
		return nil
	}

	r.mu.RLock()
	if r.cachedSummary != nil && fi.ModTime().Equal(r.summaryFileModTime) {
		res := r.cachedSummary
		r.mu.RUnlock()
		return res
	}
	r.mu.RUnlock()

	data, err := os.ReadFile(summaryPath)
	if err != nil {
		return nil
	}

	var sum UsageSummaryCacheFile
	if err := json.Unmarshal(data, &sum); err != nil {
		return nil
	}

	r.mu.Lock()
	r.cachedSummary = &sum
	r.summaryFileModTime = fi.ModTime()
	r.mu.Unlock()

	return &sum
}

// aggregateFromDiskCache 从 .deep_stats_cache.json 聚合指定时间跨度
func (r *UsageRepository) aggregateFromDiskCache(startMs, endMs int64, now time.Time, cnyRate float64, timeRange string, matcher *usageFilterMatcher) (*model.UsageStats, int64) {
	entries, convoCount, cacheUpdatedAt := r.loadDiskCacheEntries()
	if entries == nil {
		return nil, 0
	}

	loc := now.Location()
	isHourly := timeRange == "today" || timeRange == "1d" || timeRange == "24h"

	var totalTokens, totalInput, totalOutput, totalCacheRead, totalCacheWrite, totalReasoning, totalCalls int64
	var totalCost, totalSavings float64
	costLowerBound := false

	// 按天或按小时归类
	bucketMap := make(map[string]*model.DailyUsageBucket)
	modelMap := make(map[string]*model.UsageModelBucket)
	sourceMap := make(map[string]*model.UsageSourceBucket)
	activeConvoSet := make(map[string]bool)
	// 模型筛选候选：先于过滤收集，保证筛选态下 AvailableModels 仍是全量
	// （1:1 对齐 Kotlin UsageAggregator 的 scopedModelCounts）。
	candidateMap := make(map[string]*model.UsageModelBucket)

	for _, entry := range entries {
		if entry.EpochMillis < startMs || entry.EpochMillis > endMs {
			continue
		}

		// 来源筛选（对齐 Kotlin UsageAggregator L97-98，空来源回落到会话级）
		if !matcher.matchSource(entry.AppSource) {
			continue
		}

		// 候选模型桶先于模型过滤收集，供前端下拉切换
		canonID, disp := ResolveModelIdentity(entry.ModelID, entry.DisplayName)
		cand, candExists := candidateMap[canonID]
		if !candExists {
			cand = &model.UsageModelBucket{
				ID:          canonID,
				DisplayName: disp,
			}
			candidateMap[canonID] = cand
		}
		cand.TotalTokens += entry.TotalTokens
		cand.Calls++

		if !matcher.matchModel(canonID, disp) && !matcher.matchModel(entry.ModelID, entry.DisplayName) {
			continue
		}

		totalTokens += entry.TotalTokens
		totalInput += entry.Input
		totalOutput += entry.Output
		totalCacheRead += entry.CacheRead
		totalCacheWrite += entry.CacheWrite
		totalReasoning += entry.Reasoning
		totalCalls++

		if entry.ConversationID != "" {
			activeConvoSet[entry.ConversationID] = true
		}

		// 计费与节省折算（5 维计价，对齐 Kotlin PricingCatalogService）
		cost, savings := r.pricingCatalog.CalculateCostAndSavings(canonID, entry.Input, entry.Output, entry.CacheRead, entry.CacheWrite, entry.Reasoning)
		_, matched := r.pricingCatalog.LookupRate(canonID)
		if !matched {
			cost, savings = r.pricingCatalog.CalculateCostAndSavings(entry.ModelID, entry.Input, entry.Output, entry.CacheRead, entry.CacheWrite, entry.Reasoning)
			_, matched = r.pricingCatalog.LookupRate(entry.ModelID)
		}
		if !matched && entry.TotalTokens > 0 {
			costLowerBound = true
		}
		totalCost += cost
		totalSavings += savings

		// 日期聚合桶 key
		t := time.UnixMilli(entry.EpochMillis).In(loc)
		var bucketKey string
		if isHourly {
			bucketKey = fmt.Sprintf("%02d:00", t.Hour())
		} else {
			bucketKey = t.Format("2006-01-02")
		}

		b, exists := bucketMap[bucketKey]
		if !exists {
			b = &model.DailyUsageBucket{Date: bucketKey}
			bucketMap[bucketKey] = b
		}
		b.TotalTokens += entry.TotalTokens
		b.InputTokens += entry.Input
		b.OutputTokens += entry.Output
		b.CacheTokens += entry.CacheRead
		b.ReasoningTokens += entry.Reasoning
		b.CallCount++
		b.CostUsd += cost

		// 模型聚合（按标准 Canonical ID 归一化聚合）
		mb, mExists := modelMap[canonID]
		if !mExists {
			mb = &model.UsageModelBucket{
				ID:             canonID,
				DisplayName:    disp,
				PricingMatched: matched,
				CostLowerBound: !matched,
			}
			modelMap[canonID] = mb
		}
		mb.TotalTokens += entry.TotalTokens
		mb.Input += entry.Input
		mb.Output += entry.Output
		mb.CacheRead += entry.CacheRead
		mb.CacheWrite += entry.CacheWrite
		mb.Reasoning += entry.Reasoning
		mb.Calls++
		mb.CostUsd += cost
		mb.SavingsUsd += savings

		// 来源聚合
		srcKey := normalizeSource(entry.AppSource)
		sb, sExists := sourceMap[srcKey]
		if !sExists {
			disp := srcKey
			if mapped, ok := usageSourceDisplayName(srcKey); ok {
				disp = mapped
			}
			sb = &model.UsageSourceBucket{
				ID:          srcKey,
				DisplayName: disp,
			}
			sourceMap[srcKey] = sb
		}
		sb.TotalTokens += entry.TotalTokens
		sb.Calls++
		sb.CostUsd += cost
	}

	// 生成连续完整的时间序列桶，防止折线图缺失首尾或中间断层
	var dailyBuckets []model.DailyUsageBucket
	if isHourly {
		dailyBuckets = make([]model.DailyUsageBucket, 0, 24)
		for h := 0; h < 24; h++ {
			k := fmt.Sprintf("%02d:00", h)
			if b, ok := bucketMap[k]; ok {
				dailyBuckets = append(dailyBuckets, *b)
			} else {
				dailyBuckets = append(dailyBuckets, model.DailyUsageBucket{Date: k})
			}
		}
	} else {
		// 1:1 对齐 CMP Kotlin UsageAggregator.kt:280-318：
		// 以本地时区日历日连续从 fromDate 循环至 toDate (endExclusive - 1ms)，保证每一天都不丢失
		fromDate := time.UnixMilli(startMs).In(loc)
		toDate := time.UnixMilli(endMs - 1).In(loc)
		if toDate.Before(fromDate) {
			toDate = fromDate
		}
		curDate := time.Date(fromDate.Year(), fromDate.Month(), fromDate.Day(), 0, 0, 0, 0, loc)
		endDate := time.Date(toDate.Year(), toDate.Month(), toDate.Day(), 0, 0, 0, 0, loc)
		for !curDate.After(endDate) {
			k := curDate.Format("2006-01-02")
			if b, ok := bucketMap[k]; ok {
				dailyBuckets = append(dailyBuckets, *b)
			} else {
				dailyBuckets = append(dailyBuckets, model.DailyUsageBucket{Date: k})
			}
			curDate = curDate.AddDate(0, 0, 1)
		}
	}

	// 整理模型桶（过滤后的精确聚合）
	modelBuckets := make([]model.UsageModelBucket, 0, len(modelMap))
	for _, mb := range modelMap {
		modelBuckets = append(modelBuckets, *mb)
	}
	sort.SliceStable(modelBuckets, func(i, j int) bool {
		return modelBuckets[i].TotalTokens > modelBuckets[j].TotalTokens
	})

	// 可用模型清单来自候选桶（不受当前模型筛选裁剪）
	availableModels := make([]model.UsageModelFilterOption, 0, len(candidateMap))
	for _, cand := range candidateMap {
		availableModels = append(availableModels, model.UsageModelFilterOption{
			ID:          cand.ID,
			DisplayName: cand.DisplayName,
			CallCount:   cand.Calls,
			TotalTokens: cand.TotalTokens,
		})
	}
	sort.SliceStable(availableModels, func(i, j int) bool {
		return availableModels[i].TotalTokens > availableModels[j].TotalTokens
	})

	// 整理来源桶
	sourceBuckets := make([]model.UsageSourceBucket, 0, len(sourceMap))
	for _, sb := range sourceMap {
		sourceBuckets = append(sourceBuckets, *sb)
	}
	sort.SliceStable(sourceBuckets, func(i, j int) bool {
		return sourceBuckets[i].TotalTokens > sourceBuckets[j].TotalTokens
	})

	// 计算缓存命中率
	var hitRatio *float64
	denom := totalCacheRead + totalInput + totalCacheWrite
	if denom > 0 {
		rVal := float64(totalCacheRead) / float64(denom)
		hitRatio = &rVal
	}

	finalConvoCount := int64(len(activeConvoSet))
	if finalConvoCount == 0 && totalCalls > 0 {
		finalConvoCount = int64(convoCount)
		if finalConvoCount == 0 {
			finalConvoCount = 1
		}
	}

	return &model.UsageStats{
		TotalTokens:         totalTokens,
		TotalInput:          totalInput,
		TotalOutput:         totalOutput,
		TotalCacheRead:      totalCacheRead,
		TotalCacheWrite:     totalCacheWrite,
		TotalReasoning:      totalReasoning,
		TotalCalls:          totalCalls,
		TotalConversations:  finalConvoCount,
		EstimatedCostUsd:    totalCost,
		EstimatedSavingsUsd: totalSavings,
		DailyBuckets:        dailyBuckets,
		AvailableModels:     availableModels,
		CostLowerBound:      costLowerBound,
		PromptCacheHitRatio: hitRatio,
		CnyRate:             cnyRate,
		ModelBuckets:        modelBuckets,
		SourceBuckets:       sourceBuckets,
	}, cacheUpdatedAt
}

// loadDiskCacheEntries 高速加载或复用内存中的已解析条目
func (r *UsageRepository) loadDiskCacheEntries() ([]ParsedEntry, int, int64) {
	cachePath := r.paths.DeepStatsCacheFile()
	fi, err := os.Stat(cachePath)

	r.mu.RLock()
	if r.cachedEntries != nil {
		// 空快照也有有效检查点，不能与尚未加载缓存混淆。
		if err != nil || fi.ModTime().Equal(r.diskCacheFileModTime) {
			res := r.cachedEntries
			count := r.cachedConvoCount
			updatedAt := r.diskCacheUpdatedAt
			r.mu.RUnlock()
			return res, count, updatedAt
		}
	}
	r.mu.RUnlock()

	if err != nil {
		return nil, 0, 0
	}

	// 流式读取 36MB JSON
	file, err := os.Open(cachePath)
	if err != nil {
		return nil, 0, 0
	}
	defer file.Close()

	var diskCache UsageDiskCacheFile
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&diskCache); err != nil {
		return nil, 0, 0
	}

	// 预解析所有 entries
	parsed := make([]ParsedEntry, 0)
	for _, conv := range diskCache.Conversations {
		appSource := normalizeSource(conv.AppSource)
		for _, entry := range conv.Entries {
			tokens := entry.Input + entry.Output + entry.CacheRead + entry.CacheWrite + entry.Reasoning + entry.Unattributed
			if tokens <= 0 {
				continue
			}

			epoch := entry.EpochMillis
			if epoch <= 0 && entry.Timestamp != "" {
				if t, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
					epoch = t.UnixMilli()
				} else if t, err := time.Parse(time.RFC3339, entry.Timestamp); err == nil {
					epoch = t.UnixMilli()
				}
			}
			if epoch <= 0 {
				continue
			}

			modelID := "unknown"
			dispName := "未知模型"
			if entry.ModelObservation != nil {
				if entry.ModelObservation.CanonicalModelID != nil && *entry.ModelObservation.CanonicalModelID != "" {
					modelID = *entry.ModelObservation.CanonicalModelID
				} else if entry.ModelObservation.ResponseModelID != nil && *entry.ModelObservation.ResponseModelID != "" {
					modelID = *entry.ModelObservation.ResponseModelID
				} else if entry.ModelObservation.RequestedModelID != nil && *entry.ModelObservation.RequestedModelID != "" {
					modelID = *entry.ModelObservation.RequestedModelID
				}
				if entry.ModelObservation.DisplayName != nil && *entry.ModelObservation.DisplayName != "" {
					dispName = *entry.ModelObservation.DisplayName
				} else {
					dispName = modelID
				}
			}

			// 标准化模型识别与展示名，消除 raw ID 与 MODEL_PLACEHOLDER 代号
			modelID, dispName = ResolveModelIdentity(modelID, dispName)

			src := entry.AppSource
			if src == "" {
				src = appSource
			}

			parsed = append(parsed, ParsedEntry{
				ResponseID:     entry.ResponseID,
				ConversationID: conv.ConversationID,
				Timestamp:      entry.Timestamp,
				AppSource:      normalizeSource(src),
				ModelID:        modelID,
				DisplayName:    dispName,
				EpochMillis:    epoch,
				Input:          entry.Input,
				Output:         entry.Output,
				CacheRead:      entry.CacheRead,
				CacheWrite:     entry.CacheWrite,
				Reasoning:      entry.Reasoning,
				Unattributed:   entry.Unattributed,
				TotalTokens:    tokens,

				conversationTitle: conv.Title,
			})
		}
	}

	r.mu.Lock()
	r.cachedEntries = parsed
	r.cachedConvoCount = len(diskCache.Conversations)
	r.diskCacheFileModTime = fi.ModTime()
	r.diskCacheUpdatedAt = diskCache.UpdatedAt
	r.mu.Unlock()

	return parsed, len(diskCache.Conversations), diskCache.UpdatedAt
}

// mergeActivityLogs 同时约束缓存检查点和查询区间，避免重复统计或混入区间外日志。
func (r *UsageRepository) mergeActivityLogs(stats *model.UsageStats, checkpointMs, rangeStartMs, endMs int64, matcher *usageFilterMatcher) {
	if checkpointMs <= 0 || checkpointMs >= endMs {
		return
	}
	db, err := r.getDB()
	if err != nil || db == nil {
		return
	}

	// 检查点为开区间，所选范围的起点为闭区间，两者不能合并为同一个严格下界。
	query := `SELECT timestamp, coalesce(model_id, ''), coalesce(total_tokens, 0), coalesce(input_tokens, 0),
	                 coalesce(output_tokens, 0), coalesce(cache_read_tokens, 0), coalesce(cache_write_tokens, 0),
	                 coalesce(reasoning_tokens, 0), coalesce(client_source, '')
	          FROM activity_logs
	          WHERE timestamp > ? AND timestamp >= ? AND timestamp <= ?`
	rows, err := db.Query(query, checkpointMs, rangeStartMs, endMs)
	if err != nil {
		return
	}
	defer rows.Close()

	loc := time.Now().Location()
	for rows.Next() {
		var ts int64
		var mID, clientSource string
		var mTotal, mInput, mOutput, mCacheRead, mCacheWrite, mReasoning int64
		if err := rows.Scan(&ts, &mID, &mTotal, &mInput, &mOutput, &mCacheRead, &mCacheWrite, &mReasoning, &clientSource); err != nil {
			continue
		}

		// 增量融合同样遵循筛选条件，避免筛选态把未命中来源/模型的实时日志计入
		if !matcher.matchSource(clientSource) {
			continue
		}
		if !matcher.matchModel(mID, mID) {
			continue
		}

		stats.TotalTokens += mTotal
		stats.TotalInput += mInput
		stats.TotalOutput += mOutput
		stats.TotalCacheRead += mCacheRead
		stats.TotalCacheWrite += mCacheWrite
		stats.TotalReasoning += mReasoning
		stats.TotalCalls++

		cost, savings := r.pricingCatalog.CalculateCostAndSavings(mID, mInput, mOutput, mCacheRead, mCacheWrite, mReasoning)
		stats.EstimatedCostUsd += cost
		stats.EstimatedSavingsUsd += savings

		// 累加到 SourceBuckets（对齐 Kotlin UsageAggregator 的 sourceMap 覆盖全量条目）
		srcKey := normalizeSource(clientSource)
		matchedSource := false
		for i := range stats.SourceBuckets {
			if stats.SourceBuckets[i].ID == srcKey {
				stats.SourceBuckets[i].TotalTokens += mTotal
				stats.SourceBuckets[i].Calls++
				stats.SourceBuckets[i].CostUsd += cost
				matchedSource = true
				break
			}
		}
		if !matchedSource {
			disp := srcKey
			if mapped, ok := usageSourceDisplayName(srcKey); ok {
				disp = mapped
			}
			stats.SourceBuckets = append(stats.SourceBuckets, model.UsageSourceBucket{
				ID:          srcKey,
				DisplayName: disp,
				TotalTokens: mTotal,
				Calls:       1,
				CostUsd:     cost,
			})
		}

		// 累加到 DailyBuckets
		t := time.UnixMilli(ts).In(loc)
		var bucketKey string
		if len(stats.DailyBuckets) > 0 && strings.Contains(stats.DailyBuckets[0].Date, ":") {
			bucketKey = fmt.Sprintf("%02d:00", t.Hour())
		} else {
			bucketKey = t.Format("2006-01-02")
		}

		matchedBucket := false
		for i := range stats.DailyBuckets {
			if stats.DailyBuckets[i].Date == bucketKey {
				stats.DailyBuckets[i].TotalTokens += mTotal
				stats.DailyBuckets[i].InputTokens += mInput
				stats.DailyBuckets[i].OutputTokens += mOutput
				stats.DailyBuckets[i].CacheTokens += mCacheRead
				stats.DailyBuckets[i].ReasoningTokens += mReasoning
				stats.DailyBuckets[i].CallCount++
				stats.DailyBuckets[i].CostUsd += cost
				matchedBucket = true
				break
			}
		}
		if !matchedBucket {
			stats.DailyBuckets = append(stats.DailyBuckets, model.DailyUsageBucket{
				Date:            bucketKey,
				TotalTokens:     mTotal,
				InputTokens:     mInput,
				OutputTokens:    mOutput,
				CacheTokens:     mCacheRead,
				ReasoningTokens: mReasoning,
				CallCount:       1,
				CostUsd:         cost,
			})
		}

		// 累加到 ModelBuckets
		matchedModel := false
		for i := range stats.ModelBuckets {
			mbID := stats.ModelBuckets[i].ID
			mbName := stats.ModelBuckets[i].DisplayName
			if mbID == mID || strings.EqualFold(mbName, mID) ||
				(mbID != "" && strings.Contains(strings.ToLower(mID), strings.ToLower(mbID))) ||
				(mbName != "" && strings.Contains(strings.ToLower(mID), strings.ToLower(mbName))) {
				stats.ModelBuckets[i].TotalTokens += mTotal
				stats.ModelBuckets[i].Input += mInput
				stats.ModelBuckets[i].Output += mOutput
				stats.ModelBuckets[i].CacheRead += mCacheRead
				stats.ModelBuckets[i].CacheWrite += mCacheWrite
				stats.ModelBuckets[i].Reasoning += mReasoning
				stats.ModelBuckets[i].Calls++
				stats.ModelBuckets[i].CostUsd += cost
				stats.ModelBuckets[i].SavingsUsd += savings
				matchedModel = true
				break
			}
		}
		if !matchedModel {
			disp := mID
			if disp == "" {
				disp = "未知模型"
			}
			_, pMatched := r.pricingCatalog.LookupRate(mID)
			stats.ModelBuckets = append(stats.ModelBuckets, model.UsageModelBucket{
				ID:             mID,
				DisplayName:    disp,
				TotalTokens:    mTotal,
				Input:          mInput,
				Output:         mOutput,
				CacheRead:      mCacheRead,
				CacheWrite:     mCacheWrite,
				Reasoning:      mReasoning,
				Calls:          1,
				CostUsd:        cost,
				SavingsUsd:     savings,
				PricingMatched: pMatched,
				CostLowerBound: !pMatched,
			})
		}
	}

	// 重新计算 PromptCacheHitRatio
	denom := stats.TotalCacheRead + stats.TotalInput + stats.TotalCacheWrite
	if denom > 0 {
		rVal := float64(stats.TotalCacheRead) / float64(denom)
		stats.PromptCacheHitRatio = &rVal
	}

	// 增量可能引入新的来源桶，按 token 降序保持稳定排序
	sort.SliceStable(stats.SourceBuckets, func(i, j int) bool {
		return stats.SourceBuckets[i].TotalTokens > stats.SourceBuckets[j].TotalTokens
	})
}

// aggregateFromSQLiteOnly 当无缓存文件时的纯 SQLite 聚合降级实现
func (r *UsageRepository) aggregateFromSQLiteOnly(startMs, endMs int64, cnyRate float64, timeRange string, matcher *usageFilterMatcher) (*model.UsageStats, error) {
	stats := &model.UsageStats{
		DailyBuckets: []model.DailyUsageBucket{},
		CnyRate:      cnyRate,
	}
	db, err := r.getDB()
	if err != nil {
		return nil, fmt.Errorf("failed to open activity_logs.db: %w", err)
	}
	if db == nil {
		return stats, nil
	}

	// 筛选条件下推 SQL（对齐 Kotlin 聚合前的过滤语义）
	conds := []string{"timestamp >= ?", "timestamp <= ?"}
	args := []any{startMs, endMs}
	if matcher != nil && !matcher.allowAllSources {
		placeholders := make([]string, 0, len(matcher.sources))
		for src := range matcher.sources {
			placeholders = append(placeholders, "?")
			args = append(args, src)
		}
		conds = append(conds, fmt.Sprintf("coalesce(nullif(client_source, ''), 'ide') IN (%s)", strings.Join(placeholders, ",")))
	}
	// 候选模型只受日期和来源约束，不能被当前选中的模型裁剪。
	candidateWhere := strings.Join(conds, " AND ")
	candidateArgs := append([]any{}, args...)
	if matcher != nil && matcher.model != "" {
		conds = append(conds, "model_id = ?")
		args = append(args, matcher.model)
	}
	where := strings.Join(conds, " AND ")

	// 1. 查询各模型汇总（同时提取 model_identity_json 解析可读展示名与权威计费标识）
	modelSumQuery := fmt.Sprintf(`SELECT coalesce(model_id, ''),
	                         coalesce(sum(total_tokens), 0),
	                         coalesce(sum(input_tokens), 0),
	                         coalesce(sum(output_tokens), 0),
	                         coalesce(sum(cache_read_tokens), 0),
	                         coalesce(sum(cache_write_tokens), 0),
	                         coalesce(sum(reasoning_tokens), 0),
	                         count(*),
	                         coalesce(max(model_identity_json), '')
	                  FROM activity_logs
	                  WHERE %s
	                  GROUP BY coalesce(model_id, '')`, candidateWhere)
	mRows, err := db.Query(modelSumQuery, candidateArgs...)
	if err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var mID, rawIdentity string
			var mTotal, mInput, mOutput, mCacheRead, mCacheWrite, mReasoning, mCalls int64
			if mRows.Scan(&mID, &mTotal, &mInput, &mOutput, &mCacheRead, &mCacheWrite, &mReasoning, &mCalls, &rawIdentity) == nil {
				disp := strings.TrimSpace(mID)
				pricingLookupKey := mID
				if rawIdentity != "" {
					var mid model.ActivityModelIdentity
					if json.Unmarshal([]byte(rawIdentity), &mid) == nil {
						if mid.DisplayName != nil && *mid.DisplayName != "" {
							disp = *mid.DisplayName
						}
						if mid.CatalogModelID != nil && *mid.CatalogModelID != "" {
							pricingLookupKey = *mid.CatalogModelID
						} else if mid.ProviderModelID != nil && *mid.ProviderModelID != "" {
							pricingLookupKey = *mid.ProviderModelID
						}
					}
				}
				if disp == "" {
					disp = "未知模型"
				}

				stats.AvailableModels = append(stats.AvailableModels, model.UsageModelFilterOption{
					ID:          mID,
					DisplayName: disp,
					CallCount:   mCalls,
					TotalTokens: mTotal,
				})
				if !matcher.matchModel(mID, mID) {
					continue
				}
				stats.TotalTokens += mTotal
				stats.TotalInput += mInput
				stats.TotalOutput += mOutput
				stats.TotalCacheRead += mCacheRead
				stats.TotalCacheWrite += mCacheWrite
				stats.TotalReasoning += mReasoning
				stats.TotalCalls += mCalls

				cost, savings := r.pricingCatalog.CalculateCostAndSavings(pricingLookupKey, mInput, mOutput, mCacheRead, mCacheWrite, mReasoning)
				_, pMatched := r.pricingCatalog.LookupRate(pricingLookupKey)
				if !pMatched {
					// 备选尝试使用原始 model_id 查找价格
					cost, savings = r.pricingCatalog.CalculateCostAndSavings(mID, mInput, mOutput, mCacheRead, mCacheWrite, mReasoning)
					_, pMatched = r.pricingCatalog.LookupRate(mID)
				}
				if !pMatched && mCalls > 0 && mTotal > 0 {
					stats.CostLowerBound = true
				}
				stats.EstimatedCostUsd += cost
				stats.EstimatedSavingsUsd += savings

				stats.ModelBuckets = append(stats.ModelBuckets, model.UsageModelBucket{
					ID:             mID,
					DisplayName:    disp,
					TotalTokens:    mTotal,
					Input:          mInput,
					Output:         mOutput,
					CacheRead:      mCacheRead,
					CacheWrite:     mCacheWrite,
					Reasoning:      mReasoning,
					Calls:          mCalls,
					CostUsd:        cost,
					SavingsUsd:     savings,
					PricingMatched: pMatched,
					CostLowerBound: !pMatched && mTotal > 0,
				})
			}
		}
	}

	sort.SliceStable(stats.AvailableModels, func(i, j int) bool {
		return stats.AvailableModels[i].TotalTokens > stats.AvailableModels[j].TotalTokens
	})
	sort.SliceStable(stats.ModelBuckets, func(i, j int) bool {
		return stats.ModelBuckets[i].TotalTokens > stats.ModelBuckets[j].TotalTokens
	})

	// 2. 来源统计与降序排
	sourceQuery := fmt.Sprintf(`SELECT coalesce(nullif(client_source, ''), 'ide'), coalesce(sum(total_tokens), 0), count(*)
	                             FROM activity_logs
	                             WHERE %s
	                             GROUP BY coalesce(nullif(client_source, ''), 'ide')`, where)
	srcRows, srcErr := db.Query(sourceQuery, args...)
	if srcErr == nil {
		defer srcRows.Close()
		for srcRows.Next() {
			var srcID string
			var srcTokens, srcCalls int64
			if err := srcRows.Scan(&srcID, &srcTokens, &srcCalls); err == nil && srcID != "" {
				display := srcID
				if mapped, ok := usageSourceDisplayName(srcID); ok {
					display = mapped
				}
				stats.SourceBuckets = append(stats.SourceBuckets, model.UsageSourceBucket{
					ID:          srcID,
					DisplayName: display,
					TotalTokens: srcTokens,
					Calls:       srcCalls,
				})
			}
		}
	}
	sort.SliceStable(stats.SourceBuckets, func(i, j int) bool {
		return stats.SourceBuckets[i].TotalTokens > stats.SourceBuckets[j].TotalTokens
	})

	// 3. 统计独立会话数
	convQuery := fmt.Sprintf(`SELECT count(distinct session_id) FROM activity_logs WHERE %s AND session_id IS NOT NULL AND session_id != ''`, where)
	var conversations int64
	_ = db.QueryRow(convQuery, args...).Scan(&conversations)
	if conversations == 0 && stats.TotalCalls > 0 {
		conversations = 1
	}
	stats.TotalConversations = conversations

	// 4. 每日 / 每小时聚合走势桶（1:1 对齐 CMP 连续时间序列补齐与升序排列）
	isHourly := timeRange == "today" || timeRange == "1d" || timeRange == "24h"
	loc := time.Now().Location()

	var bucketFmt string
	if isHourly {
		bucketFmt = "%H:00"
	} else {
		bucketFmt = "%Y-%m-%d"
	}

	dailyQuery := fmt.Sprintf(`SELECT strftime('%s', timestamp / 1000, 'unixepoch', 'localtime') as bkey,
	                                    coalesce(sum(total_tokens), 0),
	                                    coalesce(sum(input_tokens), 0),
	                                    coalesce(sum(output_tokens), 0),
	                                    coalesce(sum(cache_read_tokens), 0),
	                                    coalesce(sum(reasoning_tokens), 0),
	                                    count(*)
	                             FROM activity_logs
	                             WHERE %s
	                             GROUP BY bkey ORDER BY bkey ASC`, bucketFmt, where)

	bucketMap := make(map[string]*model.DailyUsageBucket)
	dRows, dErr := db.Query(dailyQuery, args...)

	if dErr == nil {
		defer dRows.Close()
		for dRows.Next() {
			var bkey string
			var bTotal, bInput, bOutput, bCache, bReasoning, bCalls int64
			if err := dRows.Scan(&bkey, &bTotal, &bInput, &bOutput, &bCache, &bReasoning, &bCalls); err == nil {
				bucketMap[bkey] = &model.DailyUsageBucket{
					Date:            bkey,
					TotalTokens:     bTotal,
					InputTokens:     bInput,
					OutputTokens:    bOutput,
					CacheTokens:     bCache,
					ReasoningTokens: bReasoning,
					CallCount:       bCalls,
				}
			}
		}
	}

	// 补齐连续无断层的走势桶序列（对齐 Kotlin UsageAggregator.kt:280-318）
	if isHourly {
		stats.DailyBuckets = make([]model.DailyUsageBucket, 0, 24)
		for h := 0; h < 24; h++ {
			k := fmt.Sprintf("%02d:00", h)
			if b, ok := bucketMap[k]; ok {
				stats.DailyBuckets = append(stats.DailyBuckets, *b)
			} else {
				stats.DailyBuckets = append(stats.DailyBuckets, model.DailyUsageBucket{Date: k})
			}
		}
	} else {
		// 生成从 startMs 到 endMs 的连续完整每日序列，缺失日期自动填充 TotalTokens=0
		stats.DailyBuckets = make([]model.DailyUsageBucket, 0)
		cur := time.UnixMilli(startMs).In(loc)
		endT := time.UnixMilli(endMs).In(loc)
		curDate := time.Date(cur.Year(), cur.Month(), cur.Day(), 0, 0, 0, 0, loc)
		endDate := time.Date(endT.Year(), endT.Month(), endT.Day(), 0, 0, 0, 0, loc)
		for !curDate.After(endDate) {
			k := curDate.Format("2006-01-02")
			if b, ok := bucketMap[k]; ok {
				stats.DailyBuckets = append(stats.DailyBuckets, *b)
			} else {
				stats.DailyBuckets = append(stats.DailyBuckets, model.DailyUsageBucket{Date: k})
			}
			curDate = curDate.AddDate(0, 0, 1)
		}
	}

	denom := stats.TotalCacheRead + stats.TotalInput + stats.TotalCacheWrite
	if denom > 0 {
		rVal := float64(stats.TotalCacheRead) / float64(denom)
		stats.PromptCacheHitRatio = &rVal
	}

	return stats, nil
}

// usageFilterMatcher 用量聚合的筛选匹配器（1:1 对齐 Kotlin UsageAggregator.aggregate 的
// selectedSources / selectedModel 过滤语义）。
//
// 来源匹配：normalizeSource(entry.appSource.ifBlank { convo.appSource }) 命中所选集合；
// "all" 或空集合表示不过滤。
// 模型匹配：groupingKey / canonicalModelId / displayName 三等一（忽略大小写）。
type usageFilterMatcher struct {
	allowAllSources bool
	sources         map[string]bool
	model           string // 归一化后的模型筛选值（"" 表示不过滤）
}

func newUsageFilterMatcher(filters *model.UsageFilter) *usageFilterMatcher {
	m := &usageFilterMatcher{allowAllSources: true}
	if filters == nil {
		return m
	}
	sources := make(map[string]bool, len(filters.Sources))
	for _, raw := range filters.Sources {
		normalized := normalizeSource(raw)
		if normalized == "all" {
			continue
		}
		if normalized == "" {
			continue
		}
		sources[normalized] = true
	}
	if len(sources) > 0 {
		m.allowAllSources = false
		m.sources = sources
	}
	if mdl := strings.TrimSpace(filters.Model); mdl != "" && mdl != "all" {
		m.model = strings.ToLower(mdl)
	}
	return m
}

func (m *usageFilterMatcher) isZero() bool {
	return m == nil || (m.allowAllSources && m.model == "")
}

// matchSource 判断来源是否命中筛选集合（allowAll 时恒真）。
func (m *usageFilterMatcher) matchSource(source string) bool {
	if m == nil || m.allowAllSources {
		return true
	}
	return m.sources[normalizeSource(source)]
}

// matchModel 判断模型是否命中筛选（无筛选时恒真）。
// displayName 允许由调用方提供（磁盘缓存条目带展示名，与 CMP identity.displayName 对齐）。
func (m *usageFilterMatcher) matchModel(modelID, displayName string) bool {
	if m == nil || m.model == "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(modelID), m.model) {
		return true
	}
	return displayName != "" && strings.EqualFold(strings.TrimSpace(displayName), m.model)
}

func normalizeSource(source string) string {
	s := strings.TrimSpace(strings.ToLower(source))
	switch s {
	case "app":
		return "standalone"
	case "ide", "standalone", "cli", "vscode":
		return s
	default:
		if s == "" {
			// 1:1 对齐 Kotlin UsageAggregator.normalizeSource：空白来源回退为 ide
			return "ide"
		}
		return s
	}
}

func usageSourceDisplayName(source string) (string, bool) {
	switch normalizeSource(source) {
	case "standalone":
		return "Antigravity 2.0", true
	case "ide":
		return "Antigravity IDE", true
	case "cli":
		return "Antigravity CLI", true
	case "vscode":
		return "VS Code", true
	default:
		return source, false
	}
}

// 借用 helper
func parseFlexibleInstant(dateText, timeText string, isEnd bool, loc *time.Location) (time.Time, bool) {
	trimmedDate := strings.TrimSpace(dateText)
	if trimmedDate == "" {
		return time.Time{}, false
	}
	normalizedDate := strings.ReplaceAll(trimmedDate, "/", "-")

	// 1. 直接尝试 ISO / RFC3339 解析
	if t, err := time.Parse(time.RFC3339Nano, trimmedDate); err == nil {
		return t.In(loc), true
	}
	if t, err := time.Parse(time.RFC3339, trimmedDate); err == nil {
		return t.In(loc), true
	}

	// 2. 解析 YYYY-MM-DD
	d, err := time.ParseInLocation("2006-01-02", normalizedDate, loc)
	if err != nil {
		return time.Time{}, false
	}

	// 3. 解析时间 HH:mm
	trimmedTime := strings.TrimSpace(timeText)
	var hasTime bool
	var tHour, tMin int
	if trimmedTime != "" {
		if t, err := time.Parse("15:04", trimmedTime); err == nil {
			hasTime = true
			tHour, tMin = t.Hour(), t.Minute()
		} else if t, err := time.Parse("15:04:05", trimmedTime); err == nil {
			hasTime = true
			tHour, tMin = t.Hour(), t.Minute()
		}
	}

	if hasTime {
		base := time.Date(d.Year(), d.Month(), d.Day(), tHour, tMin, 0, 0, loc)
		if isEnd {
			return base.Add(time.Minute - time.Nanosecond), true
		}
		return base, true
	}

	if isEnd {
		return d.Add(24*time.Hour - time.Nanosecond), true
	}
	return d, true
}
