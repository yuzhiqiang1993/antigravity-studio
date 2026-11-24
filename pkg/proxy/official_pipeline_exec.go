package proxy

import (
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func (p *officialPipeline) initUpstreamState() {
	p.finalAccount = p.account
	p.finalRelayed = p.isRelayed
	p.baseWireUpstreamModelID = p.wireUpstreamModelID
	effectiveStrategy := p.requestStrategy
	p.strictPoolReq = p.isAiChat && p.relayEnabled && (effectiveStrategy == model.StrategyFailoverRelay || effectiveStrategy == model.StrategyResetFirst)
	if p.isAiChat {
		p.rawBodyBytes = p.bodyBytes
		p.prepareThoughtSignaturesForAccount()
	}
}

func (p *officialPipeline) recordFailure(statusCode int, message, source string) {
	s := p.server
	if s.activityStore == nil || (!p.isAiChat && !s.collectNonChatLogsEnabled()) {
		return
	}
	s.activityRecorder().RecordFailure(terminalActivityParams{
		ReqID:            p.reqID,
		Request:          p.r,
		Path:             p.cleanPath,
		BodyBytes:        p.bodyBytes,
		Start:            p.start,
		DurationMs:       time.Since(p.start).Milliseconds(),
		Session:          p.sess,
		ModelID:          p.modelID,
		AccountID:        p.accountID,
		AccountEmail:     p.accountEmail,
		HostAccountEmail: p.dCtx.HostAccountEmail,
		IsOfficial:       true,
		IsRelayed:        p.isRelayed,
		RoutingStrategy:  p.routingStrategy,
		Attribution:      p.attribution,
		StatusCode:       statusCode,
		RetryCount:       max(0, p.upstreamAttempts-1),
		ErrorMessage:     message,
		ErrorSource:      source,
	})
}

func (p *officialPipeline) isCrossAccountRelay() bool {
	if p.relayDisabled || !p.isAiChat || p.finalAccount == nil || strings.TrimSpace(p.finalAccount.ID) == "" {
		return false
	}
	if p.finalRelayed || p.failoverSwitches > 0 {
		return true
	}
	return p.hostAccount != nil && p.finalAccount.ID != p.hostAccount.ID
}

func (p *officialPipeline) buildUpstreamRequest(fullURL string) (*http.Request, error) {
	p.wireUpstreamModelID = p.baseWireUpstreamModelID
	upstreamBody, err := p.prepareRelayedUpstreamBody(fullURL)
	if err != nil {
		return nil, err
	}
	attemptURL := fullURL
	if p.wireUpstreamModelID != "" && p.wireUpstreamModelID != p.baseWireUpstreamModelID {
		attemptURL = rewriteModelInUpstreamURL(fullURL, p.wireUpstreamModelID)
	}
	upstreamReq, buildErr := newOfficialUpstreamRequest(p.r, attemptURL, upstreamBody)
	if buildErr != nil {
		p.abortBeforeDelivery(http.StatusInternalServerError, "无法创建上游请求", "STUDIO_PROXY")
		return nil, errAbortedBeforeDelivery
	}
	if p.isCrossAccountRelay() {
		stripCrossAccountTraceHeaders(upstreamReq.Header)
	}
	upstreamReq.Header.Set("Host", upstreamReq.Host)
	if !p.applyUpstreamAuth(upstreamReq) {
		return nil, errAbortedBeforeDelivery
	}
	return upstreamReq, nil
}

var errAbortedBeforeDelivery = errors.New("aborted before delivery")

func (p *officialPipeline) completeProjectResolveAttempt(code int, kind string) {
	if p.finalAttempt == nil {
		return
	}
	if p.r.Context().Err() != nil {
		code, kind = 499, "client_cancelled"
	}
	p.finalAttempt.Complete(&model.RelayResult{
		StatusCode:  code,
		DurationMs:  time.Since(p.attemptStart).Milliseconds(),
		FailureKind: kind,
	})
	p.finalAttempt = nil
}

func (p *officialPipeline) handleRelayedProjectResolveFailure(attempt int, err error) (retry bool, aborted bool) {
	var resolveErr *relayedProjectResolveError
	if !errors.As(err, &resolveErr) || !p.isAiChat || !p.relayEnabled || p.finalAccount == nil ||
		errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
		p.abortBeforeDelivery(http.StatusBadGateway, "无法确认所选账号的 project，已停止转发: "+err.Error(), "STUDIO_PROXY")
		return false, true
	}
	var httpErr *network.CloudCodeProjectHTTPError
	isForbidden := errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusForbidden
	isSuspended := isForbidden && model.IsAccountSuspendedMessage(httpErr.Body)
	if isSuspended && p.server.accountStore != nil {
		errMsg := httpErr.Body
		_ = p.server.accountStore.MarkAccountStatus(p.finalAccount.ID, model.AccountStatusError, &errMsg)
	}
	if isForbidden && !isSuspended {
		p.completeProjectResolveAttempt(http.StatusForbidden, "")
		p.abortBeforeDelivery(http.StatusBadGateway, "无法确认所选账号的 project，已停止转发: "+err.Error(), "STUDIO_PROXY")
		return false, true
	}
	if (isForbidden || isSuspended) && p.accountUnavailableFailovers >= 1 {
		p.completeProjectResolveAttempt(http.StatusForbidden, "account_unavailable")
		p.abortBeforeDelivery(http.StatusBadGateway, "无法确认所选账号的 project，已停止转发: "+err.Error(), "STUDIO_PROXY")
		return false, true
	}
	if isSuspended {
		p.completeProjectResolveAttempt(http.StatusForbidden, "account_unavailable")
	} else {
		p.completeProjectResolveAttempt(http.StatusBadGateway, "upstream_transport")
	}
	p.lastErr = err
	if p.r.Context().Err() != nil {
		return false, false
	}
	if p.poolPolicyChanged() {
		p.abortBeforeDelivery(http.StatusConflict, "账号调度已变更，请重试", "STUDIO_PROXY")
		return false, true
	}
	if attempt < maxOfficialRetries && p.tryFailoverNextAccount() {
		if isSuspended {
			p.accountUnavailableFailovers++
		}
		return true, false
	}
	if p.r.Context().Err() != nil {
		return false, false
	}
	if p.poolPolicyChanged() {
		p.abortBeforeDelivery(http.StatusConflict, "账号调度已变更，请重试", "STUDIO_PROXY")
		return false, true
	}
	p.abortBeforeDelivery(http.StatusBadGateway, "无法确认所选账号的 project，已停止转发: "+err.Error(), "STUDIO_PROXY")
	return false, true
}

