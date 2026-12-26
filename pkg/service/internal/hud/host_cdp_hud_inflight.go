package hud

import (
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
)

func snapshotActiveInFlightSessions(proxyServer *proxy.Server) []model.ActiveSessionNodeState {
	if proxyServer == nil {
		return nil
	}
	reg := proxyServer.GetInFlightRegistry()
	if reg == nil {
		return nil
	}
	return reg.GetActiveSessions()
}

func findActiveInFlightSession(proxyServer *proxy.Server, convID string) *model.ActiveSessionNodeState {
	if proxyServer == nil || convID == "" {
		return nil
	}
	return findActiveInFlightSessionFrom(snapshotActiveInFlightSessions(proxyServer), convID)
}

func skipHUDInFlightAction(kind string) bool {
	return kind == "prompt_optimize" || kind == "prompt_prediction" || kind == "title_generation"
}

func findActiveInFlightSessionFrom(sessions []model.ActiveSessionNodeState, convID string) *model.ActiveSessionNodeState {
	if convID == "" || len(sessions) == 0 {
		return nil
	}
	var retiringMatch *model.ActiveSessionNodeState
	for i := range sessions {
		sess := &sessions[i]
		if skipHUDInFlightAction(sess.ActionKind) {
			continue
		}
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		if sess.IsSubagent && strings.Contains(sess.SessionID, "::") {
			continue
		}
		if id, ok := model.NormalizeConversationID(sess.SessionID); ok && id == convID {
			if !sess.IsRetiring {
				copySess := *sess
				return &copySess
			}
			if retiringMatch == nil {
				copySess := *sess
				retiringMatch = &copySess
			}
		}
	}
	return retiringMatch
}

func applyInFlightHUDMetrics(
	s *Deps,
	base *model.ComposerHUDMetrics,
	sessionAgg hudSessionAggregates,
	sess *model.ActiveSessionNodeState,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
	nowMs int64,
) *model.ComposerHUDMetrics {
	if sess == nil {
		base.UpdatedAt = nowMs
		return base
	}
	actionKind, actionLabel, actionTarget := model.ResolveSessionActionLabelForLang(sess, lang)
	isCompletedRetiring := sess.IsRetiring && sess.FlowPhase == model.PhaseCompleted
	isAuxLive := model.IsAuxiliaryActionKind(actionKind)
	if isAuxLive && isCompletedRetiring && base != nil {
		base.UpdatedAt = nowMs
		return base
	}
	if isCompletedRetiring && isRetiringGatewayBaseSynced(base, sess) {
		base.UpdatedAt = nowMs
		return base
	}

	status, sourceLabel, modelID := resolveInFlightHUDHeader(base, sess, isCompletedRetiring, &actionKind, &actionLabel, &actionTarget, lang)

	var prevCtx *model.ComposerHUDContextMetrics
	var prevPerf *model.ComposerHUDPerfMetrics
	if base != nil {
		prevCtx = base.Context
		prevPerf = base.Performance
	}

	ctxMetrics := inFlightHUDContext(s, base, sess, isAuxLive && !isCompletedRetiring, modelID, sourceLabel, domLimit)

	var perf model.ComposerHUDPerfMetrics
	if prevPerf != nil {
		perf = *prevPerf
	}
	perf.Scope = "conversation"
	perf.SourceKind = "gateway"
	perf.SourceLabel = sourceLabel
	perf.Status = status
	perf.ActionKind = actionKind
	perf.ActionLabel = actionLabel
	if !isCompletedRetiring {
		perf.ActionStartedAtMs = sess.ActionStartedAtMs
	} else {
		perf.ActionStartedAtMs = 0
	}
	perf.ActionTarget = actionTarget
	perf.ErrorHint = ""
	perf.Timestamp = nowMs
	if modelID != "" {
		perf.ModelID = modelID
	}
	effectiveAgg, prevStepsCount := inFlightHUDAggregates(sessionAgg, prevPerf, prevCtx)
	applyInFlightTiming(s.ProxyServer, &perf, sess, isCompletedRetiring, nowMs)
	if !isCompletedRetiring {
		applySessionPerfFallback(&perf, effectiveAgg, false)
	} else {
		applySessionPerfFallback(&perf, sessionAgg, true)
		if perf.FirstTokenMs == nil || perf.DurationMs == nil || perf.TokensPerSecond == nil {
			applySessionPerfFallback(&perf, effectiveAgg, false)
		}
	}
	applySessionAggregatesToPerf(&perf, effectiveAgg, prevStepsCount)
	applyInFlightUsage(s.ProxyServer, &perf, sess, modelID, isCompletedRetiring, lang)

	var routing *model.ComposerHUDRoutingMetrics
	if isAuxLive && !isCompletedRetiring && base != nil && base.Routing != nil {
		copyRouting := *base.Routing
		routing = &copyRouting
	} else {
		routing = BuildRoutingFromSession(s.Identities, sess, perf.QuotaBadge, lang)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "gateway",
		SourceLabel:    sourceLabel,
		Context:        ctxMetrics,
		Performance:    &perf,
		Routing:        routing,
		OptimizeStyle:  style,
		UpdatedAt:      nowMs,
	}
}

