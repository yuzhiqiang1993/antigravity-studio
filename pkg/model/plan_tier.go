package model

import (
	"strings"
	"time"
)

// QuotaCommunityRefreshInterval 仅用于可见的套餐估值页，后台同步有独立的周期。
const QuotaCommunityRefreshInterval = 15 * time.Minute

const (
	PlanTierFree     = "FREE"
	PlanTierPro      = "PRO"
	PlanTierUltra5x  = "ULTRA_5X"
	PlanTierUltra20x = "ULTRA_20X"

	PlanTierSourceManual   = "manual"
	PlanTierSourceInferred = "inferred"
	PlanTierSourceDefault  = "default"
)

// AllPlanTiers 按展示顺序枚举全部 4 个套餐估值档位。
var AllPlanTiers = []string{
	PlanTierFree,
	PlanTierPro,
	PlanTierUltra5x,
	PlanTierUltra20x,
}

// IsUltraPlanTier 判断规范套餐档位是否属于 Ultra（5x 或 20x）。
func IsUltraPlanTier(planTier string) bool {
	return planTier == PlanTierUltra5x || planTier == PlanTierUltra20x
}

// ResolveBaseAccountTier 按快照权威证据解析基础订阅大档（FREE / PRO / ULTRA / ENTERPRISE）。
// 与前端 tierResolver.ts 保持一致：有快照时以快照为准，无快照时回退账号资料。
func ResolveBaseAccountTier(acc AccountInfo, snap *AccountQuotaSnapshot) AccountTier {
	if snap != nil {
		if paid, ok := TierFromEvidence(snap.PaidTierID, snap.PaidTierName); ok {
			return paid
		}
		tierName := ""
		if snap.TierName != nil {
			tierName = *snap.TierName
		}
		current, currentOK := TierFromEvidence(snap.CurrentTierID, tierName)
		if currentOK && current != TierFree {
			return current
		}
		switch strings.ToUpper(strings.TrimSpace(string(snap.Tier))) {
		case string(TierUltra):
			return TierUltra
		case string(TierEnterprise):
			return TierEnterprise
		case string(TierPro):
			return TierPro
		}
		if snap.IsPro {
			return TierPro
		}
		if currentOK {
			return current
		}
		return TierFree
	}
	switch strings.ToUpper(strings.TrimSpace(string(acc.Profile.Tier))) {
	case string(TierUltra):
		return TierUltra
	case string(TierEnterprise):
		return TierEnterprise
	case string(TierPro):
		return TierPro
	default:
		return TierFree
	}
}

// ResolveEffectivePlanTier 解析账号最终生效的 4 档套餐归类、来源与 Ultra 区分确定性。
//
// 契约：
//   - FREE / PRO（含 ENTERPRISE 归并入 PRO）按权威快照或账号档案判定，source = "inferred"；
//   - ULTRA 优先采用 acc.UltraTier（"5x" / "20x" -> source = "manual", unambiguousUltra = true）；
//   - 否则扫描 PaidTierID / CurrentTierID / PaidTierName / TierName：
//     含 lite 或 5x -> ULTRA_5X, "inferred", true；
//     显式含 20x -> ULTRA_20X, "inferred", true；
//     仅含模糊 ultra ID（如 g1-ultra-tier / ultra-tier）-> ULTRA_20X, "inferred", false；
//     完全无线索 -> ULTRA_5X, "default", false。
func ResolveEffectivePlanTier(acc AccountInfo, snap *AccountQuotaSnapshot) (planTier string, source string, unambiguousUltra bool) {
	base := ResolveBaseAccountTier(acc, snap)
	switch base {
	case TierFree:
		return PlanTierFree, PlanTierSourceInferred, false
	case TierPro, TierEnterprise:
		return PlanTierPro, PlanTierSourceInferred, false
	case TierUltra:
		return resolveUltraPlanTier(acc.UltraTier, snap)
	default:
		return PlanTierFree, PlanTierSourceInferred, false
	}
}

