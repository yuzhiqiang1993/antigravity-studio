// Package pricebook 负责费率、汇率、价格覆盖与运行期计价快照。
package pricebook

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Coordinator 串行提交配置和计价快照，独立控制费率与汇率的刷新间隔。
type Coordinator struct {
	Paths          *store.AppDataPaths
	Config         *store.ConfigStore
	Clients        *network.Registry
	Identities     *store.OfficialIdentityRegistry
	Tasks          *lifecycle.Group
	AutomaticTasks bool
	UpdateConfig   func(func(*model.AppConfig) error) (model.AppConfig, error)
	Publish        func(*store.PricingCatalog)

	CommitMu         sync.Mutex // 串行配置提交、价格加载与 proxy 快照发布。
	syncMu           sync.Mutex // 串行化远端费率目录下载与原子落盘。
	syncLastFail     time.Time
	exchangeMu       sync.Mutex // 串行化远端 USD/CNY 汇率拉取与原子落盘。
	exchangeLastFail time.Time
	CatalogURL       string   // 可选覆盖费率目录 URL（仅供测试注入，空时使用 models.dev 默认源）。
	ExchangeURLs     []string // 可选覆盖汇率源列表（仅供测试注入）。
	Catalog          *store.PricingCatalog
	standardCatalog  *store.PricingCatalog // 未混入用户 CustomPricingPath 的标准公共目录缓存。
}

func (p *Coordinator) catalogSourceURL() string {
	if strings.TrimSpace(p.CatalogURL) != "" {
		return strings.TrimSpace(p.CatalogURL)
	}
	return DefaultPricingCatalogURL
}

func (p *Coordinator) exchangeSourceURLs() []string {
	if len(p.ExchangeURLs) > 0 {
		return p.ExchangeURLs
	}
	return []string{defaultPrimaryExchangeURL, defaultFallbackExchangeURL}
}

// CurrentSnapshot 返回已发布的计价快照，不触发文件加载。
func (p *Coordinator) CurrentSnapshot() *store.PricingCatalog {
	p.CommitMu.Lock()
	catalog := p.Catalog
	p.CommitMu.Unlock()
	if catalog == nil {
		return nil
	}
	return catalog.Snapshot()
}

// StandardPublicCatalogSnapshot 返回不含 CustomPricingPath 的标准公共费率目录只读快照。
// 调用方配合 ignoreOverrides=true 计价时，可彻底隔离用户自定义魔改单价与自定义价格文件。
func (p *Coordinator) StandardPublicCatalogSnapshot() *store.PricingCatalog {
	if p == nil {
		return nil
	}
	if !hasCustomPricingPath(p.Config) {
		return p.CurrentSnapshot()
	}
	if p.Paths == nil {
		return nil
	}
	stdPath := p.Paths.PricingCatalogFile()
	if fi, err := os.Stat(stdPath); err != nil || fi.Size() == 0 {
		return nil
	}
	p.CommitMu.Lock()
	defer p.CommitMu.Unlock()
	if p.standardCatalog == nil {
		p.standardCatalog = store.NewPricingCatalogFromFile(stdPath)
	}
	if err := p.standardCatalog.ConfigureWithOverrides(stdPath, nil, nil, nil); err != nil {
		return nil
	}
	return p.standardCatalog.Snapshot()
}

const defaultPricebookUSDToCNY = 7.25

// USDToCNYRate 返回当前本地缓存的 USD -> CNY 汇率，不可用时回退默认 7.25。
func (p *Coordinator) USDToCNYRate() float64 {
	if p == nil || p.Paths == nil {
		return defaultPricebookUSDToCNY
	}
	raw, err := os.ReadFile(p.Paths.ExchangeRateCacheFile())
	if err != nil || len(raw) == 0 {
		return defaultPricebookUSDToCNY
	}
	var cache store.ExchangeRateCache
	if json.Unmarshal(raw, &cache) != nil || cache.UsdToCny <= 0 || math.IsNaN(cache.UsdToCny) || math.IsInf(cache.UsdToCny, 0) {
		return defaultPricebookUSDToCNY
	}
	return cache.UsdToCny
}

func (s *Coordinator) Reload() (*store.PricingCatalog, error) {
	s.CommitMu.Lock()
	defer s.CommitMu.Unlock()
	return s.ReloadLocked()
}

// 调用方持有 CommitMu；配置必须在锁内读取，不能发布并发保存前的旧配置。
func (s *Coordinator) ReloadLocked() (*store.PricingCatalog, error) {
	var cfg model.AppConfig
	if s.Config != nil {
		cfg = *s.Config.ReadOnlySnapshot()
	}
	path := ""
	if cfg.CustomPricingPath != nil {
		path = *cfg.CustomPricingPath
	}
	aliases := make(map[string][]string)
	for _, canonical := range cfg.CanonicalModels {
		if len(canonical.PricingAliases) > 0 {
			aliases[canonical.CanonicalModelID] = canonical.PricingAliases
		}
	}
	providerNamespaces := store.BuildProviderPricingNamespaces(cfg.Providers)
	if s.Catalog == nil {
		s.Catalog = store.NewPricingCatalog(s.Paths, s.Identities)
	}
	catalog := s.Catalog
	err := catalog.ConfigureWithOverrides(path, aliases, cfg.PricingOverrides, providerNamespaces)
	if path == "" && errors.Is(err, os.ErrNotExist) {
		// 默认文件缺失时使用临时空目录，保留显式别名与价格覆盖，下次查询仍重试原路径。
		catalog = store.NewPricingCatalogFromJSON(nil)
		err = catalog.ConfigureWithOverrides("", aliases, cfg.PricingOverrides, providerNamespaces)
	}
	if err != nil {
		if s.Publish != nil {
			s.Publish(nil)
		}
		return nil, fmt.Errorf("configure usage pricing: %w", err)
	}
	snapshot := catalog.Snapshot()
	if s.Publish != nil {
		s.Publish(snapshot)
	}
	return snapshot, nil
}

// SearchPricingCatalog 在当前生效的费率目录中搜索参考模型单价，供计费覆盖配置弹窗筛选。
func (s *Coordinator) SearchPricingCatalog(query string, limit int) ([]model.PricingCatalogCandidate, error) {
	snapshot, err := s.Reload()
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return []model.PricingCatalogCandidate{}, nil
	}
	results := snapshot.SearchRates(query, limit)
	if results == nil {
		return []model.PricingCatalogCandidate{}, nil
	}
	return results, nil
}

// SetModelPricingOverride 为指定计价键保存或清除（override == nil）自定义计费覆盖规则，
// 并立即发布新费率快照以重算历史与实时用量成本。
func (s *Coordinator) SetModelPricingOverride(targetKey string, override *model.ModelPricingOverride) error {
	cleanKey := strings.ToLower(strings.TrimSpace(targetKey))
	if cleanKey == "" {
		return fmt.Errorf("计价键不能为空")
	}
	var normalized model.ModelPricingOverride
	if override != nil {
		var err error
		normalized, _, err = store.NormalizePricingOverride(*override)
		if err != nil {
			return fmt.Errorf("计费配置无效: %w", err)
		}
	}
	if _, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
		if override == nil {
			if len(cfg.PricingOverrides) > 0 {
				delete(cfg.PricingOverrides, cleanKey)
			}
			return nil
		}
		if cfg.PricingOverrides == nil {
			cfg.PricingOverrides = make(map[string]model.ModelPricingOverride)
		}
		cfg.PricingOverrides[cleanKey] = normalized
		return nil
	}); err != nil {
		return err
	}
	_, err := s.Reload()
	return err
}
