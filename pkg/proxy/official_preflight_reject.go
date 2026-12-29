package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
)

func (p *officialPipeline) handlePreflightRejected() {
	s := p.server
	family := pool.ResolveModelFamily(p.modelID)
	familyName := family
	if familyName == "" {
		familyName = "Gemini"
	} else {
		familyName = strings.ToUpper(familyName[:1]) + familyName[1:]
	}
	diag := s.accountPool.DiagnosePreflight(family, p.modelID)
	reason := diag.Reason
	thresholds := p.relayCfg.QuotaThresholds()
	errorMessage := formatPreflightErrorMessage(diag, familyName, p.modelID, thresholds)
	errorSource := resolvePreflightErrorSource(diag)
	log.Printf("[ProxyServer] 预检拦截: 账号池无法为 [%s] 分配可用账号 (原因=%s): %s", familyName, reason, errorMessage)

	recorder := s.activityRecorder()
	preReqID := s.nextRequestID()
	if s.inFlightRegistry != nil {
		preReqID = s.inFlightRegistry.RegisterSessionWithParams(inflight.RegisterSessionParams{
			Request:     p.r,
			SessionID:   p.sess.SessionID,
			Host:        p.sess.ClientSource,
			ModelName:   p.modelID,
			IsSubagent:  p.sess.IsSubagent,
			IsOfficial:  true,
			Attribution: p.attribution,
		})
	}
	recorder.RecordPending(preReqID, p.r, p.cleanPath, p.sess, p.modelID, p.start.UnixMilli(), true, nil)

	statusCode := p.writePreflightRejection(reason, errorMessage)

	if s.inFlightRegistry != nil {
		p.attribution.StatusCode = statusCode
		s.inFlightRegistry.UpdateAttribution(preReqID, "", "", true, p.attribution)
		s.inFlightRegistry.FailSession(preReqID, model.PhaseFailed)
	}

	params := p.terminalActivity(preReqID, statusCode, time.Since(p.start).Milliseconds())
	params.RoutingStrategy = p.routingStrategy
	params.ErrorMessage = errorMessage
	params.ErrorSource = errorSource
	recorder.RecordFailure(params)
	recorder.EmitTopologyEnd(preReqID, p.modelID, time.Since(p.start).Milliseconds())
}

func resolvePreflightErrorSource(diag pool.PreflightDiagnosis) string {
	if diag.Reason == model.PreflightNoAccountReasonAllCircuitBroken {
		if diag.BreakerTransportInduced {
			return model.ErrorSourceUpstreamTransport
		}
		return model.ErrorSourceUpstreamResponse
	}
	return "ACCOUNT_POOL_PREFLIGHT"
}

func formatPreflightSubject(diag pool.PreflightDiagnosis, familyName, modelID string) string {
	if modelID != "" && diag.ModelSupportedAccounts > 0 {
		return fmt.Sprintf("账号池内支持 %s 的 %d 个账号", modelID, diag.ModelSupportedAccounts)
	}
	return fmt.Sprintf("账号池内支持 %s 的可用账号", familyName)
}

func formatPreflightMultiAccount(diag pool.PreflightDiagnosis) bool {
	if diag.ModelSupportedAccounts > 0 {
		return diag.ModelSupportedAccounts > 1
	}
	return diag.TotalUsableAccounts > 1
}

func formatPreflightErrorMessage(diag pool.PreflightDiagnosis, familyName, modelID string, thresholds model.QuotaThresholds) string {
	subject := formatPreflightSubject(diag, familyName, modelID)
	multi := formatPreflightMultiAccount(diag)
	switch diag.Reason {
	case model.PreflightNoAccountReasonNoAccounts:
		return fmt.Sprintf("账号池内没有可用于 %s 的有效账号，请先添加或重新登录。", familyName)
	case model.PreflightNoAccountReasonClaudeRestricted:
		return "账号池内所有账号的 Claude 权限均被上游限制，请检查账号状态。"
	case model.PreflightNoAccountReasonModelUnsupported:
		target := modelID
		if target == "" {
			target = familyName
		}
		return fmt.Sprintf("账号池内没有支持 %s 的账号，请切换模型或刷新额度。", target)
	case model.PreflightNoAccountReasonAllTrulyExhausted:
		return fmt.Sprintf("%s额度已耗尽，请等待重置或刷新额度。", subject)
	case model.PreflightNoAccountReasonAllRateLimited:
		if multi {
			return fmt.Sprintf("%s均被上游 429 限流冷却，请稍后重试。", subject)
		}
		return fmt.Sprintf("%s被上游 429 限流冷却，请稍后重试。", subject)
	case model.PreflightNoAccountReasonAllCircuitBroken:
		if diag.BreakerTransportInduced {
			return fmt.Sprintf("%s连接上游连续断开，熔断保护中，请检查网络或代理后重试。", subject)
		}
		target := modelID
		if target == "" {
			target = familyName
		}
		return fmt.Sprintf("上游针对 %s 连续返回服务异常，熔断保护中，请稍后重试。", target)
	case model.PreflightNoAccountReasonAllBelowThreshold:
		return formatBelowThresholdMessage(diag, familyName, modelID, thresholds)
	default:
		return fmt.Sprintf("账号池内暂无符合 %s 调度条件的账号，请检查账号状态或刷新额度。", familyName)
	}
}

