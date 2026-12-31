package pricebook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	// DefaultPricingCatalogURL models.dev 官方聚合费率目录。
	DefaultPricingCatalogURL = "https://models.dev/api.json"

	defaultPrimaryExchangeURL  = "https://open.er-api.com/v6/latest/USD"
	defaultFallbackExchangeURL = "https://api.exchangerate-api.com/v4/latest/USD"

	pricingCatalogSyncTTL          = 6 * time.Hour
	pricingManualAsyncRefreshAfter = 30 * time.Minute
	pricingSyncRetryCooldown       = 2 * time.Minute
	exchangeRateSyncTTL            = 24 * time.Hour
	exchangeSyncRetryCooldown      = 10 * time.Minute

	maxPricingCatalogBytes = 32 << 20 // 32 MiB 上限，防止异常响应撑爆 GOMEMLIMIT
	maxExchangeRateBytes   = 1 << 20  // 1 MiB 上限
	pricingFetchTimeout    = 30 * time.Second
	pricingManualTimeout   = 6 * time.Second
	exchangeFetchTimeout   = 6 * time.Second
)

func hasCustomPricingPath(configStore *store.ConfigStore) bool {
	if configStore == nil {
		return false
	}
	cfg := configStore.ReadOnlySnapshot()
	return cfg.CustomPricingPath != nil && strings.TrimSpace(*cfg.CustomPricingPath) != ""
}

func (s *Coordinator) httpClient(timeout time.Duration) *http.Client {
	var base *http.Client
	if s != nil && s.Clients != nil {
		base = s.Clients.GlobalAPIClient()
	}
	return network.WithTimeoutClient(base, timeout)
}

// sameCatalogFile 对比已校验的新目录，无需再次分配整个本地文件。
func sameCatalogFile(path string, raw []byte) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() != int64(len(raw)) {
		return false
	}
	var buf [32 << 10]byte
	for len(raw) > 0 {
		chunk := buf[:min(len(raw), len(buf))]
		if _, err := io.ReadFull(file, chunk); err != nil || !bytes.Equal(chunk, raw[:len(chunk)]) {
			return false
		}
		raw = raw[len(chunk):]
	}
	return true
}

// SyncCatalog 从远端同步最新费率目录并原子落盘至 Studio 主目录，
// 随后立即发布新快照使代理记账、用量大盘与 HUD 生效。
func (s *Coordinator) SyncCatalog(ctx context.Context, force bool) (bool, error) {
	if s == nil || s.Paths == nil {
		return false, nil
	}
	if hasCustomPricingPath(s.Config) {
		return false, nil
	}
	if ctx == nil {
		ctx = s.Tasks.OperationContext()
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}

	if hasCustomPricingPath(s.Config) {
		return false, nil
	}
	targetPath := s.Paths.PricingCatalogFile()
	if !force {
		if fi, err := os.Stat(targetPath); err == nil && fi.Size() > 0 && time.Since(fi.ModTime()) < pricingCatalogSyncTTL {
			return false, nil
		}
		if !s.syncLastFail.IsZero() && time.Since(s.syncLastFail) < pricingSyncRetryCooldown {
			return false, nil
		}
	}

	raw, err := s.fetchCatalog(ctx)
	if ctx.Err() == context.Canceled {
		// 页面关闭不计入失败冷却，允许立即重新加载。
		return false, ctx.Err()
	}
	if err != nil {
		if err != network.ErrMissingOutboundClient {
			s.syncLastFail = time.Now()
		}
		return false, err
	}
	count, err := store.ValidatePricingJSON(raw)
	if err != nil {
		s.syncLastFail = time.Now()
		return false, fmt.Errorf("validate pricing catalog: %w", err)
	}

	unchanged := sameCatalogFile(targetPath, raw)

	now := time.Now()
	if unchanged {
		_ = os.Chtimes(targetPath, now, now)
	} else {
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
			s.syncLastFail = time.Now()
			return false, fmt.Errorf("create pricing catalog dir: %w", err)
		}
		if err := store.WriteFileAtomically(targetPath, raw, true); err != nil {
			s.syncLastFail = time.Now()
			return false, fmt.Errorf("persist pricing catalog: %w", err)
		}
	}
	s.syncLastFail = time.Time{}

	if _, err := s.Reload(); err != nil {
		return !unchanged, fmt.Errorf("reload pricing snapshot: %w", err)
	}
	if !unchanged {
		log.Printf("[Pricing] 已同步最新费率目录（%d 条费率键）: %s", count, targetPath)
	}
	return !unchanged, nil
}

func (s *Coordinator) fetchCatalog(ctx context.Context) ([]byte, error) {
	fetchURL := s.catalogSourceURL()
	reqCtx, cancel := context.WithTimeout(ctx, pricingFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fetchURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build pricing catalog request: %w", err)
	}
	req.Header.Set(model.HeaderAccept, model.ContentTypeJSON)
	req.Header.Set(model.HeaderUserAgent, "Antigravity-Studio/1.0")

	client := s.httpClient(pricingFetchTimeout)
	if client == nil {
		return nil, network.ErrMissingOutboundClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch pricing catalog: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pricing catalog HTTP %d", resp.StatusCode)
	}

	raw, exceeded, err := limitio.Read(resp.Body, maxPricingCatalogBytes)
	if err != nil {
		return nil, fmt.Errorf("read pricing catalog response: %w", err)
	}
	if exceeded {
		return nil, fmt.Errorf("pricing catalog exceeds %d bytes limit", maxPricingCatalogBytes)
	}
	return raw, nil
}

