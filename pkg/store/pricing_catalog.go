package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Only these version spellings are known equivalents. In particular, dates,
// deployment names, reasoning variants and provider namespaces are not aliases.
var pricingVersionPattern = regexp.MustCompile(`^(gemini-|claude-(?:opus|sonnet|haiku)-|gpt-|qwen|deepseek-v|glm-|grok-)([0-9]{1,2})([.-])([0-9]{1,2})(-[a-z][a-z0-9-]*)?$`)
var pricingTokenTierPattern = regexp.MustCompile(`^(.+)_above_([1-9][0-9]*)(k?)_tokens$`)

const (
	pricingInput uint8 = 1 << iota
	pricingOutput
	pricingCacheRead
	pricingCacheWrite
	pricingReasoning
)

// TierRate 长上下文阶梯费率（单位：美元 / 百万 Token）。未声明的维度继承前一档。
type TierRate struct {
	ThresholdTokens int64   `json:"threshold_tokens"`
	Input           float64 `json:"input"`
	Output          float64 `json:"output"`
	CacheRead       float64 `json:"cache_read"`
	CacheWrite      float64 `json:"cache_write"`
	Reasoning       float64 `json:"reasoning"`
	present         uint8
}

// ModelPricingRate 单模型计费费率（单位：美元 / 百万 Token）。
// LookupRate 保留旧的数值接口；判断缺价应使用 EstimateCost，而不能用 rate == 0。
type ModelPricingRate struct {
	Input      float64   `json:"input"`
	Output     float64   `json:"output"`
	CacheRead  float64   `json:"cache_read"`
	CacheWrite float64   `json:"cache_write"`
	Reasoning  float64   `json:"reasoning"`
	AboveTier  *TierRate `json:"above_tier,omitempty"`

	present             uint8
	tiers               []TierRate
	reasoningFromOutput bool
}

// PricingEstimate 为单次请求的已知成本。Matched 表示找到价格键，Complete 表示
// 所有实际使用的维度均有费率；缺价时仍返回已知部分，不能将其当作完整账单。
type PricingEstimate struct {
	CostUSD    float64
	SavingsUSD float64
	Matched    bool
	Complete   bool
	Key        string
}

// pricingData 发布后不可变，快照和后续 Configure 可以安全共享。
type pricingData struct {
	rates map[string]ModelPricingRate
	hash  [sha256.Size]byte
}

// PricingCatalog 本地计价目录。不读取应用配置，不发起网络请求。
type PricingCatalog struct {
	mu          sync.RWMutex
	data        *pricingData
	aliases     map[string][]string
	revision    string
	filePath    string
	defaultPath string
	defaultData *pricingData // FromJSON 的内存默认目录
	frozen      bool
}

// NewPricingCatalog 创建计价目录引擎，优先读取 Studio 自身目录，
// 缺失时自动探测并复用宿主已有的 pricing_catalog.json。
func NewPricingCatalog(paths ...*AppDataPaths) *PricingCatalog {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}
	catalogPath := filepath.Join(p.RootDir(), "pricing_catalog.json")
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

// NewPricingCatalogFromFile 保留旧构造签名；加载失败得到空目录。
// 需要获知加载错误的调用方必须在查询前检查 Configure 或 Reload 的返回值。
func NewPricingCatalogFromFile(filePath string) *PricingCatalog {
	pc := NewPricingCatalogFromJSON([]byte(`{}`))
	pc.defaultPath = filePath
	pc.defaultData = nil
	pc.filePath = filePath
	_ = pc.Reload()
	return pc
}

// NewPricingCatalogFromJSON 构建隔离的内存目录；无效 JSON 得到空目录。
func NewPricingCatalogFromJSON(data []byte) *PricingCatalog {
	parsed, err := parsePricingJSON(data)
	if err != nil {
		parsed, _ = parsePricingJSON([]byte(`{}`))
	}
	return &PricingCatalog{
		data: parsed, defaultData: parsed,
		revision: pricingRevision(parsed, nil),
	}
}

