package reports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	benchmarkInitialSummaryDelay = 15 * time.Second
	benchmarkInitialUploadDelay  = 30 * time.Second
	benchmarkSyncInterval        = 6 * time.Hour
	benchmarkSummaryTTL          = 6 * time.Hour
	benchmarkFailCooldown        = 15 * time.Minute
	benchmarkManualCooldown      = 5 * time.Minute
	benchmarkRetryAfterMin       = 60 * time.Second
	benchmarkRetryAfterMax       = 24 * time.Hour
	benchmarkUploadBurstMinCount = 3
	benchmarkUploadBurstCooldown = 15 * time.Minute
	benchmarkMaxUploadBatch      = 20
	benchmarkMaxUploadBodyBytes  = 12 * 1024
	benchmarkMaxSummaryBodyBytes = 256 * 1024
	benchmarkBGHTTPTimeout       = 4 * time.Second
	benchmarkManualHTTPTimeout   = 3 * time.Second
)

type communitySampleUploadRequest struct {
	SchemaVersion int                        `json:"schema_version"`
	InstallID     string                     `json:"install_id"`
	AppVersion    string                     `json:"app_version"`
	Samples       []communitySampleWireEntry `json:"samples"`
}

type communitySampleWireEntry struct {
	SampleHash           string  `json:"sample_hash"`
	PlanTier             string  `json:"plan_tier"`
	TierSource           string  `json:"tier_source"`
	Family               string  `json:"family"`
	WindowType           string  `json:"window_type"`
	WindowDay            string  `json:"window_day"`
	CleanDeltaFraction   float64 `json:"clean_delta_fraction"`
	CleanRatio           float64 `json:"clean_ratio"`
	RequestCount         int     `json:"request_count"`
	FullCostUSD          float64 `json:"full_cost_usd"`
	FullTotalTokens      float64 `json:"full_total_tokens"`
	FullInputTokens      float64 `json:"full_input_tokens"`
	FullOutputTokens     float64 `json:"full_output_tokens"`
	FullCacheReadTokens  float64 `json:"full_cache_read_tokens"`
	FullCacheWriteTokens float64 `json:"full_cache_write_tokens"`
	FullReasoningTokens  float64 `json:"full_reasoning_tokens"`
	CacheHitRatio        float64 `json:"cache_hit_ratio"`
	PricingCoverageRatio float64 `json:"pricing_coverage_ratio"`
	DominantModel        string  `json:"dominant_model"`
	DominantModelShare   float64 `json:"dominant_model_share"`
}

// StartBenchmarkSync 启动社区基准拉取（15s 延迟 + 6h 周期）与匿名样本批量上报（30s 延迟 + 6h/积攒触发）。
func (s *QuotaValueService) StartBenchmarkSync(ctx context.Context) {
	if s == nil || s.Tasks == nil || !s.Automatic {
		return
	}
	s.Tasks.GoTracked(func() {
		if !sleepWithContext(ctx, benchmarkInitialSummaryDelay) {
			return
		}
		_ = s.FetchCommunitySummary(ctx, false)

		if !sleepWithContext(ctx, benchmarkInitialUploadDelay-benchmarkInitialSummaryDelay) {
			return
		}
		_ = s.FlushPendingCommunitySamples(ctx)

		ticker := time.NewTicker(benchmarkSyncInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.FetchCommunitySummary(ctx, false)
				_ = s.FlushPendingCommunitySamples(ctx)
			case <-s.uploadWakeCh:
				_ = s.FlushPendingCommunitySamples(ctx)
			}
		}
	})
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *QuotaValueService) maybeWakeUploadWorker() {
	if s == nil || s.Ledger == nil || !s.isCommunityShareEnabled() || s.resolvedAPIBaseURL() == "" {
		return
	}
	if s.Ledger.PendingCommunityCount() < benchmarkUploadBurstMinCount {
		return
	}
	now := s.now()
	s.syncMu.Lock()
	inCooldown := (!s.uploadCooldownUntil.IsZero() && now.Before(s.uploadCooldownUntil)) ||
		(!s.lastUploadAttemptAt.IsZero() && now.Sub(s.lastUploadAttemptAt) < benchmarkUploadBurstCooldown)
	s.syncMu.Unlock()
	if inCooldown {
		return
	}
	select {
	case s.uploadWakeCh <- struct{}{}:
	default:
	}
}

