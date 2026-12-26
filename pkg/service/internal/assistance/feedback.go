package assistance

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
)

// resolveHost 从调用上下文提取归因宿主类型、绑定邮箱及是否明确观测到宿主状态。
func (s *Service) resolveHost(ctx context.Context) (model.HostType, string, bool) {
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
	key := model.HostEmailKey(string(normalized))
	emails := s.Catalog.ActiveEmails()
	if email := strings.ToLower(strings.TrimSpace(emails[key])); email != "" {
		return normalized, email, true
	}
	email, observed := catalogmgr.ObservedEmail(s.Catalog.Hosts.ReadOnlyObserved(), key)
	return normalized, email, observed
}

func (s *Service) releaseReservation(reservation *model.RelayReservation) {
	if s == nil || s.Pool == nil || reservation == nil {
		return
	}
	s.Pool.GetCircuitBreaker().ReleaseLease(reservation.AccountID, reservation.SchedulingGroup, reservation.Generation)
}

// ReportFeedback 以选号当时的决策为准。直通失败仍可标记确认停用的账号，不参与池结算。
func (s *Service) ReportFeedback(attempt auxiliary.AuxiliaryTextAttempt, decision *model.AccountSelectionDecision) {
	direct := decision != nil && decision.ReasonCode == model.ReasonPoolDisabledUseHost
	reservation := takeReservation(decision)
	if s == nil || attempt.LocalProxy || attempt.Account == nil {
		s.releaseReservation(reservation)
		return
	}
	accountID := strings.TrimSpace(attempt.Account.ID)
	if accountID == "" {
		s.releaseReservation(reservation)
		return
	}
	rawBody := string(attempt.ResponseBody)
	fatal := model.IsAccountSuspensionResponse(rawBody, attempt.StatusCode)
	if fatal {
		s.suspendAccount(accountID, rawBody, !direct)
	}
	if direct || s.Pool == nil {
		return
	}
	var ra *pool.RelayAttempt
	if reservation != nil {
		ra = s.Pool.BeginRelayAttempt(accountID, attempt.ModelID, reservation)
	} else {
		ra = s.Pool.BeginRelayAttempt(accountID, attempt.ModelID)
	}
	result := model.RelayResult{
		StatusCode: attempt.StatusCode,
		ModelID:    attempt.ModelID,
		DurationMs: attempt.DurationMs,
	}
	switch {
	case attempt.StatusCode == model.StatusClientClosedRequest || errors.Is(attempt.Err, context.Canceled):
		result.StatusCode = model.StatusClientClosedRequest
		result.FailureKind = model.RelayFailureClientCancelled
	case attempt.StatusCode >= 200 && attempt.StatusCode < 300 && attempt.Err == nil:
		result.IsSuccess = true
	case attempt.StatusCode == http.StatusTooManyRequests:
		lower := strings.ToLower(rawBody)
		result.FailureKind = model.RelayFailureRateLimited
		if strings.Contains(lower, "quota") || strings.Contains(lower, "exhausted") {
			result.FailureKind = model.RelayFailureQuotaExhausted
		}
		if attempt.RetryAfterMs > 0 {
			ra.SetRetryAfter(time.Duration(attempt.RetryAfterMs) * time.Millisecond)
		}
	case attempt.StatusCode == http.StatusForbidden || attempt.StatusCode == http.StatusUnauthorized || fatal:
		result.FailureKind = model.RelayFailureAuthError
		if fatal || model.IsAccountSuspendedMessage(rawBody) {
			result.FailureKind = model.RelayFailureAccountUnavailable
		}
	case attempt.StatusCode >= 500 && attempt.StatusCode < 600:
		// 保留上游状态码，普通 5xx 不推断账号或额度原因。
	case attempt.StatusCode == 0 && attempt.Err != nil:
		result.StatusCode = http.StatusBadGateway
		result.FailureKind = model.RelayFailureUpstreamTransport
	default:
		ra.Cancel()
		return
	}
	ra.Complete(&result)
}

func (s *Service) suspendAccount(accountID, rawBody string, scheduled bool) {
	if s == nil || s.Accounts == nil || strings.TrimSpace(accountID) == "" {
		return
	}
	errMsg := strings.TrimSpace(rawBody)
	if errMsg == "" {
		errMsg = "Antigravity 服务已被封禁或暂停使用 (TOS_VIOLATION / SERVICE_DISABLED)"
	}
	if err := s.Accounts.MarkAccountStatus(accountID, model.AccountStatusError, &errMsg); err != nil {
		return
	}
	if scheduled && s.Pool != nil {
		s.Pool.CheckAndRestoreHostRelay()
	}
	if s.Events != nil {
		if snap, ok := s.Accounts.GetQuotaSnapshot(accountID); ok {
			s.Events.EmitQuotaUpdated(model.QuotaUpdateEvent{
				AccountID: accountID,
				Email:     snap.Email,
				Quota:     snap,
			})
		}
		if scheduled {
			s.Events.EmitAccountPoolServingChanged()
		}
		s.Events.EmitAccountListChanged(s.Accounts.GetAccounts())
	}
}
