package store

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetModelLatencyOverview 结构化查询当前筛选范围内的全量模型耗时与生成速率统计。
//
// 不受分页限制，保留状态过滤；时间边界与 QueryLogsMulti 共用解析规则，耗时与速率仅取成功样本。
func (s *ActivityStore) GetModelLatencyOverview(filter model.ActivityLogFilter) (model.ModelLatencyOverview, error) {
	emptyOverview := newEmptyModelLatencyOverview()
	if s.db == nil {
		return emptyOverview, fmt.Errorf("数据库未初始化")
	}

	bounds, err := resolveActivityTimeBounds(&filter, time.Now())
	if err != nil {
		return emptyOverview, err
	}
	selection := buildActivityWhere(filter.Search, filter.ModelID, filter.StatusCode, &filter, bounds)

	// 查询当前筛选范围内全部记录的指标关键列（不取大字段报文，极速轻量扫描）
	querySQL := fmt.Sprintf(`SELECT
		coalesce(model_id, ''),
		coalesce(model_identity_json, ''),
		coalesce(%s, 0),
		coalesce(first_token_ms, 0),
		coalesce(duration_ms, 0),
		coalesce(tokens_per_second, 0),
		coalesce(speed_metrics_version, 0),
		coalesce(speed_unmeasurable_reason, ''),
		coalesce(reasoning_tokens, 0),
		coalesce(first_chunk_performance_tokens, 0),
		is_official_passthrough,
		coalesce(tool_call_name, ''),
		coalesce(extra_metadata_json, ''),
		coalesce(max_chunk_gap_ms, 0),
		coalesce(stall_count, 0)
	FROM activity_logs%s`, activityPerformanceEligibleSQL, selection.where())

	rows, err := selection.query(s.db, querySQL)
	if err != nil {
		return emptyOverview, fmt.Errorf("查询模型延迟日志失败: %w", err)
	}
	defer rows.Close()

	acc := newModelLatencyAccumulator(s.identities)
	for rows.Next() {
		var r modelLatencyRawRow
		var isOfficial int
		if err := rows.Scan(
			&r.modelID,
			&r.modelIdentityJSON,
			&r.isPerformanceEligible,
			&r.firstTokenMs,
			&r.durationMs,
			&r.tokensPerSecond,
			&r.speedMetricsVersion,
			&r.speedUnmeasurableReason,
			&r.reasoningTokens,
			&r.firstChunkTokens,
			&isOfficial,
			&r.toolCallName,
			&r.extraMetadataJSON,
			&r.maxChunkGapMs,
			&r.stallCount,
		); err != nil {
			return emptyOverview, err
		}
		r.isOfficial = isOfficial != 0
		acc.addRow(r)
	}

	if err := rows.Err(); err != nil {
		return emptyOverview, fmt.Errorf("遍历模型延迟日志失败: %w", err)
	}
	return acc.finalize(), nil
}

func newEmptyModelLatencyOverview() model.ModelLatencyOverview {
	return model.ModelLatencyOverview{
		ActiveModelCount:       0,
		TotalCompletedRequests: 0,
		OverallAvgTtft:         nil,
		OverallAvgTps:          nil,
		OverallAvgDuration:     0,
		MaxAvgTtft:             1,
		MaxAvgTps:              100.0,
		MaxAvgDuration:         1,
		Models:                 []model.ModelLatencyStat{},
	}
}

type modelLatencyRawRow struct {
	modelID                 string
	modelIdentityJSON       string
	isPerformanceEligible   bool
	firstTokenMs            int64
	durationMs              int64
	tokensPerSecond         float64
	speedMetricsVersion     int
	speedUnmeasurableReason string
	reasoningTokens         int
	firstChunkTokens        int
	isOfficial              bool
	toolCallName            string
	extraMetadataJSON       string
	maxChunkGapMs           int64
	stallCount              int
}

type modelLatencyBucket struct {
	identityModelID string
	displayName     *string
	totalRequests   int
	completedCount  int
	firstTokenList  []int64
	durationList    []int64
	tpsList         []float64
	exactTpsList    []float64
	estTpsList      []float64
	gapList         []int64
	totalStallCount int
}

