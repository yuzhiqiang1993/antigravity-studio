package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	// DefaultPricingCatalogURL models.dev 官方聚合费率目录（与原 CMP 版一致）。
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

func (s *StudioService) pricingCatalogSourceURL() string {
	if s != nil && strings.TrimSpace(s.pricingCatalogURL) != "" {
		return strings.TrimSpace(s.pricingCatalogURL)
	}
	return DefaultPricingCatalogURL
}

func (s *StudioService) exchangeRateSourceURLs() []string {
	if s != nil && len(s.exchangeRateURLs) > 0 {
		return s.exchangeRateURLs
	}
	return []string{defaultPrimaryExchangeURL, defaultFallbackExchangeURL}
}

func (s *StudioService) hasCustomPricingPath() bool {
	if s == nil || s.configStore == nil {
		return false
	}
	cfg := s.configStore.Get()
	return cfg.CustomPricingPath != nil && strings.TrimSpace(*cfg.CustomPricingPath) != ""
}

func (s *StudioService) pricingHTTPClient(timeout time.Duration) *http.Client {
	var transport http.RoundTripper
	if s != nil && s.clientRegistry != nil {
		transport = s.clientRegistry.GlobalTransport()
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
}

// syncPricingCatalog 从远端同步最新费率目录并原子落盘至 Studio 主目录，
// 随后立即发布新快照使代理记账、用量大盘与 HUD 生效。
func (s *StudioService) syncPricingCatalog(ctx context.Context, force bool) (bool, error) {
	if s == nil || s.paths == nil {
		return false, nil
	}
	if s.hasCustomPricingPath() {
		return false, nil
	}
	if ctx == nil {
		ctx = s.operationContext()
	}

	s.pricingSyncMu.Lock()
	defer s.pricingSyncMu.Unlock()

	if s.hasCustomPricingPath() {
		return false, nil
	}
	targetPath := s.paths.PricingCatalogFile()
	if !force {
		if fi, err := os.Stat(targetPath); err == nil && fi.Size() > 0 && time.Since(fi.ModTime()) < pricingCatalogSyncTTL {
			return false, nil
		}
		if !s.pricingSyncLastFail.IsZero() && time.Since(s.pricingSyncLastFail) < pricingSyncRetryCooldown {
			return false, nil
		}
	}

	fetchURL := s.pricingCatalogSourceURL()
	reqCtx, cancel := context.WithTimeout(ctx, pricingFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fetchURL, nil)
	if err != nil {
		s.pricingSyncLastFail = time.Now()
		return false, fmt.Errorf("build pricing catalog request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Antigravity-Studio/1.0")

	resp, err := s.pricingHTTPClient(pricingFetchTimeout).Do(req)
	if err != nil {
		s.pricingSyncLastFail = time.Now()
		return false, fmt.Errorf("fetch pricing catalog: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.pricingSyncLastFail = time.Now()
		return false, fmt.Errorf("pricing catalog HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPricingCatalogBytes+1))
	if err != nil {
		s.pricingSyncLastFail = time.Now()
		return false, fmt.Errorf("read pricing catalog response: %w", err)
	}
	if len(raw) > maxPricingCatalogBytes {
		s.pricingSyncLastFail = time.Now()
		return false, fmt.Errorf("pricing catalog exceeds %d bytes limit", maxPricingCatalogBytes)
	}

	count, err := store.ValidatePricingJSON(raw)
	if err != nil {
		s.pricingSyncLastFail = time.Now()
		return false, fmt.Errorf("validate pricing catalog: %w", err)
	}

	newHash := sha256.Sum256(raw)
	unchanged := false
	if existing, readErr := os.ReadFile(targetPath); readErr == nil && len(existing) > 0 {
		if sha256.Sum256(existing) == newHash {
			unchanged = true
		}
	}

	now := time.Now()
	if unchanged {
		_ = os.Chtimes(targetPath, now, now)
	} else {
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
			s.pricingSyncLastFail = time.Now()
			return false, fmt.Errorf("create pricing catalog dir: %w", err)
		}
		if err := store.WriteFileAtomically(targetPath, raw, true); err != nil {
			s.pricingSyncLastFail = time.Now()
			return false, fmt.Errorf("persist pricing catalog: %w", err)
		}
	}
	s.pricingSyncLastFail = time.Time{}

	if _, err := s.pricingSnapshot(); err != nil {
		return !unchanged, fmt.Errorf("reload pricing snapshot: %w", err)
	}
	if !unchanged {
		log.Printf("[Pricing] 已同步最新费率目录（%d 条费率键）: %s", count, targetPath)
	}
	return !unchanged, nil
}

// syncExchangeRate 拉取权威 USD -> CNY 汇率并原子落盘至 exchange_rate_cache.json。
func (s *StudioService) syncExchangeRate(ctx context.Context, force bool) (float64, error) {
	if s == nil || s.paths == nil {
		return 0, nil
	}
	if ctx == nil {
		ctx = s.operationContext()
	}

	s.exchangeSyncMu.Lock()
	defer s.exchangeSyncMu.Unlock()

	cachePath := s.paths.ExchangeRateCacheFile()
	if !force {
		if fi, err := os.Stat(cachePath); err == nil && fi.Size() > 0 && time.Since(fi.ModTime()) < exchangeRateSyncTTL {
			return 0, nil
		}
		if !s.exchangeSyncLastFail.IsZero() && time.Since(s.exchangeSyncLastFail) < exchangeSyncRetryCooldown {
			return 0, nil
		}
	}

	client := s.pricingHTTPClient(exchangeFetchTimeout)
	var lastErr error
	for _, rawURL := range s.exchangeRateSourceURLs() {
		reqCtx, cancel := context.WithTimeout(ctx, exchangeFetchTimeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxExchangeRateBytes+1))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || len(body) > maxExchangeRateBytes {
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
		s.exchangeSyncLastFail = time.Time{}
		log.Printf("[Pricing] 已同步最新 USD/CNY 汇率: %.4f", rate)
		return rate, nil
	}

	s.exchangeSyncLastFail = time.Now()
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

// maybeSyncPricingOnManualRefresh 在用户手动刷新用量时按本地新鲜度触发费率补齐：
// - 主目录文件缺失或已超 6 小时 TTL 时短超时同步等待，确保首次/过期场景刷新即刻生效；
// - 文件未过期但已超 30 分钟时异步后台拉取，既不拖慢刷新响应又能及时追上当日新模型。
func (s *StudioService) maybeSyncPricingOnManualRefresh() {
	if s == nil || s.paths == nil || s.hasCustomPricingPath() {
		return
	}
	if flag.Lookup("test.v") != nil && strings.TrimSpace(s.pricingCatalogURL) == "" {
		return
	}
	targetPath := s.paths.PricingCatalogFile()
	fi, statErr := os.Stat(targetPath)
	missingOrStale := statErr != nil || fi.Size() == 0 || time.Since(fi.ModTime()) >= pricingCatalogSyncTTL
	if missingOrStale {
		ctx, cancel := context.WithTimeout(s.operationContext(), pricingManualTimeout)
		defer cancel()
		if _, err := s.syncPricingCatalog(ctx, false); err != nil {
			log.Printf("[Pricing] 手动刷新同步费率目录失败（继续使用本地目录）: %v", err)
		}
		return
	}
	if time.Since(fi.ModTime()) < pricingManualAsyncRefreshAfter {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	if ctx == nil {
		ctx = context.Background()
	}
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()
	go func() {
		defer s.backgroundWG.Done()
		if _, err := s.syncPricingCatalog(ctx, true); err != nil {
			log.Printf("[Pricing] 后台拉新费率目录失败: %v", err)
		}
	}()
}

// startPricingAndExchangeSync 启动费率目录（6h TTL）与汇率（24h TTL）后台自动同步循环。
func (s *StudioService) startPricingAndExchangeSync(ctx context.Context) {
	if s == nil || s.paths == nil {
		return
	}
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()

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
			if _, err := s.syncPricingCatalog(ctx, false); err != nil && ctx.Err() == nil {
				log.Printf("[Pricing] 后台同步费率目录失败（继续使用本地回退）: %v", err)
			}
			if ctx.Err() != nil {
				return
			}
			if _, err := s.syncExchangeRate(ctx, false); err != nil && ctx.Err() == nil {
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
	}()
}