// SyncExchangeRate 拉取权威 USD -> CNY 汇率并原子落盘至 exchange_rate_cache.json。
func (s *Coordinator) SyncExchangeRate(ctx context.Context, force bool) (float64, error) {
	if s == nil || s.Paths == nil {
		return 0, nil
	}
	if ctx == nil {
		ctx = s.Tasks.OperationContext()
	}

	s.exchangeMu.Lock()
	defer s.exchangeMu.Unlock()

	cachePath := s.Paths.ExchangeRateCacheFile()
	if !force {
		if fi, err := os.Stat(cachePath); err == nil && fi.Size() > 0 && time.Since(fi.ModTime()) < exchangeRateSyncTTL {
			return 0, nil
		}
		if !s.exchangeLastFail.IsZero() && time.Since(s.exchangeLastFail) < exchangeSyncRetryCooldown {
			return 0, nil
		}
	}

	client := s.httpClient(exchangeFetchTimeout)
	if client == nil {
		return 0, network.ErrMissingOutboundClient
	}
	var lastErr error
	for _, rawURL := range s.exchangeSourceURLs() {
		reqCtx, cancel := context.WithTimeout(ctx, exchangeFetchTimeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set(model.HeaderAccept, model.ContentTypeJSON)
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		body, exceeded, readErr := limitio.Read(resp.Body, maxExchangeRateBytes)
		_ = resp.Body.Close()
		cancel()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || exceeded {
			if readErr != nil {
				lastErr = readErr
			} else {
				lastErr = fmt.Errorf("exchange rate HTTP %d", resp.StatusCode)
			}
			continue
		}
		rate, ok := parseUSDToCNYRate(body)
		if !ok {
			lastErr = fmt.Errorf("invalid USD/CNY rate payload from %s", rawURL)
			continue
		}
		payload, err := json.Marshal(store.ExchangeRateCache{
			UsdToCny:  rate,
			UpdatedAt: time.Now().UnixMilli(),
		})
		if err != nil {
			lastErr = err
			continue
		}
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o700); err != nil {
			lastErr = err
			continue
		}
		if err := store.WriteFileAtomically(cachePath, payload, true); err != nil {
			lastErr = err
			continue
		}
		s.exchangeLastFail = time.Time{}
		log.Printf("[Pricing] 已同步最新 USD/CNY 汇率: %.4f", rate)
		return rate, nil
	}

	s.exchangeLastFail = time.Now()
	if lastErr == nil {
		lastErr = errors.New("no exchange rate source available")
	}
	return 0, lastErr
}

func parseUSDToCNYRate(raw []byte) (float64, bool) {
	var doc struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Rates == nil {
		return 0, false
	}
	rate, ok := doc.Rates["CNY"]
	if !ok || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 4.0 || rate > 15.0 {
		return 0, false
	}
	return rate, true
}

// RefreshOnDemand 在用户手动刷新用量时按本地新鲜度触发费率补齐：
// - 主目录文件缺失或已超 6 小时 TTL 时短超时同步等待，确保首次/过期场景刷新即刻生效；
// - 文件未过期但已超 30 分钟时异步后台拉取，既不拖慢刷新响应又能及时追上当日新模型。
func (s *Coordinator) RefreshOnDemand(parent context.Context) {
	if s == nil || s.Paths == nil || hasCustomPricingPath(s.Config) {
		return
	}
	if !s.AutomaticTasks && strings.TrimSpace(s.CatalogURL) == "" {
		return
	}
	targetPath := s.Paths.PricingCatalogFile()
	fi, statErr := os.Stat(targetPath)
	missingOrStale := statErr != nil || fi.Size() == 0 || time.Since(fi.ModTime()) >= pricingCatalogSyncTTL
	if missingOrStale {
		ctx, cancel := context.WithTimeout(parent, pricingManualTimeout)
		defer cancel()
		if _, err := s.SyncCatalog(ctx, false); err != nil && parent.Err() == nil {
			log.Printf("[Pricing] 手动刷新同步费率目录失败（继续使用本地目录）: %v", err)
		}
		return
	}
	if time.Since(fi.ModTime()) < pricingManualAsyncRefreshAfter {
		return
	}
	s.Tasks.Spawn(false, true, func(ctx context.Context) {
		if _, err := s.SyncCatalog(ctx, true); err != nil {
			log.Printf("[Pricing] 后台拉新费率目录失败: %v", err)
		}
	})
}

// Start 启动费率目录（6h TTL）与汇率（24h TTL）后台自动同步循环。
func (s *Coordinator) Start(ctx context.Context) {
	if s == nil || s.Paths == nil {
		return
	}
	s.Tasks.GoTracked(func() {

		// 启动短暂延时后再拉取，避免与首屏初始化争抢资源。
		initialTimer := time.NewTimer(1500 * time.Millisecond)
		select {
		case <-ctx.Done():
			initialTimer.Stop()
			return
		case <-initialTimer.C:
		}
		initialTimer.Stop()

		runOnce := func() {
			if ctx.Err() != nil {
				return
			}
			if _, err := s.SyncCatalog(ctx, false); err != nil && ctx.Err() == nil {
				log.Printf("[Pricing] 后台同步费率目录失败（继续使用本地回退）: %v", err)
			}
			if ctx.Err() != nil {
				return
			}
			if _, err := s.SyncExchangeRate(ctx, false); err != nil && ctx.Err() == nil {
				log.Printf("[Pricing] 后台同步 USD/CNY 汇率失败（继续使用缓存/基准汇率）: %v", err)
			}
		}

		runOnce()

		ticker := time.NewTicker(pricingCatalogSyncTTL)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	})
}
