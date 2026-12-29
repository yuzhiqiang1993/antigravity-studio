package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetSummary 获取汇总统计指标
func (s *ActivityStore) GetSummary() (totalRequests int64, totalTokens int64, err error) {
	row := s.db.QueryRow(`SELECT count(*), coalesce(sum(total_tokens), 0) FROM activity_logs`)
	err = row.Scan(&totalRequests, &totalTokens)
	return
}

// SessionTokenStats 会话级 Token 聚合与最新上下文快照
type SessionTokenStats struct {
	TotalTokens      int64
	ModelCallCount   int
	ContextTokens    int64
	ContextBreakdown *model.ContextBreakdown
	LastModelID      string
}

// QuerySessionTokenStats 按 session_id 汇总累计 Token 并提取该会话最新一轮有效主对话请求的上下文水位。
//
// 自动预测的消耗仅计入独立请求与全局用量。上下文水位排除子代理与辅助任务，
// 避免生成会话标题等百级 Token 的后台请求冲掉真实长对话上下文。
func (s *ActivityStore) QuerySessionTokenStats() (map[string]SessionTokenStats, error) {
	rows, err := s.db.Query(`
		SELECT session_id,
		       coalesce(sum(total_tokens), 0),
		       sum(CASE
		           WHEN status_code >= 200 AND status_code < 400
		            AND coalesce(is_subagent, 0) = 0
		            AND coalesce(lower(compression_state), '') NOT IN (` + activityAuxiliaryCompressionStatesSQL + `)
		           THEN 1 ELSE 0
		       END)
		FROM activity_logs
		WHERE session_id IS NOT NULL AND session_id <> ''
		  AND coalesce(lower(compression_state), '') <> 'prompt_prediction'
		GROUP BY session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]SessionTokenStats)
	var sessionID string
	var tokens int64
	var modelCalls int
	for rows.Next() {
		if err := rows.Scan(&sessionID, &tokens, &modelCalls); err != nil {
			return nil, err
		}
		result[sessionID] = SessionTokenStats{TotalTokens: tokens, ModelCallCount: modelCalls}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 沿 (session_id, timestamp) 索引逆序找到首条有效记录，仅为命中行读取上下文明细。
	const contextTokensSQL = `coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0) + coalesce(output_tokens, 0)`
	ctxRows, err := s.db.Query(`
		WITH sessions AS (
			SELECT DISTINCT session_id FROM activity_logs
			WHERE session_id IS NOT NULL AND session_id <> ''
		)
		SELECT sessions.session_id, ` + contextTokensSQL + `, coalesce(model_id, ''), coalesce(extra_metadata_json, '')
		FROM sessions CROSS JOIN activity_logs
		WHERE activity_logs.rowid = (
			SELECT rowid FROM activity_logs
			WHERE session_id = sessions.session_id
			  AND +status_code >= 200 AND +status_code < 400
			  AND is_subagent = 0
			  AND coalesce(lower(compression_state), '') NOT IN (` + activityAuxiliaryCompressionStatesSQL + `)
			  AND (` + contextTokensSQL + `) > 0
			ORDER BY timestamp DESC, rowid DESC LIMIT 1
		)`)
	if err != nil {
		return result, nil
	}
	defer ctxRows.Close()

	var modelID, extraMetaJSON string
	var ctxTokens int64
	for ctxRows.Next() {
		if err := ctxRows.Scan(&sessionID, &ctxTokens, &modelID, &extraMetaJSON); err != nil {
			continue
		}
		entry := result[sessionID]
		entry.ContextTokens = ctxTokens
		entry.LastModelID = modelID
		entry.ContextBreakdown = parseContextBreakdownFromExtraMetadata(extraMetaJSON)
		result[sessionID] = entry
	}
	if err := ctxRows.Err(); err != nil {
		return result, err
	}
	return result, nil
}

func parseContextBreakdownFromExtraMetadata(raw string) *model.ContextBreakdown {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.Contains(trimmed, `"context_breakdown"`) {
		return nil
	}
	var payload struct {
		ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return nil
	}
	return payload.ContextBreakdown
}

// GetTodayStats 获取今日请求量与今日有效会话的平均耗时。
//
// 耗时统计口径对齐 QueryLogsMulti / ActivityStatistics（2xx–3xx、无终态错误且 duration_ms > 0），
// 真实反映成功会话从发出到完整完成的耗时，排除报错与限流中断造成的瞬间短时延干扰。
func (s *ActivityStore) GetTodayStats() (todayRequests int64, avgLatencySec float64, err error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	var avgMs float64
	if err = s.db.QueryRow(`
		SELECT count(*),
		       coalesce(avg(CASE WHEN `+activityPerformanceEligibleSQL+` AND duration_ms > 0 THEN duration_ms END), 0)
		FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&todayRequests, &avgMs); err != nil {
		return 0, 0, err
	}
	avgLatencySec = avgMs / 1000.0
	return
}

