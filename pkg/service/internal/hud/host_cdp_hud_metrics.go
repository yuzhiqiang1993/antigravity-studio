package hud

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func BuildMetrics(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	conversationID string,
	domContextWindow string,
	domModelLabel string,
) *model.ComposerHUDMetrics {
	return buildMetrics(s, ctx, hostType, conversationID, domContextWindow, domModelLabel, false)
}

// 主动读取和推送都先记录采样时间，再查询可能阻塞的宿主快照。
// 直连宿主没有在途请求时，推送只发刷新信号，由宿主提供上下文再读取。
func buildMetrics(s *Deps, ctx context.Context, hostType model.HostType, conversationID, domContextWindow, domModelLabel string, push bool) *model.ComposerHUDMetrics {
	if ctx == nil {
		ctx = context.Background()
	}
	style := model.PromptOptimizeStyleConcise
	cfg := s.ConfigStore.ReadOnlySnapshot()
	lang := hudLanguage(cfg)
	started := time.Now()
	nowMs := started.UnixMilli()
	var configRevision int64
	if cfg != nil {
		configRevision = cfg.ConfigRevision
	}
	convID, _ := model.NormalizeConversationID(conversationID)
	if convID == "" {
		out := buildEmptyComposerHUDMetrics("", style, lang, nowMs)
		family := resolveHUDQuotaFamilyFromModel(resolveHUDDOMModelID(s.CatalogProbe, s.ConfigStore, domModelLabel))
		out.Quota = buildComposerHUDQuotaSummary(s, ctx, hostType, "", out, family, nowMs/1000)
		out.PoolQuota = buildHUDPoolQuota(s, ctx, hostType, "", out, family, nowMs/1000)
		applyOptimizeConfig(out, cfg)
		return out
	}

	domLimit := parseDOMContextWindow(domContextWindow)
	activeSessions := snapshotActiveInFlightSessions(s.ProxyServer)
	inFlight := findActiveInFlightSessionFrom(activeSessions, convID)
	hostDirect := inFlight == nil && isHUDHostDirect(s, ctx, hostType, convID)
	if push && hostDirect {
		return nil
	}
	base, sessionAgg := resolveCommittedComposerHUDMetrics(s, ctx, hostType, convID, style, domLimit, inFlight, hostDirect, lang)
	subagents, inFlightSubTokens := collectHUDSubagentsSummary(s, ctx, convID, nowMs, lang, activeSessions)
	subagentOverlayApplied := false
	if inFlight == nil && !hostDirect {
		subagentOverlayApplied = applyActiveSubagentHUDRouting(s.Identities, base, subagents)
	}
	if inFlight == nil && !subagentOverlayApplied && (hostDirect || isPassiveDirectHUDSnapshot(base)) {
		applyDirectHostHUDOverride(s, ctx, hostType, convID, base, domModelLabel, domLimit, lang)
	}
	out := base
	if inFlight != nil {
		if model.IsLocalExecutionActionKind(inFlight.ActionKind) {
			out = applyLocalStepHUDMetrics(s, base, inFlight, convID, lang, nowMs)
		} else {
			out = applyInFlightHUDMetrics(s, base, sessionAgg, inFlight, convID, style, domLimit, lang, nowMs)
			// 模型请求刚交付完进入 300ms retiring 期间，宿主往往已立即启动本地工具步骤；
			// 叠加本地活跃步骤可消除模型结束与本地工具启动之间的状态空白期，无本地步骤时保持原终态。
			if inFlight.IsRetiring && inFlight.FlowPhase == model.PhaseCompleted && out != nil {
				out = overlayLocalActivity(s, out, convID, lang, nowMs)
			}
		}
	} else if out != nil {
		out = overlayLocalActivity(s, base, convID, lang, nowMs)
	}
	if cfg == nil || s.ConfigStore.ReadOnlySnapshot().ConfigRevision == configRevision {
		s.HUD.reconcileWorkingWindow(convID, out.Context, configRevision, started, hudMetricsModelIDs(out)...)
	}
	if out.Context != nil && cfg != nil {
		out.Context.ModelDisplayName = hudContextModelName(out.Context.ModelID, cfg)
	}
	out.Subagents = subagents
	family := resolveHUDQuotaActiveFamily(s.Identities, out)
	out.Quota = buildComposerHUDQuotaSummary(s, ctx, hostType, convID, out, family, nowMs/1000)
	out.PoolQuota = buildHUDPoolQuota(s, ctx, hostType, convID, out, family, nowMs/1000)
	if out.Performance != nil && inFlightSubTokens > 0 {
		out.Performance.SessionTotalTokens += inFlightSubTokens
		out.Performance.SessionOutputTokens += inFlightSubTokens
	}
	out.Language = lang
	applyOptimizeConfig(out, cfg)
	out.UpdatedAt = nowMs
	return out
}

