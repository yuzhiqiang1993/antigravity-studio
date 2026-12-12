package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
)

const (
	maxOfficialOptimizeInFlight     = 2
	defaultOfficialOptimizeCooldown = 1500 * time.Millisecond
)

func optimizeScopeKey(hostType model.HostType, convID string) string {
	return string(hostType) + "|" + strings.TrimSpace(convID)
}

func pruneOptimizeCooldownMap(m map[string]time.Time, now time.Time, cooldown time.Duration) {
	if len(m) <= 64 {
		return
	}
	for k, ts := range m {
		if now.Sub(ts) >= cooldown {
			delete(m, k)
		}
	}
}

type officialOptimizeGuard struct {
	mu       sync.Mutex
	inFlight int
	lastAt   map[string]time.Time
	cooldown time.Duration
}

// acquireOfficialOptimizeSlot 为官方直连提示词优化施加并发上限与 HUD 来源短冷却防抖。
func (h *officialOptimizeGuard) acquireOfficialOptimizeSlot(ctx context.Context, convID, lang string) (func(), error) {
	if h == nil {
		return func() {}, nil
	}
	rawHost, hasHost := ctx.Value(promptOptimizeHostKey{}).(model.HostType)
	hostType := rawHost
	if hasHost {
		if norm, ok := host.NormalizeCDPHostType(rawHost); ok {
			hostType = norm
		}
	}

	h.mu.Lock()
	if h.inFlight >= maxOfficialOptimizeInFlight {
		h.mu.Unlock()
		return nil, errors.New(model.LocalizedText(lang,
			"当前提示词优化请求较多，请稍候重试",
			"Too many prompt optimization requests in progress; try again shortly"))
	}
	cooldown := h.cooldown
	if cooldown == 0 {
		cooldown = defaultOfficialOptimizeCooldown
	}
	scopeKey := optimizeScopeKey(hostType, convID)
	if hasHost && cooldown > 0 {
		if lastAt, ok := h.lastAt[scopeKey]; ok && time.Since(lastAt) < cooldown {
			h.mu.Unlock()
			return nil, errors.New(model.LocalizedText(lang,
				"操作过于频繁，请稍候再试",
				"Please wait a moment before polishing again"))
		}
	}
	h.inFlight++
	h.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			if h.inFlight > 0 {
				h.inFlight--
			}
			if hasHost && cooldown > 0 {
				if h.lastAt == nil {
					h.lastAt = make(map[string]time.Time, 8)
				}
				now := time.Now()
				h.lastAt[scopeKey] = now
				pruneOptimizeCooldownMap(h.lastAt, now, cooldown)
			}
			h.mu.Unlock()
		})
	}, nil
}

// resolveAuxiliaryHostContext 从调用上下文提取归因宿主类型、绑定邮箱及是否明确观测到宿主状态。
func resolveAuxiliaryHostContext(s *StudioService, ctx context.Context) (model.HostType, string, bool) {
	if ctx == nil || s == nil {
		return "", "", false
	}
	rawHost, ok := ctx.Value(promptOptimizeHostKey{}).(model.HostType)
	if !ok || strings.TrimSpace(string(rawHost)) == "" {
		return "", "", false
	}
	normalized, valid := host.NormalizeCDPHostType(rawHost)
	if !valid {
		return "", "", false
	}
	key := hostEmailMapKey(string(normalized))
	emails := s.GetHostActiveEmails()
	if email := strings.ToLower(strings.TrimSpace(emails[key])); email != "" {
		return normalized, email, true
	}
	for _, observed := range s.hostSup.ObservedSnapshot() {
		if observed.IsRunning && runningHostUsesEmailKey(observed.Type, key) {
			return normalized, loweredHostEmail(observed.ActiveEmail), true
		}
	}
	return normalized, "", false
}

func releaseAuxiliaryReservation(s *StudioService, reservation *model.RelayReservation) {
	if s == nil || s.accountPool == nil || reservation == nil {
		return
	}
	s.accountPool.GetCircuitBreaker().ReleaseLease(reservation.AccountID, reservation.SchedulingGroup, reservation.Generation)
}