// GetTodayTrayMetrics 聚合今日运行指标快照（耗时、TPS 与最新模型）供系统状态栏与托盘使用。
func (s *ActivityStore) GetTodayTrayMetrics() (model.TodayTrayMetrics, error) {
	var metrics model.TodayTrayMetrics
	if s == nil || s.db == nil {
		return metrics, nil
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()

	// 1–3. 今日请求数、成功会话平均耗时与平均 TPS 共用一次扫描。
	var avgMs float64
	if err := s.db.QueryRow(`
		SELECT count(*),
		       coalesce(avg(CASE WHEN `+activityPerformanceEligibleSQL+` AND duration_ms > 0 THEN duration_ms END), 0),
		       coalesce(avg(CASE WHEN `+activityTpsEligibleSQL+` THEN tokens_per_second END), 0)
		FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&metrics.TodayRequests, &avgMs, &metrics.AvgTPS); err != nil {
		// Scan 可能已写入部分结果；清零后逐项回退，保留独立的零值默认。
		metrics.TodayRequests, avgMs, metrics.AvgTPS = 0, 0, 0
		_ = s.db.QueryRow(`SELECT count(*) FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&metrics.TodayRequests)
		_ = s.db.QueryRow(`SELECT coalesce(avg(duration_ms), 0) FROM activity_logs WHERE timestamp >= ? AND `+activityPerformanceEligibleSQL+` AND duration_ms > 0`, startOfDay).Scan(&avgMs)
		_ = s.db.QueryRow(`SELECT coalesce(avg(tokens_per_second), 0) FROM activity_logs WHERE timestamp >= ? AND `+activityTpsEligibleSQL, startOfDay).Scan(&metrics.AvgTPS)
	}
	metrics.AvgLatencySec = avgMs / 1000.0

	// 4. 最新调用的模型展示名（优先复用 model_identity_json 中现成的可读展示名，避免暴露 byok-... 等内部 ID）
	rows, err := s.db.Query(`
		SELECT coalesce(model_id, ''), coalesce(model_identity_json, '')
		FROM activity_logs
		WHERE (trim(coalesce(model_id, '')) != '' AND lower(trim(model_id)) != 'unknown')
		   OR trim(coalesce(model_identity_json, '')) != ''
		ORDER BY timestamp DESC, rowid DESC
		LIMIT 5
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var rawModelID, rawIdentityJSON string
			if scanErr := rows.Scan(&rawModelID, &rawIdentityJSON); scanErr != nil {
				continue
			}
			if resolved := s.identities.resolveTrayLatestModel(rawModelID, rawIdentityJSON); resolved != "" {
				metrics.LatestModel = resolved
				break
			}
		}
	}

	return metrics, nil
}

// ActivityFilterFacets 返回筛选面板各维度（client/endpoint/route/status）的候选值及真实命中计数。
func (s *ActivityStore) ActivityFilterFacets(limit int) (model.ActivityFilterFacets, error) {
	return s.ActivityFilterFacetsForQuery(limit, nil)
}

// ActivityFilterFacetsForQuery 仅按 query 的时间范围统计候选，不联动搜索、模型或其他维度。
func (s *ActivityStore) ActivityFilterFacetsForQuery(limit int, query *model.ActivityQuery) (model.ActivityFilterFacets, error) {
	facets := model.ActivityFilterFacets{
		Clients:           []model.ActivityFilterFacet{},
		Endpoints:         []model.ActivityFilterFacet{},
		Routes:            []model.ActivityFilterFacet{},
		Statuses:          []model.ActivityFilterFacet{},
		CompressionStates: []model.ActivityFilterFacet{},
		Models:            []model.ActivityFilterFacet{},
		Sessions:          []model.ActivityFilterFacet{},
	}
	if limit <= 0 {
		limit = 50
	}
	if s.db == nil {
		return facets, fmt.Errorf("数据库未初始化")
	}
	bounds, err := resolveActivityTimeBounds(query, time.Now())
	if err != nil {
		return facets, err
	}
	selection := buildActivityWhere("", "", 0, nil, bounds)
	ver := s.Version()
	cacheKey := activityFacetsCacheKey{version: ver, limit: limit, base: selection.base, values: selection.values}
	if cached, ok := s.queryCache.getFacets(cacheKey); ok {
		return cached, nil
	}
	combinedSQL := buildActivityFacetUnionSQL(selection)
	var rows *sql.Rows
	if selection.values == "" {
		rows, err = s.db.Query(combinedSQL, limit)
	} else {
		rows, err = s.db.Query(combinedSQL, selection.values, limit)
	}
	if err != nil {
		return facets, fmt.Errorf("查询日志筛选项失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var kind string
		var f model.ActivityFilterFacet
		if err := rows.Scan(&kind, &f.Key, &f.Count); err != nil {
			return facets, fmt.Errorf("读取日志筛选项失败: %w", err)
		}
		appendActivityFacet(&facets, kind, f)
	}
	if err := rows.Err(); err != nil {
		return facets, fmt.Errorf("遍历日志筛选项失败: %w", err)
	}

	statuses, err := queryActivityStatusFacets(s.db, selection)
	if err != nil {
		return facets, err
	}
	facets.Statuses = append(facets.Statuses, statuses...)
	if s.Version() == ver {
		s.queryCache.putFacets(cacheKey, facets)
	}
	return facets, nil
}

func buildActivityFacetUnionSQL(selection activitySelection) string {
	limitParam := "?1"
	if selection.values != "" {
		limitParam = "?2"
	}
	return fmt.Sprintf(`
		SELECT 'endpoint' AS kind, k, c FROM (SELECT path AS k, count(*) AS c FROM activity_logs %[2]s AND path IS NOT NULL AND path != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT %[1]s)
		UNION ALL
		SELECT 'compression' AS kind, k, c FROM (SELECT coalesce(compression_state, '') AS k, count(*) AS c FROM activity_logs %[2]s AND coalesce(compression_state, '') != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT %[1]s)
		UNION ALL
		SELECT 'client' AS kind, k, c FROM (SELECT %[3]s AS k, count(*) AS c FROM activity_logs %[2]s AND client_source IS NOT NULL AND client_source != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT %[1]s)
		UNION ALL
		SELECT 'route' AS kind, k, c FROM (SELECT %[4]s AS k, count(*) AS c FROM activity_logs %[2]s GROUP BY k ORDER BY c DESC, k ASC LIMIT %[1]s)
		UNION ALL
		SELECT 'model' AS kind, k, c FROM (SELECT coalesce(model_id, '') AS k, count(*) AS c FROM activity_logs %[2]s AND model_id IS NOT NULL AND model_id != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT %[1]s)
		UNION ALL
		SELECT 'session' AS kind, k, c FROM (SELECT coalesce(nullif(CASE WHEN json_valid(extra_metadata_json) THEN json_extract(extra_metadata_json, '$.parent_session_id') END, ''), session_id) AS k, count(*) AS c FROM activity_logs %[2]s AND session_id IS NOT NULL AND session_id != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT %[1]s)
	`, limitParam, selection.base, clientKindCaseSQL(), activityRouteKeySQL())
}

func appendActivityFacet(facets *model.ActivityFilterFacets, kind string, f model.ActivityFilterFacet) {
	switch kind {
	case "endpoint":
		facets.Endpoints = append(facets.Endpoints, f)
	case "compression":
		facets.CompressionStates = append(facets.CompressionStates, f)
	case "client":
		facets.Clients = append(facets.Clients, f)
	case "route":
		facets.Routes = append(facets.Routes, f)
	case "model":
		facets.Models = append(facets.Models, f)
	case "session":
		facets.Sessions = append(facets.Sessions, f)
	}
}

func queryActivityStatusFacets(db *sql.DB, selection activitySelection) ([]model.ActivityFilterFacet, error) {
	// 与状态筛选共用终态判断；重试仍与成功/失败/在途正交。
	var success, failed, pending, retried int64
	if err := selection.row(db, `SELECT
		coalesce(sum(case when `+activitySuccessSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when `+activityFailedSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when `+activityPendingSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when retry_count > 0 then 1 else 0 end), 0)
		FROM activity_logs`+selection.base).Scan(&success, &failed, &pending, &retried); err != nil {
		return nil, fmt.Errorf("查询日志状态计数失败: %w", err)
	}
	return []model.ActivityFilterFacet{
		{Key: "success", Count: success},
		{Key: "failed", Count: failed},
		{Key: "pending", Count: pending},
		{Key: "retried", Count: retried},
	}, nil
}

type trayModelIdentityDoc struct {
	DetailedDisplayName      string                          `json:"detailedDisplayName"`
	DetailedDisplayNameSnake string                          `json:"detailed_display_name"`
	DisplayName              string                          `json:"displayName"`
	DisplayNameSnake         string                          `json:"display_name"`
	CanonicalModelID         string                          `json:"canonicalModelId"`
	CanonicalModelIDSnake    string                          `json:"canonical_model_id"`
	ProviderModelID          string                          `json:"providerModelId"`
	ProviderModelIDSnake     string                          `json:"provider_model_id"`
	UpstreamModelID          string                          `json:"upstreamModelId"`
	UpstreamModelIDSnake     string                          `json:"upstream_model_id"`
	RequestedModelID         string                          `json:"requestedModelId"`
	RequestedModelIDSnake    string                          `json:"requested_model_id"`
	PrimaryModelID           string                          `json:"primaryModelId"`
	PrimaryModelIDSnake      string                          `json:"primary_model_id"`
	CatalogModelID           string                          `json:"catalogModelId"`
	CatalogModelIDSnake      string                          `json:"catalog_model_id"`
	ResponseModelID          string                          `json:"responseModelId"`
	ResponseModelIDSnake     string                          `json:"response_model_id"`
	RuntimeModelID           string                          `json:"runtimeModelId"`
	RuntimeModelIDSnake      string                          `json:"runtime_model_id"`
	ReasoningProfile         *model.ActivityReasoningProfile `json:"reasoning_profile"`
	ReasoningProfileCamel    *model.ActivityReasoningProfile `json:"reasoningProfile"`
}

func stripModelWrapperPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		lower := strings.ToLower(s)
		trimmed := s
		for _, p := range []string{
			"official-variant:", "official-binding:",
			"variant:", "binding:", "catalog:", "runtime:",
			"models/",
		} {
			if strings.HasPrefix(lower, p) {
				trimmed = strings.TrimSpace(s[len(p):])
				break
			}
		}
		if trimmed == s {
			return s
		}
		s = trimmed
	}
}

