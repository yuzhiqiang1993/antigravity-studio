package store

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	dateSuffixRegex           = regexp.MustCompile(`[-@](?:default(?:-(?:20\d{6}|20\d{2}-\d{2}-\d{2}))?|(?:20\d{6}|20\d{2}-\d{2}-\d{2}))?$`)
	versionHyphenRegex        = regexp.MustCompile(`(\d)-(\d)`)
	versionDotRegex           = regexp.MustCompile(`(\d)\.(\d)`)
	geminiInternalSuffixRegex = regexp.MustCompile(`-(?:n|control|safety(?:-[a-z0-9]+)*)$`)
	reasoningSuffixRegex      = regexp.MustCompile(`-(?:extra-low|adaptive|x-high|x_high|xhigh|medium|standard|minimal|thinking|direct|default|auto|high|max|low|off)$`)
)

// TierRate 长上下文阶梯费率（单位：美元 / 百万 Token）
type TierRate struct {
	ThresholdTokens int64   `json:"threshold_tokens"`
	Input           float64 `json:"input"`
	Output          float64 `json:"output"`
	CacheRead       float64 `json:"cache_read"`
	CacheWrite      float64 `json:"cache_write"`
}

// ModelPricingRate 单模型计费费率（单位：美元 / 百万 Token）
type ModelPricingRate struct {
	Input      float64   `json:"input"`
	Output     float64   `json:"output"`
	CacheRead  float64   `json:"cache_read"`
	CacheWrite float64   `json:"cache_write"`
	Reasoning  float64   `json:"reasoning"`
	AboveTier  *TierRate `json:"above_tier,omitempty"`
}

// PricingCatalog 5.6MB pricing_catalog.json 本地计价目录解析引擎
type PricingCatalog struct {
	mu       sync.RWMutex
	rates    map[string]ModelPricingRate
	filePath string
}

// NewPricingCatalog 创建计价目录引擎，优先读取 Studio 自身目录，
// 缺失时自动探测试图复用宿主已有的 pricing_catalog.json（对齐 CMP 候选目录探测体系）。
func NewPricingCatalog(paths ...*AppDataPaths) *PricingCatalog {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}
	catalogPath := filepath.Join(p.RootDir(), "pricing_catalog.json")

	// 候选探测路径（当 Studio 目录尚未下载大盘文件时，复用本地 IDE 已下载的 5.5MB 官方权威大盘）
	if fi, err := os.Stat(catalogPath); err != nil || fi.Size() == 0 {
		userHome, _ := os.UserHomeDir()
		candidates := []string{
			filepath.Join(userHome, ".gemini", "antigravity-ide", "pricing_catalog.json"),
			filepath.Join(userHome, ".gemini", "antigravity", "pricing_catalog.json"),
			filepath.Join(userHome, ".gemini", "pricing_catalog.json"),
		}
		for _, cand := range candidates {
			if s, err := os.Stat(cand); err == nil && s.Size() > 0 {
				catalogPath = cand
				break
			}
		}
	}

	return NewPricingCatalogFromFile(catalogPath)
}

// NewPricingCatalogFromFile 从指定文件路径加载计价字典
func NewPricingCatalogFromFile(filePath string) *PricingCatalog {
	pc := &PricingCatalog{
		rates:    make(map[string]ModelPricingRate),
		filePath: filePath,
	}
	_ = pc.Reload()
	return pc
}

// NewPricingCatalogFromJSON 直接从 JSON 字节切片构建计价目录（用于测试）
func NewPricingCatalogFromJSON(data []byte) *PricingCatalog {
	pc := &PricingCatalog{
		rates: make(map[string]ModelPricingRate),
	}
	pc.parseJSON(data)
	return pc
}

// Reload 重新从磁盘加载价格目录
func (pc *PricingCatalog) Reload() error {
	pc.mu.Lock()
	defer pc.mu.Unlock()

	data, err := os.ReadFile(pc.filePath)
	if err != nil {
		// 文件不存在时优雅降级为空目录，不产生致命崩溃
		return err
	}

	pc.parseJSON(data)
	return nil
}

// Count 返回已加载有效计费模型的总数
func (pc *PricingCatalog) Count() int {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	return len(pc.rates)
}