func isRetiringGatewayBaseSynced(base *model.ComposerHUDMetrics, sess *model.ActiveSessionNodeState) bool {
	if base == nil || base.SourceKind != "gateway" || sess == nil {
		return false
	}
	ctxSynced := sess.ContextTokens <= 0 || (base.Context != nil && base.Context.UsedTokens == sess.ContextTokens)
	outSynced := sess.TokenCount <= 0
	if !outSynced && base.Performance != nil {
		baseOut := hudIntPtrVal(base.Performance.OutputTokens)
		baseTurnTotal := hudIntPtrVal(base.Performance.InputTokens) +
			hudIntPtrVal(base.Performance.CacheReadTokens) +
			hudIntPtrVal(base.Performance.CacheWriteTokens) +
			baseOut +
			hudIntPtrVal(base.Performance.ReasoningTokens)
		outSynced = baseOut == sess.TokenCount || baseTurnTotal == sess.TokenCount
	}
	return ctxSynced && outSynced
}

func resolveInFlightHUDHeader(
	base *model.ComposerHUDMetrics,
	sess *model.ActiveSessionNodeState,
	isCompletedRetiring bool,
	actionKind, actionLabel, actionTarget *string,
	lang string,
) (status, sourceLabel, modelID string) {
	status = "streaming"
	sourceLabel = *actionLabel
	if isCompletedRetiring {
		status = "ok"
		sourceLabel = msgGatewayLive.Text(lang)
		*actionKind = ""
		*actionLabel = ""
		*actionTarget = ""
	}

	modelID = model.FirstNonEmptyTrimmed(
		sess.RuntimeModelID,
		sess.UpstreamModelID,
		sess.ResponseModelID,
		sess.RequestedModelID,
		sess.ModelName,
	)
	if modelID == "" && base != nil {
		if base.Context != nil && base.Context.ModelID != "" {
			modelID = base.Context.ModelID
		} else if base.Performance != nil && base.Performance.ModelID != "" {
			modelID = base.Performance.ModelID
		}
	}
	return status, sourceLabel, modelID
}

func inFlightHUDContext(s *Deps, base *model.ComposerHUDMetrics, sess *model.ActiveSessionNodeState, keepContext bool, modelID, sourceLabel string, domLimit int64) *model.ComposerHUDContextMetrics {
	var prevCtx *model.ComposerHUDContextMetrics
	if base != nil {
		prevCtx = base.Context
	}
	if keepContext && prevCtx != nil {
		copyCtx := *prevCtx
		copyCtx.SourceKind = "gateway"
		copyCtx.SourceLabel = sourceLabel
		return &copyCtx
	}
	candidates := hudInFlightModelIDs(sess, modelID)
	prevModelIDs := hudMetricsModelIDs(base)
	sameModel := modelID == "" || sameHUDWindowModelSet(prevModelIDs, candidates)

	if sess.ContextBreakdown != nil || sess.ContextTokens > 0 {
		stepsCount := 0
		if prevCtx != nil {
			stepsCount = prevCtx.StepsCount
		}
		ctxMetrics := buildGatewayContextMetricsWithCandidates(s.Identities, s.ConfigStore, s.CatalogProbe, modelID, candidates, sourceLabel, sess.ContextTokens, sess.ContextBreakdown, stepsCount, domLimit)
		if sameModel {
			inheritWorkingContextLimit(ctxMetrics, prevCtx, false, candidates, prevModelIDs)
		}
		return ctxMetrics
	}
	if prevCtx == nil {
		return nil
	}
	if sameModel {
		copyCtx := *prevCtx
		copyCtx.SourceKind = "gateway"
		copyCtx.SourceLabel = sourceLabel
		if modelID != "" {
			copyCtx.ModelID = modelID
		}
		return &copyCtx
	}
	// 会话中切换模型后本轮尚未返回 usage：保留当前已用上下文水位，按新模型重算窗口上限，避免误隐藏整块上下文。
	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfileCandidates(s.Identities, s.ConfigStore, s.CatalogProbe, candidates, 0, "", domLimit)
	remaining, usedPct := computeHUDContextPercent(prevCtx.UsedTokens, limitTokens)
	return &model.ComposerHUDContextMetrics{
		UsedTokens:           prevCtx.UsedTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        "total_only",
		SourceKind:           "gateway",
		SourceLabel:          sourceLabel,
		StepsCount:           prevCtx.StepsCount,
		ModelID:              modelID,
	}
}

