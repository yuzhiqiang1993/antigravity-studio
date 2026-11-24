package store

import (
	"math"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// lookupOverrideLocked 查找显式计费覆盖规则（free / custom / alias）。
func (pc *PricingCatalog) lookupOverrideLocked(model string) (ModelPricingRate, string, string, bool) {
	if len(pc.overrides) == 0 {
		return ModelPricingRate{}, "", "", false
	}
	checkKey := func(candidate string) (ModelPricingRate, string, string, bool) {
		ov, ok := pc.overrides[candidate]
		if !ok {
			return ModelPricingRate{}, "", "", false
		}
		switch ov.mode {
		case "free", "custom":
			return ov.rate, candidate, candidate, true
		case "alias":
			if rate, resolvedKey, ok := pc.lookupCatalogLocked(ov.aliasKey); ok {
				return rate, resolvedKey, candidate, true
			}
			return ModelPricingRate{}, "", "", false
		default:
			return ModelPricingRate{}, "", "", false
		}
	}
	key := pricingKey(model)
	if rate, resolved, ovKey, ok := checkKey(key); ok {
		return rate, resolved, ovKey, true
	}
	if trimmedKey, ok := strings.CutPrefix(key, "models/"); ok && !strings.Contains(trimmedKey, "/") {
		if rate, resolved, ovKey, ok := checkKey(trimmedKey); ok {
			return rate, resolved, ovKey, true
		}
	}
	return ModelPricingRate{}, "", "", false
}

// lookupCatalogDirectLocked 在目录与显式别名内查找，支持 models/ 与版本号分隔符归一。
func (pc *PricingCatalog) lookupCatalogDirectLocked(key string) (ModelPricingRate, string, bool) {
	if pc.data == nil {
		return ModelPricingRate{}, "", false
	}
	lookup := func(candidate string) (ModelPricingRate, string, bool) {
		rate, ok := pc.data.rates[candidate]
		if ok {
			return rate, candidate, true
		}
		return ModelPricingRate{}, "", false
	}
	if rate, matched, ok := lookup(key); ok {
		return rate, matched, true
	}
	for _, alias := range pc.aliases[key] {
		if rate, matched, ok := lookup(alias); ok {
			return rate, matched, true
		}
	}
	// models/ is a resource prefix, only for a bare model ID, not a license
	// to discard arbitrary segments of provider/deployment paths.
	if trimmedKey, ok := strings.CutPrefix(key, "models/"); ok && !strings.Contains(trimmedKey, "/") {
		key = trimmedKey
		if rate, matched, ok := lookup(key); ok {
			return rate, matched, true
		}
		for _, alias := range pc.aliases[key] {
			if rate, matched, ok := lookup(alias); ok {
				return rate, matched, true
			}
		}
	} else if !strings.Contains(key, "/") {
		if rate, matched, ok := lookup("models/" + key); ok {
			return rate, matched, true
		}
	}
	namespace, leaf := "", key
	if idx := strings.LastIndexByte(key, '/'); idx >= 0 {
		namespace, leaf = key[:idx+1], key[idx+1:]
	}
	if parts := pricingVersionPattern.FindStringSubmatch(leaf); parts != nil {
		separator := "."
		if parts[3] == "." {
			separator = "-"
		}
		alternate := namespace + parts[1] + parts[2] + separator + parts[4] + parts[5]
		if rate, matched, ok := lookup(alternate); ok {
			return rate, matched, true
		}
		if namespace == "" {
			return lookup("models/" + alternate)
		}
	}
	return ModelPricingRate{}, "", false
}

// lookupCatalogLocked 查找目录及公网确认的服务商命名空间。
func (pc *PricingCatalog) lookupCatalogLocked(model string) (ModelPricingRate, string, bool) {
	key := pricingKey(model)
	if rate, matched, ok := pc.lookupCatalogDirectLocked(key); ok {
		return rate, matched, true
	}
	if len(pc.providerNamespaces) > 0 {
		if provider, rest, hasSlash := strings.Cut(key, "/"); hasSlash && rest != "" {
			for _, ns := range pc.providerNamespaces[provider] {
				if rate, matched, ok := pc.lookupCatalogDirectLocked(ns + "/" + rest); ok {
					return rate, matched, true
				}
			}
		}
	}
	return ModelPricingRate{}, "", false
}

// lookupPricingKeyLocked never strips a provider or adds a guessed provider.
func (pc *PricingCatalog) lookupPricingKeyLocked(model string) (ModelPricingRate, string, bool) {
	if rate, matched, _, ok := pc.lookupOverrideLocked(model); ok {
		return rate, matched, true
	}
	return pc.lookupCatalogLocked(model)
}

// LookupRate 保留现有签名，返回副本，调用方修改 AboveTier 不会污染目录或快照。
func (pc *PricingCatalog) LookupRate(model string) (ModelPricingRate, bool) {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	rate, _, ok := pc.lookupPricingKeyLocked(model)
	if rate.AboveTier != nil {
		tier := *rate.AboveTier
		rate.AboveTier = &tier
	}
	rate.tiers = append([]TierRate(nil), rate.tiers...)
	return rate, ok
}

// EstimateCost 必须逐请求调用：阶梯依据 input + cacheRead + cacheWrite，严格大于
// 阈值时整次请求使用该档费率，不做累进计费。各 Token 维度须互斥，output 不应重复
// 包含单列的 reasoning。负 Token 拒绝整个估算（Matched/Key 仍反映匹配结果）。
func (pc *PricingCatalog) EstimateCost(model string, input, output, cacheRead, cacheWrite, reasoning int64) PricingEstimate {
	pc.mu.RLock()
	rate, key, ovKey, ok := pc.lookupOverrideLocked(model)
	fromOverride := ok
	if !ok {
		rate, key, ok = pc.lookupCatalogLocked(model)
	}
	pc.mu.RUnlock()
	est := EstimateCostWithRate(rate, key, ok, input, output, cacheRead, cacheWrite, reasoning)
	est.FromOverride = fromOverride
	est.OverrideKey = ovKey
	return est
}

// LookupOverrideWithKeys 仅在用户显式配置的计费覆盖规则中按候选键优先级解析费率，不回退目录默认匹配。
func (pc *PricingCatalog) LookupOverrideWithKeys(keys []string) (rate ModelPricingRate, matchedKey string, overrideKey string, ok bool) {
	if len(keys) == 0 || pc == nil {
		return ModelPricingRate{}, "", "", false
	}
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	for _, candidate := range keys {
		if r, mk, okOvKey, hit := pc.lookupOverrideLocked(candidate); hit {
			return r, mk, okOvKey, true
		}
	}
	return ModelPricingRate{}, "", "", false
}

// LookupRateWithKeys 按候选键优先级解析费率，任意命中的用户覆盖规则优先于目录默认匹配。
func (pc *PricingCatalog) LookupRateWithKeys(keys []string) (rate ModelPricingRate, matchedKey string, overrideKey string, fromOverride bool, ok bool) {
	if len(keys) == 0 || pc == nil {
		return ModelPricingRate{}, "", "", false, false
	}
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	for _, candidate := range keys {
		if r, mk, okOvKey, hit := pc.lookupOverrideLocked(candidate); hit {
			return r, mk, okOvKey, true, true
		}
	}
	for _, candidate := range keys {
		if r, mk, hit := pc.lookupCatalogLocked(candidate); hit {
			return r, mk, "", false, true
		}
	}
	return ModelPricingRate{}, "", "", false, false
}

// EstimateCostWithKeys 按候选键优先级估算费用，其中任意命中的用户覆盖规则优先于目录默认匹配。
func (pc *PricingCatalog) EstimateCostWithKeys(keys []string, input, output, cacheRead, cacheWrite, reasoning int64) PricingEstimate {
	rate, matchedKey, overrideKey, fromOverride, ok := pc.LookupRateWithKeys(keys)
	est := EstimateCostWithRate(rate, matchedKey, ok, input, output, cacheRead, cacheWrite, reasoning)
	est.FromOverride = fromOverride
	est.OverrideKey = overrideKey
	return est
}

var majorPricingProviders = map[string]int{
	"google":                  100,
	"anthropic":               98,
	"openai":                  96,
	"deepseek":                94,
	"xai":                     92,
	"google-vertex":           90,
	"google-vertex-anthropic": 88,
	"openrouter":              85,
	"groq":                    80,
	"mistral":                 78,
	"cohere":                  76,
	"moonshotai":              74,
	"moonshotai-cn":           72,
	"zhipuai":                 70,
	"alibaba":                 68,
	"alibaba-cn":              66,
	"siliconflow":             64,
	"siliconflow-cn":          62,
	"deepinfra":               60,
	"togetherai":              58,
	"fireworks-ai":            56,
	"volcengine":              54,
	"minimax":                 52,
	"minimax-cn":              50,
}

func normalizePricingSearchText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '.' || ch == '_' || ch == '-' || ch == '/' {
			b.WriteByte(' ')
		} else {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func containsAllPricingTokens(raw, norm string, tokens []string) bool {
	for _, tok := range tokens {
		if !strings.Contains(raw, tok) && !strings.Contains(norm, tok) {
			return false
		}
	}
	return true
}

// SearchRates 在已加载的费率目录中检索参考模型单价，优先排序主流直连与官方服务商。
// 不含 "/" 的连字符模型查询（如 gemini-4-neon）仅要求全部词元命中 modelID，
// 避免服务商名（如 neon/gemini-4-argon）跨字段拼凑误命中。
func (pc *PricingCatalog) SearchRates(query string, limit int) []model.PricingCatalogCandidate {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rawQuery := strings.ToLower(strings.TrimSpace(query))
	normQuery := normalizePricingSearchText(rawQuery)
	tokens := strings.Fields(normQuery)
	hasQuerySlash := strings.Contains(rawQuery, "/")
	hasQuerySpace := strings.ContainsAny(rawQuery, " \t")

	pc.mu.RLock()
	defer pc.mu.RUnlock()
	if pc.data == nil || len(pc.data.rates) == 0 {
		return nil
	}

	var matches []scoredPricingCandidate
	for key, rate := range pc.data.rates {
		if strings.HasPrefix(key, "models/") {
			continue
		}
		if cand, ok := scorePricingCandidate(key, rate, rawQuery, normQuery, tokens, hasQuerySlash, hasQuerySpace); ok {
			matches = append(matches, cand)
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if len(matches[i].candidate.Key) != len(matches[j].candidate.Key) {
			return len(matches[i].candidate.Key) < len(matches[j].candidate.Key)
		}
		return matches[i].candidate.Key < matches[j].candidate.Key
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]model.PricingCatalogCandidate, len(matches))
	for i := range matches {
		out[i] = matches[i].candidate
	}
	return out
}

type scoredPricingCandidate struct {
	candidate model.PricingCatalogCandidate
	score     int
}

func scorePricingCandidate(
	key string,
	rate ModelPricingRate,
	rawQuery, normQuery string,
	tokens []string,
	hasQuerySlash, hasQuerySpace bool,
) (scoredPricingCandidate, bool) {
	provider, modelID, hasSlash := strings.Cut(key, "/")
	if !hasSlash {
		provider, modelID = "", key
	}
	normKey := normalizePricingSearchText(key)
	normModelID := normalizePricingSearchText(modelID)
	matched := len(tokens) == 0
	modelDirectMatch := false
	if !matched {
		if hasQuerySlash {
			matched = containsAllPricingTokens(key, normKey, tokens)
		} else if containsAllPricingTokens(modelID, normModelID, tokens) {
			matched = true
			modelDirectMatch = true
		} else if provider != "" {
			normProvider := normalizePricingSearchText(provider)
			if len(tokens) == 1 {
				matched = strings.Contains(provider, tokens[0]) || strings.Contains(normProvider, tokens[0])
			} else if hasQuerySpace && (provider == tokens[0] || strings.HasPrefix(provider, tokens[0]) || normProvider == tokens[0]) {
				matched = containsAllPricingTokens(modelID, normModelID, tokens[1:])
			}
		}
	}
	if !matched {
		return scoredPricingCandidate{}, false
	}

	score := majorPricingProviders[provider]
	if modelDirectMatch {
		score += 40
	}
	if rawQuery != "" {
		if key == rawQuery || modelID == rawQuery {
			score += 500
		} else if strings.HasSuffix(key, "/"+rawQuery) || normModelID == normQuery {
			score += 320
		} else if strings.HasPrefix(modelID, rawQuery) {
			score += 180
		} else if strings.Contains(modelID, rawQuery) {
			score += 100
		}
	}
	if strings.Contains(key, ":") || strings.Contains(key, "@") {
		score -= 25
	}
	if rate.present&(pricingInput|pricingOutput) == pricingInput|pricingOutput {
		score += 15
	}

	return scoredPricingCandidate{
		score: score,
		candidate: model.PricingCatalogCandidate{
			Key:                 key,
			Provider:            provider,
			ModelID:             modelID,
			Input:               rate.Input,
			Output:              rate.Output,
			CacheRead:           rate.CacheRead,
			CacheWrite:          rate.CacheWrite,
			Reasoning:           rate.Reasoning,
			HasInput:            rate.present&pricingInput != 0,
			HasOutput:           rate.present&pricingOutput != 0,
			HasCacheRead:        rate.present&pricingCacheRead != 0,
			HasCacheWrite:       rate.present&pricingCacheWrite != 0,
			HasReasoning:        rate.present&pricingReasoning != 0,
			ReasoningFromOutput: rate.reasoningFromOutput,
			HasTiers:            len(rate.tiers) > 0,
		},
	}, true
}

func EstimateCostWithRate(rate ModelPricingRate, key string, ok bool, input, output, cacheRead, cacheWrite, reasoning int64) PricingEstimate {
	estimate := PricingEstimate{Matched: ok, Key: key}
	if !ok || input < 0 || output < 0 || cacheRead < 0 || cacheWrite < 0 || reasoning < 0 {
		return estimate
	}
	prompt := input
	promptOverflow := false
	for _, tokens := range [...]int64{cacheRead, cacheWrite} {
		if prompt > math.MaxInt64-tokens {
			promptOverflow = true
			prompt = math.MaxInt64
		} else {
			prompt += tokens
		}
	}
	for _, tier := range rate.tiers {
		if !promptOverflow && prompt <= tier.ThresholdTokens {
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
	estimate.Complete = true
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

// CalculateCost 根据输入、输出与缓存 Token 计算已知成本（单位：美元）。
func (pc *PricingCatalog) CalculateCost(model string, inputTokens, outputTokens, cachedTokens int64) float64 {
	cost, _ := pc.CalculateCostAndSavings(model, inputTokens, outputTokens, cachedTokens, 0, 0)
	return cost
}

// CalculateCostAndSavings 保留旧签名；需要区分未知价格/免费/部分估价的调用方
// 应使用 EstimateCost。不要将多次请求的 Token 汇总后再应用阶梯。
func (pc *PricingCatalog) CalculateCostAndSavings(model string, inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens, reasoningTokens int64) (float64, float64) {
	estimate := pc.EstimateCost(model, inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens, reasoningTokens)
	return estimate.CostUSD, estimate.SavingsUSD
}
