package hud

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/sessionrpc"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func queryHUDCascadeRPCSnapshot(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) *model.ComposerHUDMetrics {
	if s == nil || s.HostManager == nil {
		return nil
	}
	rpcHandler := s.HostManager.GetConnectRPCHandler()
	if rpcHandler == nil {
		return nil
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	snap, err := sessionrpc.NewClient(rpcHandler).QueryCascadeGeneratorMetadata(rpcCtx, hostType, convID)
	if err != nil || snap == nil || (len(snap.Turns) == 0 && snap.LatestContextTokens == 0 && snap.Status == "") {
		return nil
	}

	rpcAgg, latestCost := cascadeHUDUsage(s.Pricing, snap)

	srcLabel := model.LocalizedText(lang, "实时同步", "Live Sync")
	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfile(s.Identities, s.ConfigStore, s.CatalogProbe, snap.LatestModelID, snap.MaxContextTokens, domLimit)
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
		var e2ePtr *float64
		if snap.LatestDurationMs != nil && *snap.LatestDurationMs > 0 && !snap.DurationFallbackUsed && snap.LatestOutputTokens > 0 {
			e2e := math.Round((float64(snap.LatestOutputTokens)*1000.0/float64(*snap.LatestDurationMs))*10) / 10
			if e2e > 0 {
				e2ePtr = &e2e
			}
		}
		perf = &model.ComposerHUDPerfMetrics{
			FirstTokenMs:            snap.LatestFirstTokenMs,
			FirstTokenFallbackUsed:  snap.FirstTokenFallbackUsed,
			TokensPerSecond:         snap.LatestTPS,
			TpsFallbackUsed:         snap.TpsFallbackUsed,
			TpsEstimated:            snap.LatestTPS != nil && *snap.LatestTPS > 0,
			EndToEndTokensPerSecond: e2ePtr,
			DurationMs:              snap.LatestDurationMs,
			DurationFallbackUsed:    snap.DurationFallbackUsed,
			InputTokens:             positiveInt64Ptr(snap.LatestInputTokens),
			OutputTokens:            positiveInt64Ptr(snap.LatestOutputTokens),
			CacheReadTokens:         positiveInt64Ptr(snap.LatestCacheRead),
			CacheWriteTokens:        positiveInt64Ptr(snap.LatestCacheWrite),
			ReasoningTokens:         positiveInt64Ptr(snap.LatestReasoning),
			EstimatedCostUsd:        latestCost,
			SessionCostUsd:          rpcAgg.TotalCostUSD,
			SessionTotalTokens:      snap.TotalTokens,
			ModelID:                 snap.LatestModelID,
			Status:                  snap.Status,
			ErrorHint:               snap.ErrorHint,
			Timestamp:               time.Now().UnixMilli(),
			Scope:                   "conversation",
			SourceKind:              "rpc",
			SourceLabel:             srcLabel,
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
		Routing:        buildPassiveModelHUDRouting(s.Identities, snap.LatestModelID),
		OptimizeStyle:  style,
	}
}