func (pc *PricingCatalog) parseJSON(data []byte) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return
	}

	rates := make(map[string]ModelPricingRate)

	topKeys := make([]string, 0, len(root))
	for k := range root {
		topKeys = append(topKeys, k)
	}
	sort.Strings(topKeys)

	for _, topKey := range topKeys {
		topVal := root[topKey]
		topObj, ok := topVal.(map[string]any)
		if !ok {
			continue
		}

		modelsObj, hasModels := topObj["models"].(map[string]any)
		if hasModels {
			providerID := topKey
			if idStr, ok := topObj["id"].(string); ok && idStr != "" {
				providerID = idStr
			}

			modelKeys := make([]string, 0, len(modelsObj))
			for mk := range modelsObj {
				modelKeys = append(modelKeys, mk)
			}
			sort.Strings(modelKeys)

			for _, modelKey := range modelKeys {
				modelVal := modelsObj[modelKey]
				modelObj, ok := modelVal.(map[string]any)
				if !ok {
					continue
				}
				rate, valid := parseCost(modelObj)
				if !valid {
					continue
				}

				registerKey(rates, modelKey, rate, providerID)
				if id, ok := modelObj["id"].(string); ok && id != "" {
					registerKey(rates, id, rate, providerID)
				}
				if canon, ok := modelObj["canonical_model_id"].(string); ok && canon != "" {
					registerKey(rates, canon, rate, "")
				}
			}
		} else {
			// 顶层平铺模型
			rate, valid := parseCost(topObj)
			if valid {
				registerKey(rates, topKey, rate, "")
			}
		}
	}

	pc.rates = rates
}

func registerKey(rates map[string]ModelPricingRate, key string, rate ModelPricingRate, provider string) {
	norm := strings.ToLower(strings.TrimSpace(key))
	norm = strings.TrimPrefix(norm, "models/")
	if norm == "" {
		return
	}

	setRate(rates, norm, rate, provider)

	if provider != "" && !strings.HasPrefix(norm, strings.ToLower(provider)+"/") {
		setRate(rates, strings.ToLower(provider)+"/"+norm, rate, provider)
	}
	if versionDotRegex.MatchString(norm) {
		setRate(rates, versionDotRegex.ReplaceAllString(norm, "$1-$2"), rate, provider)
	}
	if versionHyphenRegex.MatchString(norm) {
		setRate(rates, versionHyphenRegex.ReplaceAllString(norm, "$1.$2"), rate, provider)
	}
}

func setRate(rates map[string]ModelPricingRate, k string, rate ModelPricingRate, provider string) {
	if k == "" {
		return
	}
	existing, exists := rates[k]
	if !exists {
		rates[k] = rate
		return
	}

	isPositive := rate.Input > 0 || rate.Output > 0
	existingPositive := existing.Input > 0 || existing.Output > 0

	if !existingPositive && isPositive {
		rates[k] = rate
	} else if existingPositive && !isPositive {
		// 保留既有的有效正费率，拒绝被全零套餐冲洗
		return
	} else {
		// 两者皆为正费率（或皆为0）时，若当前 provider 不包含 "plan"，优先使用
		if !strings.Contains(strings.ToLower(provider), "plan") {
			rates[k] = rate
		}
	}
}