func overlayLocalActivity(s *Deps, base *model.ComposerHUDMetrics, convID, lang string, nowMs int64) *model.ComposerHUDMetrics {
	var lastTs, lastEndMs int64
	if base.Performance != nil {
		lastTs = base.Performance.Timestamp
		lastEndMs = lastTs
		if turnDurMs := hudRealTurnDurationMs(base.Performance); turnDurMs > 0 {
			lastEndMs += turnDurMs
		}
	}
	if step, _, _, ok := FindValidLocalLiveStep(s, convID, lastTs, lastEndMs, true, nowMs); ok && step != nil {
		actionKind, toolName, actionLabel, actionTarget := ResolveLocalStepActionForLang(step, lang)
		localSess := model.ActiveSessionNodeState{
			SessionID:      convID,
			ActionKind:     actionKind,
			ActionLabel:    actionLabel,
			ToolCallName:   toolName,
			ActionTarget:   actionTarget,
			ElapsedSeconds: int(max(0, nowMs-step.StartedAtMs) / 1000),
		}
		return applyLocalStepHUDMetrics(s, base, &localSess, convID, lang, nowMs)
	} else if bg, ok := FindValidBackgroundTasksSummary(s, convID, nowMs); ok && bg.Count > 0 {
		localSess := model.ActiveSessionNodeState{
			SessionID:           convID,
			ActionKind:          "background_task",
			ActionLabel:         model.FormatBackgroundTaskLabelForLang(bg.Count, lang),
			ActionTarget:        bg.ActionTarget,
			BackgroundTaskCount: bg.Count,
			ElapsedSeconds:      int(max(0, nowMs-bg.EarliestStartedAtMs) / 1000),
		}
		return applyLocalStepHUDMetrics(s, base, &localSess, convID, lang, nowMs)
	}
	return base
}

// applyActiveSubagentHUDRouting 在 Studio 代理开启且主会话等待子代理时，
// 若活跃网关子代理共用同一承接账号（或主会话本身缺少网关路由），用子代理实际消耗额度的路由覆写顶栏展示，
// 防止回退到被动本地快照后误显示宿主登录账号与错误额度。
func applyActiveSubagentHUDRouting(identities *store.OfficialIdentityRegistry, base *model.ComposerHUDMetrics, subagents *model.ComposerHUDSubagentSummary) bool {
	if base == nil || base.SourceKind == "empty" || subagents == nil || subagents.ActiveCount <= 0 {
		return false
	}
	var (
		chosen      *model.ComposerHUDSubagentItem
		sameCarrier = true
		carrierKey  string
	)
	for i := range subagents.Items {
		it := &subagents.Items[i]
		if it.Status != "streaming" || strings.EqualFold(strings.TrimSpace(it.Strategy), "DIRECT_BYPASS") {
			continue
		}
		carrier := model.FirstNonEmptyTrimmed(it.AccountEmail, it.ProviderName)
		if carrier == "" {
			continue
		}
		key := strings.ToLower(carrier)
		if chosen == nil {
			chosen = it
			carrierKey = key
		} else if key != carrierKey {
			sameCarrier = false
		}
	}
	if chosen == nil {
		return false
	}
	passiveBase := isPassiveDirectHUDSnapshot(base)
	baseCarrier := ""
	if base.Routing != nil {
		baseCarrier = strings.ToLower(model.FirstNonEmptyTrimmed(base.Routing.AccountEmail, base.Routing.ProviderName))
	}
	if !passiveBase && (!sameCarrier || (baseCarrier == carrierKey && base.Routing != nil && strings.TrimSpace(base.Routing.QuotaBadge) != "" && chosen.QuotaBadge == base.Routing.QuotaBadge)) {
		return false
	}

	var nextRouting model.ComposerHUDRoutingMetrics
	if base.Routing != nil {
		nextRouting = *base.Routing
	}
	carrierChanged := passiveBase || baseCarrier != carrierKey
	nextRouting.Strategy = chosen.Strategy
	nextRouting.StrategyLabel = chosen.StrategyLabel
	nextRouting.IsOfficial = chosen.IsOfficial
	nextRouting.IsRelayed = chosen.IsRelayed
	nextRouting.AccountEmail = chosen.AccountEmail
	nextRouting.HostAccountEmail = chosen.HostAccountEmail
	nextRouting.ProviderName = chosen.ProviderName
	if carrierChanged {
		nextRouting.QuotaBadge = chosen.QuotaBadge
		nextRouting.DecisionReason = ""
		nextRouting.DecisionReasonKey = ""
		nextRouting.DecisionRaw = ""
		nextRouting.RetryCount = 0
	} else if chosen.QuotaBadge != "" {
		nextRouting.QuotaBadge = chosen.QuotaBadge
	}
	if nextRouting.DisplayModel == "" {
		nextRouting.DisplayModel = CompactModelLabel(identities, "", "", "", "", chosen.DisplayModel, chosen.ModelID)
	}
	base.Routing = &nextRouting
	if base.Performance != nil {
		if carrierChanged {
			base.Performance.QuotaBadge = chosen.QuotaBadge
		} else if chosen.QuotaBadge != "" {
			base.Performance.QuotaBadge = chosen.QuotaBadge
		}
	}
	return true
}