func (p *officialPipeline) executeRetryLoop() (upstreamResp *http.Response, aborted bool) {
	s := p.server
	fullURL := officialUpstreamURL(p.r, p.cleanPath)

	for attempt := 0; attempt <= maxOfficialRetries; attempt++ {
		if p.r.Context().Err() != nil {
			break
		}
		if attempt > 0 && p.isAiChat && p.failoverSwitches > 0 && !waitOfficialFailoverJitter(p.r.Context()) {
			break
		}
		if p.poolPolicyChanged() {
			p.abortBeforeDelivery(http.StatusConflict, "账号调度已变更，请重试", "STUDIO_PROXY")
			return nil, true
		}
		p.attemptStart = time.Now()
		p.finalAttempt = nil
		if !p.relayDisabled && p.isAiChat && p.finalAccount != nil && s.accountPool != nil {
			p.finalAttempt = s.accountPool.BeginRelayAttempt(p.finalAccount.ID, p.modelID, p.reservation)
			p.configureAttemptFeedback()
			p.reservation = nil
		}
		p.syncAttemptAttribution()
		upstreamReq, buildErr := p.buildUpstreamRequest(fullURL)
		if buildErr != nil {
			if errors.Is(buildErr, errAbortedBeforeDelivery) {
				return nil, true
			}
			retry, didAbort := p.handleRelayedProjectResolveFailure(attempt, buildErr)
			if didAbort {
				return nil, true
			}
			if retry {
				continue
			}
			break
		}
		if p.r.Context().Err() != nil {
			break
		}
		if p.poolPolicyChanged() { // project 查询或凭据续签期间可能已关闭调度。
			p.abortBeforeDelivery(http.StatusConflict, "账号调度已变更，请重试", "STUDIO_PROXY")
			return nil, true
		}

		client := s.apiHTTPClient(p.finalAccount)
		if p.isAiChat {
			client = s.generationHTTPClient(p.finalAccount)
		}
		p.attribution.UpstreamModelID = p.wireUpstreamModelID
		p.publishAttribution()
		p.upstreamAttempts++

		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			if p.r.Context().Err() == nil {
				evictClientIdleConnections(client)
			}
			if p.handleAttemptTransportError(attempt, resp, doErr) {
				continue
			}
			break
		}

		if p.r.Context().Err() != nil {
			return resp, false // run 统一关闭响应体并记录取消，不再预读错误体。
		}
		p.lastInspection = inspectRelayResponse(resp)
		if p.r.Context().Err() == nil && resp.StatusCode != http.StatusForbidden &&
			p.lastInspection.FailureKind != "account_unavailable" && p.handlePayloadSanitizeRetry(attempt, resp) {
			_ = resp.Body.Close()
			continue
		}

		p.recordAttemptErrorFeedback(resp)
		p.lastStatusCode = resp.StatusCode
		if p.isAiChat {
			if headerModel := sniffModelFromHeaders(resp.Header); headerModel != "" {
				p.onResponseModel(headerModel)
			}
		}

		if p.lastInspection.FailureKind == "context_overflow" || p.lastInspection.FailureKind == "client_cancelled" {
			if p.lastInspection.FailureKind == "context_overflow" {
				log.Printf("[ProxyServer] 上游返回上下文超限 (status=%d, limit=%d tokens)，禁止故障转移并直接返回客户端",
					resp.StatusCode, p.lastInspection.ContextLimit)
			}
			upstreamResp = resp
			break
		}

		if p.handlePostResponseRetry(attempt, resp) {
			_ = resp.Body.Close()
			continue
		}
		upstreamResp = resp
		break
	}
	return upstreamResp, false
}

