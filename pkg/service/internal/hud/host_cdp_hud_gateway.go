package hud

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

func loadOrQueryHUDGatewayData(
	s *Deps,
	ctx context.Context,
	convID string,
	pricingSnap *store.PricingCatalog,
) (agg hudSessionAggregates, list []model.ActivityLog, stepsCount int) {
	activityVer := s.ActivityStore.Version()
	pricingRev := ""
	if pricingSnap != nil {
		pricingRev = pricingSnap.Revision()
	}
	var identityRev uint64
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		identityRev = reg.IdentityRevision()
	}

	var cached bool
	agg, list, stepsCount, cached = s.HUD.loadL1SessionCache(convID, activityVer, pricingRev, identityRev)
	if cached {
		return agg, list, stepsCount
	}

	agg, aggOK := queryConversationSessionAggregatesWithPricing(s.ActivityStore, ctx, convID, pricingSnap)
	list, listErr := s.ActivityStore.ListRecentSessionActivity(ctx, convID)
	if listErr != nil || len(list) == 0 {
		if listErr == nil && aggOK && ctx.Err() == nil {
			s.HUD.storeL1SessionCache(convID, activityVer, pricingRev, identityRev, agg, nil, 0)
		}
		return agg, nil, 0
	}
	stepsCount, stepsErr := s.ActivityStore.CountHUDCompletedSteps(ctx, convID)
	if aggOK && stepsErr == nil && ctx.Err() == nil {
		s.HUD.storeL1SessionCache(convID, activityVer, pricingRev, identityRev, agg, list, stepsCount)
	}
	return agg, list, stepsCount
}

func QueryGatewaySession(
	s *Deps,
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) (*model.ComposerHUDMetrics, hudSessionAggregates, bool) {
	if s == nil || s.ActivityStore == nil || convID == "" {
		return nil, hudSessionAggregates{}, false
	}
	pricingSnap := s.currentPricingSnapshot()
	agg, list, stepsCount := loadOrQueryHUDGatewayData(s, ctx, convID, pricingSnap)
	if len(list) == 0 {
		return nil, agg, false
	}

	latest := list[0]
	anchor, hasUsage := hudGatewayUsageAnchor(list)
	perf, modelID, extraJSON, usedTokens := buildHUDPerfFromGatewayAnchor(s, pricingSnap, latest, anchor, &agg, lang)

	var cb *model.ContextBreakdown
	if extraJSON != "" {
		var meta struct {
			ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
		}
		if json.Unmarshal([]byte(extraJSON), &meta) == nil {
			cb = meta.ContextBreakdown
		}
	}

	routing := buildComposerHUDRoutingFromActivity(s.ProxyServer, latest, anchor, list, perf.QuotaBadge, lang)

	var ctxMetrics *model.ComposerHUDContextMetrics
	if usedTokens > 0 || cb != nil {
		hasUsage = true
		var candidates []string
		if routing != nil {
			candidates = []string{
				routing.UpstreamModelID,
				routing.RuntimeModelID,
				routing.ResponseModelID,
				routing.RequestedModelID,
				routing.DisplayModel,
			}
		}
		ctxMetrics = buildGatewayContextMetricsWithCandidates(s.ConfigStore, s.CatalogProbe, strings.TrimSpace(modelID), candidates, perf.SourceLabel, usedTokens, cb, stepsCount, domLimit)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "gateway",
		SourceLabel:    perf.SourceLabel,
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        routing,
		OptimizeStyle:  style,
	}, agg, hasUsage
}