func parseCost(obj map[string]any) (ModelPricingRate, bool) {
	var rate ModelPricingRate

	costObj, hasCost := obj["cost"].(map[string]any)
	if hasCost {
		inPrice, hasIn := toFloat(costObj["input"])
		outPrice, hasOut := toFloat(costObj["output"])
		if !hasIn && !hasOut {
			return rate, false
		}

		rate.Input = inPrice
		rate.Output = outPrice
		rate.CacheRead, _ = toFloat(costObj["cache_read"])
		if cw, ok := toFloat(costObj["cache_write"]); ok {
			rate.CacheWrite = cw
		} else {
			rate.CacheWrite = inPrice
		}
		if reas, ok := toFloat(costObj["reasoning"]); ok {
			rate.Reasoning = reas
		} else {
			rate.Reasoning = outPrice
		}

		// 解析长上下文阶梯
		if tiers, ok := costObj["tiers"].([]any); ok && len(tiers) > 0 {
			if firstTier, ok := tiers[0].(map[string]any); ok {
				tInput, _ := toFloat(firstTier["input"])
				tOutput, _ := toFloat(firstTier["output"])
				tCacheRead, _ := toFloat(firstTier["cache_read"])
				tCacheWrite, _ := toFloat(firstTier["cache_write"])

				threshold := int64(272000)
				if tierMeta, ok := firstTier["tier"].(map[string]any); ok {
					if sz, ok := toInt64(tierMeta["size"]); ok && sz > 0 {
						threshold = sz
					}
				}

				rate.AboveTier = &TierRate{
					ThresholdTokens: threshold,
					Input:           tInput,
					Output:          tOutput,
					CacheRead:       tCacheRead,
					CacheWrite:      tCacheWrite,
				}
			}
		} else if over200k, ok := costObj["context_over_200k"].(map[string]any); ok {
			tInput, _ := toFloat(over200k["input"])
			tOutput, _ := toFloat(over200k["output"])
			tCacheRead, _ := toFloat(over200k["cache_read"])
			tCacheWrite, _ := toFloat(over200k["cache_write"])

			rate.AboveTier = &TierRate{
				ThresholdTokens: 200000,
				Input:           tInput,
				Output:          tOutput,
				CacheRead:       tCacheRead,
				CacheWrite:      tCacheWrite,
			}
		}

		return rate, true
	}

	// 兼容扁平格式
	inM, hasInM := toFloat(obj["input"])
	outM, hasOutM := toFloat(obj["output"])
	if hasInM || hasOutM {
		rate.Input = inM
		rate.Output = outM
		rate.CacheRead, _ = toFloat(obj["cache_read"])
		if cw, ok := toFloat(obj["cache_write"]); ok {
			rate.CacheWrite = cw
		} else {
			rate.CacheWrite = inM
		}
		return rate, true
	}

	return rate, false
}

func toFloat(val any) (float64, bool) {
	if val == nil {
		return 0, false
	}
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}
	return 0, false
}

func toInt64(val any) (int64, bool) {
	if val == nil {
		return 0, false
	}
	switch v := val.(type) {
	case float64:
		return int64(v), true
	case int:
		return int64(v), true
	case int64:
		return v, true
	}
	return 0, false
}

// LookupRate 检索指定模型名称的计费单价
func (pc *PricingCatalog) LookupRate(model string) (ModelPricingRate, bool) {
	pc.mu.RLock()
	defer pc.mu.RUnlock()

	norm := strings.ToLower(strings.TrimSpace(model))
	norm = strings.TrimPrefix(norm, "models/")
	if norm == "" {
		return ModelPricingRate{}, false
	}

	// 剥离第三方命名空间前缀（例如 workbuddy-ai/deepseek-v4.1-flash -> deepseek-v4.1-flash）
	leaf := norm
	if idx := strings.LastIndex(norm, "/"); idx != -1 {
		leaf = norm[idx+1:]
	}

	// 1. 精确匹配（同时尝试原名与剥离命名空间后的叶子名）
	if r, ok := pc.rates[norm]; ok {
		return r, true
	}
	if r, ok := pc.rates[leaf]; ok {
		return r, true
	}

	// 2. 剥离日期后缀（如 @default-20260424）
	stripped := dateSuffixRegex.ReplaceAllString(norm, "")
	strippedLeaf := dateSuffixRegex.ReplaceAllString(leaf, "")
	if r, ok := pc.rates[stripped]; ok {
		return r, true
	}
	if r, ok := pc.rates[strippedLeaf]; ok {
		return r, true
	}

	// 3. 数字间的点与横杠智能互换（如 qwen3.6-plus <-> qwen3-6-plus）
	candidates := []string{norm, leaf, stripped, strippedLeaf}
	for _, c := range candidates {
		if versionDotRegex.MatchString(c) {
			alt := versionDotRegex.ReplaceAllString(c, "$1-$2")
			if r, ok := pc.rates[alt]; ok {
				return r, true
			}
		}
		if versionHyphenRegex.MatchString(c) {
			alt := versionHyphenRegex.ReplaceAllString(c, "$1.$2")
			if r, ok := pc.rates[alt]; ok {
				return r, true
			}
		}
	}

	// 4. 常见官方前缀匹配
	knownProviders := []string{"google", "anthropic", "openai", "deepseek", "alibaba", "zhipuai", "siliconflow"}
	for _, p := range knownProviders {
		for _, c := range candidates {
			if r, ok := pc.rates[p+"/"+c]; ok {
				return r, true
			}
		}
	}

	// 5. 变体与内部后缀剥离（1:1 对齐 CMP PricingCatalogService.generateFallbackLookupCandidates）
	// 依次剥离 -tiered、推理档位后缀（-high/-medium/-thinking 等）及 Gemini 内部后缀（-n/-control 等）
	base := leaf
	for {
		next := base
		next = strings.TrimSuffix(next, "-tiered")
		next = geminiInternalSuffixRegex.ReplaceAllString(next, "")
		next = reasoningSuffixRegex.ReplaceAllString(next, "")
		if next == base {
			break
		}
		base = next
		if r, ok := pc.rates[base]; ok {
			return r, true
		}
		for _, p := range knownProviders {
			if r, ok := pc.rates[p+"/"+base]; ok {
				return r, true
			}
		}
	}

	// 6. 版本代际兼容降级（如 3.8-flash 兼容映射到 2.5-flash 费率大盘）
	if strings.Contains(base, "gemini") && strings.Contains(base, "flash") {
		if r, ok := pc.rates["google/gemini-2.5-flash"]; ok {
			return r, true
		}
		if r, ok := pc.rates["gemini-2.5-flash"]; ok {
			return r, true
		}
	}
	if strings.Contains(base, "gemini") && strings.Contains(base, "pro") {
		if r, ok := pc.rates["google/gemini-2.5-pro"]; ok {
			return r, true
		}
		if r, ok := pc.rates["gemini-2.5-pro"]; ok {
			return r, true
		}
	}

	return ModelPricingRate{}, false
}