// OnShareConfigChanged 响应用户切换匿名共建开关；关闭时立即清空待发队列并落盘，重新开启时解除冷却并尝试唤醒上报。
func (s *QuotaValueService) OnShareConfigChanged(enabled bool) {
	if s == nil {
		return
	}
	if !enabled {
		if s.Ledger != nil {
			_ = s.Ledger.ClearPendingCommunitySamples()
		}
		return
	}
	s.syncMu.Lock()
	s.uploadCooldownUntil = time.Time{}
	s.syncMu.Unlock()
	s.maybeWakeUploadWorker()
}

// RefreshSummaryOnDemand 供用户手动刷新时触发（5min 冷却 + 3s 短超时），失败静默保留旧缓存。
func (s *QuotaValueService) RefreshSummaryOnDemand(ctx context.Context) {
	if s == nil || s.resolvedAPIBaseURL() == "" {
		return
	}
	now := s.now()
	s.syncMu.Lock()
	if !s.summaryCooldownUntil.IsZero() && now.Before(s.summaryCooldownUntil) {
		s.syncMu.Unlock()
		return
	}
	if !s.lastManualSummaryAt.IsZero() && now.Sub(s.lastManualSummaryAt) < benchmarkManualCooldown {
		s.syncMu.Unlock()
		return
	}
	s.lastManualSummaryAt = now
	s.syncMu.Unlock()
	_ = s.FetchCommunitySummary(ctx, true)
}

