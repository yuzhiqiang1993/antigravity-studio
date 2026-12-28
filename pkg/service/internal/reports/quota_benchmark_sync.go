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

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	benchmarkFailCooldown        = 15 * time.Minute
	benchmarkManualCooldown      = 5 * time.Minute
	benchmarkRetryAfterMin       = 60 * time.Second
	benchmarkRetryAfterMax       = 24 * time.Hour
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

// RefreshCommunityForView 使用独立的缓存时长，不占用手动刷新次数。
func (s *QuotaValueService) RefreshCommunityForView(ctx context.Context) {
	ctx = ensureContext(ctx)
	if s == nil || !s.Automatic || ctx.Err() != nil {
		return
	}
	if s.Tasks != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(s.Tasks.OperationContext(), cancel)
		defer stop()
	}
	_ = s.fetchCommunitySummary(ctx, model.QuotaCommunityRefreshInterval)
}

// FetchCommunitySummary 拉取社区汇总，手动刷新跳过缓存有效期，仍遵守服务端限流。
func (s *QuotaValueService) FetchCommunitySummary(ctx context.Context, manual bool) error {
	ttl := benchmarkSyncInterval
	if manual {
		ttl = 0
	}
	return s.fetchCommunitySummary(ctx, ttl)
}

func (s *QuotaValueService) fetchCommunitySummary(ctx context.Context, ttl time.Duration) error {
	base := s.resolvedAPIBaseURL()
	if base == "" {
		return nil
	}
	ctx = ensureContext(ctx)
	s.summaryRequestMu.Lock()
	defer s.summaryRequestMu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	now := s.now()
	s.syncMu.Lock()
	if !s.summaryCooldownUntil.IsZero() && now.Before(s.summaryCooldownUntil) {
		s.syncMu.Unlock()
		return nil
	}
	cached := s.cachedBenchmark
	if ttl > 0 {
		if cached != nil && cached.Summary != nil && cached.FetchedAtMs > 0 && now.Sub(time.UnixMilli(cached.FetchedAtMs)) < ttl {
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
	if ttl == 0 {
		timeout = benchmarkManualHTTPTimeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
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
		s.recordSummaryFailure(ctx, now, 0)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotModified {
		s.updateCachedSummary(etag, now.UnixMilli(), nil)
		return nil
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		cooldown := parseRetryAfterDuration(resp.Header.Get("Retry-After"), now, benchmarkFailCooldown)
		s.recordSummaryFailure(ctx, now, cooldown)
		return fmt.Errorf("quota benchmark summary HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.recordSummaryFailure(ctx, now, 0)
		return fmt.Errorf("quota benchmark summary HTTP %d", resp.StatusCode)
	}
	body, err := readBoundedBody(resp.Body, benchmarkMaxSummaryBodyBytes)
	if err != nil {
		s.recordSummaryFailure(ctx, now, 0)
		return err
	}
	var payload store.QuotaBenchmarkSummaryPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.SchemaVersion != 1 {
		s.recordSummaryFailure(ctx, now, 0)
		return errors.New("invalid quota benchmark summary payload")
	}
	nextETag := strings.TrimSpace(resp.Header.Get("ETag"))
	s.updateCachedSummary(nextETag, now.UnixMilli(), &payload)
	return nil
}

func (s *QuotaValueService) recordSummaryFailure(ctx context.Context, now time.Time, cooldown time.Duration) {
	if ctx.Err() != nil && cooldown == 0 {
		return // 主动离开页面不触发离线回退。
	}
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

// FlushPendingCommunitySamples 每次只发送一批，重试复用原样本哈希，由服务端去重。
func (s *QuotaValueService) FlushPendingCommunitySamples(ctx context.Context) error {
	if s == nil || s.Ledger.PendingCommunityCount() == 0 {
		return nil
	}
	if !s.isCommunityShareEnabled() {
		return s.Ledger.ClearPendingCommunitySamples()
	}
	base := s.resolvedAPIBaseURL()
	if base == "" || s.now().Before(s.uploadAllowedAt()) {
		return nil
	}
	installID := store.LoadOrCreateInstallID(s.Paths)
	if installID == "" {
		return nil
	}
	batch, body, err := marshalUploadBatch(installID, s.AppVersion, s.Ledger.Snapshot().PendingCommunitySamples)
	if err != nil || len(batch) == 0 || !s.isCommunityShareEnabled() {
		return err
	}
	retryAfter, err := s.postCommunitySamples(ctx, base, body, len(batch))
	s.recordUploadResult(err, retryAfter)
	if err != nil {
		return err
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

func (s *QuotaValueService) postCommunitySamples(ctx context.Context, base string, body []byte, count int) (time.Duration, error) {
	reqCtx, cancel := context.WithTimeout(ensureContext(ctx), benchmarkBGHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/api/v1/quota-benchmarks/samples", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Antigravity-Studio/"+s.AppVersion)

	client := &http.Client{Transport: s.HTTPTransport}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, readErr := readBoundedBody(resp.Body, 4096)
	if resp.StatusCode == http.StatusTooManyRequests {
		delay := parseRetryAfterDuration(resp.Header.Get("Retry-After"), s.now(), benchmarkFailCooldown)
		return delay, fmt.Errorf("quota benchmark upload retryable HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return 0, fmt.Errorf("quota benchmark upload retryable HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("[QuotaBenchmark] 匿名样本批次被拒绝 HTTP %d，拒收 %d", resp.StatusCode, count)
		return 0, nil
	}
	// 服务端只返回批次计数。回执完整才移除该批，明确拒收的样本不重复投递。
	var result struct {
		OK         bool   `json:"ok"`
		Accepted   *uint8 `json:"accepted"`
		Duplicates *uint8 `json:"duplicates"`
		Rejected   *uint8 `json:"rejected"`
	}
	if readErr != nil || json.Unmarshal(raw, &result) != nil || !result.OK ||
		result.Accepted == nil || result.Duplicates == nil || result.Rejected == nil ||
		int(*result.Accepted)+int(*result.Duplicates)+int(*result.Rejected) != count {
		log.Printf("[QuotaBenchmark] 上报回执无效，保留 %d 条匿名样本重试", count)
		return 0, errors.New("invalid quota benchmark upload receipt")
	}
	log.Printf("[QuotaBenchmark] 匿名样本接收 %d，重复 %d，拒收 %d", *result.Accepted, *result.Duplicates, *result.Rejected)
	return 0, nil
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