func inFlightHUDAggregates(effectiveAgg hudSessionAggregates, prevPerf *model.ComposerHUDPerfMetrics, prevCtx *model.ComposerHUDContextMetrics) (hudSessionAggregates, int) {
	var prevStepsCount int
	if prevPerf != nil {
		prevStepsCount = prevPerf.SessionStepsCount
		if effectiveAgg.RequestCount == 0 && prevPerf.SessionRequestCount > 0 {
			effectiveAgg.RequestCount = prevPerf.SessionRequestCount
		}
		if effectiveAgg.AvgFirstTokenMs == nil {
			if prevPerf.SessionAvgFirstTokenMs != nil && *prevPerf.SessionAvgFirstTokenMs > 0 {
				v := *prevPerf.SessionAvgFirstTokenMs
				effectiveAgg.AvgFirstTokenMs = &v
			} else if prevPerf.FirstTokenMs != nil && *prevPerf.FirstTokenMs > 0 {
				v := *prevPerf.FirstTokenMs
				effectiveAgg.AvgFirstTokenMs = &v
			}
		}
		if effectiveAgg.AvgDurationMs == nil {
			if prevPerf.SessionAvgDurationMs != nil && *prevPerf.SessionAvgDurationMs > 0 {
				v := *prevPerf.SessionAvgDurationMs
				effectiveAgg.AvgDurationMs = &v
			} else if prevPerf.DurationMs != nil && *prevPerf.DurationMs > 0 {
				v := *prevPerf.DurationMs
				effectiveAgg.AvgDurationMs = &v
			}
		}
		if effectiveAgg.AvgTPS == nil {
			if prevPerf.SessionAvgTokensPerSecond != nil && *prevPerf.SessionAvgTokensPerSecond > 0 {
				v := *prevPerf.SessionAvgTokensPerSecond
				effectiveAgg.AvgTPS = &v
				effectiveAgg.SessionTpsEstimated = prevPerf.SessionTpsEstimated
			} else if prevPerf.TokensPerSecond != nil && *prevPerf.TokensPerSecond > 0 {
				v := *prevPerf.TokensPerSecond
				effectiveAgg.AvgTPS = &v
				effectiveAgg.SessionTpsEstimated = prevPerf.TpsEstimated
			}
		}
		if effectiveAgg.ExactTpsSamples == 0 && prevPerf.SessionExactTpsSamples > 0 && prevPerf.SessionExactP50Tps != nil {
			v := *prevPerf.SessionExactP50Tps
			effectiveAgg.ExactP50Tps = &v
			effectiveAgg.ExactTpsSamples = prevPerf.SessionExactTpsSamples
		}
		if effectiveAgg.EstimatedTpsSamples == 0 && prevPerf.SessionEstimatedTpsSamples > 0 && prevPerf.SessionEstimatedP50Tps != nil {
			v := *prevPerf.SessionEstimatedP50Tps
			effectiveAgg.EstimatedP50Tps = &v
			effectiveAgg.EstimatedTpsSamples = prevPerf.SessionEstimatedTpsSamples
		}
	}
	if prevStepsCount == 0 && prevCtx != nil && prevCtx.StepsCount > 0 {
		prevStepsCount = prevCtx.StepsCount
	}
	return effectiveAgg, prevStepsCount
}