func formatBelowThresholdMessage(diag pool.PreflightDiagnosis, familyName, modelID string, thresholds model.QuotaThresholds) string {
	subject := formatPreflightSubject(diag, familyName, modelID)
	all := ""
	if formatPreflightMultiAccount(diag) {
		all = "都"
	}
	five, weekly := thresholds.FiveHour, thresholds.Weekly
	var desc string
	switch diag.BelowThresholdScope {
	case pool.LowQuotaScopeFiveHour:
		desc = fmt.Sprintf("5 小时额度%s未超过 %d%% 阈值", all, five)
	case pool.LowQuotaScopeWeekly:
		desc = fmt.Sprintf("周额度%s未超过 %d%% 阈值", all, weekly)
	case pool.LowQuotaScopeBoth:
		desc = fmt.Sprintf("5 小时额度未超过 %d%% 且周额度未超过 %d%%", five, weekly)
	default:
		desc = fmt.Sprintf("5 小时额度未超过 %d%% 或周额度未超过 %d%%", five, weekly)
	}
	return fmt.Sprintf("%s，%s，请检查。", subject, desc)
}

func (p *officialPipeline) writePreflightRejection(reason, errorMessage string) int {
	isStreaming := strings.Contains(p.r.Header.Get(model.HeaderAccept), model.ContentTypeEventStream) ||
		strings.Contains(p.cleanPath, "streamGenerateContent")

	statusCode := http.StatusTooManyRequests
	category := "resource_exhausted"
	rpcStatus := "RESOURCE_EXHAUSTED"
	retryablePreflight := false
	var retryWait time.Duration
	switch reason {
	case model.PreflightNoAccountReasonAllCircuitBroken:
		statusCode = http.StatusServiceUnavailable
		category = "service_unavailable"
		rpcStatus = "UNAVAILABLE"
		retryablePreflight = true
		retryWait = p.server.accountPool.TransientRateLimitWait(p.dCtx)
	case model.PreflightNoAccountReasonAllRateLimited:
		retryWait = p.server.accountPool.TransientRateLimitWait(p.dCtx)
		if retryWait > 0 {
			retryablePreflight = true
		}
	}

	// 瞬时可恢复的熔断/短时冷却返回真实 HTTP 503/429，不伪装成 HTTP 200 模型回复，
	// 避免直接终结正在运行的 Agent 长会话，交由客户端原生退避重试接管。
	if isStreaming && !p.dCtx.IsAuxiliaryTask && !retryablePreflight {
		p.w.Header().Set(model.HeaderContentType, model.ContentTypeEventStreamUTF8)
		p.w.Header().Set(model.HeaderCacheControl, "no-cache")
		p.w.Header().Set(model.HeaderXAccelBuffering, "no")
		p.w.WriteHeader(http.StatusOK)
		// Cloud Code 逐帧按 protobuf JSON 解析，不能混入 OpenAI 的 [DONE] 标记。
		// 池内确定无合格账号是终态错误：不能复用 429/RESOURCE_EXHAUSTED，
		// 否则客户端会把每次拒绝都当成可恢复的额度错误并连续重发。
		encoder := codec.NewGeminiStreamEncoder(codec.IsCloudCodeEnvelope(p.r.URL.Path) || codec.IsCloudCodeEnvelope(p.cleanPath))
		for _, frame := range encoder.Encode(codec.NeutralChunk{
			Kind: codec.NeutralChunkError, ErrMessage: errorMessage, ErrStatus: http.StatusPreconditionFailed,
		}) {
			_, _ = io.WriteString(p.w, frame)
		}
		if f, ok := p.w.(http.Flusher); ok {
			f.Flush()
		}
	} else {
		p.w.Header().Set(model.HeaderContentType, model.ContentTypeJSONUTF8)
		if retryablePreflight {
			retryAfterSec := int((retryWait + time.Second - 1) / time.Second)
			retryAfterSec = min(max(retryAfterSec, minPreflightRetryAfterSec), maxPreflightRetryAfterSec)
			p.w.Header().Set(model.HeaderRetryAfter, fmt.Sprintf("%d", retryAfterSec))
		}
		p.w.WriteHeader(statusCode)
		_ = json.NewEncoder(p.w).Encode(gatewayErrorEnvelope{Error: gatewayErrorDetail{
			Code: statusCode, Status: rpcStatus, Category: category, Message: errorMessage,
		}})
	}
	return statusCode
}
