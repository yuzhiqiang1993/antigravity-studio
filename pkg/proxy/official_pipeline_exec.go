package proxy

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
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
	params := p.terminalActivity(p.reqID, statusCode, time.Since(p.start).Milliseconds())
	params.AccountID = p.accountID
	params.AccountEmail = p.accountEmail
	params.IsRelayed = p.isRelayed
	params.RoutingStrategy = p.routingStrategy
	params.RetryCount = max(0, p.upstreamAttempts-1)
	params.ErrorMessage = message
	params.ErrorSource = source
	s.activityRecorder().RecordFailure(params)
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
		p.abortBeforeDelivery(http.StatusInternalServerError, "无法创建上游请求", model.ErrorSourceStudioProxy)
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
		code, kind = model.StatusClientClosedRequest, model.RelayFailureClientCancelled
	}
	p.finalAttempt.Complete(&model.RelayResult{
		StatusCode:  code,
		DurationMs:  time.Since(p.attemptStart).Milliseconds(),
		FailureKind: kind,
	})
	p.finalAttempt = nil
}

type officialAttemptAction uint8

const (
	attemptReady officialAttemptAction = iota
	attemptRetry
	attemptStop    // 交回上层处理无上游响应或请求取消。
	attemptAborted // 已向客户端写入错误，不再重复响应。
)

func (p *officialPipeline) abortPoolPolicyChange() {
	p.abortBeforeDelivery(http.StatusConflict, "账号调度已变更，请重试", model.ErrorSourceStudioProxy)
}

func (p *officialPipeline) checkAttemptState() officialAttemptAction {
	if p.r.Context().Err() != nil {
		return attemptStop
	}
	if p.poolPolicyChanged() {
		p.abortPoolPolicyChange()
		return attemptAborted
	}
	return attemptReady
}

func (p *officialPipeline) handleRelayedProjectResolveFailure(attempt int, err error) officialAttemptAction {
	var resolveErr *relayedProjectResolveError
	abort := func() officialAttemptAction {
		p.abortBeforeDelivery(http.StatusBadGateway, "无法获取所选账号的 project: "+err.Error(), model.ErrorSourceStudioProxy)
		return attemptAborted
	}
	if p.r.Context().Err() != nil || !errors.As(err, &resolveErr) || !p.isAiChat || !p.relayEnabled || p.finalAccount == nil {
		return abort()
	}
	var httpErr *network.CloudCodeProjectHTTPError
	hasHTTP := errors.As(resolveErr, &httpErr)
	isForbidden := hasHTTP && httpErr.StatusCode == http.StatusForbidden
	isSuspended := isForbidden && model.IsAccountSuspendedMessage(httpErr.Body)
	switch {
	case isSuspended:
		if p.server.accountStore != nil {
			errMsg := httpErr.Body
			_ = p.server.accountStore.MarkAccountStatus(p.finalAccount.ID, model.AccountStatusError, &errMsg)
		}
		p.completeProjectResolveAttempt(http.StatusForbidden, model.RelayFailureAccountUnavailable)
		if p.accountUnavailableFailovers >= maxAccountUnavailableFailovers {
			return abort()
		}
	case isForbidden:
		kind := ""
		if httpErr.InsufficientScope {
			kind = model.RelayFailureInsufficientScope
		}
		p.completeProjectResolveAttempt(http.StatusForbidden, kind)
		return abort()
	case hasHTTP && httpErr.StatusCode >= 500 && httpErr.StatusCode < 600:
		p.completeProjectResolveAttempt(httpErr.StatusCode, "")
	case errors.Is(resolveErr, network.ErrCloudCodeProjectTransport):
		p.completeProjectResolveAttempt(http.StatusBadGateway, model.RelayFailureUpstreamTransport)
	default:
		// project 查询的其他 HTTP/格式/缺项目错误仍可换号，但不是生成模型的额度或网络反馈。
		p.finalAttempt.Cancel()
		p.finalAttempt = nil
		if !hasHTTP &&
			!errors.Is(resolveErr, network.ErrInvalidCloudCodeProjectResponse) &&
			!errors.Is(resolveErr, network.ErrMissingCloudCodeProjectID) {
			return abort() // 本地构造、凭据或存储错误
		}
	}
	p.lastErr = err
	if action := p.checkAttemptState(); action != attemptReady {
		return action
	}
	if attempt < maxOfficialRetries && p.tryFailoverNextAccount() {
		if isSuspended {
			p.accountUnavailableFailovers++
		}
		return attemptRetry
	}
	if action := p.checkAttemptState(); action != attemptReady {
		return action
	}
	return abort()
}

