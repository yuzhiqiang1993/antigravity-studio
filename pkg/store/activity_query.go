package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// HTTP 状态码保留上游原值，流读取等终态错误通过错误字段判定。
const (
	activityHasErrorSQL = "(coalesce(error_source, '') <> '' OR coalesce(error_message, '') <> '')"
	activitySuccessSQL  = "(status_code >= 200 AND status_code < 400 AND NOT " + activityHasErrorSQL + ")"
	activityFailedSQL   = "(status_code >= 400 OR " + activityHasErrorSQL + ")"
	activityPendingSQL  = "((status_code = 0 OR status_code IS NULL) AND NOT " + activityHasErrorSQL + ")"
	// 即使 JSON 损坏也保留原有的逐行回退路径，只有确定没有 generations 才省去二次筛选。
	activityHasGenerationsSQL = `(model_identity_json IS NOT NULL AND instr(model_identity_json, '"generations"') > 0)`
	// Studio 主动发起的辅助请求不参与对话性能样本。只在标题任务上解析有效 JSON，
	// 避免旧记录的损坏元数据中断整次统计。
	activityStudioAuxiliarySQL = `(CASE lower(compression_state)
		WHEN 'prompt_optimize' THEN 1
		WHEN 'prompt_prediction' THEN 1
		WHEN 'title_generation' THEN CASE
			WHEN lower(path) = '/studio/session-title' THEN 1
			WHEN json_valid(extra_metadata_json) THEN lower(coalesce(json_extract(extra_metadata_json, '$.purpose_subtype'), '')) = 'studio_session_title'
			ELSE 0 END
		ELSE 0 END)`
	activityPerformanceEligibleSQL        = activitySuccessSQL + " AND NOT " + activityStudioAuxiliarySQL
	activityAuxiliaryCompressionStatesSQL = "'title_generation', 'chapter_title', 'agent_monitoring', 'web_search', 'terminal_classifier', 'compression_task', 'prompt_optimize', 'prompt_prediction'"
)

var (
	activityGenerationRateSQL = "tokens_per_second > 0 AND speed_metrics_version = " + strconv.Itoa(model.SpeedMetricsVersionGeneration)
	activityTpsEligibleSQL    = activityGenerationRateSQL + " AND speed_unmeasurable_reason IS NULL AND " + activityPerformanceEligibleSQL
)

func scanFullActivityLog(scanner *sql.Rows) (model.ActivityLog, error) {
	var l model.ActivityLog
	var isOfficial, isRelayed, hasPayload, isSubagent int

	err := scanner.Scan(
		&l.ID, &l.Timestamp, &l.Method, &l.Path, &l.StatusCode, &l.DurationMs,
		&l.FirstTokenMs, &l.FirstTextMs, &l.LastTokenMs, &l.GenerationDurationMs, &l.TokensPerSecond, &l.TimePerOutputTokenMs,
		&l.PerformanceOutputTokens, &l.FirstChunkPerformanceTokens, &l.SpeedMetricsVersion, &l.SpeedUnmeasurableReason,
		&l.MaxChunkGapMs, &l.StallCount, &l.StallDurationMs,
		&l.InputTokens, &l.OutputTokens, &l.CacheReadTokens, &l.CacheWriteTokens, &l.ReasoningTokens, &l.UnattributedTokens, &l.TotalTokens,
		&l.ModelID, &l.ProviderName, &l.ClientSource, &isOfficial, &l.RetryCount,
		&l.SessionID, &l.HostAccountEmail, &l.RoutedAccountID, &l.RoutedAccountEmail, &isRelayed,
		&l.ErrorMessage, &l.ErrorSource, &hasPayload, &l.CompressionState, &l.CheckpointIndex,
		&l.ToolCallName, &l.ModelIdentityJSON, &l.ExtraMetadataJSON, &l.RoutingStrategy, &isSubagent,
	)
	if err != nil {
		return l, err
	}
	l.IsOfficialPassthrough = isOfficial != 0
	l.IsRelayed = isRelayed != 0
	l.HasPayload = hasPayload != 0
	l.IsSubagent = isSubagent != 0
	return l, nil
}

