package reports

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

type repricedWindowMetrics struct {
	CostUSD          float64
	PricedTokens     int64
	UnpricedTokens   int64
	TotalTokens      int64
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	CoverageRatio    float64
	HasLowerBound    bool
	GapReason        model.QuotaConfidenceReason
	CacheHitRatio    *float64
	ModelShares      []repricedModelMetric
}

type repricedModelMetric struct {
	ModelID        string
	ReasoningLevel string
	CostUSD        float64
	Tokens         int64
}

// repriceWindowRecord 按 (model_id, context_bucket) 精确重算窗口费用与覆盖率，
// 绝不将聚合后的 Token 总和直接与 200k 阈值比较。
func repriceWindowRecord(
	rec quotaledger.QuotaCapacityWindowRecord,
	catalog *store.PricingCatalog,
	ignoreOverrides bool,
	identities *store.OfficialIdentityRegistry,
) repricedWindowMetrics {
	var out repricedWindowMetrics
	if rec.DirtyDeltaFraction > 0 {
		out.GapReason = dirtyConfidenceGapReason(rec.DirtyReasons)
	}
	byModel := make(map[string]*repricedModelMetric)

	for _, b := range rec.ModelBuckets {
		if b == nil {
			continue
		}
		tok := b.TotalTokens()
		if tok <= 0 {
			continue
		}
		out.TotalTokens += tok
		out.InputTokens += b.InputTokens
		out.OutputTokens += b.OutputTokens
		out.CacheReadTokens += b.CacheReadTokens
		out.CacheWriteTokens += b.CacheWriteTokens
		out.ReasoningTokens += b.ReasoningTokens

		keys := b.PricingKeys
		if len(keys) == 0 && identities != nil {
			keys = identities.UsagePriceKeys(b.ModelID, true, nil)
		}
		if len(keys) == 0 && b.ModelID != "" {
			keys = []string{b.ModelID}
		}
		est := catalog.EstimateCostWithKeysForContextBucket(
			keys, b.ContextBucket, ignoreOverrides,
			b.InputTokens, b.OutputTokens, b.CacheReadTokens, b.CacheWriteTokens, b.ReasoningTokens,
		)
		out.CostUSD += est.CostUSD
		out.PricedTokens += est.PricedTokens
		out.UnpricedTokens += tok - est.PricedTokens
		if !est.Complete {
			out.HasLowerBound = true
		}

		mid := b.ModelID
		if mid == "" {
			mid = "unknown"
		}
		rLvl := model.NormalizeQuotaReasoningLevel(b.ReasoningLevel)
		if rLvl == "" {
			rLvl = model.InferReasoningLevelFromModelID(mid)
		}
		mid = model.StripReasoningSuffixFromModelID(mid)
		mKey := modelReasoningKey(mid, rLvl)
		entry := byModel[mKey]
		if entry == nil {
			entry = &repricedModelMetric{ModelID: mid, ReasoningLevel: rLvl}
			byModel[mKey] = entry
		}
		entry.Tokens += tok
		entry.CostUSD += est.CostUSD
	}

	if out.TotalTokens > 0 {
		out.CoverageRatio = float64(out.PricedTokens) / float64(out.TotalTokens)
	}
	if rec.IncompleteCalls > 0 {
		out.HasLowerBound = true
	}
	if prompt := out.InputTokens + out.CacheReadTokens + out.CacheWriteTokens; prompt > 0 {
		ratio := float64(out.CacheReadTokens) / float64(prompt)
		out.CacheHitRatio = &ratio
	}
	out.ModelShares = make([]repricedModelMetric, 0, len(byModel))
	for _, entry := range byModel {
		out.ModelShares = append(out.ModelShares, *entry)
	}
	sort.Slice(out.ModelShares, func(i, j int) bool {
		if out.ModelShares[i].CostUSD != out.ModelShares[j].CostUSD {
			return out.ModelShares[i].CostUSD > out.ModelShares[j].CostUSD
		}
		if out.ModelShares[i].Tokens != out.ModelShares[j].Tokens {
			return out.ModelShares[i].Tokens > out.ModelShares[j].Tokens
		}
		if out.ModelShares[i].ModelID != out.ModelShares[j].ModelID {
			return out.ModelShares[i].ModelID < out.ModelShares[j].ModelID
		}
		return out.ModelShares[i].ReasoningLevel < out.ModelShares[j].ReasoningLevel
	})
	return out
}

