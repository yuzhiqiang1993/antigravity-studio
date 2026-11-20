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

func hudActivitySucceeded(log model.ActivityLog) bool {
	return log.StatusCode >= 200 && log.StatusCode < 400 &&
		strings.TrimSpace(hudStringPtrVal(log.ErrorSource)) == "" &&
		strings.TrimSpace(hudStringPtrVal(log.ErrorMessage)) == ""
}

func hudStringPtrVal(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func hudLocalizedText(lang, zh, en string) string {
	if model.IsEnglishLanguage(lang) {
		return en
	}
	return zh
}

func (s *StudioService) queryHUDGatewaySession(
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) (*model.ComposerHUDMetrics, hudSessionAggregates, bool) {
	if s == nil || s.activityStore == nil || convID == "" {
		return nil, hudSessionAggregates{}, false
	}
	db := s.activityStore.DB()
	if db == nil {
		return nil, hudSessionAggregates{}, false
	}
	agg := s.queryConversationSessionAggregates(ctx, db, convID)

	list, err := s.activityStore.ListRecentSessionActivity(ctx, convID)
	if err != nil || len(list) == 0 {
		return nil, agg, false
	}

	latest := list[0]
	status := "ok"
	errorHint := ""
	if !hudActivitySucceeded(latest) {
		status = host.ClassifyHUDErrorStatus(latest.StatusCode, hudStringPtrVal(latest.ErrorSource), hudStringPtrVal(latest.ErrorMessage))
		errorHint = truncateHUDErrorText(hudStringPtrVal(latest.ErrorMessage))
		if errorHint == "" {
			errorHint = defaultHUDErrorHint(status, latest.StatusCode, lang)
		}
	}

	var successRow *model.ActivityLog
	for i := range list {
		if hudActivitySucceeded(list[i]) {
			successRow = &list[i]
			break
		}
	}

	anchor := latest
	hasUsage := false
	if successRow != nil {
		anchor = *successRow
		hasUsage = true
	}

	inVal := int(hudIntPtrVal(anchor.InputTokens))
	outVal := int(hudIntPtrVal(anchor.OutputTokens))
	crVal := int(hudIntPtrVal(anchor.CacheReadTokens))
	cwVal := int(hudIntPtrVal(anchor.CacheWriteTokens))
	reasVal := int(hudIntPtrVal(anchor.ReasoningTokens))

	var durPtr *int64
	if anchor.DurationMs > 0 {
		v := anchor.DurationMs
		durPtr = &v
	}
	var ttftPtr *int64
	if anchor.FirstTokenMs != nil && *anchor.FirstTokenMs > 0 {
		ttftPtr = anchor.FirstTokenMs
	}
	var tpsPtr *float64
	if anchor.TokensPerSecond != nil && *anchor.TokensPerSecond > 0 {
		tpsPtr = anchor.TokensPerSecond
	}

	modelID, identityJSON, extraJSON := hudStringPtrVal(anchor.ModelID), hudStringPtrVal(anchor.ModelIdentityJSON), hudStringPtrVal(anchor.ExtraMetadataJSON)
	costUSD := s.estimateHUDActivityCostWithIdentity(modelID, anchor.IsOfficialPassthrough, identityJSON, extraJSON, inVal, outVal, crVal, cwVal, reasVal)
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
	quotaBadge := s.resolveHUDQuotaBadge(hudStringPtrVal(anchor.RoutedAccountID), hudStringPtrVal(anchor.RoutedAccountEmail), anchor.IsOfficialPassthrough, modelID)

	srcLabel := hudLocalizedText(lang, "网关实时", "Gateway Live")
	perf := &model.ComposerHUDPerfMetrics{
		FirstTokenMs:       ttftPtr,
		TokensPerSecond:    tpsPtr,
		DurationMs:         durPtr,
		InputTokens:        anchor.InputTokens,
		OutputTokens:       anchor.OutputTokens,
		CacheReadTokens:    anchor.CacheReadTokens,
		CacheWriteTokens:   anchor.CacheWriteTokens,
		ReasoningTokens:    anchor.ReasoningTokens,
		EstimatedCostUsd:   costUSD,
		SessionCostUsd:     sessionCostUSD,
		SessionTotalTokens: sessionTotalTokens,
		QuotaBadge:         quotaBadge,
		ModelID:            strings.TrimSpace(modelID),
		Status:             status,
		ErrorHint:          errorHint,
		Timestamp:          anchor.Timestamp,
		LogID:              anchor.ID,
		Scope:              "conversation",
		SourceKind:         "gateway",
		SourceLabel:        srcLabel,
	}
	applySessionPerfFallback(perf, agg, true)
	applySessionAggregatesToPerf(perf, agg, 0)

	var cb *model.ContextBreakdown
	if extraJSON != "" {
		var meta struct {
			ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
		}
		if json.Unmarshal([]byte(extraJSON), &meta) == nil {
			cb = meta.ContextBreakdown
		}
	}

	usedTokens := int64(inVal) + int64(crVal) + int64(cwVal)

	var stepsCount int
	_ = db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM activity_logs
		WHERE `+hudCompletedSuccessWhere+` AND session_id = ?
		  AND lower(coalesce(compression_state, '')) <> 'prompt_optimize'
		  AND NOT (lower(coalesce(compression_state, '')) = 'title_generation' AND (lower(coalesce(path, '')) = '/studio/session-title' OR (json_valid(extra_metadata_json) AND lower(coalesce(json_extract(extra_metadata_json, '$.purpose_subtype'), '')) = 'studio_session_title')))
	`, convID).Scan(&stepsCount)

	var ctxMetrics *model.ComposerHUDContextMetrics
	if usedTokens > 0 || cb != nil {
		hasUsage = true
		ctxMetrics = s.buildGatewayContextMetrics(strings.TrimSpace(modelID), srcLabel, usedTokens, cb, stepsCount, domLimit)
	}

	routing := s.buildComposerHUDRoutingFromActivity(latest, anchor, list, quotaBadge, lang)

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "gateway",
		SourceLabel:    srcLabel,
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
		  AND lower(coalesce(compression_state, '')) <> 'prompt_optimize'
		  AND NOT (lower(coalesce(compression_state, '')) = 'title_generation' AND (lower(coalesce(path, '')) = '/studio/session-title' OR (json_valid(extra_metadata_json) AND lower(coalesce(json_extract(extra_metadata_json, '$.purpose_subtype'), '')) = 'studio_session_title')))
		  AND (session_id = ? OR (json_valid(extra_metadata_json) AND json_extract(extra_metadata_json, '$.parent_session_id') = ?))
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
	// 优先按当前生效费率快照（含最新目录与用户 PricingOverrides）实时重算，
	// 使免费/自定义单价/目录更新立即反映在 HUD；仅当当前快照无匹配时才回退历史落盘费用。
	trimmedModel := strings.TrimSpace(modelID)
	if trimmedModel != "" {
		if snap := s.currentPricingSnapshot(); snap != nil {
			var identity *model.ActivityModelIdentity
			if strings.TrimSpace(identityJSON) != "" {
				var parsed model.ActivityModelIdentity
				if json.Unmarshal([]byte(identityJSON), &parsed) == nil {
					identity = &parsed
				}
			}
			keys := store.UsagePriceKeys(trimmedModel, isOfficial, identity)
			est := snap.EstimateCostWithKeys(keys, int64(inTok), int64(outTok), int64(cacheReadTok), int64(cacheWriteTok), int64(reasoningTok))
			if est.Matched {
				if est.CostUSD > 0 {
					return est.CostUSD
				}
				return 0
			}
		}
	}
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
	return 0
}

func defaultHUDErrorHint(status string, statusCode int, lang string) string {
	isEn := model.IsEnglishLanguage(lang)
	switch status {
	case "rate_limited":
		return hudLocalizedText(lang, "请求触发限流 (429)", "Rate limited (429)")
	case "context_overflow":
		return hudLocalizedText(lang, "输入超出模型上下文物理上限", "Input exceeds model context limit")
	case "quota_exhausted":
		return hudLocalizedText(lang, "当前账号配额已耗尽", "Current account quota exhausted")
	case "auth_error":
		return hudLocalizedText(lang, "上游鉴权失败，请检查账号凭据", "Upstream authentication failed, check credentials")
	case "service_unavailable":
		return hudLocalizedText(lang, "上游服务暂时过载或不可用", "Upstream service overloaded or unavailable")
	case "network_error":
		return hudLocalizedText(lang, "上游网络连接或响应超时", "Upstream network error or response timeout")
	case "canceled":
		return hudLocalizedText(lang, "当前请求已被取消", "Request canceled")
	default:
		if statusCode >= 400 {
			if isEn {
				return fmt.Sprintf("Request error (%d)", statusCode)
			}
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
		"compression_task",
		"prompt_optimize":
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