func cascadeHUDUsage(pricing PricingProvider, snap *sessionrpc.CascadeGeneratorSnapshot) (hudSessionAggregates, float64) {
	rpcAgg := hudSessionAggregates{
		RequestCount:        len(snap.Turns),
		AvgFirstTokenMs:     snap.AvgFirstTokenMs,
		AvgDurationMs:       snap.AvgDurationMs,
		AvgTPS:              snap.AvgTPS,
		SessionTpsEstimated: snap.AvgTPS != nil && *snap.AvgTPS > 0,
		EstimatedP50Tps:     snap.AvgTPS,
	}
	var estSamples int
	var latestCost float64
	for i := range snap.Turns {
		t := &snap.Turns[i]
		if t.TokensPerSecond != nil && *t.TokensPerSecond > 0 {
			estSamples++
		}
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
	if estSamples > 0 && snap.AvgTPS != nil {
		rpcAgg.EstimatedTpsSamples = estSamples
	}
	return rpcAgg, latestCost
}

func ReadSessionDBHUDDetail(s *Deps, convID string) (session.SessionDBHUDDetail, bool) {
	if s == nil || convID == "" {
		return session.SessionDBHUDDetail{}, false
	}
	var best session.SessionDBHUDDetail
	found := false
	for _, root := range s.sessionRoots() {
		if root.RootDir == "" {
			continue
		}
		dbPath := session.ConversationDBPath(root.RootDir, convID)
		detail, ok := s.Sessions.ReadSessionDBHUDDetail(dbPath)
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
	s *Deps,
	convID string,
	detail session.SessionDBHUDDetail,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) *model.ComposerHUDMetrics {
	if len(detail.Rows) == 0 && detail.StepCount == 0 {
		return nil
	}

	dbAgg, latestRow, latestCost := sessionDBHUDUsage(s.Pricing, detail)

	modelID := strings.TrimSpace(detail.LastModelID)
	if modelID == "" {
		modelID = strings.TrimSpace(latestRow.ModelID)
	}
	usedTokens := detail.LastContextTokens
	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfile(s.Identities, s.ConfigStore, s.CatalogProbe, modelID, 0, domLimit)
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

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		Language:       lang,
		SourceKind:     "session_db",
		SourceLabel:    srcLabel,
		Context:        ctxMetrics,
		Performance:    sessionDBPerformance(detail, latestRow, dbAgg, latestCost, modelID, srcLabel),
		Routing:        buildPassiveModelHUDRouting(s.Identities, modelID),
		OptimizeStyle:  style,
	}
}

func sessionDBPerformance(detail session.SessionDBHUDDetail, latestRow session.SessionDBGenRow, dbAgg hudSessionAggregates, latestCost float64, modelID, srcLabel string) *model.ComposerHUDPerfMetrics {
	if len(detail.Rows) == 0 {
		return nil
	}
	var ttftPtr, durPtr *int64
	if latestRow.FirstTokenMs > 0 {
		ttftPtr = new(latestRow.FirstTokenMs)
	}
	var tpsPtr, e2ePtr *float64
	var genDurPtr *int64
	if latestRow.TokensPerSecond > 0 {
		tpsPtr = new(latestRow.TokensPerSecond)
		if latestRow.StreamingDurationMs > 0 {
			genDurPtr = new(latestRow.StreamingDurationMs)
		}
	}
	if latestRow.DurationMs > 0 && latestRow.OutputTotal > 0 {
		durPtr = new(latestRow.DurationMs)
		e2e := math.Round((float64(latestRow.OutputTotal)*1000.0/float64(latestRow.DurationMs))*10) / 10
		if e2e > 0 {
			e2ePtr = &e2e
		}
	}
	perf := &model.ComposerHUDPerfMetrics{
		FirstTokenMs:            ttftPtr,
		TokensPerSecond:         tpsPtr,
		TpsEstimated:            tpsPtr != nil,
		GenerationDurationMs:    genDurPtr,
		EndToEndTokensPerSecond: e2ePtr,
		DurationMs:              durPtr,
		LastTurnDurationMs:      latestRow.DurationMs,
		InputTokens:             positiveInt64Ptr(latestRow.InputTokens),
		OutputTokens:            positiveInt64Ptr(latestRow.OutputTotal),
		CacheReadTokens:         positiveInt64Ptr(latestRow.CacheRead),
		CacheWriteTokens:        positiveInt64Ptr(latestRow.CacheWrite),
		ReasoningTokens:         positiveInt64Ptr(latestRow.Reasoning),
		EstimatedCostUsd:        latestCost,
		SessionCostUsd:          dbAgg.TotalCostUSD,
		SessionTotalTokens:      detail.TotalTokens,
		ModelID:                 modelID,
		Status:                  "ok",
		Timestamp:               detail.UpdatedAtMs,
		Scope:                   "conversation",
		SourceKind:              "session_db",
		SourceLabel:             srcLabel,
	}
	applySessionPerfFallback(perf, dbAgg, true)
	applySessionAggregatesToPerf(perf, dbAgg, detail.StepCount)
	return perf
}

func sessionDBHUDUsage(pricing PricingProvider, detail session.SessionDBHUDDetail) (hudSessionAggregates, session.SessionDBGenRow, float64) {
	dbAgg := hudSessionAggregates{
		RequestCount:        len(detail.Rows),
		AvgFirstTokenMs:     detail.AvgFirstTokenMs,
		AvgDurationMs:       detail.AvgDurationMs,
		AvgTPS:              detail.AvgTPS,
		SessionTpsEstimated: detail.AvgTPS != nil && *detail.AvgTPS > 0,
		EstimatedP50Tps:     detail.AvgTPS,
	}
	var estSamples int
	var latestRow session.SessionDBGenRow
	var latestCost float64
	for i := range detail.Rows {
		r := detail.Rows[i]
		if r.TokensPerSecond > 0 {
			estSamples++
		}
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
		c := EstimateSessionDBRowCost(pricing, r)
		if c > 0 {
			dbAgg.TotalCostUSD += c
		}
		if r.TotalTokens > 0 || r.ModelID != "" || i == len(detail.Rows)-1 {
			latestCost = c
		}
	}
	if estSamples > 0 && detail.AvgTPS != nil {
		dbAgg.EstimatedTpsSamples = estSamples
	}
	return dbAgg, latestRow, latestCost
}

func buildHUDMetricsFromTranscript(
	s *Deps,
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	lang string,
) *model.ComposerHUDMetrics {
	var breakdown *session.ContextBreakdownResult
	appDataDir := ""
	if s.Paths != nil {
		appDataDir = s.Paths.SharedRuntimeDir()
	}
	if bd, err := s.Sessions.AnalyzeSessionContext(ctx, convID, appDataDir); err == nil && hasTranscriptBreakdownData(bd) {
		breakdown = bd
	} else {
		checkedRoots := make(map[string]bool, 3)
		if cleaned := strings.TrimSpace(appDataDir); cleaned != "" {
			clean := filepath.Clean(cleaned)
			checkedRoots[clean] = true
			if strings.EqualFold(filepath.Base(clean), model.AppDataDirName) {
				parent := filepath.Dir(clean)
				checkedRoots[filepath.Clean(filepath.Join(parent, model.IDEDataDirName))] = true
				checkedRoots[filepath.Clean(filepath.Join(parent, model.CLIDataDirName))] = true
			}
		}
		for _, root := range s.sessionRoots() {
			if root.RootDir == "" || checkedRoots[filepath.Clean(root.RootDir)] {
				continue
			}
			transcriptPath := filepath.Join(root.RootDir, "brain", convID, ".system_generated", "logs", session.TranscriptName)
			if bd, err := s.Sessions.AnalyzeTranscriptFile(ctx, convID, transcriptPath); err == nil && hasTranscriptBreakdownData(bd) {
				breakdown = bd
				break
			}
		}
	}
	if breakdown == nil {
		return nil
	}

	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfile(s.Identities, s.ConfigStore, s.CatalogProbe, breakdown.ModelID, 0, domLimit)
	breakdown.ApplyBudgetLimit(limitTokens)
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
		Routing:        buildPassiveModelHUDRouting(s.Identities, breakdown.ModelID),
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
