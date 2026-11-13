package store

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// GetModelLatencyOverview 结构化查询当前筛选范围内的全量模型耗时与生成速率统计。
//
// 不受分页限制，保留状态过滤；时间边界与 QueryLogsMulti 共用解析规则，耗时与速率仅取成功样本。
func (s *ActivityStore) GetModelLatencyOverview(filter model.ActivityLogFilter) (model.ModelLatencyOverview, error) {
	emptyOverview := model.ModelLatencyOverview{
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
	if s.db == nil {
		return emptyOverview, fmt.Errorf("数据库未初始化")
	}

	bounds, err := resolveActivityTimeBounds(&filter, time.Now())
	if err != nil {
		return emptyOverview, err
	}
	whereSQL, args := buildActivityWhere(filter.Search, filter.ModelID, filter.StatusCode, &filter, bounds)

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
		coalesce(max_chunk_gap_ms, 0),
		coalesce(stall_count, 0)
	FROM activity_logs%s`, activitySuccessSQL, whereSQL)

	rows, err := s.db.Query(querySQL, args...)
	if err != nil {
		return emptyOverview, fmt.Errorf("查询模型延迟日志失败: %w", err)
	}
	defer rows.Close()

	type rawRow struct {
		modelID                 string
		modelIdentityJSON       string
		isSuccess               bool
		firstTokenMs            int64
		durationMs              int64
		tokensPerSecond         float64
		speedMetricsVersion     int
		speedUnmeasurableReason string
		maxChunkGapMs           int64
		stallCount              int
	}

	type modelBucket struct {
		identityModelID string
		displayName     *string
		totalRequests   int
		completedCount  int
		firstTokenList  []int64
		durationList    []int64
		tpsList         []float64
		gapList         []int64
		totalStallCount int
	}

	buckets := make(map[string]*modelBucket)
	var totalTtftMs int64
	var ttftCount int
	var totalTps float64
	var tpsCount int
	var totalCompletedAll int
	var totalDurationAllMs int64

	type identityCacheKey struct {
		rawJSON         string
		fallbackModelID string
	}
	type identityCacheVal struct {
		primaryID   string
		displayName *string
	}
	identityCache := make(map[identityCacheKey]identityCacheVal)

	for rows.Next() {
		var r rawRow
		if err := rows.Scan(
			&r.modelID,
			&r.modelIdentityJSON,
			&r.isSuccess,
			&r.firstTokenMs,
			&r.durationMs,
			&r.tokensPerSecond,
			&r.speedMetricsVersion,
			&r.speedUnmeasurableReason,
			&r.maxChunkGapMs,
			&r.stallCount,
		); err != nil {
			return emptyOverview, err
		}

		key := identityCacheKey{rawJSON: r.modelIdentityJSON, fallbackModelID: r.modelID}
		cached, ok := identityCache[key]
		if !ok {
			pID, dName := resolveModelIdentityDoc(r.modelIdentityJSON, r.modelID)
			cached = identityCacheVal{primaryID: pID, displayName: dName}
			identityCache[key] = cached
		}
		primaryID, displayName := cached.primaryID, cached.displayName
		if primaryID == "" {
			continue
		}

		b, exists := buckets[primaryID]
		if !exists {
			b = &modelBucket{
				identityModelID: primaryID,
				displayName:     displayName,
			}
			buckets[primaryID] = b
		} else if b.displayName == nil && displayName != nil {
			b.displayName = displayName
		}

		b.totalRequests++

		if r.isSuccess {
			if r.durationMs > 0 {
				b.completedCount++
				b.durationList = append(b.durationList, r.durationMs)
				totalCompletedAll++
				totalDurationAllMs += r.durationMs
			}

			// 首字样本：与主界面 statsQuery 保持一致 (first_token_ms > 0)
			if r.firstTokenMs > 0 {
				b.firstTokenList = append(b.firstTokenList, r.firstTokenMs)
				totalTtftMs += r.firstTokenMs
				ttftCount++
			}

			// TPS 样本：要求 Version 5 且无不可测原因
			if r.tokensPerSecond > 0 && r.speedMetricsVersion == 5 && r.speedUnmeasurableReason == "" {
				b.tpsList = append(b.tpsList, r.tokensPerSecond)
				totalTps += r.tokensPerSecond
				tpsCount++
			}

			if r.maxChunkGapMs > 0 {
				b.gapList = append(b.gapList, r.maxChunkGapMs)
			}
			b.totalStallCount += r.stallCount
		}
	}

	if err := rows.Err(); err != nil {
		return emptyOverview, fmt.Errorf("遍历模型延迟日志失败: %w", err)
	}

	statsList := make([]model.ModelLatencyStat, 0, len(buckets))
	for _, b := range buckets {
		var avgTtft int64
		var minTtft int64
		var maxTtft int64
		if len(b.firstTokenList) > 0 {
			var sum int64
			minTtft = b.firstTokenList[0]
			maxTtft = b.firstTokenList[0]
			for _, v := range b.firstTokenList {
				sum += v
				if v < minTtft {
					minTtft = v
				}
				if v > maxTtft {
					maxTtft = v
				}
			}
			avgTtft = sum / int64(len(b.firstTokenList))
		}

		var avgDuration int64
		var minDuration int64
		var maxDuration int64
		if len(b.durationList) > 0 {
			var sum int64
			minDuration = b.durationList[0]
			maxDuration = b.durationList[0]
			for _, v := range b.durationList {
				sum += v
				if v < minDuration {
					minDuration = v
				}
				if v > maxDuration {
					maxDuration = v
				}
			}
			avgDuration = sum / int64(len(b.durationList))
		}

		var avgTpsPtr *float64
		var minTpsPtr *float64
		var maxTpsPtr *float64
		if len(b.tpsList) > 0 {
			var sum float64
			minVal := b.tpsList[0]
			maxVal := b.tpsList[0]
			for _, v := range b.tpsList {
				sum += v
				if v < minVal {
					minVal = v
				}
				if v > maxVal {
					maxVal = v
				}
			}
			avgVal := sum / float64(len(b.tpsList))
			avgTpsPtr = &avgVal
			minTpsPtr = &minVal
			maxTpsPtr = &maxVal
		}

		stat := model.ModelLatencyStat{
			ModelID:               b.identityModelID,
			DisplayName:           b.displayName,
			SampleCount:           len(b.firstTokenList),
			AverageFirstTokenMs:   avgTtft,
			MinFirstTokenMs:       minTtft,
			MaxFirstTokenMs:       maxTtft,
			P50FirstTokenMs:       calculateIntPercentile(b.firstTokenList, 50),
			P95FirstTokenMs:       calculateIntPercentile(b.firstTokenList, 95),
			AverageDurationMs:     avgDuration,
			MinDurationMs:         minDuration,
			MaxDurationMs:         maxDuration,
			P50DurationMs:         calculateIntPercentile(b.durationList, 50),
			P95DurationMs:         calculateIntPercentile(b.durationList, 95),
			AverageTps:            avgTpsPtr,
			MinTps:                minTpsPtr,
			MaxTps:                maxTpsPtr,
			P50Tps:                calculateFloatPercentile(b.tpsList, 50),
			ThroughputSampleCount: len(b.tpsList),
			P95MaxChunkGapMs:      calculateIntPercentile(b.gapList, 95),
			TotalStallCount:       b.totalStallCount,
			CompletedCount:        b.completedCount,
			TotalRequests:         b.totalRequests,
		}
		statsList = append(statsList, stat)
	}

	// 排序逻辑与前端 1:1 对齐：有数据优先 -> 请求数降序 -> 均值升序
	sort.Slice(statsList, func(i, j int) bool {
		a := statsList[i]
		b := statsList[j]
		aHasData := a.SampleCount > 0 || a.CompletedCount > 0
		bHasData := b.SampleCount > 0 || b.CompletedCount > 0
		if aHasData != bHasData {
			return aHasData
		}
		if a.TotalRequests != b.TotalRequests {
			return a.TotalRequests > b.TotalRequests
		}
		aMetric := a.AverageDurationMs
		if a.SampleCount > 0 {
			aMetric = a.AverageFirstTokenMs
		}
		bMetric := b.AverageDurationMs
		if b.SampleCount > 0 {
			bMetric = b.AverageFirstTokenMs
		}
		return aMetric < bMetric
	})

	// 计算全局 OverallSummary
	validStats := make([]model.ModelLatencyStat, 0, len(statsList))
	for _, s := range statsList {
		if s.SampleCount > 0 || s.CompletedCount > 0 {
			validStats = append(validStats, s)
		}
	}

	var overallAvgTtft *int64
	if ttftCount > 0 {
		avg := totalTtftMs / int64(ttftCount)
		overallAvgTtft = &avg
	}

	var overallAvgTps *float64
	if tpsCount > 0 {
		avg := totalTps / float64(tpsCount)
		overallAvgTps = &avg
	}

	var overallAvgDuration int64
	if totalCompletedAll > 0 {
		overallAvgDuration = totalDurationAllMs / int64(totalCompletedAll)
	}

	var maxAvgTtft int64 = 1
	var maxAvgTps float64 = 100.0
	var maxAvgDuration int64 = 1
	for _, s := range validStats {
		if s.AverageFirstTokenMs > maxAvgTtft {
			maxAvgTtft = s.AverageFirstTokenMs
		}
		if s.AverageTps != nil && *s.AverageTps > maxAvgTps {
			maxAvgTps = *s.AverageTps
		}
		if s.AverageDurationMs > maxAvgDuration {
			maxAvgDuration = s.AverageDurationMs
		}
	}

	return model.ModelLatencyOverview{
		ActiveModelCount:       len(validStats),
		TotalCompletedRequests: totalCompletedAll,
		OverallAvgTtft:         overallAvgTtft,
		OverallAvgTps:          overallAvgTps,
		OverallAvgDuration:     overallAvgDuration,
		MaxAvgTtft:             maxAvgTtft,
		MaxAvgTps:              maxAvgTps,
		MaxAvgDuration:         maxAvgDuration,
		Models:                 statsList,
	}, nil
}

type modelIdentityDoc struct {
	PrimaryModelID           string `json:"primaryModelId"`
	PrimaryModelIDSnake      string `json:"primary_model_id"`
	CanonicalModelID         string `json:"canonicalModelId"`
	CanonicalModelIDSnake    string `json:"canonical_model_id"`
	UpstreamModelID          string `json:"upstreamModelId"`
	UpstreamModelIDSnake     string `json:"upstream_model_id"`
	RequestedModelID         string `json:"requestedModelId"`
	RequestedModelIDSnake    string `json:"requested_model_id"`
	CatalogModelID           string `json:"catalogModelId"`
	CatalogModelIDSnake      string `json:"catalog_model_id"`
	ProviderModelID          string `json:"providerModelId"`
	ProviderModelIDSnake     string `json:"provider_model_id"`
	RuntimeModelID           string `json:"runtimeModelId"`
	RuntimeModelIDSnake      string `json:"runtime_model_id"`
	ResponseModelID          string `json:"responseModelId"`
	ResponseModelIDSnake     string `json:"response_model_id"`
	DisplayName              string `json:"displayName"`
	DisplayNameSnake         string `json:"display_name"`
	DetailedDisplayName      string `json:"detailedDisplayName"`
	DetailedDisplayNameSnake string `json:"detailed_display_name"`
}

func resolveModelIdentityDoc(rawJSON, fallbackModelID string) (primaryID string, displayName *string) {
	reg := DefaultOfficialIdentityRegistry()
	var placeholders []string

	if s := strings.TrimSpace(rawJSON); s != "" {
		var doc modelIdentityDoc
		if err := json.Unmarshal([]byte(s), &doc); err == nil {
			id := firstNonInternalModelCandidate(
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
				id = firstNonEmptyTrimmed(
					doc.PrimaryModelID, doc.PrimaryModelIDSnake,
					doc.RuntimeModelID, doc.RuntimeModelIDSnake,
				)
			}
			if id != "" {
				name := firstNonInternalModelCandidate(
					doc.DetailedDisplayName, doc.DetailedDisplayNameSnake,
					doc.DisplayName, doc.DisplayNameSnake,
				)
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

func firstNonInternalModelCandidate(values ...string) string {
	for _, value := range values {
		cleaned := stripModelWrapperPrefix(value)
		if cleaned != "" && !isInternalModelIdentifier(cleaned) {
			return cleaned
		}
	}
	return ""
}

func calculateIntPercentile(values []int64, percentile float64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]int64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := int(math.Ceil(percentile/100.0*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func calculateFloatPercentile(values []float64, percentile float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)
	idx := int(math.Ceil(percentile/100.0*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	res := sorted[idx]
	return &res
}

// GetUsageMetrics 聚合用量指标
func (s *ActivityStore) GetUsageMetrics() (map[string]any, error) {
	totalReqs, totalTokens, err := s.GetSummary()
	if err != nil {
		return nil, err
	}

	// 统计模型分布
	rows, err := s.db.Query(`
		SELECT coalesce(model_id, 'unknown'), count(*), coalesce(sum(total_tokens), 0)
		FROM activity_logs
		GROUP BY model_id
		ORDER BY count(*) DESC
		LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var modelStats []map[string]any
	for rows.Next() {
		var modelID string
		var count int64
		var tokens int64
		if err := rows.Scan(&modelID, &count, &tokens); err != nil {
			return nil, err
		}
		modelStats = append(modelStats, map[string]any{
			"model_id":     modelID,
			"requests":     count,
			"total_tokens": tokens,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 统计按客户端分布
	cRows, err := s.db.Query(`
		SELECT coalesce(client_source, 'unknown'), count(*), coalesce(sum(total_tokens), 0)
		FROM activity_logs
		GROUP BY client_source
		ORDER BY count(*) DESC`)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()
	var clientStats []map[string]any
	for cRows.Next() {
		var client string
		var count int64
		var tokens int64
		if err := cRows.Scan(&client, &count, &tokens); err != nil {
			return nil, err
		}
		clientStats = append(clientStats, map[string]any{
			"client":       client,
			"requests":     count,
			"total_tokens": tokens,
		})
	}
	if err := cRows.Err(); err != nil {
		return nil, err
	}

	return map[string]any{
		"total_requests": totalReqs,
		"total_tokens":   totalTokens,
		"by_models":      modelStats,
		"by_clients":     clientStats,
	}, nil
}