func buildHUDPerfFromGatewayAnchor(
	s *Deps,
	pricingSnap *store.PricingCatalog,
	latest model.ActivityLog,
	anchor model.ActivityLog,
	agg *hudSessionAggregates,
	lang string,
) (*model.ComposerHUDPerfMetrics, string, string, int64) {
	status, errorHint := hudGatewayStatus(latest, lang)
	inVal := int(hudIntPtrVal(anchor.InputTokens))
	outVal := int(hudIntPtrVal(anchor.OutputTokens))
	crVal := int(hudIntPtrVal(anchor.CacheReadTokens))
	cwVal := int(hudIntPtrVal(anchor.CacheWriteTokens))
	reasVal := int(hudIntPtrVal(anchor.ReasoningTokens))

	durPtr, ttftPtr, genDurPtr, tpsPtr, tpsEstimated, e2eTpsPtr := hudActivityTiming(anchor)
	modelID, identityJSON, extraJSON := hudStringPtrVal(anchor.ModelID), hudStringPtrVal(anchor.ModelIdentityJSON), hudStringPtrVal(anchor.ExtraMetadataJSON)
	costUSD := estimateHUDActivityCostFromSnapshot(pricingSnap, modelID, anchor.IsOfficialPassthrough, identityJSON, extraJSON, inVal, outVal, crVal, cwVal, reasVal)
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
	quotaBadge := resolveHUDQuotaBadge(s.ProxyServer, hudStringPtrVal(anchor.RoutedAccountID), hudStringPtrVal(anchor.RoutedAccountEmail), anchor.IsOfficialPassthrough, modelID)
	srcLabel := model.LocalizedText(lang, "网关实时", "Gateway Live")
	perf := &model.ComposerHUDPerfMetrics{
		FirstTokenMs:            ttftPtr,
		TokensPerSecond:         tpsPtr,
		TpsEstimated:            tpsEstimated,
		GenerationDurationMs:    genDurPtr,
		EndToEndTokensPerSecond: e2eTpsPtr,
		DurationMs:              durPtr,
		InputTokens:             anchor.InputTokens,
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
	applySessionPerfFallback(perf, *agg, true)
	applySessionAggregatesToPerf(perf, *agg, 0)
	usedTokens := int64(inVal) + int64(crVal) + int64(cwVal)
	return perf, modelID, extraJSON, usedTokens
}

func hudGatewayStatus(latest model.ActivityLog, lang string) (string, string) {
	status := "ok"
	errorHint := ""
	if !hudActivitySucceeded(latest) {
		status = sessionrpc.ClassifyHUDErrorStatus(latest.StatusCode, hudStringPtrVal(latest.ErrorSource), hudStringPtrVal(latest.ErrorMessage))
		errorHint = truncateHUDErrorText(hudStringPtrVal(latest.ErrorMessage))
		if errorHint == "" {
			errorHint = defaultHUDErrorHint(status, latest.StatusCode, lang)
		}
	}
	return status, errorHint
}

func hudGatewayUsageAnchor(list []model.ActivityLog) (model.ActivityLog, bool) {
	for i := range list {
		if hudActivitySucceeded(list[i]) {
			return list[i], true
		}
	}
	return list[0], false
}

func hudActivityTiming(anchor model.ActivityLog) (durPtr, ttftPtr, genDurPtr *int64, tpsPtr *float64, tpsEstimated bool, e2eTpsPtr *float64) {
	if anchor.DurationMs > 0 {
		v := anchor.DurationMs
		durPtr = &v
	}
	if anchor.FirstTokenMs != nil && *anchor.FirstTokenMs > 0 {
		ttftPtr = anchor.FirstTokenMs
	} else if anchor.FirstTextMs != nil && *anchor.FirstTextMs > 0 {
		ttftPtr = anchor.FirstTextMs
	}
	ver := int(hudIntPtrVal(anchor.SpeedMetricsVersion))
	reason := hudStringPtrVal(anchor.SpeedUnmeasurableReason)
	extraJSON := hudStringPtrVal(anchor.ExtraMetadataJSON)
	outVal := int(hudIntPtrVal(anchor.OutputTokens))
	reasVal := int(hudIntPtrVal(anchor.ReasoningTokens))
	if anchor.TokensPerSecond != nil && store.IsActivityGenerationTpsValid(ver, reason, *anchor.TokensPerSecond) {
		tps := math.Round(*anchor.TokensPerSecond*10) / 10
		tpsPtr = &tps
		tpsEstimated = store.IsActivitySpeedEstimated(
			extraJSON,
			reasVal,
			int(hudIntPtrVal(anchor.FirstChunkPerformanceTokens)),
			anchor.IsOfficialPassthrough,
			hudStringPtrVal(anchor.ToolCallName),
		)
		if anchor.GenerationDurationMs != nil && *anchor.GenerationDurationMs > 0 {
			g := *anchor.GenerationDurationMs
			genDurPtr = &g
		}
	}
	if e2e, ok := store.ResolveActivityEndToEndTps(outVal, reasVal, anchor.DurationMs, extraJSON); ok {
		rounded := math.Round(e2e*10) / 10
		e2eTpsPtr = &rounded
	}
	return durPtr, ttftPtr, genDurPtr, tpsPtr, tpsEstimated, e2eTpsPtr
}

func queryConversationSessionAggregates(activityStore *store.ActivityStore, pricing PricingProvider, ctx context.Context, conversationID string) hudSessionAggregates {
	var snap *store.PricingCatalog
	if pricing != nil {
		snap = pricing.CurrentSnapshot()
	}
	agg, _ := queryConversationSessionAggregatesWithPricing(activityStore, ctx, conversationID, snap)
	return agg
}

func queryConversationSessionAggregatesWithPricing(activityStore *store.ActivityStore, ctx context.Context, conversationID string, pricingSnap *store.PricingCatalog) (hudSessionAggregates, bool) {
	var out hudSessionAggregates
	if activityStore == nil || conversationID == "" {
		return out, false
	}
	rows, err := activityStore.ListConversationHUDActivityRows(ctx, conversationID)
	if err != nil {
		return out, false
	}

	var (
		ttftSum, durSum     int64
		ttftCount, durCount int
		exactTpsList        []float64
		estTpsList          []float64
	)
	for _, row := range rows {
		out.TotalCostUSD += estimateHUDActivityCostFromSnapshot(
			pricingSnap,
			row.ModelID,
			row.IsOfficialPassthrough,
			row.ModelIdentityJSON,
			row.ExtraMetadataJSON,
			row.InputTokens,
			row.OutputTokens,
			row.CacheReadTokens,
			row.CacheWriteTokens,
			row.ReasoningTokens,
		)
		if row.InputTokens > 0 {
			out.InputTokens += int64(row.InputTokens)
		}
		if row.OutputTokens > 0 {
			out.OutputTokens += int64(row.OutputTokens)
		}
		if row.CacheReadTokens > 0 {
			out.CacheReadTokens += int64(row.CacheReadTokens)
		}
		if row.CacheWriteTokens > 0 {
			out.CacheWriteTokens += int64(row.CacheWriteTokens)
		}
		if row.ReasoningTokens > 0 {
			out.ReasoningTokens += int64(row.ReasoningTokens)
		}
		out.TotalTokens += int64(row.InputTokens) + int64(row.OutputTokens) + int64(row.CacheReadTokens) + int64(row.CacheWriteTokens)

		if row.SessionID == conversationID && !row.IsSubagent && !isAuxiliaryHUDCompressionState(row.CompressionState) {
			out.RequestCount++
			if row.FirstTokenMs != nil && *row.FirstTokenMs > 0 {
				ttftSum += *row.FirstTokenMs
				ttftCount++
			}
			if row.DurationMs != nil && *row.DurationMs > 0 {
				durSum += *row.DurationMs
				durCount++
			}
			if row.TokensPerSecond != nil && store.IsActivityGenerationTpsValid(row.SpeedMetricsVersion, row.SpeedUnmeasurableReason, *row.TokensPerSecond) {
				if store.IsActivitySpeedEstimated(row.ExtraMetadataJSON, row.ReasoningTokens, row.FirstChunkTokens, row.IsOfficialPassthrough, row.ToolCallName) {
					estTpsList = append(estTpsList, *row.TokensPerSecond)
				} else {
					exactTpsList = append(exactTpsList, *row.TokensPerSecond)
				}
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
	out.ExactTpsSamples = len(exactTpsList)
	if p50, ok := store.MedianFloat64(exactTpsList); ok {
		rounded := math.Round(p50*10) / 10
		out.ExactP50Tps = &rounded
	}
	out.EstimatedTpsSamples = len(estTpsList)
	if p50, ok := store.MedianFloat64(estTpsList); ok {
		rounded := math.Round(p50*10) / 10
		out.EstimatedP50Tps = &rounded
	}
	if primary, isEst := store.PrimarySplitP50Tps(out.ExactP50Tps, out.ExactTpsSamples, out.EstimatedP50Tps, out.EstimatedTpsSamples); primary != nil {
		v := *primary
		out.AvgTPS = &v
		out.SessionTpsEstimated = isEst
	}
	return out, true
}

func estimateHUDActivityCost(
	pricing PricingProvider,
	modelID string,
	isOfficial bool,
	extraJSON string,
	inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok int,
) float64 {
	return EstimateActivityCostWithIdentity(pricing, modelID, isOfficial, "", extraJSON, inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok)
}

// EstimateSessionDBRowCost 用会话库行计价。OutputTotal 已含思考 Token，这里传 OutputText，避免和 reasoning 重复结算。
func EstimateSessionDBRowCost(pricing PricingProvider, row session.SessionDBGenRow) float64 {
	return estimateHUDActivityCost(
		pricing,
		row.ModelID,
		true,
		"",
		int(row.InputTokens),
		int(row.OutputText),
		int(row.CacheRead),
		int(row.CacheWrite),
		int(row.Reasoning),
	)
}

func EstimateActivityCostWithIdentity(
	pricing PricingProvider,
	modelID string,
	isOfficial bool,
	identityJSON string,
	extraJSON string,
	inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok int,
) float64 {
	var snap *store.PricingCatalog
	if pricing != nil {
		snap = pricing.CurrentSnapshot()
	}
	return estimateHUDActivityCostFromSnapshot(snap, modelID, isOfficial, identityJSON, extraJSON, inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok)
}

func estimateHUDActivityCostFromSnapshot(
	snap *store.PricingCatalog,
	modelID string,
	isOfficial bool,
	identityJSON string,
	extraJSON string,
	inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok int,
) float64 {
	// 优先按当前生效费率快照（含最新目录与用户 PricingOverrides）实时重算，
	// 使免费/自定义单价/目录更新立即反映在 HUD；仅当当前快照无匹配时才回退历史落盘费用。
	trimmedModel := strings.TrimSpace(modelID)
	if trimmedModel != "" && snap != nil {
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
		return model.LocalizedText(lang, "请求触发限流 (429)", "Rate limited (429)")
	case "context_overflow":
		return model.LocalizedText(lang, "输入超出模型上下文物理上限", "Input exceeds model context limit")
	case "quota_exhausted":
		return model.LocalizedText(lang, "当前账号配额已耗尽", "Current account quota exhausted")
	case "auth_error":
		return model.LocalizedText(lang, "上游鉴权失败，请检查账号凭据", "Upstream authentication failed, check credentials")
	case "service_unavailable":
		return model.LocalizedText(lang, "上游服务暂时过载或不可用", "Upstream service overloaded or unavailable")
	case "network_error":
		return model.LocalizedText(lang, "上游网络连接或响应超时", "Upstream network error or response timeout")
	case "canceled":
		return model.LocalizedText(lang, "当前请求已被取消", "Request canceled")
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
	return model.IsAuxiliaryCompressionState(strings.ToLower(strings.TrimSpace(state)))
}
