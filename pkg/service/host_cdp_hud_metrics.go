package service

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

var hudDOMContextWindowPattern = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*([kKmM])$`)

func (s *StudioService) buildComposerHUDMetrics(
	ctx context.Context,
	hostType model.HostType,
	conversationID string,
	domContextWindow string,
	domModelLabel string,
) *model.ComposerHUDMetrics {
	if ctx == nil {
		ctx = context.Background()
	}
	style := s.currentOptimizeStyle()
	optModel := s.currentOptimizeModel()
	lang := s.currentHUDLanguage()
	nowMs := time.Now().UnixMilli()
	convID, ok := normalizeHUDConversationID(conversationID)
	if !ok || convID == "" {
		out := buildEmptyComposerHUDMetrics("", style, lang, nowMs)
		out.OptimizeModel = optModel
		return out
	}

	domLimit := parseDOMContextWindow(domContextWindow)
	inFlight := s.findActiveInFlightSession(convID)
	hostDirect := inFlight == nil && s.isHUDHostDirect(ctx, hostType, convID)
	base, sessionAgg := s.resolveCommittedComposerHUDMetrics(ctx, hostType, convID, style, domLimit, inFlight != nil && !inFlight.IsRetiring, hostDirect, lang)
	if inFlight == nil && (hostDirect || isPassiveDirectHUDSnapshot(base)) {
		s.applyDirectHostHUDOverride(ctx, hostType, convID, base, domModelLabel, domLimit, lang)
	}
	out := base
	if inFlight != nil {
		if inFlight.ActionKind == "local_tool" {
			out = s.applyLocalStepHUDMetrics(base, inFlight, convID, lang, nowMs)
		} else {
			out = s.applyInFlightHUDMetrics(base, sessionAgg, inFlight, convID, style, domLimit, lang, nowMs)
		}
	} else if out != nil {
		var lastTs, lastEndMs int64
		if out.Performance != nil {
			lastTs = out.Performance.Timestamp
			lastEndMs = lastTs
			if out.Performance.DurationMs != nil && *out.Performance.DurationMs > 0 {
				lastEndMs += *out.Performance.DurationMs
			}
		}
		if step, _, _, ok := s.findValidLocalLiveStep(convID, lastTs, lastEndMs, true, nowMs); ok && step != nil {
			actionKind, toolName, actionLabel, actionTarget := resolveLocalStepActionForLang(step, lang)
			localSess := model.ActiveSessionNodeState{
				SessionID:      convID,
				ActionKind:     actionKind,
				ActionLabel:    actionLabel,
				ToolCallName:   toolName,
				ActionTarget:   actionTarget,
				ElapsedSeconds: int(max(0, nowMs-step.StartedAtMs) / 1000),
			}
			out = s.applyLocalStepHUDMetrics(base, &localSess, convID, lang, nowMs)
		}
	}
	subagents, inFlightSubTokens := s.collectHUDSubagentsSummary(ctx, convID, nowMs, lang)
	out.Subagents = subagents
	if out.Performance != nil && inFlightSubTokens > 0 {
		out.Performance.SessionTotalTokens += inFlightSubTokens
		out.Performance.SessionOutputTokens += inFlightSubTokens
	}
	out.Language = lang
	out.OptimizeModel = optModel
	out.UpdatedAt = nowMs
	return out
}

func (s *StudioService) resolveCommittedComposerHUDMetrics(
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	skipSlowRPC bool,
	hostDirect bool,
	lang string,
) (*model.ComposerHUDMetrics, hudSessionAggregates) {
	// 1. 查询 L1（Gateway activity_logs）与本地 L2b（conversations/<id>.db）头部时间戳，防止在切换直连或停用网关后仍返回过期缓存。
	l1Metrics, l1Agg, l1HasUsage := s.queryHUDGatewaySession(ctx, convID, style, domLimit, lang)
	var dbDetail session.SessionDBHUDDetail
	var dbOK bool
	nowMs := time.Now().UnixMilli()
	if skipSlowRPC && !hostDirect && l1Metrics != nil && l1HasUsage {
		if cachedDetail, cachedOK, hit := s.hud.loadStreamingDBCache(convID, nowMs); hit {
			dbDetail, dbOK = cachedDetail, cachedOK
		} else {
			dbDetail, dbOK = s.readSessionDBHUDDetail(convID)
			s.hud.storeStreamingDBCache(convID, nowMs, dbDetail, dbOK)
		}
	} else {
		dbDetail, dbOK = s.readSessionDBHUDDetail(convID)
		s.hud.storeStreamingDBCache(convID, nowMs, dbDetail, dbOK)
	}
	l1Stale := isHUDGatewaySnapshotStale(l1Metrics, dbDetail, dbOK, hostDirect)

	dbSteps := 0
	if dbOK {
		if dbDetail.StepCount > 0 {
			dbSteps = dbDetail.StepCount
		} else {
			dbSteps = len(dbDetail.Rows)
		}
		if len(dbDetail.Rows) > l1Agg.RequestCount {
			l1Agg.RequestCount = len(dbDetail.Rows)
		}
	}

	if l1Metrics != nil && l1HasUsage && !l1Stale && !hostDirect {
		if l1Metrics.Context != nil && dbOK && (dbDetail.StepCount > 0 || l1Metrics.Context.StepsCount == 0) {
			l1Metrics.Context.StepsCount = dbSteps
		}
		if dbOK {
			applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, dbSteps)
		}
		return l1Metrics, l1Agg
	}

	// 2. 查询 L2a（宿主语言服务 ConnectRPC GetCascadeTrajectoryGeneratorMetadata）。
	if !skipSlowRPC {
		if l2aMetrics := s.queryHUDCascadeRPCSnapshot(ctx, hostType, convID, style, domLimit, lang); l2aMetrics != nil {
			return mergeCascadeHUDMetrics(l1Metrics, l2aMetrics, l1HasUsage, l1Agg, dbDetail, dbOK, dbSteps, hostDirect), l1Agg
		}
	}

	if l1Metrics != nil && l1HasUsage && !l1Stale {
		if l1Metrics.Context != nil && dbOK && (dbDetail.StepCount > 0 || l1Metrics.Context.StepsCount == 0) {
			l1Metrics.Context.StepsCount = dbSteps
		}
		if dbOK {
			applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, dbSteps)
		}
		return l1Metrics, l1Agg
	}

	// 3. 查询 L2b（宿主物理库 conversations/<id>.db）。
	if dbOK {
		if dbMetrics := s.buildHUDMetricsFromSessionDB(convID, dbDetail, style, domLimit, lang); dbMetrics != nil {
			if !hostDirect {
				applyDBRouteAttribution(dbMetrics, l1Metrics)
			}
			applySessionPerfFallback(dbMetrics.Performance, l1Agg, false)
			applySessionAggregatesToPerf(dbMetrics.Performance, l1Agg, dbDetail.StepCount)
			return dbMetrics, l1Agg
		}
	}

	// 若 L1 至少记录了状态（如纯错误/限流轮次），保留该记录。
	if l1Metrics != nil {
		if dbOK {
			applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, dbDetail.StepCount)
		}
		return l1Metrics, l1Agg
	}

	// 4. 查询 L3（transcript.jsonl 本地文本估算兜底）。
	if l3Metrics := s.buildHUDMetricsFromTranscript(ctx, convID, style, domLimit, lang); l3Metrics != nil {
		return l3Metrics, l1Agg
	}

	// 5. L0：合法会话 ID 但尚无任何持久化记录。
	return buildEmptyComposerHUDMetrics(convID, style, lang, time.Now().UnixMilli()), l1Agg
}

func mergeCascadeHUDMetrics(l1Metrics, l2aMetrics *model.ComposerHUDMetrics, l1HasUsage bool, l1Agg hudSessionAggregates, dbDetail session.SessionDBHUDDetail, dbOK bool, dbSteps int, hostDirect bool) *model.ComposerHUDMetrics {
	if !hostDirect && l1Metrics != nil && l1HasUsage && isHUDL2aSameLatestTurn(l1Metrics, l2aMetrics) {
		var mergedSteps int
		if dbOK && dbDetail.StepCount > 0 {
			mergedSteps = dbDetail.StepCount
		} else {
			if l2aMetrics.Context != nil && l2aMetrics.Context.StepsCount > 0 {
				mergedSteps = l2aMetrics.Context.StepsCount
			}
			if dbOK && dbSteps > mergedSteps {
				mergedSteps = dbSteps
			}
		}
		if l1Metrics.Context != nil && mergedSteps > 0 && (l1Metrics.Context.StepsCount == 0 || (dbOK && dbDetail.StepCount > 0)) {
			l1Metrics.Context.StepsCount = mergedSteps
		}
		applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, mergedSteps)
		return l1Metrics
	}
	var l2aSteps int
	if dbOK {
		l2aSteps = dbSteps
	} else if l2aMetrics.Context != nil && l2aMetrics.Context.StepsCount > 0 {
		l2aSteps = l2aMetrics.Context.StepsCount
	}
	if l2aMetrics.Context != nil && l2aSteps > 0 && (l2aMetrics.Context.StepsCount == 0 || (dbOK && dbDetail.StepCount > 0)) {
		l2aMetrics.Context.StepsCount = l2aSteps
	}
	applySessionPerfFallback(l2aMetrics.Performance, l1Agg, false)
	applySessionAggregatesToPerf(l2aMetrics.Performance, l1Agg, l2aSteps)
	if !hostDirect && l1Metrics != nil && l1Metrics.Performance != nil && l1Metrics.Performance.Status != "" &&
		l1Metrics.Performance.Status != "ok" && l1Metrics.Performance.Timestamp > dbDetail.UpdatedAtMs &&
		l2aMetrics.Performance != nil && (l2aMetrics.Performance.Status == "" || l2aMetrics.Performance.Status == "ok") {
		l2aMetrics.Performance.Status = l1Metrics.Performance.Status
		l2aMetrics.Performance.ErrorHint = l1Metrics.Performance.ErrorHint
		if l1Metrics.Routing != nil {
			l2aMetrics.Routing = l1Metrics.Routing
		}
	}
	return l2aMetrics
}

func applyDBRouteAttribution(dbMetrics, l1Metrics *model.ComposerHUDMetrics) {
	// 宿主库只保存上游回写的响应模型名（如 Magpie 的 raccoon/sn-deepseek-v4-1-flash），
	// 无法反解 Studio 的 BYOK 变体与压缩策略；会话结束后回退到 L2b 时，
	// 沿用同会话网关记录已解析的路由归因与上下文上限，避免误显示为通用 128K。
	if l1Metrics != nil && l1Metrics.Routing != nil && !l1Metrics.Routing.IsOfficial {
		respModel := strings.TrimSpace(l1Metrics.Routing.ResponseModelID)
		upModel := strings.TrimSpace(l1Metrics.Routing.UpstreamModelID)
		matched := dbMetrics.Context != nil && ((respModel != "" && strings.EqualFold(dbMetrics.Context.ModelID, respModel)) ||
			(upModel != "" && strings.EqualFold(dbMetrics.Context.ModelID, upModel)))
		if matched {
			dbMetrics.Routing = l1Metrics.Routing
			studioModel := firstNonEmpty(l1Metrics.Routing.RequestedModelID, l1Metrics.Routing.RuntimeModelID)
			if dbMetrics.Context != nil {
				if studioModel != "" {
					dbMetrics.Context.ModelID = studioModel
				}
				if l1Metrics.Context != nil && l1Metrics.Context.LimitTokens > 0 {
					ctxMetrics := dbMetrics.Context
					ctxMetrics.LimitTokens = l1Metrics.Context.LimitTokens
					ctxMetrics.PhysicalContextLimit = l1Metrics.Context.PhysicalContextLimit
					ctxMetrics.CompressionThreshold = l1Metrics.Context.CompressionThreshold
					ctxMetrics.LimitKind = l1Metrics.Context.LimitKind
					ctxMetrics.RemainingTokens, ctxMetrics.UsedPercent = computeHUDContextPercent(ctxMetrics.UsedTokens, ctxMetrics.LimitTokens)
				}
			}
			if dbMetrics.Performance != nil && studioModel != "" {
				dbMetrics.Performance.ModelID = studioModel
			}
		}
	}
}

func hudIntPtrVal[T ~int | ~int64](p *T) int64 {
	if p == nil {
		return 0
	}
	return int64(*p)
}

func hudAbsDiff(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

// isHUDL2aSameLatestTurn 判断 L2a (宿主 RPC) 返回的最新轮次是否与 L1 (网关实时) 指向同一轮生成，
// 防止宿主在轮次结束后延迟落盘 conversations/<id>.db 导致误判 L1 过期并丢失路由与配额信息。
func isHUDL2aSameLatestTurn(l1, l2a *model.ComposerHUDMetrics) bool {
	if l1 == nil || l2a == nil || l1.Performance == nil || l2a.Performance == nil {
		return false
	}
	if l2aModel := currentHUDMetricsModelID(l2a); l2aModel != "" && currentHUDMetricsModelID(l1) != "" && !hudMatchesGatewayModel(l1, l2aModel) {
		return false
	}
	p1, p2 := l1.Performance, l2a.Performance
	out1, out2 := hudIntPtrVal(p1.OutputTokens), hudIntPtrVal(p2.OutputTokens)
	ttft1, ttft2 := hudIntPtrVal(p1.FirstTokenMs), hudIntPtrVal(p2.FirstTokenMs)
	in1, in2 := hudIntPtrVal(p1.InputTokens), hudIntPtrVal(p2.InputTokens)
	var ctx1, ctx2 int64
	if l1.Context != nil {
		ctx1 = l1.Context.UsedTokens
	}
	if l2a.Context != nil {
		ctx2 = l2a.Context.UsedTokens
	}

	outMatch := out1 > 0 && out2 > 0 && hudAbsDiff(out1, out2) <= max(int64(8), out1/50)
	ttftMatch := ttft1 > 0 && ttft2 > 0 && hudAbsDiff(ttft1, ttft2) <= 200
	ctxClose := ctx1 > 0 && ctx2 > 0 && hudAbsDiff(ctx1, ctx2) <= max(int64(64), ctx1/100)
	inClose := in1 > 0 && in2 > 0 && hudAbsDiff(in1, in2) <= max(int64(64), in1/100)

	if outMatch && (ttftMatch || ctxClose || inClose) {
		return true
	}
	if p1.SessionTotalTokens > 0 && p2.SessionTotalTokens > 0 &&
		p2.SessionTotalTokens <= p1.SessionTotalTokens+max(int64(128), p1.SessionTotalTokens/100) &&
		(outMatch || ttftMatch || ctxClose) {
		return true
	}
	return false
}

func (s *StudioService) buildGatewayContextMetrics(
	modelID string,
	sourceLabel string,
	usedTokens int64,
	cb *model.ContextBreakdown,
	stepsCount int,
	domLimit int64,
) *model.ComposerHUDContextMetrics {
	var cbLimit, cbPhysical, cbThreshold int64
	var cbLimitKind string
	breakdownKind := "total_only"
	var sysTok, toolsTok, mcpTok, skillsTok, msgTok int64

	if cb != nil {
		cbLimit = cb.ContextLimit
		cbPhysical = cb.PhysicalContextLimit
		cbThreshold = cb.CompressionThreshold
		cbLimitKind = cb.LimitKind
		cbSum := cb.SystemPromptTokens + cb.ToolsTokens + cb.McpTokens + cb.SkillsTokens + cb.MessagesTokens
		if usedTokens <= 0 && cbSum > 0 {
			usedTokens = cbSum
		}
		if cbSum > 0 {
			breakdownKind = "gateway_5"
			sysTok = cb.SystemPromptTokens
			toolsTok = cb.ToolsTokens
			mcpTok = cb.McpTokens
			skillsTok = cb.SkillsTokens
			msgTok = cb.MessagesTokens
		}
	}

	limitTokens, physicalLimit, compThreshold, limitKind := s.resolveHUDContextProfile(modelID, cbLimit, domLimit)
	if cbPhysical > 0 && (physicalLimit <= 0 || limitKind == "" || limitKind == "host_reported") {
		physicalLimit = cbPhysical
	}
	if compThreshold <= 0 && cbThreshold > 0 {
		compThreshold = cbThreshold
	}
	if cbLimitKind != "" && (limitKind == "" || limitKind == "host_reported") {
		limitKind = cbLimitKind
	}
	if limitTokens <= 0 && physicalLimit > 0 {
		limitTokens = physicalLimit
	}
	remaining, usedPct := computeHUDContextPercent(usedTokens, limitTokens)
	return &model.ComposerHUDContextMetrics{
		UsedTokens:           usedTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        breakdownKind,
		SourceKind:           "gateway",
		SourceLabel:          sourceLabel,
		SystemPromptTokens:   sysTok,
		McpTokens:            mcpTok,
		SkillsTokens:         skillsTok,
		ToolsTokens:          toolsTok,
		MessagesTokens:       msgTok,
		StepsCount:           stepsCount,
		ModelID:              strings.TrimSpace(modelID),
	}
}

func buildEmptyComposerHUDMetrics(convID string, style model.PromptOptimizeStyle, lang string, nowMs int64) *model.ComposerHUDMetrics {
	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "empty",
		SourceLabel:    hudLocalizedText(lang, "新会话", "New Chat"),
		OptimizeStyle:  style,
		UpdatedAt:      nowMs,
	}
}

func (s *StudioService) resolveHUDContextProfile(
	modelID string,
	overrideLimit int64,
	domLimit int64,
) (limitTokens, physicalLimit, compressionThreshold int64, limitKind string) {
	var cfg *model.AppConfig
	if s != nil && s.configStore != nil {
		cfg = s.configStore.ReadOnlySnapshot()
	}
	var probe = s.catalogProbe
	var candidates []string
	if m := strings.TrimSpace(modelID); m != "" {
		candidates = []string{m}
	}
	if len(candidates) > 0 {
		profile := proxy.ResolveModelContextProfile(candidates, cfg, probe)
		limitTokens = profile.WorkingLimit
		physicalLimit = profile.PhysicalLimit
		compressionThreshold = profile.CompressionThreshold
		limitKind = profile.LimitKind
	}
	if overrideLimit > 0 {
		if limitTokens <= 0 {
			limitTokens = overrideLimit
			if limitKind == "" {
				limitKind = "host_reported"
			}
		}
		if physicalLimit <= 0 {
			physicalLimit = overrideLimit
		}
	}
	if limitTokens <= 0 && domLimit > 0 {
		limitTokens = domLimit
		if limitKind == "" {
			limitKind = "dom"
		}
	}
	if limitTokens <= 0 && len(candidates) > 0 {
		limitTokens = session.DefaultModelContextBudget(candidates[0])
		if physicalLimit <= 0 {
			physicalLimit = limitTokens
		}
	}
	if limitTokens <= 0 && physicalLimit > 0 {
		limitTokens = physicalLimit
	}
	return limitTokens, physicalLimit, compressionThreshold, limitKind
}

func computeHUDContextPercent(usedTokens, limitTokens int64) (remaining int64, usedPct float64) {
	if limitTokens <= 0 {
		return 0, 0
	}
	remaining = max(limitTokens-usedTokens, 0)
	usedPct = min(math.Round((float64(usedTokens)/float64(limitTokens))*1000)/10, 100)
	return remaining, usedPct
}

type hudSessionAggregates struct {
	TotalCostUSD     float64
	TotalTokens      int64
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	RequestCount     int
	AvgFirstTokenMs  *int64
	AvgDurationMs    *int64
	AvgTPS           *float64
}

func applySessionAggregatesToPerf(perf *model.ComposerHUDPerfMetrics, agg hudSessionAggregates, dbStepCount int) {
	if perf == nil {
		return
	}
	if perf.SessionInputTokens == 0 && agg.InputTokens > 0 {
		perf.SessionInputTokens = agg.InputTokens
	}
	if perf.SessionOutputTokens == 0 && agg.OutputTokens > 0 {
		perf.SessionOutputTokens = agg.OutputTokens
	}
	if perf.SessionCacheReadTokens == 0 && agg.CacheReadTokens > 0 {
		perf.SessionCacheReadTokens = agg.CacheReadTokens
	}
	if perf.SessionCacheWriteTokens == 0 && agg.CacheWriteTokens > 0 {
		perf.SessionCacheWriteTokens = agg.CacheWriteTokens
	}
	if perf.SessionReasoningTokens == 0 && agg.ReasoningTokens > 0 {
		perf.SessionReasoningTokens = agg.ReasoningTokens
	}
	perf.SessionStepsCount = max(perf.SessionStepsCount, dbStepCount)
	perf.SessionRequestCount = max(perf.SessionRequestCount, agg.RequestCount)
	if (perf.SessionAvgFirstTokenMs == nil || *perf.SessionAvgFirstTokenMs <= 0) && agg.AvgFirstTokenMs != nil && *agg.AvgFirstTokenMs > 0 {
		v := *agg.AvgFirstTokenMs
		perf.SessionAvgFirstTokenMs = &v
	}
	if (perf.SessionAvgDurationMs == nil || *perf.SessionAvgDurationMs <= 0) && agg.AvgDurationMs != nil && *agg.AvgDurationMs > 0 {
		v := *agg.AvgDurationMs
		perf.SessionAvgDurationMs = &v
	}
	if (perf.SessionAvgTokensPerSecond == nil || *perf.SessionAvgTokensPerSecond <= 0) && agg.AvgTPS != nil && *agg.AvgTPS > 0 {
		v := *agg.AvgTPS
		perf.SessionAvgTokensPerSecond = &v
	}
}

func applySessionPerfFallback(perf *model.ComposerHUDPerfMetrics, agg hudSessionAggregates, preferSessionAvg bool) {
	if perf == nil {
		return
	}
	if perf.Status == "streaming" {
		if (perf.TokensPerSecond == nil || *perf.TokensPerSecond <= 0) && agg.AvgTPS != nil && *agg.AvgTPS > 0 {
			v := *agg.AvgTPS
			perf.TokensPerSecond = &v
			perf.TpsFallbackUsed = true
		}
		return
	}
	if (preferSessionAvg || perf.FirstTokenMs == nil || *perf.FirstTokenMs <= 0) && agg.AvgFirstTokenMs != nil && *agg.AvgFirstTokenMs > 0 {
		v := *agg.AvgFirstTokenMs
		perf.FirstTokenMs = &v
		perf.FirstTokenFallbackUsed = true
	}
	if (preferSessionAvg || perf.DurationMs == nil || *perf.DurationMs <= 0) && agg.AvgDurationMs != nil && *agg.AvgDurationMs > 0 {
		v := *agg.AvgDurationMs
		perf.DurationMs = &v
		perf.DurationFallbackUsed = true
	}
	if (perf.TokensPerSecond == nil || *perf.TokensPerSecond <= 0) && agg.AvgTPS != nil && *agg.AvgTPS > 0 {
		v := *agg.AvgTPS
		perf.TokensPerSecond = &v
		perf.TpsFallbackUsed = true
	}
}

func parseDOMContextWindow(raw string) int64 {
	m := hudDOMContextWindowPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 3 {
		return 0
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0
	}
	var mult float64
	switch strings.ToLower(m[2]) {
	case "k":
		mult = 1000
	case "m":
		mult = 1000000
	default:
		return 0
	}
	total := math.Round(val * mult)
	if total <= 0 || total > 100_000_000 {
		return 0
	}
	return int64(total)
}

func positiveInt64Ptr(v int64) *int {
	if v <= 0 {
		return nil
	}
	iv := int(v)
	return &iv
}
