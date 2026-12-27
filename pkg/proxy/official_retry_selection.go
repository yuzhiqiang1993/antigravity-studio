package proxy

import (
	"errors"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
)

const maxSameAccountTransportInPlaceRetries = 2

func (p *officialPipeline) selectPoolInitialAccount() {
	s := p.server
	decision, err := s.accountPool.SelectAccountWithContext(p.r.Context(), p.dCtx)
	p.routingDenied = errors.Is(err, pool.ErrRoutingDenied)
	if err == nil && (decision == nil || decision.SelectedAccount == nil) && !p.routingDenied {
		decision, err = s.waitAndReselectTransientRateLimited(p.r.Context(), p.dCtx)
		p.routingDenied = errors.Is(err, pool.ErrRoutingDenied)
	}
	// 软熔断兜底放行：当池内合格账号仅因网络传输闪断（如代理 unexpected EOF）触发断路器且无其他备胎时，清掉死连接直通试探上游，避免本地 503 阻断会话。
	if (decision == nil || decision.SelectedAccount == nil) && p.r.Context().Err() == nil && !p.poolPolicyChanged() {
		if soft := s.accountPool.SelectBestEffortCircuitBrokenAccount(p.dCtx); soft != nil && soft.SelectedAccount != nil {
			evictClientIdleConnections(s.generationHTTPClient(soft.SelectedAccount))
			decision, err, p.routingDenied = soft, nil, false
			p.softBreakerBypass = true
		}
	}
	if err == nil && decision != nil {
		p.reservation = decision.Reservation
		p.account = decision.SelectedAccount
		p.isRelayed = decision.IsRelayed
		if p.relayEnabled {
			p.routingStrategy = decision.Strategy
		}
		p.decisionReasonCode = decision.ReasonCode
		p.decisionReason = decision.Reason
		p.requestStrategy = decision.Strategy
	}
}

func (p *officialPipeline) configureAttemptFeedback() {
	if p.finalAttempt == nil || p.finalAccount == nil {
		return
	}
	if p.breakerPenalizedAccounts[p.finalAccount.ID] {
		p.finalAttempt.SetSkipBreakerFailure(true)
	}
	if p.softBreakerBypass {
		p.finalAttempt.SetSoftBypassStart(p.attemptStart)
	}
}

func (p *officialPipeline) markCurrentAccountBreakerPenalized() {
	if p.finalAccount != nil && p.finalAccount.ID != "" {
		p.breakerPenalizedAccounts[p.finalAccount.ID] = true
	}
}

func (p *officialPipeline) acquireTransportInPlaceRetry(attempt int) bool {
	maxInPlace := maxSameAccountTransportInPlaceRetries
	if p.softBreakerBypass {
		maxInPlace = 1
	}
	if attempt >= maxInPlace {
		return false
	}
	if p.acquireInPlaceRetry() {
		return true
	}
	if attempt > 0 || p.r.Context().Err() != nil || p.relayDisabled || !p.isAiChat || p.finalAccount == nil || p.server.accountPool == nil {
		return false
	}
	if p.relayEnabled && !p.relayModeActive() {
		return false
	}
	retryContext := p.dCtx
	retryContext.ActiveHostIDs = p.server.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.DeleteFunc(slices.Clone(p.failedAccountIDs), func(id string) bool {
		return id == p.finalAccount.ID
	})
	if soft := p.server.accountPool.SelectBestEffortCircuitBrokenAccount(retryContext); soft != nil &&
		soft.SelectedAccount != nil && soft.SelectedAccount.ID == p.finalAccount.ID {
		p.softBreakerBypass = true
		return true
	}
	return false
}

func (p *officialPipeline) onRelayDecision(decision *model.AccountSelectionDecision) {
	p.reservation = decision.Reservation
	p.pendingDecision = decision
}

