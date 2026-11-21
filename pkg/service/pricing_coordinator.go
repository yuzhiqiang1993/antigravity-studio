package service

import (
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// pricingCoordinator 收口计价目录、配置-计价线性化提交锁及远端费率/汇率同步状态。
type pricingCoordinator struct {
	commitMu         sync.Mutex // 串行配置提交、价格加载与 proxy 快照发布。
	syncMu           sync.Mutex // 串行化远端费率目录下载与原子落盘。
	syncLastFail     time.Time
	exchangeMu       sync.Mutex // 串行化远端 USD/CNY 汇率拉取与原子落盘。
	exchangeLastFail time.Time
	catalogURL       string   // 可选覆盖费率目录 URL（仅供测试注入，空时使用 models.dev 默认源）。
	exchangeURLs     []string // 可选覆盖汇率源列表（仅供测试注入）。
	catalog          *store.PricingCatalog
}

func (p *pricingCoordinator) catalogSourceURL() string {
	if strings.TrimSpace(p.catalogURL) != "" {
		return strings.TrimSpace(p.catalogURL)
	}
	return DefaultPricingCatalogURL
}

func (p *pricingCoordinator) exchangeSourceURLs() []string {
	if len(p.exchangeURLs) > 0 {
		return p.exchangeURLs
	}
	return []string{defaultPrimaryExchangeURL, defaultFallbackExchangeURL}
}

func (p *pricingCoordinator) currentSnapshot() *store.PricingCatalog {
	p.commitMu.Lock()
	catalog := p.catalog
	p.commitMu.Unlock()
	if catalog == nil {
		return nil
	}
	return catalog.Snapshot()
}

func (p *pricingCoordinator) setCatalog(catalog *store.PricingCatalog) {
	p.commitMu.Lock()
	p.catalog = catalog
	p.commitMu.Unlock()
}

func (p *pricingCoordinator) getCatalog() *store.PricingCatalog {
	p.commitMu.Lock()
	defer p.commitMu.Unlock()
	return p.catalog
}
