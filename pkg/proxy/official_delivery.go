package proxy

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

func (p *officialPipeline) writeNoUpstreamResponse() {
	msg := "上游服务不可达"
	statusCode := http.StatusBadGateway
	errorSource := model.ErrorSourceUpstreamTransport
	if p.lastErr != nil {
		var diag pool.PreflightDiagnosis
		if p.isAiChat && !p.relayDisabled && p.server.accountPool != nil {
			diag = p.server.accountPool.DiagnosePreflight(pool.ResolveModelFamily(p.modelID), p.modelID)
		}
		msg = formatOfficialUpstreamTransportError(p.lastErr, p.modelID, diag)
	}
	log.Printf("[ProxyServer] 上游请求转发异常: %v (lastStatus=%d)", requestLogValue(p.r, p.lastErr), p.lastStatusCode)
	if p.lastErr == nil {
		errorSource = model.ErrorSourceStudioProxy
	} else if p.r.Context().Err() == nil && network.UsesGlobalOutboundRoute(p.finalAccount) {
		if kind, ok := network.ClassifyUpstreamError(p.lastErr); ok {
			p.server.emitUpstreamHealthSignal(UpstreamHealthSignal{
				Healthy:     false,
				Kind:        kind,
				Source:      "proxy_request",
				Message:     p.lastErr.Error(),
				GlobalRoute: true,
			})
		}
	}
	p.abortBeforeDelivery(statusCode, msg, errorSource)
}

// terminalActivity 只填充请求本身的字段。预检拒绝尚无上游账号，重试与用量由实际执行路径补充。
func (p *officialPipeline) terminalActivity(reqID string, statusCode int, durationMs int64) terminalActivityParams {
	return terminalActivityParams{
		ReqID:            reqID,
		Request:          p.r,
		Path:             p.cleanPath,
		BodyBytes:        p.bodyBytes,
		Start:            p.start,
		DurationMs:       durationMs,
		Session:          p.sess,
		ModelID:          p.modelID,
		HostAccountEmail: p.dCtx.HostAccountEmail,
		IsOfficial:       true,
		Attribution:      p.attribution,
		StatusCode:       statusCode,
	}
}