func (p *officialPipeline) markRetryingAction() {
	if p.isAiChat && p.server.inFlightRegistry != nil && p.reqID != "" {
		p.server.inFlightRegistry.SetLiveAction(p.reqID, "retrying", "", "", false)
	}
}

func (p *officialPipeline) waitAndSwitchRelayAccount(nextAccount *model.AccountInfo, nextRelayed bool) bool {
	p.markRetryingAction()
	if !p.server.waitRelayFailoverDelay(p.r.Context()) || p.r.Context().Err() != nil || !p.relayModeActive() {
		return false
	}
	if p.server.accountStore.IsAccountDisabled(nextAccount.ID) {
		return false
	}
	p.finalAccount = nextAccount
	p.finalRelayed = nextRelayed
	p.tokenRefreshed = false
	p.softBreakerBypass = false
	p.prepareThoughtSignaturesForAccount()
	return true
}

func (p *officialPipeline) selectPoolRetry(failed *model.AccountInfo, modelScoped ...bool) *model.AccountSelectionDecision {
	s := p.server
	if p.relayDisabled || p.r.Context().Err() != nil || !p.relayModeActive() {
		return nil
	}

	retryContext := p.dCtx
	retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.Clone(p.failedAccountIDs)
	if len(modelScoped) > 0 && modelScoped[0] {
		retryContext.ModelScopedFailure = true
	}

	decision, err := s.accountPool.SelectNextAfterFailure(p.r.Context(), failed.ID, retryContext)
	if err != nil || decision == nil || decision.SelectedAccount == nil || decision.Strategy != p.requestStrategy ||
		p.r.Context().Err() != nil || !p.relayModeActive() || slices.Contains(p.failedAccountIDs, decision.SelectedAccount.ID) {
		if decision != nil {
			p.releaseReservation(decision.Reservation)
		}
		return nil
	}
	return decision
}

func (p *officialPipeline) selectRetryAccount(failed *model.AccountInfo, modelScoped ...bool) (*model.AccountInfo, bool) {
	if failed == nil || !p.isAiChat || !p.relayEnabled || p.r.Context().Err() != nil {
		return nil, false
	}
	if p.failoverSwitches >= maxOfficialFailoverSwitches {
		return nil, false
	}
	if !slices.Contains(p.failedAccountIDs, failed.ID) {
		p.failedAccountIDs = append(p.failedAccountIDs, failed.ID)
	}
	if decision := p.selectPoolRetry(failed, modelScoped...); decision != nil {
		p.onRelayDecision(decision)
		if p.finalAccount == nil || decision.SelectedAccount.ID != p.finalAccount.ID {
			p.failoverSwitches++
		}
		return decision.SelectedAccount, decision.IsRelayed
	}
	return nil, false
}

func (p *officialPipeline) syncAttemptAttribution() {
	s := p.server
	nextID, nextEmail := "", ""
	if p.finalAccount != nil {
		nextID, nextEmail = p.finalAccount.ID, p.finalAccount.Profile.Email
	}
	accountChanged := p.accountID != nextID || p.accountEmail != nextEmail
	if accountChanged {
		p.routingStrategy, p.decisionReasonCode, p.decisionReason = "", "", ""
		p.finalRelayed = pool.IsRelayedAccount(p.finalAccount, p.hostAccount)
	}
	if p.pendingDecision != nil && p.pendingDecision.SelectedAccount != nil && p.pendingDecision.SelectedAccount.ID == nextID {
		p.routingStrategy = p.pendingDecision.Strategy
		p.decisionReasonCode = p.pendingDecision.ReasonCode
		p.decisionReason = p.pendingDecision.Reason
		p.finalRelayed = p.pendingDecision.IsRelayed
	}
	p.pendingDecision = nil
	p.accountID, p.accountEmail = nextID, nextEmail
	p.isRelayed = p.finalRelayed
	p.attribution.RoutingStrategy = p.routingStrategy
	p.attribution.DecisionReasonCode = p.decisionReasonCode
	p.attribution.DecisionReason = p.decisionReason
	p.attribution.IsRelayed = p.isRelayed
	p.publishAttribution()
	if accountChanged && p.isAiChat && s.inFlightRegistry != nil {
		badgeEmail := p.accountEmail
		if badgeEmail == "" {
			badgeEmail = p.attribution.HostAccountEmail
		}
		s.inFlightRegistry.SetQuotaBadge(p.reqID, s.resolveQuotaBadgeText(p.accountID, badgeEmail, p.modelID))
	}
}

