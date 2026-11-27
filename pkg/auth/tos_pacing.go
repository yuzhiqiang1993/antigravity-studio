package auth

import (
	"context"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func sleepRandomDelay(ctx context.Context, minMs, maxMs int) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if maxMs < minMs {
		maxMs = minMs
	}
	delay := time.Duration(minMs+rand.IntN(maxMs-minMs+1)) * time.Millisecond
	if delay <= 0 {
		return true
	}
	if ctx == nil {
		time.Sleep(delay)
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

var (
	wakeTargetDelayFn         = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 1500, 4000) }
	wakeAccountJitterFn       = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 600, 1600) }
	wakeCandidateRetryDelayFn = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 400, 900) }
	claudeRoundDelayFn        = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 1500, 3000) }
	claudeAccountJitterFn     = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 600, 1600) }
	batchImportJitterFn       = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 500, 1500) }
	claudeRateLimitBackoffFn  = defaultClaudeRateLimitBackoff
)

var defaultWakePrompts = []string{
	"hi，你是什么模型",
	"你好，请问当前是什么模型",
	"hello, which model is this?",
	"hi, what model are you?",
	"你好，简单说一下你是哪个模型",
	"hey, which model am I talking to?",
}

func defaultWakePrompt() string {
	return defaultWakePrompts[rand.IntN(len(defaultWakePrompts))]
}

func defaultClaudeRateLimitBackoff(retry int, retryAfterHeader string) time.Duration {
	base := time.Duration(max(retry, 1)*3) * time.Second
	return parseRetryAfterDuration(retryAfterHeader, base)
}

func parseRetryAfterDuration(headerVal string, fallback time.Duration) time.Duration {
	const (
		minRetryAfter = time.Second
		maxRetryAfter = 30 * time.Second
	)
	raw := strings.TrimSpace(headerVal)
	if raw != "" {
		if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			return min(max(time.Duration(secs)*time.Second, minRetryAfter), maxRetryAfter)
		}
		if at, err := http.ParseTime(raw); err == nil {
			if d := time.Until(at); d > 0 {
				return min(max(d, minRetryAfter), maxRetryAfter)
			}
		}
	}
	jitter := time.Duration(rand.IntN(1501)) * time.Millisecond
	return min(max(fallback+jitter, minRetryAfter), maxRetryAfter)
}

func waitAuthPacing(ctx context.Context, fn func(context.Context) bool) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if fn == nil {
		return true
	}
	return fn(ctx)
}

const (
	batchRiskTripThreshold      = 3
	batchRateLimitTripThreshold = 4
)

type routeRiskState struct {
	consecutiveRisk      int
	consecutiveRateLimit int
	trippedReason        string
}

// batchRiskBreaker 在批量唤醒/筛查中按出口路由统计连续风控或 429 命中，达阈值即熔断该出口剩余任务。
type batchRiskBreaker struct {
	mu     sync.Mutex
	routes map[string]*routeRiskState
}

func newBatchRiskBreaker() *batchRiskBreaker {
	return &batchRiskBreaker{routes: make(map[string]*routeRiskState)}
}

func accountRouteKey(account model.AccountInfo) string {
	if account.ProxyConfig != nil && network.IsValidProxyConfig(*account.ProxyConfig) {
		return network.CacheKey(*account.ProxyConfig)
	}
	return "global"
}

func (b *batchRiskBreaker) TrippedReason(routeKey string) string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if st := b.routes[routeKey]; st != nil {
		return st.trippedReason
	}
	return ""
}

func (b *batchRiskBreaker) RecordSuccess(routeKey string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if st := b.routes[routeKey]; st != nil && st.trippedReason == "" {
		st.consecutiveRisk = 0
		st.consecutiveRateLimit = 0
	}
	b.mu.Unlock()
}

func (b *batchRiskBreaker) RecordRisk(routeKey string) string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.routeLocked(routeKey)
	if st.trippedReason != "" {
		return st.trippedReason
	}
	st.consecutiveRisk++
	st.consecutiveRateLimit = 0
	if st.consecutiveRisk >= batchRiskTripThreshold {
		st.trippedReason = "同出口连续触发风控拒绝，已自动暂停该出口剩余任务"
	}
	return st.trippedReason
}

func (b *batchRiskBreaker) RecordRateLimit(routeKey string) string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.routeLocked(routeKey)
	if st.trippedReason != "" {
		return st.trippedReason
	}
	st.consecutiveRateLimit++
	if st.consecutiveRateLimit >= batchRateLimitTripThreshold {
		st.trippedReason = "同出口连续触发 429 限流，已自动暂停该出口剩余任务"
	}
	return st.trippedReason
}

func (b *batchRiskBreaker) routeLocked(routeKey string) *routeRiskState {
	st := b.routes[routeKey]
	if st == nil {
		st = &routeRiskState{}
		b.routes[routeKey] = st
	}
	return st
}

func isWakeRiskFailure(state model.AccountWakeItemState) bool {
	if state.ErrorMessage == nil {
		return false
	}
	msg := strings.TrimSpace(*state.ErrorMessage)
	if msg == "" {
		return false
	}
	if model.IsAccountSuspendedMessage(msg) {
		return true
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "http 403") && (strings.Contains(lower, "validation") || strings.Contains(lower, "verify") || strings.Contains(lower, "challenge"))
}

func isWakeRateLimitedFailure(state model.AccountWakeItemState) bool {
	if state.Status != model.AccountWakeStatusFailed || state.ErrorMessage == nil {
		return false
	}
	return strings.Contains(*state.ErrorMessage, "429")
}