func (p *officialPipeline) tryFailoverNextAccount(modelScoped ...bool) bool {
	nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount, modelScoped...)
	if nextAccount == nil || (p.finalAccount != nil && nextAccount.ID == p.finalAccount.ID) {
		return false
	}
	return p.waitAndSwitchRelayAccount(nextAccount, nextRelayed)
}

func (p *officialPipeline) handlePostResponseRetry(attempt int, resp *http.Response) bool {
	if attempt >= maxOfficialRetries || p.r.Context().Err() != nil {
		return false
	}
	// 单号明确不可用（封禁/停用/ToS）：最多允许 1 次兜底切换绕开旧死号；若切换后再次命中 403/封禁则立即双命中熔断。
	if p.lastInspection.FailureKind == "account_unavailable" {
		if p.isAiChat && p.relayEnabled && p.finalAccount != nil && p.accountUnavailableFailovers < 1 && p.tryFailoverNextAccount() {
			p.accountUnavailableFailovers++
			return true
		}
		return false
	}
	// 原因不明的普通 403 / PERMISSION_DENIED / 超限未知错误：绝不盲试换号，防止风控请求连坐全池。
	if p.lastInspection.stopRetry {
		return false
	}
	if p.lastInspection.FailureKind == "location_unsupported" {
		return p.isAiChat && p.relayEnabled && p.finalAccount != nil && p.tryFailoverNextAccount()
	}
	if p.lastInspection.FailureKind == "model_unsupported" {
		return p.isAiChat && p.relayEnabled && p.finalAccount != nil && p.tryFailoverNextAccount(true)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		retried, refreshFailed := p.retrySameAccountAuth()
		if retried {
			return true
		}
		// 原地续签成功但池租约/资格复查未通过时必须停手，不得越权换号；仅在账号自身凭据已无法续签时切健康备用号。
		if refreshFailed && p.isAiChat && p.relayEnabled && p.finalAccount != nil {
			return p.tryFailoverNextAccount()
		}
		return false
	}
	if ShouldRetryUpstream(resp.StatusCode) {
		return p.handleRateLimitOrBackoffRetry(attempt, resp)
	}
	return false
}

