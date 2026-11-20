package proxy

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func (p *officialPipeline) initUpstreamState() {
	s := p.server
	if !p.isAiChat && !p.relayDisabled {
		p.controlPlaneTokens = s.controlPlaneAuthTokens(p.r.Context(), p.incomingToken, p.account)
	}
	p.finalAccount = p.account
	p.finalRelayed = p.isRelayed
	effectiveStrategy := p.requestStrategy
	p.strictPoolReq = p.isAiChat && p.relayEnabled && (effectiveStrategy == model.StrategyFailoverRelay || effectiveStrategy == model.StrategyResetFirst)
	if p.isAiChat {
		p.thoughtScopeKey = "official:" + p.modelID
		p.bodyBytes, _ = s.thoughtSignatures.PrepareRequest(p.sess.SessionID, p.thoughtScopeKey, p.bodyBytes)
	}
}

func (p *officialPipeline) onRelayDecision(decision *model.AccountSelectionDecision) {
	p.reservation = decision.Reservation
	p.pendingDecision = decision
}

func (p *officialPipeline) switchRelayAccount(nextAccount *model.AccountInfo, nextRelayed bool) {
	p.finalAccount = nextAccount
	p.finalRelayed = nextRelayed
	p.tokenRefreshed = false
}

func (p *officialPipeline) selectPoolRetry(failed *model.AccountInfo, modelScoped ...bool) *model.AccountSelectionDecision {
	s := p.server
	if p.relayDisabled || p.r.Context().Err() != nil || !p.relayModeActive() {
		return nil
	}
	var decision *model.AccountSelectionDecision
	var err error
	retryContext := p.dCtx
	retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.Clone(p.failedAccountIDs)
	if len(modelScoped) > 0 && modelScoped[0] {
		retryContext.ModelScopedFailure = true
	}
	if failed == nil {
		decision, err = s.accountPool.SelectAccountWithContext(p.r.Context(), retryContext)
	} else {
		decision, err = s.accountPool.SelectNextAfterFailure(p.r.Context(), failed.ID, retryContext)
	}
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
	if !p.isAiChat || !p.relayEnabled || p.r.Context().Err() != nil {
		return nil, false
	}
	if p.failoverSwitches >= maxOfficialFailoverSwitches {
		return nil, false
	}
	if failed != nil && !slices.Contains(p.failedAccountIDs, failed.ID) {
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
		p.routingStrategy, p.decisionReason = "", ""
		p.finalRelayed = pool.IsRelayedAccount(p.finalAccount, p.hostAccount)
	}
	if p.pendingDecision != nil && p.pendingDecision.SelectedAccount != nil && p.pendingDecision.SelectedAccount.ID == nextID {
		p.routingStrategy = p.pendingDecision.Strategy
		p.decisionReason = p.pendingDecision.Reason
		p.finalRelayed = p.pendingDecision.IsRelayed
	}
	p.pendingDecision = nil
	p.accountID, p.accountEmail = nextID, nextEmail
	p.isRelayed = p.finalRelayed
	p.attribution.RoutingStrategy = p.routingStrategy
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

func (p *officialPipeline) recordFailure(statusCode int, message, source string) {
	s := p.server
	if s.activityStore == nil || (!p.isAiChat && (s.configStore == nil || !s.configStore.Get().CollectNonChatLogs)) {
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

func (p *officialPipeline) executeRetryLoop() (upstreamResp *http.Response, aborted bool) {
	s := p.server
	fullURL := officialUpstreamURL(p.r, p.cleanPath)

retryLoop:
	for attempt := 0; attempt <= maxOfficialRetries; attempt++ {
		p.attemptStart = time.Now()
		p.finalAttempt = nil
		if !p.relayDisabled && p.isAiChat && p.finalAccount != nil && s.accountPool != nil {
			p.finalAttempt = s.accountPool.BeginRelayAttempt(p.finalAccount.ID, p.modelID, p.reservation)
			p.reservation = nil
		}
		if p.r.Context().Err() != nil {
			break
		}
		upstreamReq, buildErr := newOfficialUpstreamRequest(p.r, fullURL, p.bodyBytes)
		if buildErr != nil {
			p.attribution.StatusCode = http.StatusInternalServerError
			p.recordFailure(http.StatusInternalServerError, "无法创建上游请求: "+buildErr.Error(), "STUDIO_PROXY")
			http.Error(p.w, "无法创建上游请求", http.StatusInternalServerError)
			return nil, true
		}
		upstreamReq.Header.Set("Host", upstreamReq.Host)

		if !p.applyUpstreamAuth(upstreamReq) {
			return nil, true
		}

		var client *http.Client
		if p.isAiChat {
			client = s.generationHTTPClient(p.finalAccount)
		} else {
			client = s.apiHTTPClient(p.finalAccount)
		}
		p.attribution.UpstreamModelID = p.wireUpstreamModelID
		p.syncAttemptAttribution()
		p.upstreamAttempts++

		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			if p.handleAttemptTransportError(attempt, resp, doErr) {
				continue
			}
			break retryLoop
		}

		if p.handlePayloadSanitizeRetry(attempt, resp) {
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
				if p.lastInspection.ContextLimit > 0 {
					log.Printf("[ProxyServer] 上游返回上下文超限 (status=%d, limit=%d tokens)，禁止故障转移并直接返回客户端",
						resp.StatusCode, p.lastInspection.ContextLimit)
				} else {
					log.Printf("[ProxyServer] 上游返回上下文超限 (status=%d)，禁止故障转移并直接返回客户端",
						resp.StatusCode)
				}
			}
			upstreamResp = resp
			break
		}

		if retry, doneResp := p.handleAuthRetry(attempt, resp); retry {
			continue
		} else if doneResp != nil {
			upstreamResp = doneResp
			break
		}

		if !ShouldRetryUpstream(resp.StatusCode) {
			shouldFailover := resp.StatusCode == http.StatusForbidden ||
				p.lastInspection.FailureKind == "account_unavailable" ||
				p.lastInspection.FailureKind == "model_unsupported"
			if p.isAiChat && p.finalAccount != nil && shouldFailover && attempt < maxOfficialRetries {
				modelScoped := p.lastInspection.FailureKind == "model_unsupported" ||
					(resp.StatusCode == http.StatusForbidden && p.lastInspection.FailureKind != "account_unavailable")
				if nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount, modelScoped); nextAccount != nil && nextAccount.ID != p.finalAccount.ID {
					reasonSuffix := ""
					if p.lastInspection.FailureKind != "" {
						reasonSuffix = " (" + p.lastInspection.FailureKind + ")"
					}
					log.Printf("[ProxyServer] 账号 %s 遭遇 %d%s，切换接力至 %s",
						accountEmailOf(p.finalAccount), resp.StatusCode, reasonSuffix, nextAccount.Profile.Email)
					_ = resp.Body.Close()
					p.switchRelayAccount(nextAccount, nextRelayed)
					continue
				}
			}
			upstreamResp = resp
			break
		}

		if attempt >= maxOfficialRetries {
			upstreamResp = resp
			break
		}

		if p.handleRateLimitOrBackoffRetry(attempt, resp) {
			continue
		}
		upstreamResp = resp
		break
	}
	return upstreamResp, false
}