// CalculateCost 根据输入、输出与缓存 Token 计算调用预估花费（单位：美元）
func (pc *PricingCatalog) CalculateCost(model string, inputTokens, outputTokens, cachedTokens int64) float64 {
	cost, _ := pc.CalculateCostAndSavings(model, inputTokens, outputTokens, cachedTokens, 0, 0)
	return cost
}

// CalculateCostAndSavings 同时计算花费与由于上下文缓存命中节省的费用（单位：美元）。
//
// 计费口径 1:1 对齐 Kotlin `PricingCatalogService.calculateCostAndSavings`:
// cost = input*rate.input + output*rate.output + cacheRead*rate.cacheRead
//      + cacheWrite*rate.cacheWrite + reasoning*rate.reasoning
// 全部按每百万 Token 美元计价；任一维度费率为 0 时该维度不计费。
func (pc *PricingCatalog) CalculateCostAndSavings(
	model string,
	inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens, reasoningTokens int64,
) (float64, float64) {
	rate, ok := pc.LookupRate(model)
	if !ok {
		// 未能匹配到价格时，按 0 费率保底
		return 0.0, 0.0
	}

	safeInput := max(0, inputTokens)
	safeOutput := max(0, outputTokens)
	safeCacheRead := max(0, cacheReadTokens)
	safeCacheWrite := max(0, cacheWriteTokens)
	safeReasoning := max(0, reasoningTokens)

	effectiveRate := rate
	promptTokens := safeInput + safeCacheRead + safeCacheWrite
	if promptTokens < 0 {
		promptTokens = math.MaxInt64
	}
	if rate.AboveTier != nil && promptTokens > rate.AboveTier.ThresholdTokens {
		effectiveRate.Input = rate.AboveTier.Input
		effectiveRate.Output = rate.AboveTier.Output
		if rate.AboveTier.CacheRead > 0 {
			effectiveRate.CacheRead = rate.AboveTier.CacheRead
		}
		if rate.AboveTier.CacheWrite > 0 {
			effectiveRate.CacheWrite = rate.AboveTier.CacheWrite
		}
	}

	cost := (float64(safeInput)*effectiveRate.Input +
		float64(safeOutput)*effectiveRate.Output +
		float64(safeCacheRead)*effectiveRate.CacheRead +
		float64(safeCacheWrite)*effectiveRate.CacheWrite +
		float64(safeReasoning)*effectiveRate.Reasoning) / 1_000_000.0

	savings := 0.0
	if effectiveRate.CacheRead > 0 && effectiveRate.Input > effectiveRate.CacheRead && safeCacheRead > 0 {
		savings = float64(safeCacheRead) * (effectiveRate.Input - effectiveRate.CacheRead) / 1_000_000.0
	}

	return max(0.0, cost), max(0.0, savings)
}
