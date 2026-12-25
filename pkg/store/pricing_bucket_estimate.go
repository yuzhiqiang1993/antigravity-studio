package store

import (
	"math"
	"strconv"
	"strings"
)

const (
	// PricingContextBucketStd 表示单次请求 prompt <= 200k 的标准上下文分桶。
	PricingContextBucketStd = "std"
	// PricingContextBucketOver200k 表示单次请求 prompt > 200k 的长上下文阶梯分桶。
	PricingContextBucketOver200k = "over_200k"
	// PricingLongContextThreshold 主流长上下文阶梯切换阈值（input + cache_read + cache_write）。
	PricingLongContextThreshold int64 = 200_000
)

func pricingPromptSize(input, cacheRead, cacheWrite int64) (int64, bool) {
	total := input
	for _, v := range [...]int64{cacheRead, cacheWrite} {
		if total > math.MaxInt64-v {
			return math.MaxInt64, true
		}
		total += v
	}
	return total, false
}

// EstimateQuotaCall 在累加前记录单次请求跨过的最高分界点。取本机和公共价格表的
// 分界点并集，保证跨档请求不会在台账中合并。始终保留旧版的 200k 分界。
func (pc *PricingCatalog) EstimateQuotaCall(standard *PricingCatalog, keys []string,
	input, output, cacheRead, cacheWrite, reasoning int64,
) (PricingEstimate, string) {
	rate, key, overrideKey, custom, ok := pc.LookupRateWithKeys(keys)
	est := EstimateCostWithRate(rate, key, ok, input, output, cacheRead, cacheWrite, reasoning)
	est.FromOverride, est.OverrideKey = custom, overrideKey
	prompt, overflow := pricingPromptSize(input, cacheRead, cacheWrite)
	var threshold int64
	if prompt > PricingLongContextThreshold {
		threshold = PricingLongContextThreshold
	}
	include := func(r ModelPricingRate) {
		for _, tier := range r.tiers {
			if !overflow && prompt <= tier.ThresholdTokens {
				break
			}
			threshold = max(threshold, tier.ThresholdTokens)
		}
	}
	include(rate)
	if standard != nil && (standard != pc || custom) {
		publicRate, _, _ := standard.lookupStandardCatalogWithKeys(keys)
		include(publicRate)
	}
	switch threshold {
	case 0:
		return est, PricingContextBucketStd
	case PricingLongContextThreshold:
		return est, PricingContextBucketOver200k
	default:
		return est, "over_" + strconv.FormatInt(threshold, 10)
	}
}

// EstimateCostWithKeysForContextBucket 按采集时的费率档位重算，不用多条请求的总和判断档位。
// ignoreOverrides 为 true 时跳过用户自定义 PricingOverrides，仅使用标准公共目录费率（供社区样本重算）。
func (pc *PricingCatalog) EstimateCostWithKeysForContextBucket(
	keys []string,
	contextBucket string,
	ignoreOverrides bool,
	input, output, cacheRead, cacheWrite, reasoning int64,
) PricingEstimate {
	if pc == nil || len(keys) == 0 {
		return PricingEstimate{}
	}
	var (
		rate         ModelPricingRate
		matchedKey   string
		overrideKey  string
		fromOverride bool
		ok           bool
	)
	if ignoreOverrides {
		rate, matchedKey, ok = pc.lookupStandardCatalogWithKeys(keys)
	} else {
		rate, matchedKey, overrideKey, fromOverride, ok = pc.LookupRateWithKeys(keys)
	}
	est := estimateCostForContextBucket(rate, matchedKey, ok, contextBucket, input, output, cacheRead, cacheWrite, reasoning)
	est.FromOverride = fromOverride
	est.OverrideKey = overrideKey
	return est
}

func (pc *PricingCatalog) lookupStandardCatalogWithKeys(keys []string) (ModelPricingRate, string, bool) {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	for _, candidate := range keys {
		if r, mk, hit := pc.lookupCatalogLocked(candidate); hit {
			return r, mk, true
		}
	}
	return ModelPricingRate{}, "", false
}

func estimateCostForContextBucket(
	rate ModelPricingRate,
	key string,
	ok bool,
	contextBucket string,
	input, output, cacheRead, cacheWrite, reasoning int64,
) PricingEstimate {
	estimate := PricingEstimate{Matched: ok, Key: key}
	if !ok || input < 0 || output < 0 || cacheRead < 0 || cacheWrite < 0 || reasoning < 0 {
		return estimate
	}
	if contextBucket == PricingContextBucketOver200k {
		rate = applyTierForPrompt(rate, PricingLongContextThreshold+1, false)
	} else if raw, found := strings.CutPrefix(contextBucket, "over_"); found {
		threshold, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || threshold <= 0 {
			return PricingEstimate{}
		}
		rate = applyTierForPrompt(rate, threshold+1, threshold == math.MaxInt64)
	}
	return computeFlatRateEstimate(rate, key, input, output, cacheRead, cacheWrite, reasoning)
}

func applyTierForPrompt(rate ModelPricingRate, prompt int64, overflow bool) ModelPricingRate {
	for _, tier := range rate.tiers {
		if !overflow && prompt <= tier.ThresholdTokens {
			break
		}
		if tier.present&pricingInput != 0 {
			rate.Input = tier.Input
		}
		if tier.present&pricingOutput != 0 {
			rate.Output = tier.Output
		}
		if tier.present&pricingCacheRead != 0 {
			rate.CacheRead = tier.CacheRead
		}
		if tier.present&pricingCacheWrite != 0 {
			rate.CacheWrite = tier.CacheWrite
		}
		if tier.present&pricingReasoning != 0 {
			rate.Reasoning = tier.Reasoning
		}
		rate.present |= tier.present
		if tier.present&pricingReasoning != 0 {
			rate.reasoningFromOutput = false
		}
		if rate.reasoningFromOutput && rate.present&pricingOutput != 0 {
			rate.Reasoning = rate.Output
			rate.present |= pricingReasoning
		}
	}
	return rate
}

func computeFlatRateEstimate(rate ModelPricingRate, key string, input, output, cacheRead, cacheWrite, reasoning int64) PricingEstimate {
	estimate := PricingEstimate{Matched: true, Key: key, Complete: true}
	tokens := [...]int64{input, output, cacheRead, cacheWrite, reasoning}
	prices := [...]float64{rate.Input, rate.Output, rate.CacheRead, rate.CacheWrite, rate.Reasoning}
	for i, dim := range pricingDimensions {
		if tokens[i] == 0 {
			continue
		}
		if rate.present&dim.bit == 0 {
			estimate.Complete = false
			continue
		}
		cost := float64(tokens[i]) / 1_000_000 * prices[i]
		if math.IsInf(cost, 0) || math.IsInf(estimate.CostUSD+cost, 0) {
			estimate.Complete = false
			continue
		}
		estimate.CostUSD += cost
		estimate.PricedTokens += min(tokens[i], math.MaxInt64-estimate.PricedTokens)
	}
	if cacheRead > 0 && rate.present&(pricingInput|pricingCacheRead) == pricingInput|pricingCacheRead && rate.Input > rate.CacheRead {
		savings := float64(cacheRead) / 1_000_000 * (rate.Input - rate.CacheRead)
		if !math.IsInf(savings, 0) {
			estimate.SavingsUSD = savings
		} else {
			estimate.Complete = false
		}
	}
	return estimate
}