func reportAuxiliaryUpstreamFeedback(s *StudioService, attempt auxiliary.AuxiliaryTextAttempt, reservations ...*model.RelayReservation) {
	var reservation *model.RelayReservation
	if len(reservations) > 0 {
		reservation = reservations[0]
	}
	if s == nil || attempt.LocalProxy || attempt.Account == nil {
		releaseAuxiliaryReservation(s, reservation)
		return
	}
	accountID := strings.TrimSpace(attempt.Account.ID)
	if accountID == "" {
		releaseAuxiliaryReservation(s, reservation)
		return
	}
	rawBody := string(attempt.ResponseBody)
	if quota.IsFatalAccountProbeError(rawBody, attempt.StatusCode) {
		persistAuxiliaryAccountSuspended(s, accountID, rawBody)
	}
	if s.accountPool == nil {
		return
	}
	var ra *pool.RelayAttempt
	if reservation != nil {
		ra = s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID, reservation)
	} else {
		ra = s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID)
	}
	if attempt.StatusCode == model.StatusClientClosedRequest || errors.Is(attempt.Err, context.Canceled) {
		ra.Complete(&model.RelayResult{
			StatusCode:  model.StatusClientClosedRequest,
			FailureKind: model.RelayFailureClientCancelled,
			ModelID:     attempt.ModelID,
			DurationMs:  attempt.DurationMs,
		})
		return
	}
	if attempt.StatusCode >= 200 && attempt.StatusCode < 300 && attempt.Err == nil {
		ra.Complete(&model.RelayResult{
			IsSuccess:  true,
			StatusCode: attempt.StatusCode,
			ModelID:    attempt.ModelID,
			DurationMs: attempt.DurationMs,
		})
		return
	}
	if attempt.StatusCode == http.StatusTooManyRequests {
		lower := strings.ToLower(string(attempt.ResponseBody))
		kind := model.RelayFailureRateLimited
		if strings.Contains(lower, "quota") || strings.Contains(lower, "exhausted") {
			kind = model.RelayFailureQuotaExhausted
		}
		if attempt.RetryAfterMs > 0 {
			ra.SetRetryAfter(time.Duration(attempt.RetryAfterMs) * time.Millisecond)
		}
		ra.Complete(&model.RelayResult{
			StatusCode:  http.StatusTooManyRequests,
			FailureKind: kind,
			ModelID:     attempt.ModelID,
			DurationMs:  attempt.DurationMs,
		})
		return
	}
	if attempt.StatusCode == http.StatusForbidden || attempt.StatusCode == http.StatusUnauthorized ||
		quota.IsFatalAccountProbeError(rawBody, attempt.StatusCode) {
		kind := model.RelayFailureAuthError
		if isAuxiliaryAccountUnavailableBody(rawBody) {
			kind = model.RelayFailureAccountUnavailable
		}
		ra.Complete(&model.RelayResult{
			StatusCode:  attempt.StatusCode,
			FailureKind: kind,
			ModelID:     attempt.ModelID,
			DurationMs:  attempt.DurationMs,
		})
		return
	}
	if attempt.StatusCode >= 500 && attempt.StatusCode < 600 {
		ra.Complete(&model.RelayResult{
			StatusCode: attempt.StatusCode,
			ModelID:    attempt.ModelID,
			DurationMs: attempt.DurationMs,
		})
		return
	}
	if attempt.StatusCode == 0 && attempt.Err != nil {
		ra.Complete(&model.RelayResult{
			StatusCode:  http.StatusBadGateway,
			FailureKind: model.RelayFailureUpstreamTransport,
			ModelID:     attempt.ModelID,
			DurationMs:  attempt.DurationMs,
		})
		return
	}
	ra.Cancel()
}

func isAuxiliaryAccountUnavailableBody(raw string) bool {
	return model.IsAccountSuspendedMessage(raw)
}

func persistAuxiliaryAccountSuspended(s *StudioService, accountID, rawBody string) {
	if s == nil || s.accountStore == nil || strings.TrimSpace(accountID) == "" {
		return
	}
	errMsg := strings.TrimSpace(rawBody)
	if errMsg == "" {
		errMsg = "Antigravity 服务已被封禁或暂停使用 (TOS_VIOLATION / SERVICE_DISABLED)"
	}
	if err := s.accountStore.MarkAccountStatus(accountID, model.AccountStatusError, &errMsg); err != nil {
		return
	}
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		if snap, ok := s.accountStore.GetQuotaSnapshot(accountID); ok {
			s.eventBus.EmitQuotaUpdated(model.QuotaUpdateEvent{
				AccountID: accountID,
				Email:     snap.Email,
				Quota:     snap,
			})
		}
		s.eventBus.EmitAccountPoolServingChanged()
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
}