func (reg *OfficialIdentityRegistry) isInternalModelIdentifier(raw string) bool {
	cleaned := stripModelWrapperPrefix(raw)
	if cleaned == "" {
		return true
	}
	lower := strings.ToLower(cleaned)
	if lower == "unknown" {
		return true
	}
	for _, prefix := range []string{
		"byok-", "variant-", "binding-", "catalog-", "runtime-", "model_placeholder_",
		"tab_", "chat_", "internal_", "checkpointer", "summarizer",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return reg.isKnownInternal(lower)
}

// resolveTrayLatestModel 从活动日志的 model_id 与 model_identity_json 中解析最适合托盘/状态栏展示的模型名称：
// 1. 优先复用 BYOK/身份快照中现成的非脏 detailed_display_name / display_name；
// 2. 官方请求未写 display_name 时，保留非内部的 model_id，避免误退化为截断的 response_model_id；
// 3. 若 model_id 为内部合成或占位 ID，从身份快照挑选真实可读模型名或查动态注册表还原。
func (reg *OfficialIdentityRegistry) resolveTrayLatestModel(rawModelID, rawIdentityJSON string) string {
	var doc trayModelIdentityDoc
	hasDoc := false
	if trimmedJSON := strings.TrimSpace(rawIdentityJSON); trimmedJSON != "" {
		if err := json.Unmarshal([]byte(trimmedJSON), &doc); err == nil {
			hasDoc = true
		}
	}

	profile := doc.ReasoningProfile
	if profile == nil {
		profile = doc.ReasoningProfileCamel
	}
	withLevel := func(name string) string {
		if profile == nil || profile.Level == nil {
			return name
		}
		return model.FormatActivityModelLabel(name, model.ReasoningLevel(strings.ToLower(strings.TrimSpace(string(*profile.Level)))))
	}
	for _, name := range []string{doc.DetailedDisplayNameSnake, doc.DetailedDisplayName, doc.DisplayNameSnake, doc.DisplayName} {
		if cleaned := stripModelWrapperPrefix(name); !reg.isInternalModelIdentifier(cleaned) && !upperConstantRegex.MatchString(cleaned) {
			return withLevel(cleaned)
		}
	}

	cleanedModelID := stripModelWrapperPrefix(rawModelID)
	if cleanedModelID != "" && !reg.isInternalModelIdentifier(cleanedModelID) {
		return withLevel(cleanedModelID)
	}

	if hasDoc {
		for _, candidate := range []string{
			doc.CanonicalModelIDSnake, doc.CanonicalModelID,
			doc.ProviderModelIDSnake, doc.ProviderModelID,
			doc.UpstreamModelIDSnake, doc.UpstreamModelID,
			doc.RequestedModelIDSnake, doc.RequestedModelID,
			doc.PrimaryModelIDSnake, doc.PrimaryModelID,
			doc.CatalogModelIDSnake, doc.CatalogModelID,
			doc.ResponseModelIDSnake, doc.ResponseModelID,
			doc.RuntimeModelIDSnake, doc.RuntimeModelID,
		} {
			if cleaned := stripModelWrapperPrefix(candidate); cleaned != "" && !reg.isInternalModelIdentifier(cleaned) {
				return withLevel(cleaned)
			}
		}

		for _, placeholder := range []string{
			cleanedModelID,
			doc.CanonicalModelIDSnake, doc.CanonicalModelID,
			doc.UpstreamModelIDSnake, doc.UpstreamModelID,
			doc.RequestedModelIDSnake, doc.RequestedModelID,
			doc.RuntimeModelIDSnake, doc.RuntimeModelID,
		} {
			if canonical, ok := reg.LookupPlaceholder(placeholder); ok {
				return withLevel(canonical)
			}
		}
	} else if canonical, ok := reg.LookupPlaceholder(cleanedModelID); ok {
		return withLevel(canonical)
	}

	return ""
}