func (p *officialPipeline) executeRetryLoop() (upstreamResp *http.Response, aborted bool) {
	s := p.server
	fullURL := officialUpstreamURL(p.r, p.cleanPath)

	for attempt := 0; attempt <= maxOfficialRetries; attempt++ {
		upstreamReq, action := p.prepareRetryAttempt(attempt, fullURL)
		switch action {
		case attemptAborted:
			return nil, true
		case attemptRetry:
			continue
		case attemptStop:
			return nil, false
		}

		client := s.apiHTTPClient(p.finalAccount)
		if p.isAiChat {
			client = s.generationHTTPClient(p.finalAccount)
		}
		p.attribution.UpstreamModelID = p.wireUpstreamModelID
		p.publishAttribution()
		p.upstreamAttempts++

		resp, doErr, recorded := p.trace.do(client, upstreamReq, p.start, model.ActivityAttempt{AccountID: p.accountID, Decision: p.decisionReasonCode})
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
			return resp, false
		}
		p.lastInspection = inspectRelayResponse(resp)
		recorded.Failure = p.lastInspection.FailureKind
		if p.r.Context().Err() == nil && resp.StatusCode != http.StatusForbidden &&
			p.lastInspection.FailureKind != model.RelayFailureAccountUnavailable && p.handlePayloadSanitizeRetry(attempt, resp) {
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

		if p.lastInspection.FailureKind == model.RelayFailureContextOverflow || p.lastInspection.FailureKind == model.RelayFailureClientCancelled {
			if p.lastInspection.FailureKind == model.RelayFailureContextOverflow {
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

func (p *officialPipeline) prepareRetryAttempt(attempt int, fullURL string) (*http.Request, officialAttemptAction) {
	s := p.server
	if p.r.Context().Err() != nil {
		return nil, attemptStop
	}
	if attempt > 0 && p.isAiChat && p.failoverSwitches > 0 && !waitOfficialFailoverJitter(p.r.Context()) {
		return nil, attemptStop
	}
	if p.poolPolicyChanged() {
		p.abortPoolPolicyChange()
		return nil, attemptAborted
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
			return nil, attemptAborted
		}
		p.traceProjectFailure(buildErr)
		return nil, p.handleRelayedProjectResolveFailure(attempt, buildErr)
	}
	if action := p.checkAttemptState(); action != attemptReady {
		return nil, action
	}
	return upstreamReq, attemptReady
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
	if p.lastInspection.FailureKind == model.RelayFailureAccountUnavailable {
		if p.isAiChat && p.relayEnabled && p.finalAccount != nil && p.accountUnavailableFailovers < maxAccountUnavailableFailovers && p.tryFailoverNextAccount() {
			p.accountUnavailableFailovers++
			return true
		}
		return false
	}
	// 原因不明的普通 403 / PERMISSION_DENIED / 超限未知错误：绝不盲试换号，防止风控请求连坐全池。
	if p.lastInspection.stopRetry {
		return false
	}
	if p.lastInspection.FailureKind == model.RelayFailureLocationUnsupported {
		return p.isAiChat && p.relayEnabled && p.finalAccount != nil && p.tryFailoverNextAccount()
	}
	if p.lastInspection.FailureKind == model.RelayFailureModelUnsupported {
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

		message := "所选账号凭据不可用，请重新登录"
		if p.relayDisabled || !p.isAiChat {
			message = "宿主未提供可用凭据，请重新登录"
		}
		p.abortBeforeDelivery(http.StatusBadGateway, message, model.ErrorSourceStudioProxy)
		return false
	}
	if overrideToken != "" {
		upstreamReq.Header.Set(model.HeaderAuthorization, model.BearerPrefix+overrideToken)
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
	code, kind := http.StatusBadGateway, model.RelayFailureUpstreamTransport
	if p.r.Context().Err() != nil {
		code, kind = model.StatusClientClosedRequest, model.RelayFailureClientCancelled
	}
	p.finalAttempt.Complete(&model.RelayResult{
		StatusCode:  code,
		DurationMs:  time.Since(p.attemptStart).Milliseconds(),
		FailureKind: kind,
	})
	if kind == model.RelayFailureUpstreamTransport {
		p.markCurrentAccountBreakerPenalized()
	}
	p.lastErr = doErr
	if p.r.Context().Err() != nil || attempt >= maxOfficialRetries {
		return false
	}
	if nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount); nextAccount != nil {
		return p.waitAndSwitchRelayAccount(nextAccount, nextRelayed)
	}
	p.markRetryingAction()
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
	if !p.inlineMediaStripped {
		if strippedBody, strippedCount := tryStripMediaOnTooLarge(resp, p.bodyBytes); strippedCount > 0 {
			p.inlineMediaStripped = true
			p.finalAttempt.Cancel()
			if p.acquireInPlaceRetry() {
				p.markRetryingAction()
				log.Printf("[ProxyServer] 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并原地重试",
					resp.StatusCode, strippedCount, len(p.bodyBytes), len(strippedBody))
				p.bodyBytes = strippedBody
				p.rawBodyBytes = strippedBody
				p.trace.next = "historical_media"
				return true
			}
		} else if requestctx.IsPayloadTooLargeResponse(resp) {
			p.inlineMediaStripped = true
		}
	}
	// 上游返回 400 Invalid thought signature 时，被动清洗异源历史思考签名并原地重试一次。
	if !p.thoughtSigSanitized {
		if sanitizedBody, sanitizedCount := p.server.trySanitizeThoughtSignatureOn400(resp, p.sess.SessionID, p.thoughtScopeKey, p.bodyBytes); sanitizedCount > 0 {
			p.thoughtSigSanitized = true
			p.finalAttempt.Cancel()
			if p.acquireInPlaceRetry() {
				p.markRetryingAction()
				log.Printf("[ProxyServer] 官方上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并原地重试", sanitizedCount)
				p.bodyBytes = sanitizedBody
				p.trace.next = "thought_signature"
				return true
			}
		} else if isInvalidThoughtSignatureResponse(resp) {
			p.thoughtSigSanitized = true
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
	if p.r.Context().Err() != nil || resp.StatusCode == model.StatusClientClosedRequest {
		inspection.FailureKind = model.RelayFailureClientCancelled
	}
	p.lastInspection = inspection
	if p.finalAttempt != nil {
		if inspection.FailureKind == model.RelayFailureRateLimited && inspection.RetryAfterMs > 0 {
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
	if inspection.FailureKind == model.RelayFailureAccountUnavailable && p.finalAccount != nil && s.accountStore != nil {
		errMsg := inspection.Message
		if model.IsAccountSuspendedMessage(inspection.RawBody) {
			errMsg = inspection.RawBody
		}
		if strings.TrimSpace(errMsg) == "" {
			errMsg = "Antigravity 服务已被封禁或暂停使用 (TOS_VIOLATION / SERVICE_DISABLED)"
		}
		_ = s.accountStore.MarkAccountStatus(p.finalAccount.ID, model.AccountStatusError, &errMsg)
	}
	if p.isAiChat && resp.StatusCode == http.StatusTooManyRequests && p.finalAccount != nil &&
		inspection.FailureKind != model.RelayFailureContextOverflow && inspection.FailureKind != model.RelayFailureClientCancelled &&
		inspection.FailureKind != model.RelayFailureServerOverloaded {
		s.triggerQuotaRefreshOn429(p.finalAccount.ID, p.modelID, p.attemptStart)
	}
	if inspection.FailureKind == model.RelayFailureLocationUnsupported && network.UsesGlobalOutboundRoute(p.finalAccount) {
		msg := strings.TrimSpace(inspection.Message)
		if msg == "" {
			msg = "当前代理节点所在地区不支持 Antigravity 服务"
		}
		s.emitUpstreamHealthSignal(UpstreamHealthSignal{
			Healthy:     false,
			Kind:        model.UpstreamHealthLocationUnsupported,
			Source:      "proxy_request",
			Message:     msg,
			GlobalRoute: true,
		})
	}
	if p.isAiChat && p.finalAccount != nil &&
		inspection.FailureKind != model.RelayFailureAccountUnavailable &&
		inspection.FailureKind != model.RelayFailureLocationUnsupported &&
		inspection.FailureKind != model.RelayFailureInsufficientScope &&
		(inspection.FailureKind == model.RelayFailureModelUnsupported || resp.StatusCode == http.StatusForbidden) {
		s.emitQuotaRefresh(p.finalAccount.ID, p.attemptStart)
	}
}