type latencyIdentityCacheKey struct {
	rawJSON         string
	fallbackModelID string
}

type latencyIdentityCacheVal struct {
	primaryID   string
	displayName *string
}

type modelLatencyAccumulator struct {
	identities         *OfficialIdentityRegistry
	buckets            map[string]*modelLatencyBucket
	identityCache      map[latencyIdentityCacheKey]latencyIdentityCacheVal
	totalTtftMs        int64
	ttftCount          int
	totalTps           float64
	tpsCount           int
	allExactTpsList    []float64
	allEstTpsList      []float64
	totalCompletedAll  int
	totalDurationAllMs int64
}

func newModelLatencyAccumulator(identities *OfficialIdentityRegistry) *modelLatencyAccumulator {
	return &modelLatencyAccumulator{
		identities:    identities,
		buckets:       make(map[string]*modelLatencyBucket),
		identityCache: make(map[latencyIdentityCacheKey]latencyIdentityCacheVal),
	}
}

func (a *modelLatencyAccumulator) resolveIdentity(rawJSON, fallbackModelID string) (string, *string) {
	key := latencyIdentityCacheKey{rawJSON: rawJSON, fallbackModelID: fallbackModelID}
	if cached, ok := a.identityCache[key]; ok {
		return cached.primaryID, cached.displayName
	}
	primaryID, displayName := a.identities.resolveModelIdentityDoc(rawJSON, fallbackModelID)
	a.identityCache[key] = latencyIdentityCacheVal{primaryID: primaryID, displayName: displayName}
	return primaryID, displayName
}

func (a *modelLatencyAccumulator) addRow(r modelLatencyRawRow) {
	primaryID, displayName := a.resolveIdentity(r.modelIdentityJSON, r.modelID)
	if primaryID == "" {
		return
	}

	b, exists := a.buckets[primaryID]
	if !exists {
		b = &modelLatencyBucket{
			identityModelID: primaryID,
			displayName:     displayName,
		}
		a.buckets[primaryID] = b
	} else if b.displayName == nil && displayName != nil {
		b.displayName = displayName
	}

	b.totalRequests++
	if !r.isPerformanceEligible {
		return
	}
	if r.durationMs > 0 {
		b.completedCount++
		b.durationList = append(b.durationList, r.durationMs)
		a.totalCompletedAll++
		a.totalDurationAllMs += r.durationMs
	}
	// 首字样本：与主界面 statsQuery 保持一致 (first_token_ms > 0)
	if r.firstTokenMs > 0 {
		b.firstTokenList = append(b.firstTokenList, r.firstTokenMs)
		a.totalTtftMs += r.firstTokenMs
		a.ttftCount++
	}
	// TPS 样本：要求 Version 5 且无不可测原因，并拆分精确样本与估算样本
	if IsActivityGenerationTpsValid(r.speedMetricsVersion, r.speedUnmeasurableReason, r.tokensPerSecond) {
		b.tpsList = append(b.tpsList, r.tokensPerSecond)
		a.totalTps += r.tokensPerSecond
		a.tpsCount++
		if IsActivitySpeedEstimated(r.extraMetadataJSON, r.reasoningTokens, r.firstChunkTokens, r.isOfficial, r.toolCallName) {
			b.estTpsList = append(b.estTpsList, r.tokensPerSecond)
			a.allEstTpsList = append(a.allEstTpsList, r.tokensPerSecond)
		} else {
			b.exactTpsList = append(b.exactTpsList, r.tokensPerSecond)
			a.allExactTpsList = append(a.allExactTpsList, r.tokensPerSecond)
		}
	}
	if r.maxChunkGapMs > 0 {
		b.gapList = append(b.gapList, r.maxChunkGapMs)
	}
	b.totalStallCount += r.stallCount
}

func summarizeInt64Metrics(samples []int64) (avg, minVal, maxVal int64) {
	if len(samples) == 0 {
		return 0, 0, 0
	}
	var sum int64
	minVal, maxVal = samples[0], samples[0]
	for _, v := range samples {
		sum += v
		minVal = min(minVal, v)
		maxVal = max(maxVal, v)
	}
	return sum / int64(len(samples)), minVal, maxVal
}