func resolveUltraPlanTier(manualRaw UltraTier, snap *AccountQuotaSnapshot) (string, string, bool) {
	if manual, ok := NormalizeUltraTier(manualRaw); ok && manual != UltraTierAuto {
		if manual == UltraTier20x {
			return PlanTierUltra20x, PlanTierSourceManual, true
		}
		return PlanTierUltra5x, PlanTierSourceManual, true
	}
	if snap == nil {
		return PlanTierUltra5x, PlanTierSourceDefault, false
	}
	tierName := ""
	if snap.TierName != nil {
		tierName = *snap.TierName
	}
	ambiguousUltraID := false
	ids := []string{snap.PaidTierID, snap.CurrentTierID}
	for _, raw := range ids {
		v := strings.ToLower(strings.TrimSpace(raw))
		if !strings.Contains(v, "ultra") {
			continue
		}
		if strings.Contains(v, "lite") || strings.Contains(v, "5x") {
			return PlanTierUltra5x, PlanTierSourceInferred, true
		}
		if strings.Contains(v, "20x") {
			return PlanTierUltra20x, PlanTierSourceInferred, true
		}
		ambiguousUltraID = true
	}
	names := []string{snap.PaidTierName, tierName}
	for _, raw := range names {
		v := strings.ToLower(strings.TrimSpace(raw))
		if !strings.Contains(v, "ultra") {
			continue
		}
		if strings.Contains(v, "lite") || strings.Contains(v, "5x") {
			return PlanTierUltra5x, PlanTierSourceInferred, true
		}
		if strings.Contains(v, "20x") {
			return PlanTierUltra20x, PlanTierSourceInferred, true
		}
	}
	if ambiguousUltraID {
		return PlanTierUltra20x, PlanTierSourceInferred, false
	}
	return PlanTierUltra5x, PlanTierSourceDefault, false
}

// NormalizeQuotaReasoningLevel 将原始推理等级归一到标准键（x_high/max/high/medium/low/adaptive/thinking/off）。
func NormalizeQuotaReasoningLevel(raw string) string {
	norm := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), "-", "_")
	switch norm {
	case "x_high", "xhigh", "extra_high":
		return ReasoningLevelXHigh
	case "max":
		return ReasoningLevelMax
	case "high":
		return ReasoningLevelHigh
	case "medium", "med":
		return ReasoningLevelMedium
	case "low", "minimal", "extra_low":
		return ReasoningLevelLow
	case "adaptive":
		return ReasoningLevelAdaptive
	case "thinking":
		return "thinking"
	case "off", "none", "disabled":
		return ReasoningLevelOff
	default:
		return ""
	}
}

var reasoningModelSuffixes = []struct {
	suffix string
	level  string
}{
	{"-extra-high", ReasoningLevelXHigh},
	{"-extra_high", ReasoningLevelXHigh},
	{"-x-high", ReasoningLevelXHigh},
	{"-x_high", ReasoningLevelXHigh},
	{"-xhigh", ReasoningLevelXHigh},
	{"-extra-low", ReasoningLevelLow},
	{"-extra_low", ReasoningLevelLow},
	{"-minimal", ReasoningLevelLow},
	{"-adaptive", ReasoningLevelAdaptive},
	{"-thinking", "thinking"},
	{"-medium", ReasoningLevelMedium},
	{"-high", ReasoningLevelHigh},
	{"-low", ReasoningLevelLow},
	{"-max", ReasoningLevelMax},
	{"-off", ReasoningLevelOff},
}

// InferReasoningLevelFromModelID 从模型 ID 后缀或括号标注提取标准推理等级（无法识别返回空串）。
func InferReasoningLevelFromModelID(modelID string) string {
	s := strings.TrimSpace(modelID)
	if s == "" {
		return ""
	}
	if idx := strings.LastIndex(s, "("); idx >= 0 && strings.HasSuffix(s, ")") {
		if lvl := NormalizeQuotaReasoningLevel(s[idx+1 : len(s)-1]); lvl != "" {
			return lvl
		}
		s = strings.TrimSpace(s[:idx])
	}
	lower := strings.ToLower(s)
	for _, entry := range reasoningModelSuffixes {
		if strings.HasSuffix(lower, entry.suffix) {
			return entry.level
		}
	}
	return ""
}