// ListRecent 获取最近的完整活动日志。
func (s *ActivityStore) ListRecent(limit int) ([]model.ActivityLog, error) {
	return s.listRecent(limit, false)
}

// ListRecentCompleted 获取最近已结束的调用，避免在途记录占满概览历史列表。
func (s *ActivityStore) ListRecentCompleted(limit int) ([]model.ActivityLog, error) {
	return s.listRecent(limit, true)
}

func (s *ActivityStore) listRecent(limit int, completedOnly bool) ([]model.ActivityLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	where := ""
	if completedOnly {
		where = "WHERE status_code != 0"
	}
	query := fmt.Sprintf(`
		SELECT %s
		FROM activity_logs
		%s
		ORDER BY timestamp DESC
		LIMIT ?`, fullActivityLogColumns, where)

	rows, err := s.db.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []model.ActivityLog
	for rows.Next() {
		l, err := scanFullActivityLog(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

const recentSessionActivitySQL = `
	FROM activity_logs
	WHERE session_id = ?
	  AND (
	      is_subagent = 0
	      OR NOT (json_valid(extra_metadata_json) AND coalesce(json_extract(extra_metadata_json, '$.parent_session_id'), '') <> '')
	  )
	  AND ` + hudNonAuxCompressionWhereSQL + `
	ORDER BY timestamp DESC, rowid DESC`

// LatestSessionClientSource 按会话活动顺序读取最新一条来源，空来源不回退到更早的宿主。
func (s *ActivityStore) LatestSessionClientSource(ctx context.Context, sessionID string) (string, error) {
	var source sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT client_source "+recentSessionActivitySQL+" LIMIT 1", sessionID).Scan(&source)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return source.String, err
}

// LatestMainSessionModel 读取主会话最近一条非子代理、非辅助请求的模型 ID，
// 供服务重启或内存缓存淘汰后恢复 inherit 子代理策略的父会话模型。
func (s *ActivityStore) LatestMainSessionModel(ctx context.Context, sessionID string) (string, error) {
	if s == nil || s.db == nil || strings.TrimSpace(sessionID) == "" {
		return "", nil
	}
	var modelID, identityJSON sql.NullString
	query := `SELECT coalesce(model_id, ''), coalesce(model_identity_json, '')
	FROM activity_logs
	WHERE session_id = ?
	  AND (
	      is_subagent = 0
	      OR NOT (json_valid(extra_metadata_json) AND coalesce(json_extract(extra_metadata_json, '$.parent_session_id'), '') <> '')
	  )
	  AND ` + hudNonAuxCompressionWhereSQL + `
	  AND (trim(coalesce(model_id, '')) <> '' OR trim(coalesce(model_identity_json, '')) <> '')
	ORDER BY timestamp DESC, rowid DESC
	LIMIT 1`
	err := s.db.QueryRowContext(ctx, query, strings.TrimSpace(sessionID)).Scan(&modelID, &identityJSON)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return extractMainSessionModelID(modelID.String, identityJSON.String), nil
}

func extractMainSessionModelID(modelID, identityJSON string) string {
	var meta struct {
		CatalogModelID   string `json:"catalog_model_id"`
		RequestedModelID string `json:"requested_model_id"`
		UpstreamModelID  string `json:"upstream_model_id"`
	}
	if trimmed := strings.TrimSpace(identityJSON); trimmed != "" {
		_ = json.Unmarshal([]byte(trimmed), &meta)
	}
	isPlaceholder := func(id string) bool {
		return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(id)), "MODEL_PLACEHOLDER_")
	}
	for _, cand := range []string{meta.CatalogModelID, meta.RequestedModelID, modelID, meta.UpstreamModelID} {
		if v := strings.TrimSpace(cand); v != "" && !isPlaceholder(v) {
			return v
		}
	}
	for _, cand := range []string{meta.RequestedModelID, modelID} {
		if v := strings.TrimSpace(cand); v != "" {
			return v
		}
	}
	return ""
}

// ListRecentSessionActivity 获取会话最近 30 条活动，排除辅助任务和带父会话关联的子代理请求。
func (s *ActivityStore) ListRecentSessionActivity(ctx context.Context, sessionID string) ([]model.ActivityLog, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+fullActivityLogColumns+recentSessionActivitySQL+" LIMIT 30", sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []model.ActivityLog
	for rows.Next() {
		log, err := scanFullActivityLog(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}
	return logs, rows.Err()
}

// QueryLogs 条件分页查询日志（完整 45 列）
func (s *ActivityStore) QueryLogs(page, pageSize int, search, modelID string, statusCode int) (model.ActivityLogPage, error) {
	return s.QueryLogsMulti(page, pageSize, search, modelID, statusCode, nil)
}

func (s *ActivityStore) queryLogStatistics(selection activitySelection) (model.ActivityStatistics, int, error) {
	ver := s.Version()
	cacheKey := activityStatsCacheKey{version: ver, selection: selection}
	if cachedStats, cachedFiltered, ok := s.queryCache.getStats(cacheKey); ok {
		return cachedStats, cachedFiltered, nil
	}

	// 1. 统计筛选范围内（不受状态过滤截断，确保全部/异常总数基线稳定）的 6 大 KPI：
	//    - 首字/耗时/速率只取成功请求（2xx–3xx 且无终态错误）；
	//    - 生成速率要求 Version 5 且无不可测原因，另给 E2E 回退；
	//    - 缓存命中率分母 = 输入 + 缓存读取 + 缓存写入。
	//    *Samples 为 0 时前端展示“--”，不能用 0 冒充真实测量值。
	const success = activityPerformanceEligibleSQL
	tpsEligible := activityTpsEligibleSQL
	const totalGeneratedSQL = "((case when coalesce(output_tokens, 0) > 0 then output_tokens else 0 end) + (case when coalesce(reasoning_tokens, 0) > 0 then reasoning_tokens else 0 end))"
	const usageNotIncompleteSQL = "(CASE WHEN json_valid(extra_metadata_json) THEN coalesce(json_extract(extra_metadata_json, '$.usage_complete'), 1) <> 0 ELSE 1 END)"
	const durationEligible = "duration_ms > 0 AND " + success
	const e2eEligible = "(output_tokens > 0 OR reasoning_tokens > 0) AND " + durationEligible + " AND " + usageNotIncompleteSQL
	const ttftEligible = "first_token_ms > 0 AND " + success
	const cacheEligible = "input_tokens >= 0 and cache_read_tokens >= 0 and coalesce(cache_write_tokens, 0) >= 0"
	const baseCacheEligible = cacheEligible + " and not " + activityHasGenerationsSQL

	// 同一次聚合返回状态过滤后的总数，避免分页再执行一次相同筛选。
	count := "count(*)"
	if selection.band != "" {
		count = "count(CASE WHEN " + selection.band + " THEN 1 END)"
	}
	statsQuery := fmt.Sprintf(`SELECT count(*), %s,
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then first_token_ms end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then tokens_per_second end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then %s * 1000.0 / duration_ms end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(avg(case when %s then duration_ms end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      coalesce(sum(case when %s then cache_read_tokens end), 0),
	                      coalesce(sum(case when %s then coalesce(input_tokens, 0) + cache_read_tokens + coalesce(cache_write_tokens, 0) end), 0),
	                      coalesce(count(case when %s then 1 end), 0),
	                      count(case when %s then 1 end)
	               FROM activity_logs%s`,
		count, activityFailedSQL, ttftEligible, ttftEligible, tpsEligible, tpsEligible, e2eEligible, totalGeneratedSQL, e2eEligible,
		durationEligible, durationEligible, baseCacheEligible, baseCacheEligible, baseCacheEligible, activityHasGenerationsSQL, selection.base)
	var stats model.ActivityStatistics
	var totalCacheRead, totalCacheInput int64
	var generationRows, filtered int
	err := selection.row(s.db, statsQuery).Scan(
		&stats.TotalCount, &filtered, &stats.FailedCount,
		&stats.AverageFirstTokenMs, &stats.FirstTokenSamples,
		&stats.AverageTps, &stats.TpsSamples,
		&stats.AverageE2eTps, &stats.E2eTpsSamples,
		&stats.AverageDuration, &stats.DurationSamples,
		&totalCacheRead, &totalCacheInput, &stats.CacheSamples, &generationRows,
	)
	if err != nil {
		return stats, 0, err
	}
	if generationRows > 0 {
		read, input, samples := s.queryGenerationCacheStats(selection)
		totalCacheRead += read
		totalCacheInput += input
		stats.CacheSamples += samples
	}
	if totalCacheInput > 0 {
		stats.CacheHitRate = float64(totalCacheRead) * 100.0 / float64(totalCacheInput)
	}
	if stats.TpsSamples > 0 || stats.E2eTpsSamples > 0 {
		s.populateActivitySpeedPercentiles(&stats, selection)
	}
	if s.Version() == ver {
		s.queryCache.putStats(cacheKey, stats, filtered)
	}
	return stats, filtered, nil
}

// queryGenerationCacheStats 对多轮工具纠偏记录按轮汇总已回报缓存，避免缺报轮次稀释命中率。
func (s *ActivityStore) queryGenerationCacheStats(selection activitySelection) (read, input int64, samples int) {
	whereClause := selection.base + " AND " + activityHasGenerationsSQL
	rows, err := selection.query(s.db, `SELECT input_tokens, cache_read_tokens, cache_write_tokens, model_identity_json FROM activity_logs`+whereClause)
	if err != nil {
		return 0, 0, 0
	}
	defer rows.Close()
	for rows.Next() {
		var inTok, readTok, writeTok sql.NullInt64
		var identityJSON string
		if rows.Scan(&inTok, &readTok, &writeTok, &identityJSON) != nil {
			continue
		}
		var identity model.ActivityModelIdentity
		if json.Unmarshal([]byte(identityJSON), &identity) == nil {
			if r, in, _, hasReported, ok := identity.GenerationCacheCoverage(); ok {
				if hasReported {
					read += r
					input += in
					samples++
				}
				continue
			}
		}
		if inTok.Valid && readTok.Valid && inTok.Int64 >= 0 && readTok.Int64 >= 0 && (!writeTok.Valid || writeTok.Int64 >= 0) {
			read += readTok.Int64
			input += inTok.Int64 + readTok.Int64 + writeTok.Int64
			samples++
		}
	}
	return read, input, samples
}

func (s *ActivityStore) populateActivitySpeedPercentiles(stats *model.ActivityStatistics, selection activitySelection) {
	const maxPercentileSampleRows = 12000
	condSQL := activityPerformanceEligibleSQL + ` AND (
		(` + activityGenerationRateSQL + `) OR
		(duration_ms > 0 AND (output_tokens > 0 OR reasoning_tokens > 0)))`
	whereClause := selection.base + " AND " + condSQL
	rows, err := selection.query(s.db, `SELECT
		coalesce(tokens_per_second, 0),
		coalesce(speed_metrics_version, 0),
		coalesce(speed_unmeasurable_reason, ''),
		coalesce(output_tokens, 0),
		coalesce(reasoning_tokens, 0),
		coalesce(first_chunk_performance_tokens, 0),
		coalesce(duration_ms, 0),
		is_official_passthrough,
		coalesce(tool_call_name, ''),
		coalesce(extra_metadata_json, '')
	FROM activity_logs`+whereClause+` ORDER BY timestamp DESC LIMIT `+strconv.Itoa(maxPercentileSampleRows))
	if err != nil {
		return
	}
	defer rows.Close()

	exactList := make([]float64, 0, stats.TpsSamples/2)
	estList := make([]float64, 0, stats.TpsSamples/2)
	e2eList := make([]float64, 0, stats.E2eTpsSamples)
	var (
		tps                              float64
		ver, outTok, reasTok, firstChunk int
		isOff                            int
		durMs                            int64
		reason, toolName, extraJSON      string
	)
	for rows.Next() {
		if rows.Scan(&tps, &ver, &reason, &outTok, &reasTok, &firstChunk, &durMs, &isOff, &toolName, &extraJSON) != nil {
			continue
		}
		precision, usageComplete := ParseActivitySpeedMeta(extraJSON)
		if IsActivityGenerationTpsValid(ver, reason, tps) {
			if IsActivitySpeedEstimatedFromFields(precision, usageComplete, reasTok, firstChunk, isOff != 0, toolName) {
				estList = append(estList, tps)
			} else {
				exactList = append(exactList, tps)
			}
		}
		if e2e, ok := activityEndToEndTps(outTok, reasTok, durMs, usageComplete); ok {
			e2eList = append(e2eList, e2e)
		}
	}
	stats.ExactTpsSamples = len(exactList)
	if p50, ok := medianFloat64InPlace(exactList); ok {
		stats.ExactP50Tps = p50
	}
	stats.EstimatedTpsSamples = len(estList)
	if p50, ok := medianFloat64InPlace(estList); ok {
		stats.EstimatedP50Tps = p50
	}
	if p50, ok := medianFloat64InPlace(e2eList); ok {
		stats.P50E2eTps = p50
	}
}

// QueryLogsMulti 按多维过滤条件分页查询调用日志。
func (s *ActivityStore) QueryLogsMulti(
	page, pageSize int,
	search, modelID string,
	statusCode int,
	filter *model.ActivityLogFilter,
) (model.ActivityLogPage, error) {
	page = max(page, 1)
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	// 固定一次 now，避免滚动范围的列表、分页计数与去状态 KPI 使用不同边界。
	bounds, err := s.activityCacheBounds(filter, time.Now())
	if err != nil {
		return model.ActivityLogPage{}, err
	}
	selection := buildActivityWhere(search, modelID, statusCode, filter, bounds)
	stats, filteredTotal, err := s.queryLogStatistics(selection)
	if err != nil {
		return model.ActivityLogPage{}, err
	}

	// 2. 查询分页数据 (45 列完整查询)
	querySQL := fmt.Sprintf(`
		SELECT %s
		FROM activity_logs
		%s
		ORDER BY timestamp DESC
		LIMIT ? OFFSET ?`, fullActivityLogColumns, selection.where())

	var rows *sql.Rows
	if selection.values == "" {
		rows, err = s.db.Query(querySQL, pageSize, offset)
	} else {
		rows, err = s.db.Query(querySQL, selection.values, pageSize, offset)
	}
	if err != nil {
		return model.ActivityLogPage{}, err
	}
	defer rows.Close()

	var items []model.ActivityLog
	if n := min(pageSize, filteredTotal-offset); n > 0 {
		items = make([]model.ActivityLog, 0, n)
	}
	for rows.Next() {
		l, err := scanFullActivityLog(rows)
		if err != nil {
			return model.ActivityLogPage{}, err
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return model.ActivityLogPage{}, err
	}

	totalPages := max((filteredTotal+pageSize-1)/pageSize, 1)

	return model.ActivityLogPage{
		Items:      items,
		Total:      filteredTotal,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
		Statistics: stats,
	}, nil
}

// QueryLogsFilter 基于结构化过滤器分页查询日志
func (s *ActivityStore) QueryLogsFilter(filter model.ActivityLogFilter) (model.ActivityLogPage, error) {
	return s.QueryLogsMulti(filter.Page, filter.PageSize, filter.Search, filter.ModelID, filter.StatusCode, &filter)
}

// GetPayload 获取请求/响应 Payload 明细
func (s *ActivityStore) GetPayload(logID string) (*model.ActivityPayload, error) {
	row := s.db.QueryRow(`
		SELECT log_id, request_headers_json, request_body, response_headers_json, response_body
		FROM activity_payloads
		WHERE log_id = ?`, logID)

	var p model.ActivityPayload
	err := row.Scan(&p.LogID, &p.RequestHeadersJSON, &p.RequestBody, &p.ResponseHeadersJSON, &p.ResponseBody)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