func (p *officialPipeline) abortBeforeDelivery(statusCode int, msg, errorSource string) {
	if p.r.Context().Err() != nil {
		statusCode, msg, errorSource = model.StatusClientClosedRequest, "客户端取消了请求", model.ErrorSourceRequestCancelled
	}
	p.attribution.StatusCode = statusCode
	http.Error(p.w, msg, statusCode)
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
		if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && network.UsesGlobalOutboundRoute(p.finalAccount) {
			s.emitUpstreamHealthSignal(UpstreamHealthSignal{
				Healthy:     true,
				Kind:        model.UpstreamHealthHealthy,
				Source:      "proxy_request",
				GlobalRoute: true,
			})
		}
	}
	if p.isAiChat && upstreamResp.StatusCode == http.StatusTooManyRequests && p.finalAccount != nil {
		switch p.lastInspection.FailureKind {
		case model.RelayFailureQuotaExhausted:
			log.Printf("[ProxyServer] 账号 %s 遭遇 429 配额耗尽 (quota_exhausted)", p.finalAccount.Profile.Email)
		case model.RelayFailureRateLimited:
			if p.lastInspection.RetryAfterMs > 0 {
				log.Printf("[ProxyServer] 账号 %s 遭遇 429 短时限流 (rate_limited, retry_after=%dms)，已触发冷却", p.finalAccount.Profile.Email, p.lastInspection.RetryAfterMs)
			} else {
				log.Printf("[ProxyServer] 账号 %s 遭遇 429 短时限流 (rate_limited)，已触发冷却", p.finalAccount.Profile.Email)
			}
		case model.RelayFailureContextOverflow:
			// 上下文超限由请求体触发，不记录限流冷却日志
		default:
			log.Printf("[ProxyServer] 账号 %s 遭遇 429 限流，已标记冷却", p.finalAccount.Profile.Email)
		}
	}

	copyUpstreamResponseHeaders(p.w.Header(), upstreamResp.Header)
	p.w.WriteHeader(upstreamResp.StatusCode)

	contentType := strings.ToLower(upstreamResp.Header.Get("Content-Type"))
	isStreaming := strings.Contains(contentType, "event-stream") ||
		(upstreamResp.StatusCode < 400 && requestctx.IsGenerationPath(p.cleanPath) && strings.Contains(strings.ToLower(p.cleanPath), "stream"))

	var recordedTTFT int64
	var errorCapture *officialErrorCapture
	var upstreamBody io.Reader = upstreamResp.Body
	if p.isAiChat && s.activityStore != nil && upstreamResp.StatusCode >= 400 {
		errorCapture = &officialErrorCapture{reader: upstreamBody}
		upstreamBody = errorCapture
	}
	responseBody := &responseTransportReader{Reader: upstreamBody}
	if isStreaming {
		baseOnChunk := s.newStreamChunkCallback(p.reqID, p.modelID, p.start, p.isAiChat, &recordedTTFT)
		p.metrics, p.responseErr = sse.StreamSSEThroughWithHooks(p.w, responseBody, p.start, sse.StreamSSEHooks{
			OnChunk: func(tokens int, isFirst bool) {
				if isFirst && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
					p.finalAttempt.ConfirmStreamProgress()
				}
				if baseOnChunk != nil {
					baseOnChunk(tokens, isFirst)
				}
			},
			OnContext:  s.newStreamContextCallback(p.reqID, p.isAiChat),
			OnActivity: s.newStreamActivityCallback(p.reqID, p.isAiChat),
			OnModel:    []func(string){p.onResponseModel},
		})
	} else {
		p.metrics, p.responseErr = sse.CopyResponseWithUsageObservation(p.w, responseBody, p.onResponseModel)
	}
	if upstreamResp.StatusCode >= 400 && errors.Is(p.responseErr, sse.ErrIncompleteSSE) {
		p.responseErr = nil
	}
	p.responseFailed = p.metrics != nil && p.metrics.ResponseError
	if p.isAiChat && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && p.metrics != nil {
		s.thoughtSignatures.RecordIssued(p.thoughtScopeKey, p.metrics.ThoughtSignatures)
	}

	p.settleDelivery(upstreamResp.StatusCode, responseBody, errorCapture, recordedTTFT, isStreaming)
}

