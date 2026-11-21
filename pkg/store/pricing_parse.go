package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func pricingKey(key string) string { return strings.ToLower(strings.TrimSpace(key)) }

func normalizePricingAliases(aliases map[string][]string) (map[string][]string, error) {
	var normalized map[string][]string
	for canonical, keys := range aliases {
		canonical = pricingKey(canonical)
		if canonical == "" {
			return nil, fmt.Errorf("empty canonical pricing alias")
		}
		if len(keys) == 0 {
			continue
		}
		if normalized == nil {
			normalized = make(map[string][]string)
		}
		if _, exists := normalized[canonical]; exists {
			return nil, fmt.Errorf("duplicate canonical pricing alias %q", canonical)
		}
		for _, key := range keys {
			key = pricingKey(key)
			if key == "" {
				return nil, fmt.Errorf("empty pricing key for alias %q", canonical)
			}
			normalized[canonical] = append(normalized[canonical], key)
		}
	}
	return normalized, nil
}

// NormalizePricingOverride 校验并规范化单个模型计费覆盖规则，供配置保存与目录加载共用。
func NormalizePricingOverride(raw model.ModelPricingOverride) (model.ModelPricingOverride, ModelPricingRate, error) {
	mode := strings.ToLower(strings.TrimSpace(raw.Mode))
	switch mode {
	case "free":
		rate := ModelPricingRate{
			present: pricingInput | pricingOutput | pricingCacheRead | pricingCacheWrite | pricingReasoning,
		}
		return model.ModelPricingOverride{Mode: "free"}, rate, nil
	case "alias":
		aliasKey := pricingKey(raw.AliasKey)
		if aliasKey == "" {
			return model.ModelPricingOverride{}, ModelPricingRate{}, fmt.Errorf("alias_key is required for alias pricing override")
		}
		return model.ModelPricingOverride{Mode: "alias", AliasKey: aliasKey}, ModelPricingRate{}, nil
	case "custom":
		var rate ModelPricingRate
		var out model.ModelPricingOverride
		out.Mode = "custom"
		checkPtr := func(ptr *float64, name string, bit uint8, dstRate *float64, dstOut **float64) error {
			if ptr == nil {
				return nil
			}
			v := *ptr
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return fmt.Errorf("%s must be a finite nonnegative rate", name)
			}
			val := v
			*dstRate = val
			*dstOut = &val
			rate.present |= bit
			return nil
		}
		if err := checkPtr(raw.Input, "input", pricingInput, &rate.Input, &out.Input); err != nil {
			return model.ModelPricingOverride{}, ModelPricingRate{}, err
		}
		if err := checkPtr(raw.Output, "output", pricingOutput, &rate.Output, &out.Output); err != nil {
			return model.ModelPricingOverride{}, ModelPricingRate{}, err
		}
		if err := checkPtr(raw.CacheRead, "cache_read", pricingCacheRead, &rate.CacheRead, &out.CacheRead); err != nil {
			return model.ModelPricingOverride{}, ModelPricingRate{}, err
		}
		if err := checkPtr(raw.CacheWrite, "cache_write", pricingCacheWrite, &rate.CacheWrite, &out.CacheWrite); err != nil {
			return model.ModelPricingOverride{}, ModelPricingRate{}, err
		}
		if err := checkPtr(raw.Reasoning, "reasoning", pricingReasoning, &rate.Reasoning, &out.Reasoning); err != nil {
			return model.ModelPricingOverride{}, ModelPricingRate{}, err
		}
		if rate.present == 0 {
			return model.ModelPricingOverride{}, ModelPricingRate{}, fmt.Errorf("custom pricing override requires at least one rate")
		}
		if out.Reasoning == nil && out.Output != nil {
			rate.Reasoning = rate.Output
			rate.present |= pricingReasoning
			rate.reasoningFromOutput = true
		}
		return out, rate, nil
	default:
		return model.ModelPricingOverride{}, ModelPricingRate{}, fmt.Errorf("unsupported pricing override mode %q", raw.Mode)
	}
}