func (p *officialPipeline) applyUpstreamAuth(upstreamReq *http.Request) bool {
	s := p.server
	if !p.isAiChat && len(p.controlPlaneTokens) > 0 {
		upstreamReq.Header.Set("Authorization", "Bearer "+p.controlPlaneTokens[p.controlPlaneAuthIndex])
		return true
	}
	overrideToken := s.resolveUpstreamBearerToken(
		p.r.Context(), p.finalAccount, p.hostAccount, p.incomingToken, p.isAiChat && !p.relayDisabled, p.finalRelayed, p.tokenRefreshed,
	)
	if (p.relayDisabled || (p.isAiChat && p.finalAccount != nil)) && overrideToken == "" {
		statusCode, source := http.StatusBadGateway, "STUDIO_PROXY"
		message := "无法获取所选账号的上游凭据，已停止转发"
		if p.relayDisabled {
			message = "宿主未提供可用凭据，已停止转发"
		}
		if p.r.Context().Err() != nil {
			statusCode, source = 499, "REQUEST_CANCELLED"
			message = "客户端取消了请求"
		}
		p.attribution.StatusCode = statusCode
		p.recordFailure(statusCode, message, source)
		http.Error(p.w, message, statusCode)
		if p.isAiChat {
			s.activityRecorder().EmitTopologyEnd(p.reqID, p.modelID, time.Since(p.start).Milliseconds())
		}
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
	p.lastErr = doErr
	if p.r.Context().Err() != nil || attempt >= maxOfficialRetries {
		return false
	}
	if nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount); nextAccount != nil {
		p.switchRelayAccount(nextAccount, nextRelayed)
		return true
	}
	select {
	case <-p.r.Context().Done():
		return false
	case <-time.After(time.Duration(CalculateBackoffMs(attempt, 0, false)) * time.Millisecond):
	}
	return p.acquireInPlaceRetry()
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
				_ = resp.Body.Close()
				p.bodyBytes = strippedBody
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
				_ = resp.Body.Close()
				p.bodyBytes = sanitizedBody
				return true
			}
		}
	}
	return false
}