// StripReasoningSuffixFromModelID 剥离模型 ID 尾部的推理等级后缀（如 gemini-3-pro-xhigh -> gemini-3-pro）。
func StripReasoningSuffixFromModelID(modelID string) string {
	s := strings.TrimSpace(modelID)
	lower := strings.ToLower(s)
	for _, entry := range reasoningModelSuffixes {
		if strings.HasSuffix(lower, entry.suffix) && len(s) > len(entry.suffix) {
			return s[:len(s)-len(entry.suffix)]
		}
	}
	return s
}

// QuotaValueEstimateReport 描述全量套餐 5h/周额度估值报告（本机实测 + 匿名社区汇总）。
type QuotaValueEstimateReport struct {
	GeneratedAtMs int64                    `json:"generated_at_ms"`
	CNYRate       float64                  `json:"cny_rate"`
	CommunityMeta QuotaValueCommunityMeta  `json:"community_meta"`
	Families      []QuotaValueFamilyReport `json:"families"`
}

// QuotaValueCommunityMeta 描述匿名社区汇总的开关、缓存新鲜度与离线状态。
type QuotaValueCommunityMeta struct {
	Enabled         bool  `json:"enabled"`
	ShareEnabled    bool  `json:"share_enabled"`
	Available       bool  `json:"available"`
	OfflineFallback bool  `json:"offline_fallback"`
	FetchedAtMs     int64 `json:"fetched_at_ms"`
	GeneratedAt     int64 `json:"generated_at"`
	WindowDays      int   `json:"window_days"`
	MinContributors int   `json:"min_contributors"`
	PendingUploads  int   `json:"pending_uploads"`
}

// QuotaValueFamilyReport 单个官方额度池（claude | gemini）的 4 档套餐估值与池内算力预测。
type QuotaValueFamilyReport struct {
	Family       string                   `json:"family"`
	Tiers        []QuotaTierValueEstimate `json:"tiers"`
	PoolForecast *QuotaPoolForecast       `json:"pool_forecast,omitempty"`
}

// QuotaPoolForecast 描述当前模型族在账号池内的剩余等效算力（USD）及按近期真实速率推算的燃尽 ETA。
// 缺少足够估值基准或近期消耗样本时对应字段省略，不编造估算值。
type QuotaPoolForecast struct {
	RemainingFiveHourUSD *float64 `json:"remaining_five_hour_usd,omitempty"`
	RemainingWeeklyUSD   *float64 `json:"remaining_weekly_usd,omitempty"`
	BurnRateUSDPerHour   *float64 `json:"burn_rate_usd_per_hour,omitempty"`
	FiveHourETASeconds   *int64   `json:"five_hour_eta_seconds,omitempty"`
	WeeklyETASeconds     *int64   `json:"weekly_eta_seconds,omitempty"`
	CoveredAccounts      int      `json:"covered_accounts"`
	TotalPoolAccounts    int      `json:"total_pool_accounts"`
}

// QuotaTierValueEstimate 单个套餐档位在当前模型族下的 5h/周估值与账号明细。
type QuotaTierValueEstimate struct {
	TierKey               string `json:"tier_key"`
	AccountCount          int    `json:"account_count"`
	UnconfirmedUltraCount int    `json:"unconfirmed_ultra_count,omitempty"`
	FiveHourSupported     bool   `json:"five_hour_supported"`
	// FiveHourUnitsPerWeek 按同期额度扣减折算。没有可配对的快照时省略。
	FiveHourUnitsPerWeek float64                    `json:"five_hour_units_per_week,omitempty"`
	FiveHour             QuotaWindowDualEstimate    `json:"five_hour"`
	Weekly               QuotaWindowDualEstimate    `json:"weekly"`
	Accounts             []QuotaAccountWindowSample `json:"accounts"`
}

// QuotaWindowDualEstimate 同一窗口下彼此独立的本机实测与社区匿名汇总估值。
type QuotaWindowDualEstimate struct {
	Local     *QuotaWindowValueEstimate     `json:"local,omitempty"`
	Community *QuotaCommunityWindowEstimate `json:"community,omitempty"`
}