func normalizePricingOverrides(overrides map[string]model.ModelPricingOverride) (map[string]normalizedPricingOverride, map[string]model.ModelPricingOverride, error) {
	if len(overrides) == 0 {
		return nil, nil, nil
	}
	norm := make(map[string]normalizedPricingOverride, len(overrides))
	rawClean := make(map[string]model.ModelPricingOverride, len(overrides))
	for _, k := range sortedPricingKeysAny(overrides) {
		cleanKey := pricingKey(k)
		if cleanKey == "" {
			return nil, nil, fmt.Errorf("empty pricing override key")
		}
		if _, dup := norm[cleanKey]; dup {
			return nil, nil, fmt.Errorf("duplicate pricing override key %q", cleanKey)
		}
		ov, rate, err := NormalizePricingOverride(overrides[k])
		if err != nil {
			return nil, nil, fmt.Errorf("pricing override %q: %w", cleanKey, err)
		}
		norm[cleanKey] = normalizedPricingOverride{
			raw:      ov,
			mode:     ov.Mode,
			aliasKey: ov.AliasKey,
			rate:     rate,
		}
		rawClean[cleanKey] = ov
	}
	return norm, rawClean, nil
}

func sortedPricingKeysAny[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func normalizeProviderNamespaces(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]string, len(src))
	for rawProvider, namespaces := range src {
		pKey := pricingKey(rawProvider)
		if pKey == "" || len(namespaces) == 0 {
			continue
		}
		var clean []string
		for _, ns := range namespaces {
			nsKey := pricingKey(ns)
			if nsKey == "" {
				continue
			}
			dup := false
			for _, existing := range clean {
				if existing == nsKey {
					dup = true
					break
				}
			}
			if !dup {
				clean = append(clean, nsKey)
			}
		}
		if len(clean) > 0 {
			out[pKey] = clean
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// BuildProviderPricingNamespaces 从已配置的公网官方/主流聚合供应商端点提取可信计费目录命名空间。
// 自建/本地网关（如 127.0.0.1、自定义中转域名）不参与自动推断，保持严格隔离。
func BuildProviderPricingNamespaces(providers []model.Provider) map[string][]string {
	if len(providers) == 0 {
		return nil
	}
	var out map[string][]string
	for _, p := range providers {
		id := pricingKey(p.ID)
		if id == "" {
			continue
		}
		ns := inferCatalogNamespacesFromBaseURL(p.BaseURL)
		if len(ns) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string][]string)
		}
		out[id] = ns
	}
	return out
}

func inferCatalogNamespacesFromBaseURL(rawURL string) []string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" {
		return nil
	}
	switch {
	case host == "api.openai.com":
		return []string{"openai"}
	case host == "api.anthropic.com":
		return []string{"anthropic"}
	case host == "generativelanguage.googleapis.com":
		return []string{"google"}
	case host == "aiplatform.googleapis.com" || strings.HasSuffix(host, "-aiplatform.googleapis.com"):
		return []string{"google-vertex", "google-vertex-anthropic", "google"}
	case host == "api.x.ai":
		return []string{"xai"}
	case host == "api.deepseek.com":
		return []string{"deepseek"}
	case host == "openrouter.ai":
		return []string{"openrouter"}
	case host == "api.groq.com":
		return []string{"groq"}
	case host == "api.together.xyz":
		return []string{"togetherai"}
	case host == "api.fireworks.ai":
		return []string{"fireworks-ai"}
	case host == "api.cerebras.ai":
		return []string{"cerebras"}
	case host == "api.sambanova.ai":
		return []string{"sambanova"}
	case host == "api.mistral.ai":
		return []string{"mistral"}
	case host == "api.cohere.ai" || host == "api.cohere.com":
		return []string{"cohere"}
	case host == "api.moonshot.cn":
		return []string{"moonshotai-cn", "moonshotai"}
	case host == "api.moonshot.ai":
		return []string{"moonshotai"}
	case host == "open.bigmodel.cn":
		return []string{"zhipuai"}
	case host == "api.deepinfra.com":
		return []string{"deepinfra"}
	case host == "api.siliconflow.cn":
		return []string{"siliconflow-cn", "siliconflow"}
	case host == "api.siliconflow.com":
		return []string{"siliconflow"}
	case host == "api.perplexity.ai":
		return []string{"perplexity"}
	case host == "integrate.api.nvidia.com":
		return []string{"nvidia"}
	case host == "router.huggingface.co":
		return []string{"huggingface"}
	case host == "dashscope.aliyuncs.com":
		return []string{"alibaba-cn", "alibaba"}
	case host == "dashscope-intl.aliyuncs.com":
		return []string{"alibaba"}
	case host == "api.minimax.chat" || host == "api.minimaxi.com":
		return []string{"minimax-cn", "minimax"}
	case strings.HasSuffix(host, ".volces.com"):
		return []string{"volcengine"}
	default:
		return nil
	}
}