func resolveCommittedComposerHUDMetrics(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	inFlight *model.ActiveSessionNodeState,
	hostDirect bool,
	lang string,
) (*model.ComposerHUDMetrics, hudSessionAggregates) {
	// 1. 查询 L1（Gateway activity_logs）与本地 L2b（conversations/<id>.db）头部时间戳，防止在切换直连或停用网关后仍返回过期缓存。
	l1Metrics, l1Agg, l1HasUsage := QueryGatewaySession(s, ctx, convID, style, domLimit, lang)
	active := inFlight != nil && !inFlight.IsRetiring
	dbDetail, dbOK := s.sessionDetail(convID, active && !hostDirect && l1Metrics != nil && l1HasUsage)
	// 网关已确认本轮仍在执行本地任务。任务写库也会更新文件时间，不能据此切回上一轮模型。
	localStep := active && model.IsLocalExecutionActionKind(inFlight.ActionKind)
	l1Stale := !localStep && isHUDGatewaySnapshotStale(l1Metrics, dbDetail, dbOK, hostDirect)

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

	gatewayReady := l1Metrics != nil && l1HasUsage && !l1Stale
	// 2. 查询 L2a（宿主语言服务 ConnectRPC GetCascadeTrajectoryGeneratorMetadata）。
	if !active && (hostDirect || !gatewayReady) {
		if l2aMetrics := queryHUDCascadeRPCSnapshot(s, ctx, hostType, convID, style, domLimit, lang); l2aMetrics != nil {
			return mergeCascadeHUDMetrics(l1Metrics, l2aMetrics, l1HasUsage, l1Stale, l1Agg, dbDetail, dbOK, dbSteps, hostDirect), l1Agg
		}
	}

	if gatewayReady {
		if localStep && l1Metrics.Context == nil && inFlight.ContextTokens > 0 {
			modelID := model.FirstNonEmptyTrimmed(inFlight.RuntimeModelID, inFlight.RequestedModelID)
			l1Metrics.Context = inFlightHUDContext(s, l1Metrics, inFlight, false, modelID, l1Metrics.SourceLabel, domLimit)
		}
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
		if dbMetrics := buildHUDMetricsFromSessionDB(s, convID, dbDetail, style, domLimit, lang); dbMetrics != nil {
			if !hostDirect {
				applyDBRouteAttribution(dbMetrics, l1Metrics)
			} else if l1Metrics != nil {
				inheritWorkingContextLimit(dbMetrics.Context, l1Metrics.Context, false, hudMetricsModelIDs(dbMetrics), hudMetricsModelIDs(l1Metrics))
			}
			if !hostDirect && !l1Stale {
				applySessionPerfFallback(dbMetrics.Performance, l1Agg, false)
				applySessionAggregatesToPerf(dbMetrics.Performance, l1Agg, dbDetail.StepCount)
			} else if dbDetail.StepCount > 0 && dbMetrics.Performance != nil {
				dbMetrics.Performance.SessionStepsCount = dbDetail.StepCount
			}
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
	if l3Metrics := buildHUDMetricsFromTranscript(s, ctx, convID, style, domLimit, lang); l3Metrics != nil {
		return l3Metrics, l1Agg
	}

	// 5. L0：合法会话 ID 但尚无任何持久化记录。
	return buildEmptyComposerHUDMetrics(convID, style, lang, time.Now().UnixMilli()), l1Agg
}

// 流式网关指标可短暂复用会话详情。直连或没有可用网关统计时继续读取宿主最新记录。
func (s *Deps) sessionDetail(convID string, reuse bool) (session.SessionDBHUDDetail, bool) {
	now := time.Now().UnixMilli()
	if reuse {
		if detail, ok, hit := s.HUD.loadStreamingDBCache(convID, now); hit {
			return detail, ok
		}
	}
	detail, ok := ReadSessionDBHUDDetail(s, convID)
	s.HUD.storeStreamingDBCache(convID, now, detail, ok)
	return detail, ok
}

func mergeCascadeHUDMetrics(l1Metrics, l2aMetrics *model.ComposerHUDMetrics, l1HasUsage, l1Stale bool, l1Agg hudSessionAggregates, dbDetail session.SessionDBHUDDetail, dbOK bool, dbSteps int, hostDirect bool) *model.ComposerHUDMetrics {
	if !hostDirect && l1Metrics != nil && l1HasUsage && IsL2aSameLatestTurn(l1Metrics, l2aMetrics) {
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
	if !hostDirect && !l1Stale {
		applySessionPerfFallback(l2aMetrics.Performance, l1Agg, false)
		applySessionAggregatesToPerf(l2aMetrics.Performance, l1Agg, l2aSteps)
	} else if l2aSteps > 0 && l2aMetrics.Performance != nil {
		l2aMetrics.Performance.SessionStepsCount = l2aSteps
	}
	if !hostDirect && l1Metrics != nil && l1Metrics.Performance != nil && l1Metrics.Performance.Status != "" &&
		l1Metrics.Performance.Status != "ok" && l1Metrics.Performance.Timestamp > dbDetail.UpdatedAtMs &&
		l2aMetrics.Performance != nil && (l2aMetrics.Performance.Status == "" || l2aMetrics.Performance.Status == "ok") {
		l2aMetrics.Performance.Status = l1Metrics.Performance.Status
		l2aMetrics.Performance.ErrorHint = l1Metrics.Performance.ErrorHint
		if l1Metrics.Routing != nil {
			l2aMetrics.Routing = l1Metrics.Routing
		}
	}
	if l1Metrics != nil {
		inheritWorkingContextLimit(l2aMetrics.Context, l1Metrics.Context, false, hudMetricsModelIDs(l2aMetrics), hudMetricsModelIDs(l1Metrics))
	}
	return l2aMetrics
}

func inheritWorkingContextLimit(dst, src *model.ComposerHUDContextMetrics, force bool, dstModels, srcModels []string) {
	if dst == nil || src == nil || src.LimitTokens <= 0 {
		return
	}
	if !force {
		if len(dstModels) == 0 {
			dstModels = compactHUDModelIDs(dst.ModelID)
		}
		if len(srcModels) == 0 {
			srcModels = compactHUDModelIDs(src.ModelID)
		}
		if !sameHUDWindowModelSet(dstModels, srcModels) || (dst.PhysicalContextLimit > 0 && src.LimitTokens > dst.PhysicalContextLimit) || dst.LimitTokens > 0 || (src.LimitKind != requestctx.LimitKindOfficialCompression && src.LimitKind != "host_reported") {
			return
		}
	}
	dst.LimitTokens = src.LimitTokens
	if src.PhysicalContextLimit > 0 && (force || dst.PhysicalContextLimit <= 0) {
		dst.PhysicalContextLimit = src.PhysicalContextLimit
	}
	dst.CompressionThreshold = src.CompressionThreshold
	dst.LimitKind = src.LimitKind
	dst.RemainingTokens, dst.UsedPercent = computeHUDContextPercent(dst.UsedTokens, dst.LimitTokens)
}

func applyDBRouteAttribution(dbMetrics, l1Metrics *model.ComposerHUDMetrics) {
	if dbMetrics == nil || l1Metrics == nil {
		return
	}
	// 宿主库只保存上游回写的响应模型名（如 Magpie 的 raccoon/sn-deepseek-v4-1-flash），
	// 无法反解 Studio 的 BYOK 变体与压缩策略；会话结束后回退到 L2b 时，
	// 沿用同会话网关记录已解析的路由归因与上下文上限，避免误显示为通用 128K。
	if l1Metrics.Routing != nil && !l1Metrics.Routing.IsOfficial {
		respModel := strings.TrimSpace(l1Metrics.Routing.ResponseModelID)
		upModel := strings.TrimSpace(l1Metrics.Routing.UpstreamModelID)
		matched := dbMetrics.Context != nil && ((respModel != "" && strings.EqualFold(dbMetrics.Context.ModelID, respModel)) ||
			(upModel != "" && strings.EqualFold(dbMetrics.Context.ModelID, upModel)))
		if matched {
			dbMetrics.Routing = l1Metrics.Routing
			studioModel := model.FirstNonEmptyTrimmed(l1Metrics.Routing.RequestedModelID, l1Metrics.Routing.RuntimeModelID)
			if dbMetrics.Context != nil {
				if studioModel != "" {
					dbMetrics.Context.ModelID = studioModel
				}
				inheritWorkingContextLimit(dbMetrics.Context, l1Metrics.Context, true, nil, nil)
			}
			if dbMetrics.Performance != nil && studioModel != "" {
				dbMetrics.Performance.ModelID = studioModel
			}
			return
		}
	}
	if dbMetrics.Context != nil && l1Metrics.Context != nil && hudMatchesGatewayModel(l1Metrics, dbMetrics.Context.ModelID) {
		inheritWorkingContextLimit(dbMetrics.Context, l1Metrics.Context, false, hudMetricsModelIDs(dbMetrics), hudMetricsModelIDs(l1Metrics))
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

// IsL2aSameLatestTurn 判断 L2a (宿主 RPC) 返回的最新轮次是否与 L1 (网关实时) 指向同一轮生成，
// 防止宿主在轮次结束后延迟落盘 conversations/<id>.db 导致误判 L1 过期并丢失路由与配额信息。
func IsL2aSameLatestTurn(l1, l2a *model.ComposerHUDMetrics) bool {
	if l1 == nil || l2a == nil || l1.Performance == nil || l2a.Performance == nil {
		return false
	}
	if l2aModel := currentHUDMetricsModelID(l2a); l2aModel != "" && currentHUDMetricsModelID(l1) != "" && !hudMatchesGatewayModel(l1, l2aModel) {
		return false
	}
	p1, p2 := l1.Performance, l2a.Performance
	out1, out2 := hudIntPtrVal(p1.OutputTokens), hudIntPtrVal(p2.OutputTokens)
	reas1 := hudIntPtrVal(p1.ReasoningTokens)
	ttft1, ttft2 := hudIntPtrVal(p1.FirstTokenMs), hudIntPtrVal(p2.FirstTokenMs)
	in1, in2 := hudIntPtrVal(p1.InputTokens), hudIntPtrVal(p2.InputTokens)
	var ctx1, ctx2 int64
	if l1.Context != nil {
		ctx1 = l1.Context.UsedTokens
	}
	if l2a.Context != nil {
		ctx2 = l2a.Context.UsedTokens
	}

	outTol := max(int64(8), max(out1, out2)/50)
	outMatch := out1 > 0 && out2 > 0 && (hudAbsDiff(out1, out2) <= outTol || (reas1 > 0 && hudAbsDiff(out1+reas1, out2) <= outTol))
	ttftMatch := ttft1 > 0 && ttft2 > 0 && hudAbsDiff(ttft1, ttft2) <= 200
	ctxTol := max(int64(64), ctx1/100)
	ctxClose := ctx1 > 0 && ctx2 > 0 && (hudAbsDiff(ctx1, ctx2) <= ctxTol || (out1 > 0 && hudAbsDiff(ctx1+out1, ctx2) <= ctxTol))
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