func (p *officialPipeline) acquireInPlaceRetry() bool {
	s := p.server
	if p.r.Context().Err() != nil {
		return false
	}
	if p.relayDisabled || !p.isAiChat || p.finalAccount == nil || s.accountPool == nil {
		return true
	}
	if p.relayEnabled && !p.relayModeActive() {
		return false
	}
	retryContext := p.dCtx
	retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.DeleteFunc(slices.Clone(p.failedAccountIDs), func(id string) bool {
		return id == p.finalAccount.ID
	})
	var admitted bool
	p.reservation, admitted = s.accountPool.AcquireRetryLease(p.finalAccount.ID, retryContext)
	if p.r.Context().Err() != nil || (p.relayEnabled && !p.relayModeActive()) {
		p.releaseReservation(p.reservation)
		p.reservation = nil
		return false
	}
	return admitted
}

func (p *officialPipeline) retrySameAccountAuth() (retried bool, refreshFailed bool) {
	if p.finalAccount == nil || p.refreshedAccounts[p.finalAccount.ID] {
		return false, false
	}
	p.refreshedAccounts[p.finalAccount.ID] = true
	account, ok := p.server.recoverFromUnauthorized(p.r.Context(), p.finalAccount)
	if !ok {
		return false, true
	}
	if p.isAiChat && !p.acquireInPlaceRetry() {
		return false, false
	}
	p.markRetryingAction()
	p.finalAccount, p.tokenRefreshed = account, true
	return true, false
}

const (
	maxServerOverloadedRetries   = 2
	cachePreserveMinContextChars = 32768
	maxCachePreserveRetryAfterMs = 3000
	cachePreserveJitterMs        = 100
)

func (p *officialPipeline) shouldMicroWaitToPreserveCache(resp *http.Response, retryAfterMs int64) bool {
	if !p.isAiChat || p.relayDisabled || p.cachePreservingWaitUsed || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		return false
	}
	if p.lastInspection.FailureKind != model.RelayFailureRateLimited || retryAfterMs <= 0 || retryAfterMs > maxCachePreserveRetryAfterMs {
		return false
	}
	if p.requestStrategy != model.StrategyStickySession && p.requestStrategy != model.StrategyFailoverRelay {
		return false
	}
	return p.contextWeights.TotalLen() >= cachePreserveMinContextChars
}