func (p *officialPipeline) applyUpstreamAuth(upstreamReq *http.Request) bool {
	s := p.server
	overrideToken := s.resolveUpstreamBearerToken(
		p.r.Context(), p.finalAccount, p.hostAccount, p.incomingToken, p.isAiChat && !p.relayDisabled, p.finalRelayed, p.tokenRefreshed,
	)
	if (p.relayDisabled || !p.isAiChat || p.finalAccount != nil) && overrideToken == "" {

		message := "无法获取所选账号的上游凭据，已停止转发"
		if p.relayDisabled || !p.isAiChat {
			message = "宿主未提供可用凭据，已停止转发"
		}
		p.abortBeforeDelivery(http.StatusBadGateway, message, "STUDIO_PROXY")
		return false
	}
	if overrideToken != "" {
		upstreamReq.Header.Set("Authorization", "Bearer "+overrideToken)
		if p.relayDisabled && overrideToken != p.incomingToken {
			p.tokenRefreshed = true
		}
	}
	return true
}

func (p *officialPipeline) handleAttemptTransportError(attempt int, resp *http.Response, doErr error) bool {
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	code, kind := http.StatusBadGateway, "upstream_transport"
	if p.r.Context().Err() != nil {
		code, kind = 499, "client_cancelled"
	}
	p.finalAttempt.Complete(&model.RelayResult{
		StatusCode:  code,
		DurationMs:  time.Since(p.attemptStart).Milliseconds(),
		FailureKind: kind,
	})
	if kind == "upstream_transport" {
		p.markCurrentAccountBreakerPenalized()
	}
	p.lastErr = doErr
	if p.r.Context().Err() != nil || attempt >= maxOfficialRetries {
		return false
	}
	if nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount); nextAccount != nil {
		return p.waitAndSwitchRelayAccount(nextAccount, nextRelayed)
	}
	select {
	case <-p.r.Context().Done():
		return false
	case <-time.After(time.Duration(CalculateBackoffMs(attempt, 0, false)) * time.Millisecond):
	}
	return p.acquireTransportInPlaceRetry(attempt)
}

func (p *officialPipeline) handlePayloadSanitizeRetry(attempt int, resp *http.Response) bool {
	if !p.isAiChat || attempt >= maxOfficialRetries {
		return false
	}
	// 上游返回 413（或 400 请求体超限）时，被动剥离早期历史轮次的内联媒体并原地重试一次。
	if !p.inlineMediaStripped && isPayloadTooLargeResponse(resp) {
		p.inlineMediaStripped = true
		if strippedBody, strippedCount := tryStripHistoricalInlineMedia(p.bodyBytes); strippedCount > 0 {
			p.finalAttempt.Cancel()
			if p.acquireInPlaceRetry() {
				log.Printf("[ProxyServer] 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并原地重试",
					resp.StatusCode, strippedCount, len(p.bodyBytes), len(strippedBody))
				p.bodyBytes = strippedBody
				p.rawBodyBytes = strippedBody
				return true
			}
		}
	}
	// 上游返回 400 Invalid thought signature 时，被动清洗异源历史思考签名并原地重试一次。
	if !p.thoughtSigSanitized && isInvalidThoughtSignatureResponse(resp) {
		p.thoughtSigSanitized = true
		if sanitizedBody, sanitizedCount := p.server.thoughtSignatures.SanitizeOnError(p.sess.SessionID, p.thoughtScopeKey, p.bodyBytes); sanitizedCount > 0 {
			p.finalAttempt.Cancel()
			if p.acquireInPlaceRetry() {
				log.Printf("[ProxyServer] 官方上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并原地重试", sanitizedCount)
				p.bodyBytes = sanitizedBody
				return true
			}
		}
	}
	return false
}