// FetchCommunitySummary 从 Studio 后端拉取社区匿名基准汇总（支持 ETag / 304、429 冷却与离线缓存回退）。
func (s *QuotaValueService) FetchCommunitySummary(ctx context.Context, manual bool) error {
	if s == nil {
		return nil
	}
	base := s.resolvedAPIBaseURL()
	if base == "" {
		return nil
	}
	now := s.now()
	s.syncMu.Lock()
	if !s.summaryCooldownUntil.IsZero() && now.Before(s.summaryCooldownUntil) {
		s.syncMu.Unlock()
		return nil
	}
	cached := s.cachedBenchmark
	if !manual {
		if cached != nil && cached.FetchedAtMs > 0 && now.Sub(time.UnixMilli(cached.FetchedAtMs)) < benchmarkSummaryTTL {
			s.syncMu.Unlock()
			return nil
		}
		if !s.lastSummaryFail.IsZero() && now.Sub(s.lastSummaryFail) < benchmarkFailCooldown {
			s.syncMu.Unlock()
			return nil
		}
	}
	etag := ""
	if cached != nil {
		etag = strings.TrimSpace(cached.ETag)
	}
	s.syncMu.Unlock()

	timeout := benchmarkBGHTTPTimeout
	if manual {
		timeout = benchmarkManualHTTPTimeout
	}
	reqCtx, cancel := context.WithTimeout(ensureContext(ctx), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/api/v1/quota-benchmarks/summary", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Antigravity-Studio/"+s.AppVersion)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	client := &http.Client{Transport: s.HTTPTransport}
	resp, err := client.Do(req)
	if err != nil {
		s.recordSummaryFailure(now, 0)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotModified {
		s.updateCachedSummary(etag, now.UnixMilli(), nil)
		return nil
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		cooldown := parseRetryAfterDuration(resp.Header.Get("Retry-After"), now, benchmarkFailCooldown)
		s.recordSummaryFailure(now, cooldown)
		return fmt.Errorf("quota benchmark summary HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.recordSummaryFailure(now, 0)
		return fmt.Errorf("quota benchmark summary HTTP %d", resp.StatusCode)
	}
	body, err := readBoundedBody(resp.Body, benchmarkMaxSummaryBodyBytes)
	if err != nil {
		s.recordSummaryFailure(now, 0)
		return err
	}
	var payload store.QuotaBenchmarkSummaryPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.SchemaVersion != 1 {
		s.recordSummaryFailure(now, 0)
		return errors.New("invalid quota benchmark summary payload")
	}
	nextETag := strings.TrimSpace(resp.Header.Get("ETag"))
	s.updateCachedSummary(nextETag, now.UnixMilli(), &payload)
	return nil
}

func (s *QuotaValueService) recordSummaryFailure(now time.Time, cooldown time.Duration) {
	s.syncMu.Lock()
	s.lastSummaryFail = now
	s.offlineFallback = true
	if cooldown > 0 {
		s.summaryCooldownUntil = now.Add(cooldown)
	}
	s.syncMu.Unlock()
}

func (s *QuotaValueService) updateCachedSummary(etag string, fetchedAtMS int64, payload *store.QuotaBenchmarkSummaryPayload) {
	s.syncMu.Lock()
	next := &store.QuotaCommunityBenchmarkCache{
		ETag:        etag,
		FetchedAtMs: fetchedAtMS,
	}
	if payload != nil {
		next.Summary = payload
	} else if s.cachedBenchmark != nil {
		next.Summary = s.cachedBenchmark.Summary
		if next.ETag == "" {
			next.ETag = s.cachedBenchmark.ETag
		}
	}
	s.cachedBenchmark = next
	s.lastSummaryFail = time.Time{}
	s.summaryCooldownUntil = time.Time{}
	s.offlineFallback = false
	s.syncMu.Unlock()

	if s.Paths != nil && next.Summary != nil {
		_ = store.SaveQuotaCommunityBenchmarkCache(s.Paths.QuotaCommunityBenchmarkPath(), next)
	}
}

// FlushPendingCommunitySamples 批量异步上报本地待发脱敏样本；开关关闭时清空队列，429 按 Retry-After 冷却。
func (s *QuotaValueService) FlushPendingCommunitySamples(ctx context.Context) error {
	if s == nil || s.Ledger == nil {
		return nil
	}
	if !s.isCommunityShareEnabled() {
		_ = s.Ledger.ClearPendingCommunitySamples()
		return nil
	}
	base := s.resolvedAPIBaseURL()
	if base == "" {
		return nil
	}
	now := s.now()
	s.syncMu.Lock()
	if !s.uploadCooldownUntil.IsZero() && now.Before(s.uploadCooldownUntil) {
		s.syncMu.Unlock()
		return nil
	}
	s.syncMu.Unlock()

	ledger := s.Ledger.Snapshot()
	if len(ledger.PendingCommunitySamples) == 0 {
		return nil
	}
	installID := store.LoadOrCreateInstallID(s.Paths)
	if installID == "" {
		return nil
	}
	s.syncMu.Lock()
	s.lastUploadAttemptAt = now
	s.syncMu.Unlock()

	batch, body, err := marshalUploadBatch(installID, s.AppVersion, ledger.PendingCommunitySamples)
	if err != nil || len(batch) == 0 {
		return err
	}

	reqCtx, cancel := context.WithTimeout(ensureContext(ctx), benchmarkBGHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/api/v1/quota-benchmarks/samples", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Antigravity-Studio/"+s.AppVersion)

	client := &http.Client{Transport: s.HTTPTransport}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = readBoundedBody(resp.Body, 4096)

	if resp.StatusCode == http.StatusTooManyRequests {
		cooldown := parseRetryAfterDuration(resp.Header.Get("Retry-After"), now, benchmarkFailCooldown)
		s.syncMu.Lock()
		s.uploadCooldownUntil = now.Add(cooldown)
		s.syncMu.Unlock()
		return fmt.Errorf("quota benchmark upload retryable HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return fmt.Errorf("quota benchmark upload retryable HTTP %d", resp.StatusCode)
	}
	s.syncMu.Lock()
	s.uploadCooldownUntil = time.Time{}
	s.syncMu.Unlock()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("[QuotaBenchmark] 匿名样本批次被拒绝 HTTP %d", resp.StatusCode)
	}
	sentHashes := make(map[string]bool, len(batch))
	for _, item := range batch {
		sentHashes[item.SampleHash] = true
	}
	return s.Ledger.Update(func(file *store.QuotaCapacityLedgerFile) bool {
		if len(file.PendingCommunitySamples) == 0 {
			return false
		}
		kept := make([]store.QuotaCommunityUploadSample, 0, len(file.PendingCommunitySamples))
		for _, item := range file.PendingCommunitySamples {
			if !sentHashes[item.SampleHash] {
				kept = append(kept, item)
			}
		}
		file.PendingCommunitySamples = kept
		return true
	})
}

func parseRetryAfterDuration(raw string, now time.Time, fallback time.Duration) time.Duration {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return clampRetryAfter(fallback)
	}
	if secs, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return clampRetryAfter(time.Duration(secs) * time.Second)
	}
	if t, err := http.ParseTime(trimmed); err == nil {
		return clampRetryAfter(t.Sub(now))
	}
	return clampRetryAfter(fallback)
}

