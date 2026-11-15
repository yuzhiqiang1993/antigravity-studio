package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const hudCompletedSuccessWhere = `
	status_code >= 200 AND status_code < 400
	AND coalesce(error_source, '') = ''
	AND coalesce(error_message, '') = ''
`

type hudActivityRow struct {
	id                string
	ts                int64
	durationMs        int64
	firstTokenMs      sql.NullInt64
	tps               sql.NullFloat64
	inTok             sql.NullInt64
	outTok            sql.NullInt64
	cacheRead         sql.NullInt64
	cacheWrite        sql.NullInt64
	reasoning         sql.NullInt64
	modelID           string
	routedAccID       string
	routedEmail       string
	hostAccEmail      string
	routingStrategy   string
	isRelayed         bool
	providerName      string
	modelIdentityJSON string
	retryCount        int
	isOfficial        bool
	extraJSON         string
	statusCode        int
	errorSource       string
	errorMsg          string
}

func (r hudActivityRow) isSuccess() bool {
	return r.statusCode >= 200 && r.statusCode < 400 &&
		strings.TrimSpace(r.errorSource) == "" &&
		strings.TrimSpace(r.errorMsg) == ""
}

func (s *StudioService) queryHUDGatewaySession(
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
) (*model.ComposerHUDMetrics, hudSessionAggregates, bool) {
	if s == nil || s.activityStore == nil || convID == "" {
		return nil, hudSessionAggregates{}, false
	}
	db := s.activityStore.DB()
	if db == nil {
		return nil, hudSessionAggregates{}, false
	}
	agg := s.queryConversationSessionAggregates(ctx, db, convID)

	rows, err := db.QueryContext(ctx, `
		SELECT id, timestamp, duration_ms, first_token_ms, tokens_per_second,
		       input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
		       coalesce(model_id, ''), coalesce(routed_account_id, ''), coalesce(routed_account_email, ''),
		       coalesce(host_account_email, ''), coalesce(routing_strategy, ''), is_relayed,
		       coalesce(provider_name, ''), coalesce(model_identity_json, ''), retry_count,
		       is_official_passthrough, coalesce(extra_metadata_json, ''),
		       status_code, coalesce(error_source, ''), coalesce(error_message, '')
		FROM activity_logs
		WHERE session_id = ?
		  AND (
		      is_subagent = 0
		      OR coalesce(json_extract(extra_metadata_json, '$.parent_session_id'), '') = ''
		  )
		  AND lower(coalesce(compression_state, '')) NOT IN (
		      'terminal_classifier',
		      'title_generation',
		      'chapter_title',
		      'agent_monitoring',
		      'web_search',
		      'compression_task'
		  )
		ORDER BY timestamp DESC, rowid DESC
		LIMIT 30
	`, convID)
	if err != nil {
		return nil, agg, false
	}
	defer rows.Close()

	var list []hudActivityRow
	for rows.Next() {
		var r hudActivityRow
		if scanErr := rows.Scan(
			&r.id, &r.ts, &r.durationMs, &r.firstTokenMs, &r.tps,
			&r.inTok, &r.outTok, &r.cacheRead, &r.cacheWrite, &r.reasoning,
			&r.modelID, &r.routedAccID, &r.routedEmail,
			&r.hostAccEmail, &r.routingStrategy, &r.isRelayed,
			&r.providerName, &r.modelIdentityJSON, &r.retryCount,
			&r.isOfficial, &r.extraJSON,
			&r.statusCode, &r.errorSource, &r.errorMsg,
		); scanErr != nil {
			continue
		}
		list = append(list, r)
	}
	if len(list) == 0 {
		return nil, agg, false
	}

	latest := list[0]
	status := "ok"
	errorHint := ""
	if !latest.isSuccess() {
		status = host.ClassifyHUDErrorStatus(latest.statusCode, latest.errorSource, latest.errorMsg)
		errorHint = truncateHUDErrorText(latest.errorMsg)
		if errorHint == "" {
			errorHint = defaultHUDErrorHint(status, latest.statusCode)
		}
	}

	var successRow *hudActivityRow
	for i := range list {
		if list[i].isSuccess() {
			rowCopy := list[i]
			successRow = &rowCopy
			break
		}
	}

	anchor := latest
	hasUsage := false
	if successRow != nil {
		anchor = *successRow
		hasUsage = true
	}

	inPtr, inVal := nullInt64Ptr(anchor.inTok)
	outPtr, outVal := nullInt64Ptr(anchor.outTok)
	crPtr, crVal := nullInt64Ptr(anchor.cacheRead)
	cwPtr, cwVal := nullInt64Ptr(anchor.cacheWrite)
	reasPtr, reasVal := nullInt64Ptr(anchor.reasoning)

	var durPtr *int64
	if anchor.durationMs > 0 {
		v := anchor.durationMs
		durPtr = &v
	}
	var ttftPtr *int64
	if anchor.firstTokenMs.Valid && anchor.firstTokenMs.Int64 > 0 {
		v := anchor.firstTokenMs.Int64
		ttftPtr = &v
	}
	var tpsPtr *float64
	if anchor.tps.Valid && anchor.tps.Float64 > 0 {
		v := anchor.tps.Float64
		tpsPtr = &v
	}

	costUSD := s.estimateHUDActivityCost(anchor.modelID, anchor.isOfficial, anchor.extraJSON, inVal, outVal, crVal, cwVal, reasVal)
	sessionCostUSD := agg.TotalCostUSD
	sessionTotalTokens := agg.TotalTokens
	if sessionCostUSD == 0 && costUSD > 0 {
		sessionCostUSD = costUSD
	}
	if sessionTotalTokens == 0 {
		sessionTotalTokens = int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		if agg.InputTokens == 0 && inVal > 0 {
			agg.InputTokens = int64(inVal)
		}
		if agg.OutputTokens == 0 && outVal > 0 {
			agg.OutputTokens = int64(outVal)
		}
		if agg.CacheReadTokens == 0 && crVal > 0 {
			agg.CacheReadTokens = int64(crVal)
		}
		if agg.CacheWriteTokens == 0 && cwVal > 0 {
			agg.CacheWriteTokens = int64(cwVal)
		}
		if agg.ReasoningTokens == 0 && reasVal > 0 {
			agg.ReasoningTokens = int64(reasVal)
		}
	}
	quotaBadge := s.resolveHUDQuotaBadge(anchor.routedAccID, anchor.routedEmail, anchor.isOfficial, anchor.modelID)

	perf := &model.ComposerHUDPerfMetrics{
		FirstTokenMs:       ttftPtr,
		TokensPerSecond:    tpsPtr,
		DurationMs:         durPtr,
		InputTokens:        inPtr,
		OutputTokens:       outPtr,
		CacheReadTokens:    crPtr,
		CacheWriteTokens:   cwPtr,
		ReasoningTokens:    reasPtr,
		EstimatedCostUsd:   costUSD,
		SessionCostUsd:     sessionCostUSD,
		SessionTotalTokens: sessionTotalTokens,
		QuotaBadge:         quotaBadge,
		ModelID:            strings.TrimSpace(anchor.modelID),
		Status:             status,
		ErrorHint:          errorHint,
		Timestamp:          anchor.ts,
		LogID:              anchor.id,
		Scope:              "conversation",
		SourceKind:         "gateway",
		SourceLabel:        "网关实时",
	}
	applySessionPerfFallback(perf, agg, true)
	applySessionAggregatesToPerf(perf, agg, 0)

	var cb *model.ContextBreakdown
	if anchor.extraJSON != "" {
		var meta struct {
			ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
		}
		if json.Unmarshal([]byte(anchor.extraJSON), &meta) == nil {
			cb = meta.ContextBreakdown
		}
	}

	usedTokens := int64(inVal) + int64(crVal) + int64(cwVal)

	var stepsCount int
	_ = db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM activity_logs
		WHERE `+hudCompletedSuccessWhere+` AND session_id = ?
	`, convID).Scan(&stepsCount)

	var ctxMetrics *model.ComposerHUDContextMetrics
	if usedTokens > 0 || cb != nil {
		hasUsage = true
		ctxMetrics = s.buildGatewayContextMetrics(strings.TrimSpace(anchor.modelID), "网关实时", usedTokens, cb, stepsCount, domLimit)
	}

	routing := s.buildComposerHUDRoutingFromActivity(latest, anchor, list, quotaBadge)

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "gateway",
		SourceLabel:    "网关实时",
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        routing,
		OptimizeStyle:  style,
	}, agg, hasUsage
}

func (s *StudioService) queryConversationSessionAggregates(ctx context.Context, db *sql.DB, conversationID string) hudSessionAggregates {
	var out hudSessionAggregates
	if db == nil || conversationID == "" {
		return out
	}
	rows, err := db.QueryContext(ctx, `
		SELECT coalesce(session_id, ''), coalesce(is_subagent, 0), coalesce(compression_state, ''),
		       coalesce(model_id, ''), is_official_passthrough, coalesce(model_identity_json, ''), coalesce(extra_metadata_json, ''),
		       coalesce(input_tokens, 0), coalesce(output_tokens, 0),
		       coalesce(cache_read_tokens, 0), coalesce(cache_write_tokens, 0), coalesce(reasoning_tokens, 0),
		       duration_ms, first_token_ms, tokens_per_second
		FROM activity_logs
		WHERE `+hudCompletedSuccessWhere+`
		  AND (session_id = ? OR json_extract(extra_metadata_json, '$.parent_session_id') = ?)
	`, conversationID, conversationID)
	if err != nil {
		return out
	}
	defer rows.Close()

	var (
		ttftSum, durSum     int64
		ttftCount, durCount int
		tpsSum              float64
		tpsCount            int
	)
	for rows.Next() {
		var (
			rowSessionID, compState, modelID, identityJSON, extraJSON string
			isSubagentInt                                             int
			isOfficial                                                bool
			inTok, outTok, cacheRead, cacheWrite, reas                int
			durMs, ttftMs                                             sql.NullInt64
			tps                                                       sql.NullFloat64
		)
		if err := rows.Scan(
			&rowSessionID, &isSubagentInt, &compState,
			&modelID, &isOfficial, &identityJSON, &extraJSON,
			&inTok, &outTok, &cacheRead, &cacheWrite, &reas,
			&durMs, &ttftMs, &tps,
		); err != nil {
			continue
		}
		out.TotalCostUSD += s.estimateHUDActivityCostWithIdentity(modelID, isOfficial, identityJSON, extraJSON, inTok, outTok, cacheRead, cacheWrite, reas)
		if inTok > 0 {
			out.InputTokens += int64(inTok)
		}
		if outTok > 0 {
			out.OutputTokens += int64(outTok)
		}
		if cacheRead > 0 {
			out.CacheReadTokens += int64(cacheRead)
		}
		if cacheWrite > 0 {
			out.CacheWriteTokens += int64(cacheWrite)
		}
		if reas > 0 {
			out.ReasoningTokens += int64(reas)
		}
		out.TotalTokens += int64(inTok) + int64(outTok) + int64(cacheRead) + int64(cacheWrite)

		if rowSessionID == conversationID && isSubagentInt == 0 && !isAuxiliaryHUDCompressionState(compState) {
			out.RequestCount++
			if ttftMs.Valid && ttftMs.Int64 > 0 {
				ttftSum += ttftMs.Int64
				ttftCount++
			}
			if durMs.Valid && durMs.Int64 > 0 {
				durSum += durMs.Int64
				durCount++
			}
			if tps.Valid && tps.Float64 > 0 {
				tpsSum += tps.Float64
				tpsCount++
			}
		}
	}
	if ttftCount > 0 {
		v := int64(math.Round(float64(ttftSum) / float64(ttftCount)))
		out.AvgFirstTokenMs = &v
	}
	if durCount > 0 {
		v := int64(math.Round(float64(durSum) / float64(durCount)))
		out.AvgDurationMs = &v
	}
	if tpsCount > 0 {
		v := math.Round((tpsSum/float64(tpsCount))*10) / 10
		out.AvgTPS = &v
	}
	return out
}

func (s *StudioService) estimateHUDActivityCost(
	modelID string,
	isOfficial bool,
	extraJSON string,
	inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok int,
) float64 {
	return s.estimateHUDActivityCostWithIdentity(modelID, isOfficial, "", extraJSON, inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok)
}

func (s *StudioService) estimateHUDActivityCostWithIdentity(
	modelID string,
	isOfficial bool,
	identityJSON string,
	extraJSON string,
	inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok int,
) float64 {
	if extraJSON != "" {
		var meta map[string]any
		if json.Unmarshal([]byte(extraJSON), &meta) == nil {
			if rawCost, ok := meta["cost_usd"]; ok {
				if val, ok := rawCost.(float64); ok && val > 0 {
					return val
				}
			}
		}
	}
	trimmedModel := strings.TrimSpace(modelID)
	if trimmedModel == "" || s.pricingCatalog == nil {
		return 0
	}
	snap := s.pricingCatalog.Snapshot()
	if snap == nil {
		return 0
	}
	var identity *model.ActivityModelIdentity
	if strings.TrimSpace(identityJSON) != "" {
		var parsed model.ActivityModelIdentity
		if json.Unmarshal([]byte(identityJSON), &parsed) == nil {
			identity = &parsed
		}
	}
	keys := store.UsagePriceKeys(trimmedModel, isOfficial, identity)
	est := snap.EstimateCostWithKeys(keys, int64(inTok), int64(outTok), int64(cacheReadTok), int64(cacheWriteTok), int64(reasoningTok))
	if est.Matched && est.CostUSD > 0 {
		return est.CostUSD
	}
	return 0
}

func defaultHUDErrorHint(status string, statusCode int) string {
	switch status {
	case "rate_limited":
		return "请求触发限流 (429)"
	case "context_overflow":
		return "输入超出模型上下文物理上限"
	case "quota_exhausted":
		return "当前账号配额已耗尽"
	case "auth_error":
		return "上游鉴权失败，请检查账号凭据"
	case "service_unavailable":
		return "上游服务暂时过载或不可用"
	case "network_error":
		return "上游网络连接或响应超时"
	case "canceled":
		return "当前请求已被取消"
	default:
		if statusCode >= 400 {
			return fmt.Sprintf("请求异常 (%d)", statusCode)
		}
		return ""
	}
}

func truncateHUDErrorText(s string) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if clean == "" {
		return ""
	}
	runes := []rune(clean)
	if len(runes) > 80 {
		return string(runes[:79]) + "…"
	}
	return clean
}

func isAuxiliaryHUDCompressionState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "terminal_classifier",
		"title_generation",
		"chapter_title",
		"agent_monitoring",
		"web_search",
		"compression_task":
		return true
	default:
		return false
	}
}

func nullInt64Ptr(v sql.NullInt64) (*int, int) {
	if !v.Valid {
		return nil, 0
	}
	iv := int(v.Int64)
	return &iv, iv
}