func summarizeFloat64Metrics(samples []float64) (avgPtr, minPtr, maxPtr *float64) {
	if len(samples) == 0 {
		return nil, nil, nil
	}
	var sum float64
	minVal, maxVal := samples[0], samples[0]
	for _, v := range samples {
		sum += v
		minVal = min(minVal, v)
		maxVal = max(maxVal, v)
	}
	avgVal := sum / float64(len(samples))
	return &avgVal, &minVal, &maxVal
}

func buildModelLatencyStat(b *modelLatencyBucket) model.ModelLatencyStat {
	slices.Sort(b.firstTokenList)
	slices.Sort(b.durationList)
	slices.Sort(b.tpsList)
	slices.Sort(b.exactTpsList)
	slices.Sort(b.estTpsList)
	slices.Sort(b.gapList)
	avgTtft, minTtft, maxTtft := summarizeInt64Metrics(b.firstTokenList)
	avgDuration, minDuration, maxDuration := summarizeInt64Metrics(b.durationList)
	avgTpsPtr, minTpsPtr, maxTpsPtr := summarizeFloat64Metrics(b.tpsList)

	return model.ModelLatencyStat{
		ModelID:               b.identityModelID,
		DisplayName:           b.displayName,
		SampleCount:           len(b.firstTokenList),
		AverageFirstTokenMs:   avgTtft,
		MinFirstTokenMs:       minTtft,
		MaxFirstTokenMs:       maxTtft,
		P50FirstTokenMs:       percentileFromSortedInt(b.firstTokenList, 50),
		P95FirstTokenMs:       percentileFromSortedInt(b.firstTokenList, 95),
		AverageDurationMs:     avgDuration,
		MinDurationMs:         minDuration,
		MaxDurationMs:         maxDuration,
		P50DurationMs:         percentileFromSortedInt(b.durationList, 50),
		P95DurationMs:         percentileFromSortedInt(b.durationList, 95),
		AverageTps:            avgTpsPtr,
		MinTps:                minTpsPtr,
		MaxTps:                maxTpsPtr,
		P50Tps:                MedianSortedFloat64(b.tpsList),
		ThroughputSampleCount: len(b.tpsList),
		ExactP50Tps:           MedianSortedFloat64(b.exactTpsList),
		ExactSampleCount:      len(b.exactTpsList),
		EstimatedP50Tps:       MedianSortedFloat64(b.estTpsList),
		EstimatedSampleCount:  len(b.estTpsList),
		P95MaxChunkGapMs:      percentileFromSortedInt(b.gapList, 95),
		TotalStallCount:       b.totalStallCount,
		CompletedCount:        b.completedCount,
		TotalRequests:         b.totalRequests,
	}
}