func (p *officialPipeline) settleDelivery(statusCode int, responseBody *responseTransportReader, errorCapture *officialErrorCapture, recordedTTFT int64, isStreaming bool) {
	s := p.server
	duration := time.Since(p.start).Milliseconds()
	terminalFailureKind := p.lastInspection.FailureKind
	if p.r.Context().Err() != nil || statusCode == model.StatusClientClosedRequest {
		// 下游可能已经收到响应头；仅修正日志、在途状态和结算，不重写 HTTP 响应。
		statusCode, p.attribution.StatusCode = model.StatusClientClosedRequest, model.StatusClientClosedRequest
		p.terminalPhase = model.PhaseCancelled
		terminalFailureKind = model.RelayFailureClientCancelled
	} else if p.responseErr != nil {
		if responseBody.errorSource(p.responseErr) == model.ErrorSourceUpstreamTransport {
			terminalFailureKind = model.RelayFailureUpstreamTransport
			if p.isAiChat {
				evictClientIdleConnections(s.generationHTTPClient(p.finalAccount))
			} else {
				evictClientIdleConnections(s.apiHTTPClient(p.finalAccount))
			}
		} else {
			terminalFailureKind = model.RelayFailureDownstreamError
		}
	}

	shouldRecordLog := p.isAiChat || s.collectNonChatLogsEnabled()
	if s.activityStore != nil && shouldRecordLog {
		errMsg, errSrc := p.deliveryError(statusCode, errorCapture)
		responseErrorSource, responseErrorMessage := "", ""
		if p.responseErr != nil {
			responseErrorSource = responseBody.errorSource(p.responseErr)
			responseErrorMessage = p.responseErr.Error()
			if responseErrorSource == model.ErrorSourceUpstreamTransport && p.r.Context().Err() == nil {
				responseErrorMessage = formatOfficialStreamTransportError(p.responseErr)
			}
		} else if p.responseFailed {
			responseErrorSource = model.ErrorSourceUpstreamResponse
			responseErrorMessage = "上游响应包含错误"
			if isStreaming {
				responseErrorMessage = "上游流返回错误事件"
			}
		}

		var loggedStrategy model.AccountSelectionStrategy
		if p.isAiChat {
			loggedStrategy = p.routingStrategy
		}
		requestSucceeded := statusCode >= 200 && statusCode < 400 && !p.responseFailed && p.responseErr == nil && p.r.Context().Err() == nil
		params := p.terminalActivity(p.reqID, statusCode, duration)
		params.PricingModelID = p.modelID
		params.AccountID = p.accountID
		params.AccountEmail = p.accountEmail
		params.IsRelayed = p.isRelayed
		params.RoutingStrategy = loggedStrategy
		params.Metrics = p.metrics
		params.UsageComplete = p.upstreamAttempts == 1 && p.responseErr == nil && statusCode < 400 && p.r.Context().Err() == nil
		params.RequestSucceeded = requestSucceeded
		params.RecordedTTFT = recordedTTFT
		params.RetryCount = max(0, p.upstreamAttempts-1)
		params.ContextWeights = p.contextWeights
		params.ContextProfile = s.ResolveModelContextProfile(p.attribution.UpstreamModelID, p.attribution.RuntimeModelID, p.attribution.ResponseModelID, p.attribution.RequestedModelID, p.modelID)
		params.ErrorMessage = errMsg
		params.ErrorSource = errSrc
		params.ResponseErrorSource = responseErrorSource
		params.ResponseErrorMsg = responseErrorMessage
		params.FailureKind = terminalFailureKind
		params.ContextLimitTokens = p.lastInspection.ContextLimit
		params.RetryAfterMs = p.lastInspection.RetryAfterMs
		s.activityRecorder().RecordTerminal(params)
	}

	p.finalAttempt.Complete(&model.RelayResult{
		StatusCode:  statusCode,
		DurationMs:  time.Since(p.attemptStart).Milliseconds(),
		IsSuccess:   statusCode >= 200 && statusCode < 300 && !p.responseFailed && p.responseErr == nil && p.r.Context().Err() == nil,
		FailureKind: terminalFailureKind,
	})

	if p.isAiChat {
		s.activityRecorder().EmitTopologyEnd(p.reqID, p.modelID, duration)
	}
}

func (p *officialPipeline) deliveryError(statusCode int, errorCapture *officialErrorCapture) (string, string) {
	if p.r.Context().Err() != nil {
		return "客户端取消了请求", model.ErrorSourceRequestCancelled
	}
	errMsg, errSrc := "", ""
	if statusCode >= 400 {
		errMsg = fmt.Sprintf("上游返回状态码 %d", statusCode)
		if errorCapture != nil && p.r.Context().Err() == nil {
			if summary := errorCapture.message(); summary != "" {
				errMsg = summary
			} else if p.lastInspection.FailureKind == model.RelayFailureContextOverflow {
				if p.lastInspection.ContextLimit > 0 {
					errMsg = fmt.Sprintf("请求上下文长度超出模型限制 (%d tokens)", p.lastInspection.ContextLimit)
				} else {
					errMsg = "请求上下文长度超出模型限制"
				}
			} else if p.lastInspection.FailureKind == model.RelayFailureQuotaExhausted {
				errMsg = "当前账号配额已耗尽 (quota_exhausted)"
			} else if p.lastInspection.FailureKind == model.RelayFailureRateLimited {
				errMsg = "上游触发短时限流 (rate_limited)"
			} else if p.lastInspection.FailureKind == model.RelayFailureServerOverloaded {
				errMsg = "上游模型算力暂时不足 (server_overloaded)"
			} else if p.lastInspection.FailureKind == model.RelayFailureModelUnsupported {
				errMsg = "当前账号暂不支持所选模型或思考档位 (model_unsupported)"
			}
		}
		errSrc = model.ErrorSourceUpstreamResponse
	}
	return errMsg, errSrc
}
