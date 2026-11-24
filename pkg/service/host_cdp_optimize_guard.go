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
func (s *StudioService) acquireOfficialOptimizeSlot(ctx context.Context, convID, lang string) (func(), error) {
	if s == nil {
		return func() {}, nil
	}
	rawHost, hasHost := ctx.Value(promptOptimizeHostKey{}).(model.HostType)
	hostType := rawHost
	if hasHost {
		if norm, ok := host.NormalizeCDPHostType(rawHost); ok {
			hostType = norm
		}
	}

	s.hud.optimizeMu.Lock()
	if s.hud.optimizeInFlight >= maxOfficialOptimizeInFlight {
		s.hud.optimizeMu.Unlock()
		return nil, errors.New(hudLocalizedText(lang,
			"当前提示词优化请求较多，请稍候重试",
			"Too many prompt optimization requests in progress; try again shortly"))
	}
	cooldown := s.hud.optimizeCooldown
	if cooldown == 0 {
		cooldown = defaultOfficialOptimizeCooldown
	}
	scopeKey := optimizeScopeKey(hostType, convID)
	if hasHost && cooldown > 0 {
		if lastAt, ok := s.hud.optimizeLastAt[scopeKey]; ok && time.Since(lastAt) < cooldown {
			s.hud.optimizeMu.Unlock()
			return nil, errors.New(hudLocalizedText(lang,
				"操作过于频繁，请稍候再试",
				"Please wait a moment before polishing again"))
		}
	}
	s.hud.optimizeInFlight++
	s.hud.optimizeMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.hud.optimizeMu.Lock()
			if s.hud.optimizeInFlight > 0 {
				s.hud.optimizeInFlight--
			}
			if hasHost && cooldown > 0 {
				if s.hud.optimizeLastAt == nil {
					s.hud.optimizeLastAt = make(map[string]time.Time, 8)
				}
				now := time.Now()
				s.hud.optimizeLastAt[scopeKey] = now
				pruneOptimizeCooldownMap(s.hud.optimizeLastAt, now, cooldown)
			}
			s.hud.optimizeMu.Unlock()
		})
	}, nil
}

// resolveAuxiliaryHostContext 从调用上下文提取归因宿主类型、绑定邮箱及是否明确观测到宿主状态。
func (s *StudioService) resolveAuxiliaryHostContext(ctx context.Context) (model.HostType, string, bool) {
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
	for _, observed := range s.observedHostsSnapshot() {
		if observed.IsRunning && (observed.Type == key || (key == model.HostTypeVSCode && observed.Type == model.HostTypeExtension)) {
			if observed.ActiveEmail == nil {
				return normalized, "", true
			}
			return normalized, strings.ToLower(strings.TrimSpace(*observed.ActiveEmail)), true
		}
	}
	return normalized, "", false
}

func (s *StudioService) isAccountBlockedForAuxiliary(accountID, modelID string, snap model.AccountQuotaSnapshot) bool {
	if s == nil || s.accountPool == nil || strings.TrimSpace(accountID) == "" {
		return false
	}
	family := ""
	scope := ""
	if modelID != "" {
		family = pool.ResolveQuotaFamily(modelID)
		scope = pool.ResolveQuotaScope(&snap, modelID)
	}
	if ct := s.accountPool.GetCooldownTracker(); ct != nil {
		if modelID == "" {
			if ct.IsCoolingDown(accountID) {
				return true
			}
		} else {
			modelScope := "model/" + strings.ToLower(model.NormalizeModelID(modelID))
			if ct.IsCoolingDown(accountID, family) ||
				ct.IsCoolingDown(accountID, "quota/"+scope) ||
				ct.IsCoolingDown(accountID, modelScope) {
				return true
			}
		}
	}
	if cb := s.accountPool.GetCircuitBreaker(); cb != nil && modelID != "" {
		if !cb.CanAcquireLease(accountID, family, true) {
			return true
		}
	}
	return false
}

func (s *StudioService) reportAuxiliaryUpstreamFeedback(attempt session.AuxiliaryTextAttempt) {
	if s == nil || s.accountPool == nil || attempt.LocalProxy || attempt.Account == nil {
		return
	}
	accountID := strings.TrimSpace(attempt.Account.ID)
	if accountID == "" || attempt.StatusCode == 499 || errors.Is(attempt.Err, context.Canceled) {
		return
	}
	if attempt.StatusCode >= 200 && attempt.StatusCode < 300 && attempt.Err == nil {
		s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID).Complete(&model.RelayResult{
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
		ra := s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID)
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
		s.accountPool.BeginRelayAttempt(accountID, attempt.ModelID).Complete(&model.RelayResult{
			StatusCode:  attempt.StatusCode,
			FailureKind: kind,
			ModelID:     attempt.ModelID,
			DurationMs:  attempt.DurationMs,
		})
	}
}

func isAuxiliaryAccountUnavailableBody(raw string) bool {
	if model.IsAccountSuspendedMessage(raw) {
		return true
	}
	lower := strings.ToLower(raw)
	for _, marker := range []string{
		"tos_rejected", "tos_denied", "tos_not_accepted", "tos violation", "terms_of_service",
		"account disabled", "account is disabled", "account has been disabled",
		"account suspended", "account is suspended", "permission_denied",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