func (p *officialPipeline) handleRateLimitOrBackoffRetry(attempt int, resp *http.Response) bool {
	s := p.server
	retryAfterMs := p.lastInspection.RetryAfterMs
	hasRetryAfter := retryAfterMs > 0
	if headerRetryAfterMs, hasHeader := ParseRetryAfterMs(resp.Header); hasHeader {
		if headerRetryAfterMs > retryAfterMs {
			retryAfterMs = headerRetryAfterMs
		}
		hasRetryAfter = true
	}

	// 服务端模型级算力过载属于上游全局拥塞而非单账号故障：禁止遍历扫池连坐健康备用号，
	// 仅做有限次短退避原地重试；仍过载则透传真实 503/429 由客户端原生重试接管。
	if p.lastInspection.FailureKind == model.RelayFailureServerOverloaded {
		if attempt >= maxServerOverloadedRetries || retryAfterMs > maxRetryAfterForLocalRetryMs {
			log.Printf("[ProxyServer] 上游模型算力暂时不足 (%d, server_overloaded)，结束本地重试并透传客户端", resp.StatusCode)
			return false
		}
		backoffMs := CalculateBackoffMs(attempt, retryAfterMs, hasRetryAfter)
		log.Printf("[ProxyServer] 上游模型算力暂时不足 (%d, server_overloaded)，%dms 后原地重试 (第 %d/%d 次)",
			resp.StatusCode, backoffMs, attempt+1, maxServerOverloadedRetries)
		return p.retryAfterBackoff(backoffMs)
	}

	if p.shouldMicroWaitToPreserveCache(resp, retryAfterMs) {
		p.cachePreservingWaitUsed = true
		p.markRetryingAction()
		waitMs := min(retryAfterMs+cachePreserveJitterMs, maxInPlaceBackoffMs)
		log.Printf("[ProxyServer] 账号 %s 命中高上下文短时限流 (context_chars=%d, retry_after=%dms)，原地微等 %dms 以保护 Prompt Cache",
			accountEmailOf(p.finalAccount), p.contextWeights.TotalLen(), retryAfterMs, waitMs)
		select {
		case <-p.r.Context().Done():
			return false
		case <-time.After(time.Duration(waitMs) * time.Millisecond):
		}
		if p.acquireInPlaceRetry() {
			return true
		}
	}

	nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount)
	if nextAccount == nil && resp.StatusCode == http.StatusTooManyRequests && p.isAiChat && p.relayEnabled {
		retryCtx := p.dCtx
		retryCtx.ActiveHostIDs = s.resolveActiveHostIDs()
		retryCtx.FailedAccountIDs = slices.Clone(p.failedAccountIDs)
		if decision, err := s.waitAndReselectTransientRateLimited(p.r.Context(), retryCtx); err == nil && decision != nil && decision.SelectedAccount != nil &&
			decision.Strategy == p.requestStrategy && !slices.Contains(p.failedAccountIDs, decision.SelectedAccount.ID) && p.relayModeActive() {
			p.onRelayDecision(decision)
			nextAccount, nextRelayed = decision.SelectedAccount, decision.IsRelayed
		} else if decision != nil {
			p.releaseReservation(decision.Reservation)
		}
	}
	if nextAccount != nil && (p.finalAccount == nil || nextAccount.ID != p.finalAccount.ID) {
		log.Printf("[ProxyServer] 账号 %s 遭遇 %d，切换接力至 %s",
			accountEmailOf(p.finalAccount), resp.StatusCode, nextAccount.Profile.Email)
		return p.waitAndSwitchRelayAccount(nextAccount, nextRelayed)
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		if !p.relayDisabled && p.strictPoolReq {
			return false
		}
		if p.lastInspection.FailureKind == model.RelayFailureQuotaExhausted {
			log.Printf("[ProxyServer] 账号 %s 遭遇 429 配额耗尽 (quota_exhausted)，跳过无效原地重试", accountEmailOf(p.finalAccount))
			return false
		}
		if p.lastInspection.FailureKind == model.RelayFailureRateLimited && retryAfterMs > maxRetryAfterForLocalRetryMs {
			log.Printf("[ProxyServer] 上游 429 建议退避 %dms 超过单次请求等待上限，结束原地重试", retryAfterMs)
			return false
		}
	}

	if attempt >= maxSameAccountTransportInPlaceRetries {
		return false
	}
	backoffMs := CalculateBackoffMs(attempt, retryAfterMs, hasRetryAfter)
	log.Printf("[ProxyServer] 上游返回 %d，%dms 后原地重试 (第 %d/%d 次)",
		resp.StatusCode, backoffMs, attempt+1, maxSameAccountTransportInPlaceRetries)
	return p.retryAfterBackoff(backoffMs)
}

func (p *officialPipeline) retryAfterBackoff(backoffMs int64) bool {
	p.markRetryingAction()
	select {
	case <-p.r.Context().Done():
		return false
	case <-time.After(time.Duration(backoffMs) * time.Millisecond):
	}
	return p.acquireInPlaceRetry()
}