// QuotaWindowSampleEvidence 描述参与本机满额估算的单条样本依据（账号、消耗比例、模型与推理等级及实测/折算用量）。
type QuotaWindowSampleEvidence struct {
	AccountID            string                 `json:"account_id"`
	Email                string                 `json:"email"`
	Source               string                 `json:"source"` // "sealed" | "active" | "cold"
	ConsumedPercent      float64                `json:"consumed_percent"`
	ObservedCostUSD      float64                `json:"observed_cost_usd"`
	CostLowerBound       bool                   `json:"cost_lower_bound,omitempty"`
	ObservedTokens       int64                  `json:"observed_tokens"`
	ProjectedFullCostUSD float64                `json:"projected_full_cost_usd"`
	ProjectedFullTokens  float64                `json:"projected_full_tokens"`
	RequestCount         int                    `json:"request_count"`
	ObservedAtMs         int64                  `json:"observed_at_ms"`
	Models               []QuotaValueModelShare `json:"models,omitempty"`
}

// QuotaConfidenceReason 记录影响本次估算可信度的主要原因，供原生界面解释。
type QuotaConfidenceReason string

const (
	QuotaReasonFewWindows      QuotaConfidenceReason = "few_windows"
	QuotaReasonSmallSpan       QuotaConfidenceReason = "small_span"
	QuotaReasonConcentrated    QuotaConfidenceReason = "concentrated"
	QuotaReasonCostSpread      QuotaConfidenceReason = "cost_spread"
	QuotaReasonTokenSpread     QuotaConfidenceReason = "token_spread"
	QuotaReasonLowerBound      QuotaConfidenceReason = "lower_bound"
	QuotaReasonMissingInterval QuotaConfidenceReason = "missing_interval"
	QuotaReasonUnmatchedUsage  QuotaConfidenceReason = "unmatched_usage"
	QuotaReasonBackfill        QuotaConfidenceReason = "backfill"
)

// QuotaWindowValueEstimate 本机网关实测折算的 100% 完整窗口估值。
type QuotaWindowValueEstimate struct {
	Status               string                      `json:"status"`
	Confidence           string                      `json:"confidence"`
	ConfidenceReason     QuotaConfidenceReason       `json:"-"`
	SampleWindowCount    int                         `json:"sample_window_count"`
	IncludesLiveWindow   bool                        `json:"includes_live_window,omitempty"`
	EstimatedCostUSD     float64                     `json:"estimated_cost_usd"`
	CostUSDP25           *float64                    `json:"cost_usd_p25,omitempty"`
	CostUSDP75           *float64                    `json:"cost_usd_p75,omitempty"`
	EstimatedTotalTokens float64                     `json:"estimated_total_tokens"`
	TotalTokensP25       *float64                    `json:"total_tokens_p25,omitempty"`
	TotalTokensP75       *float64                    `json:"total_tokens_p75,omitempty"`
	PricingCoverageRatio float64                     `json:"pricing_coverage_ratio"`
	CostLowerBound       bool                        `json:"cost_lower_bound"`
	PromptCacheHitRatio  *float64                    `json:"prompt_cache_hit_ratio,omitempty"`
	TokenBreakdown       QuotaValueTokenBreakdown    `json:"token_breakdown"`
	ModelMix             []QuotaValueModelShare      `json:"model_mix"`
	Samples              []QuotaWindowSampleEvidence `json:"samples,omitempty"`
}

// QuotaValueTokenRatio 五维 Token 归一化占比（0 ~ 1）。
type QuotaValueTokenRatio struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
	Reasoning  float64 `json:"reasoning"`
}

