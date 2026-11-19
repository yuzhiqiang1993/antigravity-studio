package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
	CostUSD      float64
	SavingsUSD   float64
	Matched      bool
	Complete     bool
	Key          string
	FromOverride bool
	OverrideKey  string
}

type normalizedPricingOverride struct {
	raw      model.ModelPricingOverride
	mode     string
	aliasKey string
	rate     ModelPricingRate
}

// pricingData 发布后不可变，快照和后续 Configure 可以安全共享。
type pricingData struct {
	rates map[string]ModelPricingRate
	hash  [sha256.Size]byte
}

// PricingCatalog 本地计价目录。不读取应用配置，不发起网络请求。
type PricingCatalog struct {
	mu                 sync.RWMutex
	data               *pricingData
	aliases            map[string][]string
	overrides          map[string]normalizedPricingOverride
	rawOverrides       map[string]model.ModelPricingOverride
	providerNamespaces map[string][]string
	revision           string
	filePath           string
	primaryPath        string // Studio 主目录默认路径；运行期生成后可自动接管宿主回退路径
	defaultPath        string
	defaultData        *pricingData // FromJSON 的内存默认目录
	frozen             bool
}

// NewPricingCatalog 创建计价目录引擎，优先读取 Studio 自身目录，
// 缺失时自动探测并复用宿主已有的 pricing_catalog.json；运行期主目录文件就绪后自动切回。
func NewPricingCatalog(paths ...*AppDataPaths) *PricingCatalog {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}
	primaryPath := p.PricingCatalogFile()
	catalogPath := primaryPath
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
	pc := NewPricingCatalogFromFile(catalogPath)
	pc.primaryPath = primaryPath
	return pc
}

// ValidatePricingJSON 校验原始定价 JSON 是否可被目录引擎无错解析，并返回有效费率键数。
func ValidatePricingJSON(raw []byte) (int, error) {
	parsed, err := parsePricingJSON(raw)
	if err != nil {
		return 0, err
	}
	if len(parsed.rates) == 0 {
		return 0, fmt.Errorf("pricing catalog contains no valid model rates")
	}
	return len(parsed.rates), nil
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
		revision: pricingRevision(parsed, nil, nil, nil),
	}
}

// Configure 原子切换价格来源及显式别名。空路径恢复构造时的默认来源；
// FromJSON 的默认来源始终为原始内存目录。nil aliases 清除先前配置的别名。
// 每次读取文件并核对内容 hash（即使 mtime/size 没变），内容不变时不重复解析。
// 失败不改变旧状态，但调用方必须停止本次查询，不能把旧价当作指定文件的价。
func (pc *PricingCatalog) Configure(filePath string, aliases map[string][]string) error {
	return pc.ConfigureWithOverrides(filePath, aliases, nil, nil)
}

// ConfigureWithOverrides 在保留原有语义的基础上同步配置用户计费覆盖规则与已确认的服务商命名空间。
func (pc *PricingCatalog) ConfigureWithOverrides(
	filePath string,
	aliases map[string][]string,
	overrides map[string]model.ModelPricingOverride,
	providerNamespaces map[string][]string,
) error {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.frozen {
		return fmt.Errorf("pricing snapshot is read-only")
	}
	normalized, err := normalizePricingAliases(aliases)
	if err != nil {
		return err
	}
	normOverrides, rawOverrides, err := normalizePricingOverrides(overrides)
	if err != nil {
		return err
	}
	normNamespaces := normalizeProviderNamespaces(providerNamespaces)
	if filePath == "" {
		filePath = pc.defaultPath
		if pc.primaryPath != "" && pc.primaryPath != filePath {
			if fi, err := os.Stat(pc.primaryPath); err == nil && fi.Size() > 0 {
				filePath = pc.primaryPath
				pc.defaultPath = pc.primaryPath
			}
		}
	}
	return pc.configureLocked(filePath, normalized, normOverrides, rawOverrides, normNamespaces)
}

func (pc *PricingCatalog) configureLocked(
	filePath string,
	aliases map[string][]string,
	overrides map[string]normalizedPricingOverride,
	rawOverrides map[string]model.ModelPricingOverride,
	providerNamespaces map[string][]string,
) error {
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
	pc.overrides = overrides
	pc.rawOverrides = rawOverrides
	pc.providerNamespaces = providerNamespaces
	pc.revision = pricingRevision(data, aliases, rawOverrides, providerNamespaces)
	return nil
}

// Reload 刷新当前成功配置的来源，保留显式别名与覆盖规则；加载失败保留有效表并返回错误。
func (pc *PricingCatalog) Reload() error {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.frozen {
		return fmt.Errorf("pricing snapshot is read-only")
	}
	return pc.configureLocked(pc.filePath, pc.aliases, pc.overrides, pc.rawOverrides, pc.providerNamespaces)
}

// Snapshot 返回固定价格、别名与覆盖规则的只读视图；一次统计的全部请求应使用同一快照。
func (pc *PricingCatalog) Snapshot() *PricingCatalog {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	return &PricingCatalog{
		data:               pc.data,
		aliases:            pc.aliases,
		overrides:          pc.overrides,
		rawOverrides:       pc.rawOverrides,
		providerNamespaces: pc.providerNamespaces,
		revision:           pc.revision,
		frozen:             true,
	}
}

// Revision 是价格文件内容、别名、覆盖规则与服务商命名空间的 SHA-256，不依赖路径或 mtime。
func (pc *PricingCatalog) Revision() string {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	return pc.revision
}

func pricingRevision(
	data *pricingData,
	aliases map[string][]string,
	overrides map[string]model.ModelPricingOverride,
	providerNamespaces map[string][]string,
) string {
	encoded, _ := json.Marshal(aliases)
	h := sha256.New()
	_, _ = h.Write(data.hash[:])
	_, _ = h.Write(encoded)
	if len(overrides) > 0 {
		ovEncoded, _ := json.Marshal(overrides)
		_, _ = h.Write([]byte("|overrides|"))
		_, _ = h.Write(ovEncoded)
	}
	if len(providerNamespaces) > 0 {
		nsEncoded, _ := json.Marshal(providerNamespaces)
		_, _ = h.Write([]byte("|namespaces|"))
		_, _ = h.Write(nsEncoded)
	}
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
	est := estimateCostWithRate(rate, key, ok, input, output, cacheRead, cacheWrite, reasoning)
	est.FromOverride = fromOverride
	est.OverrideKey = ovKey
	return est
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
	est := estimateCostWithRate(rate, matchedKey, ok, input, output, cacheRead, cacheWrite, reasoning)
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

	type scoredCandidate struct {
		candidate model.PricingCatalogCandidate
		score     int
	}
	var matches []scoredCandidate
	for key, rate := range pc.data.rates {
		if strings.HasPrefix(key, "models/") {
			continue
		}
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
			continue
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

		matches = append(matches, scoredCandidate{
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
		})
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
