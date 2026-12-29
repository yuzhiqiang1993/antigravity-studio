package hud

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

var hudDOMContextWindowPattern = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*([kKmM])$`)

var hudBYOKCatalogID = regexp.MustCompile(`^byok-(.+)-[0-9a-f]{8}(-.*)?$`)

func lookupBYOKVariantDisplayName(cfg *model.AppConfig, ids ...string) string {
	if cfg == nil {
		return ""
	}
	for _, id := range ids {
		key := model.NormalizeModelID(strings.ToLower(id))
		if key == "" {
			continue
		}
		for _, v := range cfg.ModelRouteVariants {
			if strings.EqualFold(key, v.CatalogModelID) || strings.EqualFold(key, v.VariantID) || strings.EqualFold(key, v.RuntimeModelID) {
				if name := strings.TrimSpace(v.DisplayName); name != "" {
					return name
				}
			}
		}
	}
	return ""
}

func hudContextModelName(id string, cfg *model.AppConfig) string {
	if name := lookupBYOKVariantDisplayName(cfg, id); name != "" {
		return name
	}
	key := model.NormalizeModelID(strings.ToLower(id))
	// 已删除的 BYOK 配置仍可能出现在历史会话中。
	if parts := hudBYOKCatalogID.FindStringSubmatch(key); parts != nil {
		return parts[1] + parts[2]
	}
	return ""
}

func buildGatewayContextMetricsWithCandidates(
	identities *store.OfficialIdentityRegistry,
	cfgStore *store.ConfigStore,
	catalogProbe *catalog.Probe,
	modelID string,
	modelCandidates []string,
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

	candidates := append(append([]string(nil), modelCandidates...), modelID)
	limitTokens, physicalLimit, compThreshold, limitKind := resolveHUDContextProfileCandidates(identities, cfgStore, catalogProbe, candidates, cbLimit, cbLimitKind, domLimit)
	if cbPhysical > 0 && (physicalLimit <= 0 || limitKind == "" || limitKind == "host_reported" || (limitTokens == cbLimit && cbPhysical > physicalLimit)) {
		physicalLimit = cbPhysical
	}
	if compThreshold <= 0 && cbThreshold > 0 && limitKind == cbLimitKind && limitTokens == cbLimit && limitTokens > 0 {
		compThreshold = cbThreshold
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
		SourceLabel:    msgNewChat.Text(lang),
		OptimizeStyle:  style,
		UpdatedAt:      nowMs,
	}
}

func resolveHUDContextProfile(
	identities *store.OfficialIdentityRegistry,
	cfgStore *store.ConfigStore,
	probe *catalog.Probe,
	modelID string,
	overrideLimit int64,
	domLimit int64,
) (limitTokens, physicalLimit, compressionThreshold int64, limitKind string) {
	return resolveHUDContextProfileCandidates(identities, cfgStore, probe, []string{modelID}, overrideLimit, "host_reported", domLimit)
}

func resolveHUDContextProfileCandidates(
	identities *store.OfficialIdentityRegistry,
	cfgStore *store.ConfigStore,
	probe *catalog.Probe,
	modelCandidates []string,
	overrideLimit int64,
	overrideKind string,
	domLimit int64,
) (limitTokens, physicalLimit, compressionThreshold int64, limitKind string) {
	var cfg *model.AppConfig
	if cfgStore != nil {
		cfg = cfgStore.ReadOnlySnapshot()
	}
	profile := requestctx.ResolveModelContextProfile(identities, modelCandidates, cfg, probe)
	physicalLimit = profile.PhysicalLimit
	// DOM 只报告模型选择按钮上的标称容量，可能经过取整。
	if physicalLimit <= 0 {
		physicalLimit = domLimit
	}
	if profile.WorkingLimitConfirmed {
		limitTokens, compressionThreshold, limitKind = profile.WorkingLimit, profile.CompressionThreshold, profile.LimitKind
	}
	if overrideLimit > 0 && (profile.PhysicalLimit <= 0 || overrideLimit <= profile.PhysicalLimit) {
		switch overrideKind {
		case requestctx.LimitKindOfficialCompression:
			if limitTokens == 0 {
				limitTokens, limitKind = overrideLimit, overrideKind
			}
		case "host_reported":
			if (limitTokens == 0 && overrideLimit != profile.PhysicalLimit) || (limitKind == requestctx.LimitKindPhysical && overrideLimit < limitTokens) {
				limitTokens, limitKind = overrideLimit, overrideKind
			}
		case requestctx.LimitKindPhysical:
			if physicalLimit == 0 {
				physicalLimit = overrideLimit
			}
		}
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
	TotalCostUSD        float64
	TotalTokens         int64
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheWriteTokens    int64
	ReasoningTokens     int64
	RequestCount        int
	AvgFirstTokenMs     *int64
	AvgDurationMs       *int64
	AvgTPS              *float64
	SessionTpsEstimated bool
	ExactP50Tps         *float64
	ExactTpsSamples     int
	EstimatedP50Tps     *float64
	EstimatedTpsSamples int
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
		perf.SessionTpsEstimated = agg.SessionTpsEstimated
	}
	if perf.SessionExactTpsSamples == 0 && agg.ExactTpsSamples > 0 && agg.ExactP50Tps != nil {
		v := *agg.ExactP50Tps
		perf.SessionExactP50Tps = &v
		perf.SessionExactTpsSamples = agg.ExactTpsSamples
	}
	if perf.SessionEstimatedTpsSamples == 0 && agg.EstimatedTpsSamples > 0 && agg.EstimatedP50Tps != nil {
		v := *agg.EstimatedP50Tps
		perf.SessionEstimatedP50Tps = &v
		perf.SessionEstimatedTpsSamples = agg.EstimatedTpsSamples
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
			perf.TpsEstimated = agg.SessionTpsEstimated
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
		perf.TpsEstimated = agg.SessionTpsEstimated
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

func hudRealTurnDurationMs(perf *model.ComposerHUDPerfMetrics) int64 {
	if perf == nil {
		return 0
	}
	if perf.LastTurnDurationMs > 0 {
		return perf.LastTurnDurationMs
	}
	if !perf.DurationFallbackUsed && perf.DurationMs != nil && *perf.DurationMs > 0 {
		return *perf.DurationMs
	}
	return 0
}

func positiveInt64Ptr(v int64) *int {
	if v <= 0 {
		return nil
	}
	iv := int(v)
	return &iv
}