// Configure 原子切换价格来源及显式别名。空路径恢复构造时的默认来源；
// FromJSON 的默认来源始终为原始内存目录。nil aliases 清除先前配置的别名。
// 每次读取文件并核对内容 hash（即使 mtime/size 没变），内容不变时不重复解析。
// 失败不改变旧状态，但调用方必须停止本次查询，不能把旧价当作指定文件的价。
func (pc *PricingCatalog) Configure(filePath string, aliases map[string][]string) error {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.frozen {
		return fmt.Errorf("pricing snapshot is read-only")
	}
	normalized, err := normalizePricingAliases(aliases)
	if err != nil {
		return err
	}
	if filePath == "" {
		filePath = pc.defaultPath
	}
	return pc.configureLocked(filePath, normalized)
}

func (pc *PricingCatalog) configureLocked(filePath string, aliases map[string][]string) error {
	data := pc.defaultData
	if filePath != "" || data == nil {
		raw, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("read pricing catalog %q: %w", filePath, err)
		}
		hash := sha256.Sum256(raw)
		if pc.data != nil && hash == pc.data.hash {
			data = pc.data
		} else {
			data, err = parsePricingJSON(raw)
			if err != nil {
				return fmt.Errorf("parse pricing catalog %q: %w", filePath, err)
			}
		}
	}
	pc.data = data
	pc.filePath = filePath
	pc.aliases = aliases
	pc.revision = pricingRevision(data, aliases)
	return nil
}

// Reload 刷新当前成功配置的来源，保留显式别名；加载失败保留有效表并返回错误。
func (pc *PricingCatalog) Reload() error {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.frozen {
		return fmt.Errorf("pricing snapshot is read-only")
	}
	return pc.configureLocked(pc.filePath, pc.aliases)
}

// Snapshot 返回固定价格及别名的只读视图；一次统计的全部请求应使用同一快照。
func (pc *PricingCatalog) Snapshot() *PricingCatalog {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	return &PricingCatalog{data: pc.data, aliases: pc.aliases, revision: pc.revision, frozen: true}
}

// Revision 是价格文件内容与规范化、有序别名的 SHA-256，不依赖路径或 mtime。
func (pc *PricingCatalog) Revision() string {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	return pc.revision
}

func pricingRevision(data *pricingData, aliases map[string][]string) string {
	encoded, _ := json.Marshal(aliases)
	h := sha256.New()
	_, _ = h.Write(data.hash[:])
	_, _ = h.Write(encoded)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Count 返回精确价格键数量，不包含配置别名或自动生成的拼写变体。
func (pc *PricingCatalog) Count() int {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	if pc.data == nil {
		return 0
	}
	return len(pc.data.rates)
}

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

// lookupPricingKeyLocked never strips a provider or adds a guessed provider.
func (pc *PricingCatalog) lookupPricingKeyLocked(model string) (ModelPricingRate, string, bool) {
	if pc.data == nil {
		return ModelPricingRate{}, "", false
	}
	key := pricingKey(model)
	lookup := func(key string) (ModelPricingRate, string, bool) {
		rate, ok := pc.data.rates[key]
		if ok {
			return rate, key, true
		}
		return ModelPricingRate{}, "", false
	}
	if rate, key, ok := lookup(key); ok {
		return rate, key, true
	}
	for _, alias := range pc.aliases[key] {
		if rate, key, ok := lookup(alias); ok {
			return rate, key, true
		}
	}
	// models/ is a resource prefix, only for a bare model ID, not a license
	// to discard arbitrary segments of provider/deployment paths.
	if trimmedKey, ok := strings.CutPrefix(key, "models/"); ok && !strings.Contains(trimmedKey, "/") {
		key = trimmedKey
		if rate, key, ok := lookup(key); ok {
			return rate, key, true
		}
		for _, alias := range pc.aliases[key] {
			if rate, key, ok := lookup(alias); ok {
				return rate, key, true
			}
		}
	} else if !strings.Contains(key, "/") {
		if rate, key, ok := lookup("models/" + key); ok {
			return rate, key, true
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
		if rate, key, ok := lookup(alternate); ok {
			return rate, key, true
		}
		if namespace == "" {
			return lookup("models/" + alternate)
		}
	}
	return ModelPricingRate{}, "", false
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
	rate, key, ok := pc.lookupPricingKeyLocked(model)
	pc.mu.RUnlock()
	return estimateCostWithRate(rate, key, ok, input, output, cacheRead, cacheWrite, reasoning)
}

func estimateCostWithRate(rate ModelPricingRate, key string, ok bool, input, output, cacheRead, cacheWrite, reasoning int64) PricingEstimate {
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