func computeSampleHash(localSalt, accountID, family, window, bucketID string, normalizedReset int64) string {
	accSum := sha256.Sum256([]byte(localSalt + "|acc|" + accountID))
	accAnon := hex.EncodeToString(accSum[:])
	raw := fmt.Sprintf("%s|%s|%s|%s|%s|%d", localSalt, accAnon, family, window, bucketID, normalizedReset)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

type weightedValue struct {
	Value  float64
	Weight float64
}

// 等级和原因在同一处分配。多个条件同时命中时，先解释导致降级的记录缺失或样本分歧。
func (a *weightedSampleAccumulator) confidence(costSpread, tokenSpread float64, disputed bool) (string, model.QuotaConfidenceReason) {
	n := len(a.costVals)
	spread, spreadReason := costSpread, model.QuotaReasonCostSpread
	if tokenSpread > costSpread {
		spread, spreadReason = tokenSpread, model.QuotaReasonTokenSpread
	}
	// Kish 有效样本量。权重集中时，不能把一条长观测和几条短观测当作等量证据。
	effective := a.sumWeight * a.sumWeight / a.sumSquaredWeights
	switch {
	case disputed:
		return "low", model.QuotaReasonCostSpread
	case a.limitedWeight >= a.sumWeight/2:
		return "low", a.limitation()
	case n < 2:
		return "low", model.QuotaReasonFewWindows
	case spread >= .5:
		return "low", spreadReason
	case a.sumDelta < .6 || a.sumDelta/float64(n) < .15:
		return "low", model.QuotaReasonSmallSpan
	case effective < 1.5:
		return "low", model.QuotaReasonConcentrated
	case a.limitedWeight > 0:
		return "medium", a.limitation()
	case spread >= .25:
		return "medium", spreadReason
	case n < 5:
		return "medium", model.QuotaReasonFewWindows
	case a.sumDelta < 2:
		return "medium", model.QuotaReasonSmallSpan
	case effective < 3:
		return "medium", model.QuotaReasonConcentrated
	default:
		return "high", ""
	}
}

func (a *weightedSampleAccumulator) limitation() model.QuotaConfidenceReason {
	if a.hasLowerBound {
		return model.QuotaReasonLowerBound
	}
	if a.gapReason != "" {
		return a.gapReason
	}
	return model.QuotaReasonBackfill
}

// dirtyConfidenceGapReason 区分真正影响可信度的记录缺失与正常的进程重启跳过段。
// 仅因重启跳过的空白段不会混入干净段分子分母，其观测跨度缩短已体现在权重与 sumDelta 中。
func dirtyConfidenceGapReason(reasons []string) model.QuotaConfidenceReason {
	if len(reasons) == 0 {
		return model.QuotaReasonMissingInterval
	}
	if slices.Contains(reasons, dirtyReasonExternalConsumption) {
		return model.QuotaReasonUnmatchedUsage
	}
	for _, r := range reasons {
		if r != "" && r != dirtyReasonProcessRestartGap {
			return model.QuotaReasonMissingInterval
		}
	}
	return ""
}

func weightedQuantile(items []weightedValue, q float64) float64 {
	if len(items) == 0 {
		return 0
	}
	sorted := make([]weightedValue, 0, len(items))
	totalWeight := 0.0
	for _, it := range items {
		if math.IsNaN(it.Value) || math.IsInf(it.Value, 0) || it.Weight <= 0 {
			continue
		}
		sorted = append(sorted, it)
		totalWeight += it.Weight
	}
	if len(sorted) == 0 || totalWeight <= 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0].Value
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Value == sorted[j].Value {
			return sorted[i].Weight < sorted[j].Weight
		}
		return sorted[i].Value < sorted[j].Value
	})
	if q <= 0 {
		return sorted[0].Value
	}
	if q >= 1 {
		return sorted[len(sorted)-1].Value
	}
	cdfs := make([]float64, len(sorted))
	cum := 0.0
	for i, it := range sorted {
		cdfs[i] = (cum + 0.5*it.Weight) / totalWeight
		cum += it.Weight
	}
	if q <= cdfs[0] {
		return sorted[0].Value
	}
	if q >= cdfs[len(cdfs)-1] {
		return sorted[len(sorted)-1].Value
	}
	for i := 0; i < len(cdfs)-1; i++ {
		if q <= cdfs[i+1] {
			span := cdfs[i+1] - cdfs[i]
			if span <= 0 {
				return sorted[i+1].Value
			}
			t := (q - cdfs[i]) / span
			return sorted[i].Value + t*(sorted[i+1].Value-sorted[i].Value)
		}
	}
	return sorted[len(sorted)-1].Value
}

func medianFloat64(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	slices.Sort(cp)
	n := len(cp)
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2
}

func isSafeDominantModelID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	first := id[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')) {
		return false
	}
	for i := 1; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '/' || c == ':' || c == '@'
		if !ok {
			return false
		}
	}
	return true
}

func scaleTokenBreakdown(totalTok, wSum, wIn, wOut, wCR, wCW, wReas float64) model.QuotaValueTokenBreakdown {
	if totalTok <= 0 || wSum <= 0 {
		return model.QuotaValueTokenBreakdown{}
	}
	return model.QuotaValueTokenBreakdown{
		TotalTokens: int64(math.Round(totalTok)),
		Input:       int64(math.Round(totalTok * (wIn / wSum))),
		Output:      int64(math.Round(totalTok * (wOut / wSum))),
		CacheRead:   int64(math.Round(totalTok * (wCR / wSum))),
		CacheWrite:  int64(math.Round(totalTok * (wCW / wSum))),
		Reasoning:   int64(math.Round(totalTok * (wReas / wSum))),
	}
}
