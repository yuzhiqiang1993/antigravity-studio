package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	PricedTokens int64 // 只包含具有明确费率的维度，显式免费也计入。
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
	identities         *OfficialIdentityRegistry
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
func NewPricingCatalog(p *AppDataPaths, identities *OfficialIdentityRegistry) *PricingCatalog {
	primaryPath := p.PricingCatalogFile()
	catalogPath := primaryPath
	if fi, err := os.Stat(catalogPath); err != nil || fi.Size() == 0 {
		userHome, _ := os.UserHomeDir()
		candidates := []string{
			filepath.Join(userHome, model.GeminiDirName, model.IDEDataDirName, PricingCatalogFileName),
			filepath.Join(userHome, model.GeminiDirName, model.AppDataDirName, PricingCatalogFileName),
			filepath.Join(userHome, model.GeminiDirName, PricingCatalogFileName),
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
	pc.identities = identities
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
		identities:         pc.identities,
		aliases:            pc.aliases,
		overrides:          pc.overrides,
		rawOverrides:       pc.rawOverrides,
		providerNamespaces: pc.providerNamespaces,
		revision:           pc.revision,
		frozen:             true,
	}
}

// ModelIdentities 返回与计价目录共享的官方身份表；纯内存价表可仅使用结构规则。
func (pc *PricingCatalog) ModelIdentities() *OfficialIdentityRegistry {
	if pc == nil {
		return nil
	}
	return pc.identities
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