func (p *officialPipeline) recordAttemptErrorFeedback(resp *http.Response) {
	p.lastInspection = relayResponseInspection{}
	if resp.StatusCode < 400 {
		return
	}
	s := p.server
	inspection := inspectRelayResponse(resp)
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
	}
	if inspection.FailureKind == "account_unavailable" && p.finalAccount != nil && s.accountStore != nil {
		errMsg := inspection.Message
		if strings.TrimSpace(errMsg) == "" {
			errMsg = "账号服务已被封禁或暂停使用 (ToS Violation / Account Suspended)"
		}
		_ = s.accountStore.MarkAccountStatus(p.finalAccount.ID, model.AccountStatusError, &errMsg)
	}
	if p.isAiChat && resp.StatusCode == http.StatusTooManyRequests && p.finalAccount != nil &&
		inspection.FailureKind != "context_overflow" && inspection.FailureKind != "client_cancelled" &&
		inspection.FailureKind != "server_overloaded" {
		s.triggerQuotaRefreshOn429(p.finalAccount.ID, p.modelID, p.attemptStart)
	}
	if p.isAiChat && p.finalAccount != nil &&
		(inspection.FailureKind == "model_unsupported" ||
			(resp.StatusCode == http.StatusForbidden && inspection.FailureKind != "account_unavailable")) {
		s.emitQuotaRefresh(p.finalAccount.ID, p.attemptStart)
	}
}