func parsePricingJSON(raw []byte) (*pricingData, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("pricing catalog must be an object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing pricing JSON: %v", err)
	}
	rates := make(map[string]ModelPricingRate)
	// canonical_model_id is an explicit alias, but multiple providers claiming
	// the same alias are ambiguous. Never select a provider by iteration order.
	canonicalKeys := make(map[string]string)
	for _, topKey := range sortedPricingKeys(root) {
		if topKey == "sample_spec" {
			continue // LiteLLM's schema documentation contains strings, not rates.
		}
		obj, ok := root[topKey].(map[string]any)
		if !ok {
			continue // Catalog metadata (e.g. LiteLLM sample_spec) is not a rate.
		}
		if models, ok := obj["models"].(map[string]any); ok {
			provider := topKey
			if id, ok := obj["id"].(string); ok && strings.TrimSpace(id) != "" {
				provider = id
			}
			provider = pricingKey(provider)
			for _, modelKey := range sortedPricingKeys(models) {
				modelObj, ok := models[modelKey].(map[string]any)
				if !ok {
					continue
				}
				rate, valid, err := parseCost(modelObj)
				if err != nil {
					return nil, fmt.Errorf("%s/%s: %w", provider, modelKey, err)
				}
				if !valid {
					continue
				}
				key := qualifiedPricingKey(provider, modelKey)
				if err := registerPricingKey(rates, key, rate); err != nil {
					return nil, err
				}
				if id, ok := modelObj["id"].(string); ok && pricingKey(id) != "" {
					id = qualifiedPricingKey(provider, id)
					if id != key {
						if err := registerPricingKey(rates, id, rate); err != nil {
							return nil, err
						}
					}
				}
				if canonical, ok := modelObj["canonical_model_id"].(string); ok && pricingKey(canonical) != "" {
					canonical = pricingKey(canonical)
					if _, exists := canonicalKeys[canonical]; exists {
						canonicalKeys[canonical] = ""
					} else {
						canonicalKeys[canonical] = key
					}
				}
			}
		} else {
			rate, valid, err := parseCost(obj)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", topKey, err)
			}
			if valid {
				if err := registerPricingKey(rates, topKey, rate); err != nil {
					return nil, err
				}
			}
		}
	}
	for alias, key := range canonicalKeys {
		if _, exact := rates[alias]; !exact && key != "" {
			rates[alias] = rates[key]
		}
	}
	return &pricingData{rates: rates, hash: sha256.Sum256(raw)}, nil
}