func (a *modelLatencyAccumulator) finalize() model.ModelLatencyOverview {
	statsList := make([]model.ModelLatencyStat, 0, len(a.buckets))
	for _, b := range a.buckets {
		statsList = append(statsList, buildModelLatencyStat(b))
	}

	// 排序逻辑与前端 1:1 对齐：有数据优先 -> 请求数降序 -> 均值升序
	sort.Slice(statsList, func(i, j int) bool {
		x, y := statsList[i], statsList[j]
		xHasData := x.SampleCount > 0 || x.CompletedCount > 0
		yHasData := y.SampleCount > 0 || y.CompletedCount > 0
		if xHasData != yHasData {
			return xHasData
		}
		if x.TotalRequests != y.TotalRequests {
			return x.TotalRequests > y.TotalRequests
		}
		xMetric := x.AverageDurationMs
		if x.SampleCount > 0 {
			xMetric = x.AverageFirstTokenMs
		}
		yMetric := y.AverageDurationMs
		if y.SampleCount > 0 {
			yMetric = y.AverageFirstTokenMs
		}
		return xMetric < yMetric
	})

	validCount := 0
	var maxAvgTtft int64 = 1
	var maxAvgTps float64 = 100.0
	var maxAvgDuration int64 = 1
	for _, s := range statsList {
		if s.SampleCount == 0 && s.CompletedCount == 0 {
			continue
		}
		validCount++
		maxAvgTtft = max(maxAvgTtft, s.AverageFirstTokenMs)
		if primaryP50, _ := PrimarySplitP50Tps(s.ExactP50Tps, s.ExactSampleCount, s.EstimatedP50Tps, s.EstimatedSampleCount); primaryP50 != nil {
			maxAvgTps = max(maxAvgTps, *primaryP50)
		} else if s.AverageTps != nil {
			maxAvgTps = max(maxAvgTps, *s.AverageTps)
		}
		maxAvgDuration = max(maxAvgDuration, s.AverageDurationMs)
	}

	var overallAvgTtft *int64
	if a.ttftCount > 0 {
		avg := a.totalTtftMs / int64(a.ttftCount)
		overallAvgTtft = &avg
	}
	var overallAvgTps *float64
	if a.tpsCount > 0 {
		avg := a.totalTps / float64(a.tpsCount)
		overallAvgTps = &avg
	}
	var overallAvgDuration int64
	if a.totalCompletedAll > 0 {
		overallAvgDuration = a.totalDurationAllMs / int64(a.totalCompletedAll)
	}
	slices.Sort(a.allExactTpsList)
	slices.Sort(a.allEstTpsList)

	return model.ModelLatencyOverview{
		ActiveModelCount:           validCount,
		TotalCompletedRequests:     a.totalCompletedAll,
		OverallAvgTtft:             overallAvgTtft,
		OverallAvgTps:              overallAvgTps,
		OverallExactP50Tps:         MedianSortedFloat64(a.allExactTpsList),
		OverallExactTpsSamples:     len(a.allExactTpsList),
		OverallEstimatedP50Tps:     MedianSortedFloat64(a.allEstTpsList),
		OverallEstimatedTpsSamples: len(a.allEstTpsList),
		OverallAvgDuration:         overallAvgDuration,
		MaxAvgTtft:                 maxAvgTtft,
		MaxAvgTps:                  maxAvgTps,
		MaxAvgDuration:             maxAvgDuration,
		Models:                     statsList,
	}
}

type modelIdentityDoc struct {
	ReasoningProfile         *model.ActivityReasoningProfile `json:"reasoning_profile"`
	ReasoningProfileCamel    *model.ActivityReasoningProfile `json:"reasoningProfile"`
	PrimaryModelID           string                          `json:"primaryModelId"`
	PrimaryModelIDSnake      string                          `json:"primary_model_id"`
	CanonicalModelID         string                          `json:"canonicalModelId"`
	CanonicalModelIDSnake    string                          `json:"canonical_model_id"`
	UpstreamModelID          string                          `json:"upstreamModelId"`
	UpstreamModelIDSnake     string                          `json:"upstream_model_id"`
	RequestedModelID         string                          `json:"requestedModelId"`
	RequestedModelIDSnake    string                          `json:"requested_model_id"`
	CatalogModelID           string                          `json:"catalogModelId"`
	CatalogModelIDSnake      string                          `json:"catalog_model_id"`
	ProviderModelID          string                          `json:"providerModelId"`
	ProviderModelIDSnake     string                          `json:"provider_model_id"`
	RuntimeModelID           string                          `json:"runtimeModelId"`
	RuntimeModelIDSnake      string                          `json:"runtime_model_id"`
	ResponseModelID          string                          `json:"responseModelId"`
	ResponseModelIDSnake     string                          `json:"response_model_id"`
	DisplayName              string                          `json:"displayName"`
	DisplayNameSnake         string                          `json:"display_name"`
	DetailedDisplayName      string                          `json:"detailedDisplayName"`
	DetailedDisplayNameSnake string                          `json:"detailed_display_name"`
	RequestedServiceTier     string                          `json:"requested_service_tier"`
	RequestedServiceTierCam  string                          `json:"requestedServiceTier"`
	ResponseServiceTier      string                          `json:"response_service_tier"`
	ResponseServiceTierCam   string                          `json:"responseServiceTier"`
}