// QuotaCommunityWindowEstimate 社区匿名实测折算的 100% 完整窗口参考估值。
type QuotaCommunityWindowEstimate struct {
	Status              string                   `json:"status"`
	ContributorCount    int                      `json:"contributor_count"`
	SampleCount         int                      `json:"sample_count"`
	CostUSDMin          *float64                 `json:"cost_usd_min,omitempty"`
	CostUSDP25          *float64                 `json:"cost_usd_p25,omitempty"`
	CostUSDP50          *float64                 `json:"cost_usd_p50,omitempty"`
	CostUSDP75          *float64                 `json:"cost_usd_p75,omitempty"`
	CostUSDMax          *float64                 `json:"cost_usd_max,omitempty"`
	TotalTokensMin      *float64                 `json:"total_tokens_min,omitempty"`
	TotalTokensP25      *float64                 `json:"total_tokens_p25,omitempty"`
	TotalTokensP50      *float64                 `json:"total_tokens_p50,omitempty"`
	TotalTokensP75      *float64                 `json:"total_tokens_p75,omitempty"`
	TotalTokensMax      *float64                 `json:"total_tokens_max,omitempty"`
	MedianCacheHitRatio *float64                 `json:"median_cache_hit_ratio,omitempty"`
	TokenRatio          *QuotaValueTokenRatio    `json:"token_ratio,omitempty"`
	TokenBreakdown      QuotaValueTokenBreakdown `json:"token_breakdown"`
	TopModels           []QuotaValueModelShare   `json:"top_models"`
}

// QuotaValueTokenBreakdown 五维 Token 构成（兼容前端 UsageTokenBreakdownStrip）。
type QuotaValueTokenBreakdown struct {
	TotalTokens  int64 `json:"total_tokens"`
	Input        int64 `json:"input"`
	Output       int64 `json:"output"`
	CacheRead    int64 `json:"cache_read"`
	CacheWrite   int64 `json:"cache_write"`
	Reasoning    int64 `json:"reasoning"`
	Unattributed int64 `json:"unattributed"`
}

// QuotaValueModelShare 窗口样本内的主力模型与推理等级分布。
type QuotaValueModelShare struct {
	ModelID          string  `json:"model_id"`
	DisplayName      string  `json:"display_name"`
	ReasoningLevel   string  `json:"reasoning_level,omitempty"`
	ShareRatio       float64 `json:"share_ratio"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd,omitempty"`
	EstimatedTokens  float64 `json:"estimated_tokens,omitempty"`
}

// QuotaAccountWindowSample 单个官方账号在当前模型族下的实时窗口进度与样本计数。
type QuotaAccountWindowSample struct {
	AccountID            string                   `json:"account_id"`
	Email                string                   `json:"email"`
	PlanTier             string                   `json:"plan_tier"`
	TierSource           string                   `json:"tier_source"`
	UnambiguousUltra     bool                     `json:"unambiguous_ultra,omitempty"`
	CurrentFiveHour      *QuotaWindowLiveSnapshot `json:"current_five_hour,omitempty"`
	CurrentWeekly        *QuotaWindowLiveSnapshot `json:"current_weekly,omitempty"`
	CompletedWindowCount int                      `json:"completed_window_count"`
}

// QuotaEstimateProgress 记录单个账号还缺什么。进度和门槛均用百分数，不能跨账号相加。
type QuotaEstimateProgress struct {
	Reason          string  `json:"reason"`
	Percent         float64 `json:"percent"`
	RequiredPercent float64 `json:"required_percent"`
}

// QuotaWindowLiveSnapshot 单个账号当前活跃窗口的实时消耗进度与参考估值。
type QuotaWindowLiveSnapshot struct {
	BucketID             string                 `json:"bucket_id,omitempty"`
	ObservedRequests     int                    `json:"observed_requests,omitempty"`
	CanEstimatePace      bool                   `json:"can_estimate_pace,omitempty"`
	ConsumedPercent      float64                `json:"consumed_percent"`
	CleanConsumedPercent float64                `json:"clean_consumed_percent"`
	Pending              *QuotaEstimateProgress `json:"pending,omitempty"`
	ObservedTokens       int64                  `json:"observed_tokens"`
	ObservedCostUSD      float64                `json:"observed_cost_usd"`
	ProjectedFullTokens  *float64               `json:"projected_full_tokens,omitempty"`
	ProjectedFullCostUSD *float64               `json:"projected_full_cost_usd,omitempty"`
	PricingIncomplete    bool                   `json:"pricing_incomplete"`
	SuspectedOffGateway  bool                   `json:"suspected_off_gateway"`
	IsColdBackfill       bool                   `json:"is_cold_backfill,omitempty"`
	ResetAtEpochSec      *int64                 `json:"reset_at_epoch_sec,omitempty"`
}