func clampRetryAfter(d time.Duration) time.Duration {
	if d < benchmarkRetryAfterMin {
		return benchmarkRetryAfterMin
	}
	if d > benchmarkRetryAfterMax {
		return benchmarkRetryAfterMax
	}
	return d
}

func marshalUploadBatch(installID, appVersion string, pending []store.QuotaCommunityUploadSample) ([]communitySampleWireEntry, []byte, error) {
	limit := min(len(pending), benchmarkMaxUploadBatch)
	wire := make([]communitySampleWireEntry, 0, limit)
	for i := 0; i < limit; i++ {
		wire = append(wire, toWireUploadSample(pending[i]))
	}
	for len(wire) > 0 {
		raw, err := json.Marshal(communitySampleUploadRequest{
			SchemaVersion: 1,
			InstallID:     installID,
			AppVersion:    appVersion,
			Samples:       wire,
		})
		if err != nil {
			return nil, nil, err
		}
		if len(raw) <= benchmarkMaxUploadBodyBytes || len(wire) == 1 {
			return wire, raw, nil
		}
		wire = wire[:len(wire)-1]
	}
	return nil, nil, nil
}

func toWireUploadSample(sp store.QuotaCommunityUploadSample) communitySampleWireEntry {
	return communitySampleWireEntry{
		SampleHash:           sp.SampleHash,
		PlanTier:             sp.PlanTier,
		TierSource:           sp.TierSource,
		Family:               sp.Family,
		WindowType:           sp.WindowType,
		WindowDay:            sp.WindowDay,
		CleanDeltaFraction:   sp.CleanDeltaFraction,
		CleanRatio:           sp.CleanRatio,
		RequestCount:         sp.RequestCount,
		FullCostUSD:          sp.FullCostUSD,
		FullTotalTokens:      sp.FullTotalTokens,
		FullInputTokens:      sp.FullInputTokens,
		FullOutputTokens:     sp.FullOutputTokens,
		FullCacheReadTokens:  sp.FullCacheReadTokens,
		FullCacheWriteTokens: sp.FullCacheWriteTokens,
		FullReasoningTokens:  sp.FullReasoningTokens,
		CacheHitRatio:        sp.CacheHitRatio,
		PricingCoverageRatio: sp.PricingCoverageRatio,
		DominantModel:        sp.DominantModel,
		DominantModelShare:   sp.DominantModelShare,
	}
}

func (s *QuotaValueService) resolvedAPIBaseURL() string {
	if s == nil || s.APIBaseURL == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(s.APIBaseURL()), "/")
}

func ensureContext(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func readBoundedBody(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response body exceeds %d bytes", limit)
	}
	return data, nil
}