func (reg *OfficialIdentityRegistry) resolveModelIdentityDoc(rawJSON, fallbackModelID string) (primaryID string, displayName *string) {
	var placeholders []string

	if s := strings.TrimSpace(rawJSON); s != "" {
		var doc modelIdentityDoc
		if err := json.Unmarshal([]byte(s), &doc); err == nil {
			id := reg.FirstNonInternalModelCandidate(
				doc.PrimaryModelID, doc.PrimaryModelIDSnake,
				doc.CanonicalModelID, doc.CanonicalModelIDSnake,
				doc.UpstreamModelID, doc.UpstreamModelIDSnake,
				doc.CatalogModelID, doc.CatalogModelIDSnake,
				doc.ProviderModelID, doc.ProviderModelIDSnake,
				doc.RequestedModelID, doc.RequestedModelIDSnake,
				doc.RuntimeModelID, doc.RuntimeModelIDSnake,
			)
			placeholders = append(placeholders,
				doc.PrimaryModelID, doc.PrimaryModelIDSnake,
				doc.CanonicalModelID, doc.CanonicalModelIDSnake,
				doc.UpstreamModelID, doc.UpstreamModelIDSnake,
				doc.RequestedModelID, doc.RequestedModelIDSnake,
				doc.RuntimeModelID, doc.RuntimeModelIDSnake,
			)
			if id == "" {
				for _, ph := range placeholders {
					if canon, ok := reg.LookupPlaceholder(ph); ok {
						id = canon
						break
					}
				}
			}
			if id == "" {
				id = model.FirstNonEmptyTrimmed(
					doc.PrimaryModelID, doc.PrimaryModelIDSnake,
					doc.RuntimeModelID, doc.RuntimeModelIDSnake,
				)
			}
			if id != "" {
				name := reg.FirstNonInternalModelCandidate(doc.DisplayName, doc.DisplayNameSnake)
				if name == "" {
					name = model.StripDisplayLevelSuffix(reg.FirstNonInternalModelCandidate(doc.DetailedDisplayName, doc.DetailedDisplayNameSnake))
				} else if doc.ReasoningProfile != nil || doc.ReasoningProfileCamel != nil {
					name = model.StripDisplayLevelSuffix(name)
				}
				id, name = applyLatencyServiceTierGroup(id, name, doc)
				var ptr *string
				if name != "" {
					ptr = &name
				}
				return id, ptr
			}
		}
	}

	if fallback := strings.TrimSpace(fallbackModelID); fallback != "" {
		if canon, ok := reg.LookupPlaceholder(fallback); ok {
			disp := reg.ResolveCanonicalDisplayName(canon)
			if disp != "" {
				return canon, &disp
			}
			return canon, nil
		}
		return fallback, nil
	}
	return "", nil
}

func applyLatencyServiceTierGroup(id, name string, doc modelIdentityDoc) (string, string) {
	tierIdentity := model.ActivityModelIdentity{
		RequestedServiceTier: model.FirstNonEmptyTrimmed(doc.RequestedServiceTier, doc.RequestedServiceTierCam),
		ResponseServiceTier:  model.FirstNonEmptyTrimmed(doc.ResponseServiceTier, doc.ResponseServiceTierCam),
	}
	suffix := tierIdentity.BYOKPriceSuffix()
	if suffix == "" {
		return id, name
	}
	if name != "" && !strings.Contains(strings.ToLower(name), "fast") {
		name += " Fast"
		if suffix == model.BYOKUnconfirmedFastSuffix {
			name += " (Unconfirmed)"
		}
	}
	return id + suffix, name
}

// FirstNonInternalModelCandidate 返回首个适合展示的模型名，跳过内部标识。
func (reg *OfficialIdentityRegistry) FirstNonInternalModelCandidate(values ...string) string {
	for _, value := range values {
		cleaned := stripModelWrapperPrefix(value)
		if cleaned != "" && !reg.isInternalModelIdentifier(cleaned) {
			return cleaned
		}
	}
	return ""
}

func percentileFromSortedInt(sorted []int64, percentile float64) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := min(max(int(math.Ceil(percentile/100.0*float64(len(sorted))))-1, 0), len(sorted)-1)
	return sorted[idx]
}