func (p *officialPipeline) handleAuthRetry(attempt int, resp *http.Response) (retry bool, terminalResp *http.Response) {
	s := p.server
	if !p.isAiChat && resp.StatusCode == http.StatusForbidden {
		log.Printf("[ProxyServer] 控制面 403 path=%s auth_index=%d/%d account=%s",
			p.cleanPath, p.controlPlaneAuthIndex+1, len(p.controlPlaneTokens), p.accountEmail)
	}
	if !p.isAiChat && resp.StatusCode == http.StatusForbidden && p.controlPlaneAuthIndex+1 < len(p.controlPlaneTokens) {
		_ = resp.Body.Close()
		p.controlPlaneAuthIndex++
		return true, nil
	}

	if resp.StatusCode == http.StatusUnauthorized && attempt < maxOfficialRetries {
		if !p.isAiChat && p.controlPlaneAuthIndex+1 < len(p.controlPlaneTokens) {
			_ = resp.Body.Close()
			p.controlPlaneAuthIndex++
			log.Printf("[ProxyServer] 控制面 401 path=%s，切换候选 Token %d/%d",
				p.cleanPath, p.controlPlaneAuthIndex+1, len(p.controlPlaneTokens))
			return true, nil
		}
		if (!p.isAiChat && !p.relayDisabled) || (p.finalAccount != nil && !p.refreshedAccounts[p.finalAccount.ID]) {
			if p.isAiChat || p.relayDisabled {
				p.refreshedAccounts[p.finalAccount.ID] = true
			}
			if refreshedAcc, ok := s.recoverFromUnauthorized(p.r.Context(), p.finalAccount, !p.isAiChat && !p.relayDisabled); ok {
				if p.isAiChat && p.relayEnabled {
					if decision := p.selectPoolRetry(nil); decision != nil {
						p.tokenRefreshed = decision.SelectedAccount.ID == refreshedAcc.ID
						if p.tokenRefreshed {
							decision.SelectedAccount.Tokens = refreshedAcc.Tokens
						}
						p.onRelayDecision(decision)
						_ = resp.Body.Close()
						p.finalAccount, p.finalRelayed = decision.SelectedAccount, decision.IsRelayed
						return true, nil
					}
				}
				if p.isAiChat && !p.acquireInPlaceRetry() {
					return false, resp
				}
				_ = resp.Body.Close()
				p.finalAccount = refreshedAcc
				p.tokenRefreshed = true
				if !p.isAiChat && p.controlPlaneAuthIndex < len(p.controlPlaneTokens) {
					if refreshedToken := s.ensureAccountAccessToken(p.r.Context(), refreshedAcc, false); refreshedToken != "" {
						p.controlPlaneTokens[p.controlPlaneAuthIndex] = refreshedToken
					}
				}
				return true, nil
			}
		}
		if p.isAiChat {
			if nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount); nextAccount != nil && (p.finalAccount == nil || nextAccount.ID != p.finalAccount.ID) {
				_ = resp.Body.Close()
				p.switchRelayAccount(nextAccount, nextRelayed)
				return true, nil
			}
		}
	}
	return false, nil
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
		select {
		case <-p.r.Context().Done():
			_ = resp.Body.Close()
			return false
		case <-time.After(time.Duration(backoffMs) * time.Millisecond):
		}
		if !p.acquireInPlaceRetry() {
			return false
		}
		_ = resp.Body.Close()
		return true
	}

	if p.shouldMicroWaitToPreserveCache(resp, retryAfterMs) {
		p.cachePreservingWaitUsed = true
		waitMs := min(retryAfterMs+cachePreserveJitterMs, maxInPlaceBackoffMs)
		log.Printf("[ProxyServer] 账号 %s 命中高上下文短时限流 (context_chars=%d, retry_after=%dms)，原地微等 %dms 以保护 Prompt Cache",
			accountEmailOf(p.finalAccount), p.contextWeights.TotalLen(), retryAfterMs, waitMs)
		select {
		case <-p.r.Context().Done():
			_ = resp.Body.Close()
			return false
		case <-time.After(time.Duration(waitMs) * time.Millisecond):
		}
		if p.acquireInPlaceRetry() {
			_ = resp.Body.Close()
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
		_ = resp.Body.Close()
		p.switchRelayAccount(nextAccount, nextRelayed)
		return true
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

	backoffMs := CalculateBackoffMs(attempt, retryAfterMs, hasRetryAfter)
	log.Printf("[ProxyServer] 上游返回 %d，%dms 后原地重试 (第 %d/%d 次)",
		resp.StatusCode, backoffMs, attempt+1, maxOfficialRetries)
	select {
	case <-p.r.Context().Done():
		_ = resp.Body.Close()
		return false
	case <-time.After(time.Duration(backoffMs) * time.Millisecond):
	}
	if !p.acquireInPlaceRetry() {
		return false
	}
	_ = resp.Body.Close()
	return true
}

func (p *officialPipeline) writeNoUpstreamResponse() {
	msg := "上游服务不可达"
	statusCode := http.StatusBadGateway
	errorSource := "UPSTREAM_TRANSPORT"
	if p.r.Context().Err() != nil {
		msg = "客户端取消了请求"
		statusCode = 499
		errorSource = "REQUEST_CANCELLED"
	} else if p.lastErr != nil {
		msg += ": " + p.lastErr.Error()
	}
	p.attribution.StatusCode = statusCode
	log.Printf("[ProxyServer] 上游请求转发异常: %v (lastStatus=%d)", requestLogValue(p.r, p.lastErr), p.lastStatusCode)
	http.Error(p.w, msg, statusCode)
	if p.lastErr == nil && p.r.Context().Err() == nil {
		errorSource = "STUDIO_PROXY"
	}
	p.recordFailure(statusCode, msg, errorSource)
	if p.isAiChat {
		p.server.activityRecorder().EmitTopologyEnd(p.reqID, p.modelID, time.Since(p.start).Milliseconds())
	}
}

func (p *officialPipeline) deliverAndRecord(upstreamResp *http.Response) {
	s := p.server
	p.attribution.StatusCode = upstreamResp.StatusCode
	p.publishAttribution()

	if p.isAiChat && upstreamResp.StatusCode == http.StatusUnauthorized && p.finalAccount != nil {
		s.emitQuotaRefresh(p.finalAccount.ID, p.attemptStart)
	}
	if upstreamResp.StatusCode < 400 {
		p.terminalPhase = model.PhaseCompleted
	}
	if p.isAiChat && upstreamResp.StatusCode == http.StatusTooManyRequests && p.finalAccount != nil {
		switch p.lastInspection.FailureKind {
		case "quota_exhausted":
			log.Printf("[ProxyServer] 账号 %s 遭遇 429 配额耗尽 (quota_exhausted)", p.finalAccount.Profile.Email)
		case "rate_limited":
			if p.lastInspection.RetryAfterMs > 0 {
				log.Printf("[ProxyServer] 账号 %s 遭遇 429 短时限流 (rate_limited, retry_after=%dms)，已触发冷却", p.finalAccount.Profile.Email, p.lastInspection.RetryAfterMs)
			} else {
				log.Printf("[ProxyServer] 账号 %s 遭遇 429 短时限流 (rate_limited)，已触发冷却", p.finalAccount.Profile.Email)
			}
		case "context_overflow":
			// 上下文超限由请求体触发，不记录限流冷却日志
		default:
			log.Printf("[ProxyServer] 账号 %s 遭遇 429 限流，已标记冷却", p.finalAccount.Profile.Email)
		}
	}

	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			p.w.Header().Add(k, v)
		}
	}
	p.w.WriteHeader(upstreamResp.StatusCode)

	contentType := strings.ToLower(upstreamResp.Header.Get("Content-Type"))
	isStreaming := strings.Contains(contentType, "event-stream") ||
		(upstreamResp.StatusCode < 400 && IsGenerationPath(p.cleanPath) && strings.Contains(strings.ToLower(p.cleanPath), "stream"))

	var recordedTTFT int64
	var errorCapture *officialErrorCapture
	var upstreamBody io.Reader = upstreamResp.Body
	if p.isAiChat && s.activityStore != nil && upstreamResp.StatusCode >= 400 {
		errorCapture = &officialErrorCapture{reader: upstreamBody}
		upstreamBody = errorCapture
	}
	responseBody := &responseTransportReader{Reader: upstreamBody}
	if isStreaming {
		var onContext func(int64)
		if p.isAiChat && s.inFlightRegistry != nil {
			onContext = func(ctxTokens int64) {
				s.inFlightRegistry.SetContextTokens(p.reqID, ctxTokens)
			}
		}
		p.metrics, p.responseErr = StreamSSEThroughWithHooks(p.w, responseBody, p.start, StreamSSEHooks{
			OnChunk:    s.newStreamChunkCallback(p.reqID, p.modelID, p.start, p.isAiChat, &recordedTTFT),
			OnContext:  onContext,
			OnActivity: s.newStreamActivityCallback(p.reqID, p.isAiChat),
			OnModel:    []func(string){p.onResponseModel},
		})
	} else {
		p.metrics, p.responseErr = copyResponseWithUsageObservation(p.w, responseBody, p.onResponseModel)
	}
	if upstreamResp.StatusCode >= 400 && errors.Is(p.responseErr, errIncompleteSSE) {
		p.responseErr = nil
	}
	p.responseFailed = p.metrics != nil && p.metrics.ResponseError
	if p.isAiChat && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && p.metrics != nil {
		s.thoughtSignatures.RecordIssued(p.thoughtScopeKey, p.metrics.ThoughtSignatures)
	}

	duration := time.Since(p.start).Milliseconds()
	terminalFailureKind := p.lastInspection.FailureKind
	if p.r.Context().Err() != nil || upstreamResp.StatusCode == 499 {
		terminalFailureKind = "client_cancelled"
	} else if p.responseErr != nil {
		if responseBody.errorSource(p.responseErr) == "UPSTREAM_TRANSPORT" {
			terminalFailureKind = "upstream_transport"
		} else {
			terminalFailureKind = "downstream_error"
		}
	}

	shouldRecordLog := p.isAiChat || (s.configStore != nil && s.configStore.Get().CollectNonChatLogs)
	if s.activityStore != nil && shouldRecordLog {
		errMsg, errSrc := "", ""
		if upstreamResp.StatusCode >= 400 {
			errMsg = fmt.Sprintf("上游返回状态码 %d", upstreamResp.StatusCode)
			if errorCapture != nil && p.r.Context().Err() == nil {
				if summary := errorCapture.message(); summary != "" {
					errMsg = summary
				} else if p.lastInspection.FailureKind == "context_overflow" {
					if p.lastInspection.ContextLimit > 0 {
						errMsg = fmt.Sprintf("请求上下文长度超出模型限制 (%d tokens)", p.lastInspection.ContextLimit)
					} else {
						errMsg = "请求上下文长度超出模型限制"
					}
				} else if p.lastInspection.FailureKind == "quota_exhausted" {
					errMsg = "当前账号配额已耗尽 (quota_exhausted)"
				} else if p.lastInspection.FailureKind == "rate_limited" {
					errMsg = "上游触发短时限流 (rate_limited)"
				} else if p.lastInspection.FailureKind == "server_overloaded" {
					errMsg = "上游模型算力暂时不足 (server_overloaded)"
				} else if p.lastInspection.FailureKind == "model_unsupported" {
					errMsg = "当前账号暂不支持所选模型或思考档位 (model_unsupported)"
				}
			}
			errSrc = "UPSTREAM_RESPONSE"
		}
		responseErrorSource, responseErrorMessage := "", ""
		if p.responseErr != nil {
			responseErrorSource = responseBody.errorSource(p.responseErr)
			responseErrorMessage = p.responseErr.Error()
		} else if p.responseFailed {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游响应包含错误"
			if isStreaming {
				responseErrorMessage = "上游流返回错误事件"
			}
		}

		var loggedStrategy model.AccountSelectionStrategy
		if p.isAiChat {
			loggedStrategy = p.routingStrategy
		}
		requestSucceeded := upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 400 && !p.responseFailed && p.responseErr == nil && p.r.Context().Err() == nil
		s.activityRecorder().RecordTerminal(terminalActivityParams{
			ReqID:               p.reqID,
			Request:             p.r,
			Path:                p.cleanPath,
			BodyBytes:           p.bodyBytes,
			Start:               p.start,
			DurationMs:          duration,
			Session:             p.sess,
			ModelID:             p.modelID,
			PricingModelID:      p.modelID,
			AccountID:           p.accountID,
			AccountEmail:        p.accountEmail,
			HostAccountEmail:    p.dCtx.HostAccountEmail,
			IsOfficial:          true,
			IsRelayed:           p.isRelayed,
			RoutingStrategy:     loggedStrategy,
			Attribution:         p.attribution,
			StatusCode:          upstreamResp.StatusCode,
			Metrics:             p.metrics,
			UsageComplete:       p.upstreamAttempts == 1 && p.responseErr == nil && upstreamResp.StatusCode < 400 && p.r.Context().Err() == nil,
			RequestSucceeded:    requestSucceeded,
			RecordedTTFT:        recordedTTFT,
			RetryCount:          max(0, p.upstreamAttempts-1),
			ContextWeights:      p.contextWeights,
			ContextProfile:      s.ResolveModelContextProfile(p.attribution.UpstreamModelID, p.attribution.RuntimeModelID, p.attribution.ResponseModelID, p.attribution.RequestedModelID, p.modelID),
			ErrorMessage:        errMsg,
			ErrorSource:         errSrc,
			ResponseErrorSource: responseErrorSource,
			ResponseErrorMsg:    responseErrorMessage,
			FailureKind:         terminalFailureKind,
			ContextLimitTokens:  p.lastInspection.ContextLimit,
			RetryAfterMs:        p.lastInspection.RetryAfterMs,
		})
	}

	p.finalAttempt.Complete(&model.RelayResult{
		StatusCode:  upstreamResp.StatusCode,
		DurationMs:  time.Since(p.attemptStart).Milliseconds(),
		IsSuccess:   upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && !p.responseFailed && p.responseErr == nil && p.r.Context().Err() == nil,
		FailureKind: terminalFailureKind,
	})

	if p.isAiChat {
		s.activityRecorder().EmitTopologyEnd(p.reqID, p.modelID, duration)
	}
}
