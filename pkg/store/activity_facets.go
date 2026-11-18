package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

// SumTokensBySession 按 session_id 聚合真实 Token 消耗。
//
// 供会话列表展示真实用量，替代「按步数推算」的伪数据；无记录的会话不出现在结果中。
func (s *ActivityStore) SumTokensBySession() (map[string]int64, error) {
	stats, err := s.QuerySessionTokenStats()
	if err != nil {
		return nil, err
	}
	result := make(map[string]int64, len(stats))
	for id, st := range stats {
		result[id] = st.TotalTokens
	}
	return result, nil
}

// QuerySessionTokenStats 按 session_id 汇总累计 Token 并提取该会话最新一轮有效主对话请求的上下文水位。
//
// 上下文水位排除子代理 (is_subagent=1) 与辅助任务 (title_generation/chapter_title/agent_monitoring/web_search/terminal_classifier/compression_task/prompt_optimize)，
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
		GROUP BY session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]SessionTokenStats)
	for rows.Next() {
		var sessionID string
		var tokens int64
		var modelCalls int
		if err := rows.Scan(&sessionID, &tokens, &modelCalls); err != nil {
			return nil, err
		}
		result[sessionID] = SessionTokenStats{TotalTokens: tokens, ModelCallCount: modelCalls}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	ctxRows, err := s.db.Query(`
		WITH ranked AS (
			SELECT session_id,
			       coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0) + coalesce(output_tokens, 0) AS ctx_tokens,
			       coalesce(model_id, '') AS model_id,
			       coalesce(extra_metadata_json, '') AS extra_metadata_json,
			       row_number() OVER (PARTITION BY session_id ORDER BY timestamp DESC, rowid DESC) AS rn
			FROM activity_logs
			WHERE session_id IS NOT NULL AND session_id <> ''
			  AND status_code >= 200 AND status_code < 400
			  AND is_subagent = 0
			  AND coalesce(lower(compression_state), '') NOT IN (` + activityAuxiliaryCompressionStatesSQL + `)
			  AND (coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0) + coalesce(output_tokens, 0)) > 0
		)
		SELECT session_id, ctx_tokens, model_id, extra_metadata_json
		FROM ranked
		WHERE rn = 1`)
	if err != nil {
		return result, nil
	}
	defer ctxRows.Close()

	for ctxRows.Next() {
		var sessionID, modelID, extraMetaJSON string
		var ctxTokens int64
		if err := ctxRows.Scan(&sessionID, &ctxTokens, &modelID, &extraMetaJSON); err != nil {
			continue
		}
		entry := result[sessionID]
		entry.ContextTokens = ctxTokens
		entry.LastModelID = modelID
		entry.ContextBreakdown = parseContextBreakdownFromExtraMetadata(extraMetaJSON)
		result[sessionID] = entry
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
	if err = s.db.QueryRow(`SELECT count(*) FROM activity_logs WHERE timestamp >= ?`, startOfDay).Scan(&todayRequests); err != nil {
		return
	}
	var avgMs float64
	if err = s.db.QueryRow(`SELECT coalesce(avg(duration_ms), 0) FROM activity_logs WHERE timestamp >= ? AND `+activityPerformanceEligibleSQL+` AND duration_ms > 0`, startOfDay).Scan(&avgMs); err != nil {
		return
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
			if resolved := resolveTrayLatestModel(rawModelID, rawIdentityJSON); resolved != "" {
				metrics.LatestModel = resolved
				break
			}
		}
	}

	return metrics, nil
}

