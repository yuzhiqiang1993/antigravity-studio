package service

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

func queryHUDCascadeRPCSnapshot(
	s *StudioService,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) *model.ComposerHUDMetrics {
	if s == nil || s.hostManager == nil {
		return nil
	}
	rpcHandler := s.hostManager.GetConnectRPCHandler()
	if rpcHandler == nil {
		return nil
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	snap, err := sessionrpc.NewClient(rpcHandler).QueryCascadeGeneratorMetadata(rpcCtx, hostType, convID)
	if err != nil || snap == nil || (len(snap.Turns) == 0 && snap.LatestContextTokens == 0 && snap.Status == "") {
		return nil
	}

	rpcAgg, latestCost := cascadeHUDUsage(&s.pricing, snap)

	srcLabel := model.LocalizedText(lang, "实时同步", "Live Sync")
	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfile(s.configStore, s.catalogProbe, snap.LatestModelID, snap.MaxContextTokens, domLimit)
	remaining, usedPct := computeHUDContextPercent(snap.LatestContextTokens, limitTokens)
	ctxMetrics := &model.ComposerHUDContextMetrics{
		UsedTokens:           snap.LatestContextTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        "total_only",
		SourceKind:           "rpc",
		SourceLabel:          srcLabel,
		StepsCount:           snap.StepCount,
		ModelID:              snap.LatestModelID,
	}

	var perf *model.ComposerHUDPerfMetrics
	if len(snap.Turns) > 0 || snap.Status != "" {
		perf = &model.ComposerHUDPerfMetrics{
			FirstTokenMs:           snap.LatestFirstTokenMs,
			FirstTokenFallbackUsed: snap.FirstTokenFallbackUsed,
			TokensPerSecond:        snap.LatestTPS,
			TpsFallbackUsed:        snap.TpsFallbackUsed,
			DurationMs:             snap.LatestDurationMs,
			DurationFallbackUsed:   snap.DurationFallbackUsed,
			InputTokens:            positiveInt64Ptr(snap.LatestInputTokens),
			OutputTokens:           positiveInt64Ptr(snap.LatestOutputTokens),
			CacheReadTokens:        positiveInt64Ptr(snap.LatestCacheRead),
			CacheWriteTokens:       positiveInt64Ptr(snap.LatestCacheWrite),
			ReasoningTokens:        positiveInt64Ptr(snap.LatestReasoning),
			EstimatedCostUsd:       latestCost,
			SessionCostUsd:         rpcAgg.TotalCostUSD,
			SessionTotalTokens:     snap.TotalTokens,
			ModelID:                snap.LatestModelID,
			Status:                 snap.Status,
			ErrorHint:              snap.ErrorHint,
			Timestamp:              time.Now().UnixMilli(),
			Scope:                  "conversation",
			SourceKind:             "rpc",
			SourceLabel:            srcLabel,
		}
		applySessionPerfFallback(perf, rpcAgg, true)
		applySessionAggregatesToPerf(perf, rpcAgg, snap.StepCount)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "rpc",
		SourceLabel:    srcLabel,
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        buildPassiveModelHUDRouting(snap.LatestModelID),
		OptimizeStyle:  style,
	}
}

func cascadeHUDUsage(pricing *pricingCoordinator, snap *sessionrpc.CascadeGeneratorSnapshot) (hudSessionAggregates, float64) {
	rpcAgg := hudSessionAggregates{
		RequestCount:    len(snap.Turns),
		AvgFirstTokenMs: snap.AvgFirstTokenMs,
		AvgDurationMs:   snap.AvgDurationMs,
		AvgTPS:          snap.AvgTPS,
	}
	var latestCost float64
	for i := range snap.Turns {
		t := &snap.Turns[i]
		if t.InputTokens > 0 {
			rpcAgg.InputTokens += t.InputTokens
		}
		if t.OutputTokens > 0 {
			rpcAgg.OutputTokens += t.OutputTokens
		}
		if t.CacheReadTokens > 0 {
			rpcAgg.CacheReadTokens += t.CacheReadTokens
		}
		if t.CacheWriteTokens > 0 {
			rpcAgg.CacheWriteTokens += t.CacheWriteTokens
		}
		if t.ReasoningTokens > 0 {
			rpcAgg.ReasoningTokens += t.ReasoningTokens
		}
		// EstimateCost 要求 output 与 reasoning 互斥；t.OutputTokens 包含推理 Token，算价时扣除思考部分。
		outTextTokens := max(int64(0), t.OutputTokens-t.ReasoningTokens)
		c := estimateHUDActivityCost(
			pricing,
			t.ModelID,
			true,
			"",
			int(t.InputTokens),
			int(outTextTokens),
			int(t.CacheReadTokens),
			int(t.CacheWriteTokens),
			int(t.ReasoningTokens),
		)
		if c > 0 {
			rpcAgg.TotalCostUSD += c
			if i == len(snap.Turns)-1 {
				latestCost = c
			}
		}
	}
	return rpcAgg, latestCost
}

func readSessionDBHUDDetail(s *StudioService, convID string) (session.SessionDBHUDDetail, bool) {
	if s == nil || convID == "" {
		return session.SessionDBHUDDetail{}, false
	}
	var best session.SessionDBHUDDetail
	found := false
	for _, root := range sessionRoots(s) {
		if root.rootDir == "" {
			continue
		}
		dbPath := session.ConversationDBPath(root.rootDir, convID)
		detail, ok := session.ReadSessionDBHUDDetail(dbPath)
		if !ok {
			continue
		}
		if !found || detail.UpdatedAtMs > best.UpdatedAtMs || (detail.UpdatedAtMs == best.UpdatedAtMs && len(detail.Rows) > len(best.Rows)) {
			best = detail
			found = true
		}
	}
	return best, found
}

func buildHUDMetricsFromSessionDB(
	s *StudioService,
	convID string,
	detail session.SessionDBHUDDetail,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) *model.ComposerHUDMetrics {
	if len(detail.Rows) == 0 && detail.StepCount == 0 {
		return nil
	}

	dbAgg, latestRow, latestCost := sessionDBHUDUsage(&s.pricing, detail)

	modelID := strings.TrimSpace(detail.LastModelID)
	if modelID == "" {
		modelID = strings.TrimSpace(latestRow.ModelID)
	}
	usedTokens := detail.LastContextTokens
	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfile(s.configStore, s.catalogProbe, modelID, 0, domLimit)
	remaining, usedPct := computeHUDContextPercent(usedTokens, limitTokens)
	stepsCount := detail.StepCount
	if stepsCount == 0 {
		stepsCount = len(detail.Rows)
	}

	srcLabel := model.LocalizedText(lang, "本地记录", "Local History")
	ctxMetrics := &model.ComposerHUDContextMetrics{
		UsedTokens:           usedTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        "total_only",
		SourceKind:           "session_db",
		SourceLabel:          srcLabel,
		StepsCount:           stepsCount,
		ModelID:              modelID,
	}

	var perf *model.ComposerHUDPerfMetrics
	if len(detail.Rows) > 0 {
		var ttftPtr, durPtr *int64
		if latestRow.FirstTokenMs > 0 {
			v := latestRow.FirstTokenMs
			ttftPtr = &v
		}
		if latestRow.DurationMs > 0 && latestRow.OutputTotal > 0 {
			v := latestRow.DurationMs
			durPtr = &v
		}
		var tpsPtr *float64
		if latestRow.TokensPerSecond > 0 {
			v := latestRow.TokensPerSecond
			tpsPtr = &v
		}
		perf = &model.ComposerHUDPerfMetrics{
			FirstTokenMs:       ttftPtr,
			TokensPerSecond:    tpsPtr,
			DurationMs:         durPtr,
			InputTokens:        positiveInt64Ptr(latestRow.InputTokens),
			OutputTokens:       positiveInt64Ptr(latestRow.OutputTotal),
			CacheReadTokens:    positiveInt64Ptr(latestRow.CacheRead),
			CacheWriteTokens:   positiveInt64Ptr(latestRow.CacheWrite),
			ReasoningTokens:    positiveInt64Ptr(latestRow.Reasoning),
			EstimatedCostUsd:   latestCost,
			SessionCostUsd:     dbAgg.TotalCostUSD,
			SessionTotalTokens: detail.TotalTokens,
			ModelID:            modelID,
			Status:             "ok",
			Timestamp:          detail.UpdatedAtMs,
			Scope:              "conversation",
			SourceKind:         "session_db",
			SourceLabel:        srcLabel,
		}
		applySessionPerfFallback(perf, dbAgg, true)
		applySessionAggregatesToPerf(perf, dbAgg, detail.StepCount)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "session_db",
		SourceLabel:    srcLabel,
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        buildPassiveModelHUDRouting(modelID),
		OptimizeStyle:  style,
	}
}

func sessionDBHUDUsage(pricing *pricingCoordinator, detail session.SessionDBHUDDetail) (hudSessionAggregates, session.SessionDBGenRow, float64) {
	dbAgg := hudSessionAggregates{
		RequestCount:    len(detail.Rows),
		AvgFirstTokenMs: detail.AvgFirstTokenMs,
		AvgDurationMs:   detail.AvgDurationMs,
		AvgTPS:          detail.AvgTPS,
	}
	var latestRow session.SessionDBGenRow
	var latestCost float64
	for i := range detail.Rows {
		r := detail.Rows[i]
		if r.TotalTokens > 0 || r.ModelID != "" {
			latestRow = r
		}
		if r.InputTokens > 0 {
			dbAgg.InputTokens += r.InputTokens
		}
		if r.OutputTotal > 0 {
			dbAgg.OutputTokens += r.OutputTotal
		}
		if r.CacheRead > 0 {
			dbAgg.CacheReadTokens += r.CacheRead
		}
		if r.CacheWrite > 0 {
			dbAgg.CacheWriteTokens += r.CacheWrite
		}
		if r.Reasoning > 0 {
			dbAgg.ReasoningTokens += r.Reasoning
		}
		// EstimateCost 要求 output 与 reasoning 互斥；r.OutputTotal 已含思考 Token，须传 r.OutputText。
		c := estimateHUDActivityCost(
			pricing,
			r.ModelID,
			true,
			"",
			int(r.InputTokens),
			int(r.OutputText),
			int(r.CacheRead),
			int(r.CacheWrite),
			int(r.Reasoning),
		)
		if c > 0 {
			dbAgg.TotalCostUSD += c
			latestCost = c
		}
	}
	return dbAgg, latestRow, latestCost
}

func buildHUDMetricsFromTranscript(
	s *StudioService,
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) *model.ComposerHUDMetrics {
	var breakdown *session.ContextBreakdownResult
	appDataDir := ""
	if s.paths != nil {
		appDataDir = s.paths.SharedRuntimeDir()
	}
	if bd, err := session.AnalyzeSessionContext(ctx, convID, appDataDir); err == nil && hasTranscriptBreakdownData(bd) {
		breakdown = bd
	} else {
		checkedRoots := make(map[string]bool, 3)
		if cleaned := strings.TrimSpace(appDataDir); cleaned != "" {
			clean := filepath.Clean(cleaned)
			checkedRoots[clean] = true
			if strings.EqualFold(filepath.Base(clean), "antigravity") {
				parent := filepath.Dir(clean)
				checkedRoots[filepath.Clean(filepath.Join(parent, "antigravity-ide"))] = true
				checkedRoots[filepath.Clean(filepath.Join(parent, "antigravity-cli"))] = true
			}
		}
		for _, root := range sessionRoots(s) {
			if root.rootDir == "" || checkedRoots[filepath.Clean(root.rootDir)] {
				continue
			}
			transcriptPath := filepath.Join(root.rootDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl")
			if bd, err := session.AnalyzeTranscriptFile(ctx, convID, transcriptPath); err == nil && hasTranscriptBreakdownData(bd) {
				breakdown = bd
				break
			}
		}
	}
	if breakdown == nil {
		return nil
	}

	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfile(s.configStore, s.catalogProbe, breakdown.ModelID, breakdown.BudgetLimit, domLimit)
	if limitTokens > 0 {
		breakdown.ApplyBudgetLimit(limitTokens)
	}
	srcLabel := model.LocalizedText(lang, "本地估算", "Local Estimate")
	ctxMetrics := breakdown.ToHUDContextMetrics()
	ctxMetrics.SourceKind = "transcript"
	ctxMetrics.SourceLabel = srcLabel
	ctxMetrics.BreakdownKind = "conversation_6"
	ctxMetrics.PhysicalContextLimit = physicalLimit
	ctxMetrics.CompressionThreshold = compThreshold
	ctxMetrics.LimitKind = limitKind

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "transcript",
		SourceLabel:    srcLabel,
		Context:        ctxMetrics,
		Routing:        buildPassiveModelHUDRouting(breakdown.ModelID),
		OptimizeStyle:  style,
	}
}

func hasTranscriptBreakdownData(bd *session.ContextBreakdownResult) bool {
	if bd == nil {
		return false
	}
	return bd.StepsCount > 0 || bd.TotalChars > 0 || bd.TotalTokens > 0 ||
		bd.ReportedContextTokens > 0 || bd.AttachmentCount > 0
}