func (p *officialPipeline) recordAttemptErrorFeedback(resp *http.Response) {

	if resp.StatusCode < 400 {
		return
	}
	s := p.server
	inspection := p.lastInspection
	if p.r.Context().Err() != nil || resp.StatusCode == 499 {
		inspection.FailureKind = "client_cancelled"
	}
	p.lastInspection = inspection
	if p.finalAttempt != nil {
		if inspection.FailureKind == "rate_limited" && inspection.RetryAfterMs > 0 {
			p.finalAttempt.SetRetryAfter(time.Duration(inspection.RetryAfterMs) * time.Millisecond)
		}
		p.finalAttempt.Complete(&model.RelayResult{
			StatusCode:  resp.StatusCode,
			DurationMs:  time.Since(p.attemptStart).Milliseconds(),
			FailureKind: inspection.FailureKind,
		})
		if resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode >= 500 && resp.StatusCode <= 599) {
			p.markCurrentAccountBreakerPenalized()
		}
	}
	if inspection.FailureKind == "account_unavailable" && p.finalAccount != nil && s.accountStore != nil {
		errMsg := inspection.Message
		if model.IsAccountSuspendedMessage(inspection.RawBody) {
			errMsg = inspection.RawBody
		}
		if strings.TrimSpace(errMsg) == "" {
			errMsg = "反重力服务已被封禁或暂停使用 (TOS_VIOLATION / SERVICE_DISABLED)"
		}
		_ = s.accountStore.MarkAccountStatus(p.finalAccount.ID, model.AccountStatusError, &errMsg)
	}
	if p.isAiChat && resp.StatusCode == http.StatusTooManyRequests && p.finalAccount != nil &&
		inspection.FailureKind != "context_overflow" && inspection.FailureKind != "client_cancelled" &&
		inspection.FailureKind != "server_overloaded" {
		s.triggerQuotaRefreshOn429(p.finalAccount.ID, p.modelID, p.attemptStart)
	}
	if inspection.FailureKind == "location_unsupported" && s.usesGlobalOutboundRoute(p.finalAccount) {
		msg := strings.TrimSpace(inspection.Message)
		if msg == "" {
			msg = "当前代理节点所在地区不支持反重力服务"
		}
		s.emitUpstreamHealthSignal(UpstreamHealthSignal{
			Healthy:     false,
			Kind:        model.UpstreamHealthLocationUnsupported,
			Source:      "proxy_request",
			Message:     msg,
			GlobalRoute: true,
		})
	}
	if p.isAiChat && p.finalAccount != nil && inspection.FailureKind != "location_unsupported" &&
		(inspection.FailureKind == "model_unsupported" || resp.StatusCode == http.StatusForbidden) {
		s.emitQuotaRefresh(p.finalAccount.ID, p.attemptStart)
	}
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
	if p.lastInspection.FailureKind != "rate_limited" || retryAfterMs <= 0 || retryAfterMs > maxCachePreserveRetryAfterMs {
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
	if p.lastInspection.FailureKind == "server_overloaded" {
		if attempt >= maxServerOverloadedRetries || retryAfterMs > 10*maxInPlaceBackoffMs {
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
		if !p.relayDisabled && (p.strictPoolReq || (p.isAiChat && pool.ResolveQuotaFamily(p.modelID) == model.QuotaGroupGeminiArgon)) {
			return false
		}
		if p.lastInspection.FailureKind == "quota_exhausted" {
			log.Printf("[ProxyServer] 账号 %s 遭遇 429 配额耗尽 (quota_exhausted)，跳过无效原地重试", accountEmailOf(p.finalAccount))
			return false
		}
		if p.lastInspection.FailureKind == "rate_limited" && retryAfterMs > 10*maxInPlaceBackoffMs {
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
	select {
	case <-p.r.Context().Done():
		return false
	case <-time.After(time.Duration(backoffMs) * time.Millisecond):
	}
	return p.acquireInPlaceRetry()
}