// ActivityFilterFacets 返回筛选面板各维度的候选值及真实命中计数。
//
// 1:1 对齐 Kotlin `ActivityFilterDialog` 的
// clientCounts / endpointCounts / routeCounts / statusCounts 入参来源。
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
	whereSQL, args := buildActivityWhere("", "", 0, nil, bounds)

	// 与查询过滤共用客户端和路由表达式，合并 6 组聚合扫描为单次 UNION ALL 查询
	var unionArgs []any
	for i := 0; i < 6; i++ {
		unionArgs = append(unionArgs, args...)
		unionArgs = append(unionArgs, limit)
	}

	combinedSQL := fmt.Sprintf(`
		SELECT 'endpoint' AS kind, k, c FROM (SELECT path AS k, count(*) AS c FROM activity_logs %s AND path IS NOT NULL AND path != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'compression' AS kind, k, c FROM (SELECT coalesce(compression_state, '') AS k, count(*) AS c FROM activity_logs %s AND coalesce(compression_state, '') != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'client' AS kind, k, c FROM (SELECT %s AS k, count(*) AS c FROM activity_logs %s AND client_source IS NOT NULL AND client_source != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'route' AS kind, k, c FROM (SELECT %s AS k, count(*) AS c FROM activity_logs %s GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'model' AS kind, k, c FROM (SELECT coalesce(model_id, '') AS k, count(*) AS c FROM activity_logs %s AND model_id IS NOT NULL AND model_id != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
		UNION ALL
		SELECT 'session' AS kind, k, c FROM (SELECT coalesce(nullif(json_extract(extra_metadata_json, '$.parent_session_id'), ''), session_id) AS k, count(*) AS c FROM activity_logs %s AND session_id IS NOT NULL AND session_id != '' GROUP BY k ORDER BY c DESC, k ASC LIMIT ?)
	`, whereSQL, whereSQL, clientKindCaseSQL(), whereSQL, activityRouteKeySQL(), whereSQL, whereSQL, whereSQL)

	rows, err := s.db.Query(combinedSQL, unionArgs...)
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
	if err := rows.Err(); err != nil {
		return facets, fmt.Errorf("遍历日志筛选项失败: %w", err)
	}

	// 与状态筛选共用终态判断；重试仍与成功/失败/在途正交。
	var success, failed, pending, retried int64
	if err := s.db.QueryRow(`SELECT
		coalesce(sum(case when `+activitySuccessSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when `+activityFailedSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when `+activityPendingSQL+` then 1 else 0 end), 0),
		coalesce(sum(case when retry_count > 0 then 1 else 0 end), 0)
		FROM activity_logs`+whereSQL, args...).Scan(&success, &failed, &pending, &retried); err != nil {
		return facets, fmt.Errorf("查询日志状态计数失败: %w", err)
	}
	facets.Statuses = append(facets.Statuses,
		model.ActivityFilterFacet{Key: "success", Count: success},
		model.ActivityFilterFacet{Key: "failed", Count: failed},
		model.ActivityFilterFacet{Key: "pending", Count: pending},
		model.ActivityFilterFacet{Key: "retried", Count: retried},
	)

	return facets, nil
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

func isInternalModelIdentifier(raw string) bool {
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
	return DefaultOfficialIdentityRegistry().isKnownInternal(lower)
}

func firstNonEmptyTrimmed(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// resolveTrayLatestModel 从活动日志的 model_id 与 model_identity_json 中解析最适合托盘/状态栏展示的模型名称：
// 1. 优先复用 BYOK/身份快照中现成的非脏 detailed_display_name / display_name；
// 2. 官方请求未写 display_name 时，保留非内部的 model_id，避免误退化为截断的 response_model_id；
// 3. 若 model_id 为内部合成或占位 ID，从身份快照挑选真实可读模型名或查动态注册表还原。
func resolveTrayLatestModel(rawModelID, rawIdentityJSON string) string {
	var doc trayModelIdentityDoc
	hasDoc := false
	if trimmedJSON := strings.TrimSpace(rawIdentityJSON); trimmedJSON != "" {
		if err := json.Unmarshal([]byte(trimmedJSON), &doc); err == nil {
			hasDoc = true
		}
	}

	if hasDoc {
		if detailed := firstNonEmptyTrimmed(doc.DetailedDisplayNameSnake, doc.DetailedDisplayName); detailed != "" && !isInternalModelIdentifier(detailed) && !upperConstantRegex.MatchString(detailed) {
			return detailed
		}
		if base := firstNonEmptyTrimmed(doc.DisplayNameSnake, doc.DisplayName); base != "" && !isInternalModelIdentifier(base) && !upperConstantRegex.MatchString(base) {
			profile := doc.ReasoningProfile
			if profile == nil {
				profile = doc.ReasoningProfileCamel
			}
			if profile != nil && profile.Level != nil {
				level := model.ReasoningLevel(strings.ToLower(strings.TrimSpace(string(*profile.Level))))
				if level != "" && level != model.ReasoningLevelOff {
					if label := model.ActivityReasoningLevelLabel(level); label != "" && !strings.Contains(strings.ToLower(base), strings.ToLower(label)) {
						return model.StripDisplayLevelSuffix(base) + " (" + label + ")"
					}
				}
			}
			return base
		}
	}

	cleanedModelID := stripModelWrapperPrefix(rawModelID)
	if cleanedModelID != "" && !isInternalModelIdentifier(cleanedModelID) {
		return cleanedModelID
	}

	reg := DefaultOfficialIdentityRegistry()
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
			if cleaned := stripModelWrapperPrefix(candidate); cleaned != "" && !isInternalModelIdentifier(cleaned) {
				return cleaned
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
				return canonical
			}
		}
	} else if canonical, ok := reg.LookupPlaceholder(cleanedModelID); ok {
		return canonical
	}

	if strings.EqualFold(cleanedModelID, "unknown") {
		return ""
	}
	return cleanedModelID
}