func sortedPricingKeys(obj map[string]any) []string {
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func qualifiedPricingKey(provider, key string) string {
	key = pricingKey(key)
	key = strings.TrimPrefix(key, "models/")
	if strings.HasPrefix(key, provider+"/") {
		return key
	}
	return provider + "/" + key
}

func registerPricingKey(rates map[string]ModelPricingRate, key string, rate ModelPricingRate) error {
	key = pricingKey(key)
	if key == "" {
		return fmt.Errorf("empty pricing key")
	}
	if _, exists := rates[key]; exists {
		return fmt.Errorf("duplicate pricing key %q", key)
	}
	rates[key] = rate
	return nil
}

var pricingDimensions = [...]struct {
	flat  string
	token string
	bit   uint8
}{
	{"input", "input_cost_per_token", pricingInput},
	{"output", "output_cost_per_token", pricingOutput},
	{"cache_read", "cache_read_input_token_cost", pricingCacheRead},
	{"cache_write", "cache_creation_input_token_cost", pricingCacheWrite},
	{"reasoning", "output_cost_per_reasoning_token", pricingReasoning},
}

func parsePricingDimensions(obj map[string]any, modelMetadata bool) (ModelPricingRate, error) {
	var rate ModelPricingRate
	values := []*float64{&rate.Input, &rate.Output, &rate.CacheRead, &rate.CacheWrite, &rate.Reasoning}
	for i, dim := range pricingDimensions {
		for _, field := range []struct {
			key   string
			scale float64
		}{{dim.flat, 1}, {dim.token, 1_000_000}} {
			raw, exists := obj[field.key]
			if !exists || raw == nil {
				continue // null is unspecified, never an explicit free rate.
			}
			// At model level, reasoning: true/false is a capability flag, not a
			// price. Inside cost or a tier, boolean rates remain invalid.
			if _, capability := raw.(bool); modelMetadata && capability && field.key == "reasoning" {
				continue
			}
			value, ok := toFloat(raw)
			value *= field.scale
			if !ok || math.IsInf(value, 0) || math.IsNaN(value) {
				return rate, fmt.Errorf("%s must be a finite nonnegative rate", field.key)
			}
			if rate.present&dim.bit != 0 && *values[i] != value {
				return rate, fmt.Errorf("conflicting units for %s", dim.flat)
			}
			*values[i] = value
			rate.present |= dim.bit
		}
	}
	return rate, nil
}

func parseCost(obj map[string]any) (ModelPricingRate, bool, error) {
	cost := obj
	nested := false
	if raw, exists := obj["cost"]; exists && raw != nil {
		var ok bool
		cost, ok = raw.(map[string]any)
		if !ok {
			return ModelPricingRate{}, false, fmt.Errorf("cost must be an object")
		}
		nested = true
	}
	rate, err := parsePricingDimensions(cost, !nested)
	if err != nil {
		return rate, false, err
	}
	// The existing nested cost schema defines reasoning as output-priced unless
	// explicitly overridden. Flat/LiteLLM schemas make no such promise.
	rate.reasoningFromOutput = nested && rate.present&pricingReasoning == 0
	if rate.reasoningFromOutput && rate.present&pricingOutput != 0 {
		rate.Reasoning = rate.Output
		rate.present |= pricingReasoning
	}
	addTier := func(threshold int64, obj map[string]any) error {
		parsed, err := parsePricingDimensions(obj, false)
		if err != nil {
			return err
		}
		if threshold <= 0 || parsed.present == 0 {
			return fmt.Errorf("tier needs a positive threshold and at least one rate")
		}
		// Catalogs may publish the same context tier in both tiers and
		// context_over_200k. Merge only compatible, explicitly priced dimensions.
		for i := range rate.tiers {
			existing := &rate.tiers[i]
			if existing.ThresholdTokens != threshold {
				continue
			}
			values := []*float64{&existing.Input, &existing.Output, &existing.CacheRead, &existing.CacheWrite, &existing.Reasoning}
			prices := [...]float64{parsed.Input, parsed.Output, parsed.CacheRead, parsed.CacheWrite, parsed.Reasoning}
			for j, dim := range pricingDimensions {
				if parsed.present&dim.bit == 0 {
					continue
				}
				if existing.present&dim.bit != 0 && *values[j] != prices[j] {
					return fmt.Errorf("conflicting tier dimension %q at threshold %d: %g != %g", dim.flat, threshold, *values[j], prices[j])
				}
				*values[j] = prices[j]
			}
			existing.present |= parsed.present
			return nil
		}
		rate.tiers = append(rate.tiers, TierRate{
			ThresholdTokens: threshold, Input: parsed.Input, Output: parsed.Output,
			CacheRead: parsed.CacheRead, CacheWrite: parsed.CacheWrite,
			Reasoning: parsed.Reasoning, present: parsed.present,
		})
		return nil
	}
	if raw, exists := cost["tiers"]; exists {
		tiers, ok := raw.([]any)
		if !ok {
			return rate, false, fmt.Errorf("tiers must be an array")
		}
		for _, rawTier := range tiers {
			tier, ok := rawTier.(map[string]any)
			if !ok {
				return rate, false, fmt.Errorf("tier must be an object")
			}
			size := tier["threshold_tokens"]
			if meta, ok := tier["tier"].(map[string]any); ok && size == nil {
				size = meta["size"]
			}
			threshold, ok := toInt64(size)
			if !ok {
				return rate, false, fmt.Errorf("tier needs an explicit integer threshold")
			}
			if err := addTier(threshold, tier); err != nil {
				return rate, false, err
			}
		}
	}
	if raw, exists := cost["context_over_200k"]; exists {
		tier, ok := raw.(map[string]any)
		if !ok {
			return rate, false, fmt.Errorf("context_over_200k must be an object")
		}
		if err := addTier(200000, tier); err != nil {
			return rate, false, err
		}
	}
	// LiteLLM keeps tiered per-token prices in sibling *_above_200k_tokens
	// (and analogous threshold) fields rather than the nested cost schema.
	tokenTiers := make(map[int64]map[string]any)
	for key, value := range cost {
		parts := pricingTokenTierPattern.FindStringSubmatch(key)
		if parts == nil {
			continue
		}
		known := false
		for _, dim := range pricingDimensions {
			known = known || parts[1] == dim.token
		}
		if !known {
			continue
		}
		threshold, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || (parts[3] == "k" && threshold > math.MaxInt64/1000) {
			return rate, false, fmt.Errorf("invalid tier threshold %q", key)
		}
		if parts[3] == "k" {
			threshold *= 1000
		}
		if tokenTiers[threshold] == nil {
			tokenTiers[threshold] = make(map[string]any)
		}
		if _, exists := tokenTiers[threshold][parts[1]]; exists {
			return rate, false, fmt.Errorf("duplicate tier dimension %q at threshold %d", parts[1], threshold)
		}
		tokenTiers[threshold][parts[1]] = value
	}
	for threshold, tier := range tokenTiers {
		if err := addTier(threshold, tier); err != nil {
			return rate, false, err
		}
	}
	sort.Slice(rate.tiers, func(i, j int) bool { return rate.tiers[i].ThresholdTokens < rate.tiers[j].ThresholdTokens })

	if len(rate.tiers) > 0 {
		first := rate.tiers[0]
		rate.AboveTier = &first
	}
	return rate, rate.present != 0 || len(rate.tiers) != 0, nil
}

func toFloat(val any) (float64, bool) {
	var value float64
	switch v := val.(type) {
	case json.Number:
		if strings.HasPrefix(v.String(), "-") {
			return 0, false
		}
		var err error
		value, err = v.Float64()
		if err != nil {
			return 0, false
		}
	case float64:
		value = v
	case float32:
		value = float64(v)
	case int:
		value = float64(v)
	case int64:
		value = float64(v)
	default:
		return 0, false
	}
	return value, value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func toInt64(val any) (int64, bool) {
	if number, ok := val.(json.Number); ok {
		if value, err := number.Int64(); err == nil {
			return value, value >= 0
		}
	}
	value, ok := toFloat(val)
	if !ok || value >= float64(math.MaxInt64) || math.Trunc(value) != value {
		return 0, false
	}
	return int64(value), true
}