func applyInFlightTiming(proxyServer *proxy.Server, perf *model.ComposerHUDPerfMetrics, sess *model.ActiveSessionNodeState, isCompletedRetiring bool, nowMs int64) {
	if sess.TimeToFirstTokenMs > 0 {
		ttft := sess.TimeToFirstTokenMs
		perf.FirstTokenMs = &ttft
		perf.FirstTokenFallbackUsed = false
	} else {
		perf.FirstTokenMs = nil
		perf.FirstTokenFallbackUsed = false
	}
	var startedAtMs, completedAtMs int64
	var timingOK bool
	if proxyServer != nil && sess.RequestID != "" {
		if reg := proxyServer.GetInFlightRegistry(); reg != nil {
			startedAtMs, completedAtMs, timingOK = reg.GetSessionTimingMillis(sess.RequestID)
		}
	}
	if !isCompletedRetiring {
		if !timingOK || startedAtMs <= 0 {
			if nowMs > 0 {
				if sess.ElapsedSeconds > 0 {
					startedAtMs = nowMs - int64(sess.ElapsedSeconds)*1000
				} else {
					startedAtMs = nowMs
				}
			}
		}
		elapsedMs := int64(0)
		if startedAtMs > 0 && nowMs > startedAtMs {
			elapsedMs = nowMs - startedAtMs
		}
		perf.StartedAtMs = startedAtMs
		perf.DurationMs = &elapsedMs
		perf.DurationFallbackUsed = false
	} else {
		perf.StartedAtMs = 0
		if timingOK && startedAtMs > 0 && completedAtMs >= startedAtMs {
			if completedDurMs := completedAtMs - startedAtMs; completedDurMs > 0 {
				perf.DurationMs = &completedDurMs
				perf.DurationFallbackUsed = false
			} else {
				perf.DurationMs = nil
				perf.DurationFallbackUsed = false
			}
		}
	}
	perf.GenerationDurationMs = nil
	perf.EndToEndTokensPerSecond = nil
	if sess.TokensPerSecond > 0 {
		tps := math.Round(sess.TokensPerSecond*10) / 10
		perf.TokensPerSecond = &tps
		perf.TpsFallbackUsed = false
		perf.TpsEstimated = !isCompletedRetiring
	} else {
		perf.TokensPerSecond = nil
		perf.TpsFallbackUsed = false
		perf.TpsEstimated = false
	}
}

func applyInFlightUsage(proxyServer *proxy.Server, perf *model.ComposerHUDPerfMetrics, sess *model.ActiveSessionNodeState, modelID string, isCompletedRetiring bool, lang string) {
	if sess.ContextTokens > 0 {
		perf.InputTokens = positiveInt64Ptr(sess.ContextTokens)
	}
	if sess.TokenCount > 0 {
		// CompleteSession 写入的 sess.TokenCount 是整轮 TotalTokens（含上下文输入），
		// 退场期必须剥离上下文输入，避免把输入 Token 覆写到本轮输出和会话输出累计。
		if isCompletedRetiring && sess.ContextTokens > 0 && sess.TokenCount >= sess.ContextTokens {
			estOut := sess.TokenCount - sess.ContextTokens
			if estOut > 0 {
				perf.OutputTokens = positiveInt64Ptr(estOut)
				perf.SessionOutputTokens += estOut
			}
			perf.SessionTotalTokens += sess.TokenCount
		} else {
			perf.OutputTokens = positiveInt64Ptr(sess.TokenCount)
			perf.SessionTotalTokens += sess.TokenCount
			perf.SessionOutputTokens += sess.TokenCount
		}
	}
	if quotaBadge := localizeHUDQuotaBadge(sess.QuotaBadgeText, lang); quotaBadge != "" {
		perf.QuotaBadge = quotaBadge
	} else if perf.QuotaBadge == "" {
		if q := resolveHUDQuotaBadge(proxyServer, sess.AccountID, sess.AccountEmail, sess.IsOfficial, modelID); q != "" {
			perf.QuotaBadge = localizeHUDQuotaBadge(q, lang)
		}
	}
}
