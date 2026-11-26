package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	maxOfficialOptimizeInFlight    = 2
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

// acquireOfficialOptimizeSlot 为官方直连提示词优化施加并发上限与 HUD 来源短冷却防抖。
func (h *composerHUDCoordinator) acquireOfficialOptimizeSlot(ctx context.Context, convID, lang string) (func(), error) {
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

	h.optimizeMu.Lock()
	if h.optimizeInFlight >= maxOfficialOptimizeInFlight {
		h.optimizeMu.Unlock()
		return nil, errors.New(hudLocalizedText(lang,
			"当前提示词优化请求较多，请稍候重试",
			"Too many prompt optimization requests in progress; try again shortly"))
	}
	cooldown := h.optimizeCooldown
	if cooldown == 0 {
		cooldown = defaultOfficialOptimizeCooldown
	}
	scopeKey := optimizeScopeKey(hostType, convID)
	if hasHost && cooldown > 0 {
		if lastAt, ok := h.optimizeLastAt[scopeKey]; ok && time.Since(lastAt) < cooldown {
			h.optimizeMu.Unlock()
			return nil, errors.New(hudLocalizedText(lang,
				"操作过于频繁，请稍候再试",
				"Please wait a moment before polishing again"))
		}
	}
	h.optimizeInFlight++
	h.optimizeMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.optimizeMu.Lock()
			if h.optimizeInFlight > 0 {
				h.optimizeInFlight--
			}
			if hasHost && cooldown > 0 {
				if h.optimizeLastAt == nil {
					h.optimizeLastAt = make(map[string]time.Time, 8)
				}
				now := time.Now()
				h.optimizeLastAt[scopeKey] = now
				pruneOptimizeCooldownMap(h.optimizeLastAt, now, cooldown)
			}
			h.optimizeMu.Unlock()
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
	key := string(normalized)
	if key == model.HostTypeExtension {
		key = model.HostTypeVSCode
	}
	emails := s.GetHostActiveEmails()
	if email := strings.ToLower(strings.TrimSpace(emails[key])); email != "" {
		return normalized, email, true
	}
	for _, observed := range s.hostSup.observedSnapshot() {
		if observed.IsRunning && (observed.Type == key || (key == model.HostTypeVSCode && observed.Type == model.HostTypeExtension)) {
			if observed.ActiveEmail == nil {
				return normalized, "", true
			}
			return normalized, strings.ToLower(strings.TrimSpace(*observed.ActiveEmail)), true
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

func reportAuxiliaryUpstreamFeedback(s *StudioService, attempt session.AuxiliaryTextAttempt, reservations ...*model.RelayReservation) {
	var reservation *model.RelayReservation
	if len(reservations) > 0 {
		reservation = reservations[0]
	}
	if s == nil || s.accountPool == nil || attempt.LocalProxy || attempt.Account == nil {
		releaseAuxiliaryReservation(s, reservation)
		return
	}
	accountID := strings.TrimSpace(attempt.Account.ID)
	if accountID == "" {
		releaseAuxiliaryReservation(s, reservation)
		return
	}
	var ra *pool.RelayAttempt
	if reservation != nil {
		ra = s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID, reservation)
	} else {
		ra = s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID)
	}
	if attempt.StatusCode == 499 || errors.Is(attempt.Err, context.Canceled) {
		ra.Complete(&model.RelayResult{
			StatusCode:  499,
			FailureKind: "client_cancelled",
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
		kind := "rate_limited"
		if strings.Contains(lower, "quota") || strings.Contains(lower, "exhausted") {
			kind = "quota_exhausted"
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
	if attempt.StatusCode == http.StatusForbidden || attempt.StatusCode == http.StatusUnauthorized {
		kind := "auth_error"
		if isAuxiliaryAccountUnavailableBody(string(attempt.ResponseBody)) {
			kind = "account_unavailable"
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
			FailureKind: "upstream_transport",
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
