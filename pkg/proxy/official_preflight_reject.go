package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
)

func (p *officialPipeline) handlePreflightRejected() {
	s := p.server
	family := pool.ResolveModelFamily(p.modelID)
	familyName := family
	if pool.ResolveQuotaFamily(p.modelID) == model.QuotaGroupGeminiArgon {
		familyName = "Gemini Argon"
	}
	if familyName == "" {
		familyName = "Gemini"
	} else {
		familyName = strings.ToUpper(familyName[:1]) + familyName[1:]
	}
	diag := s.accountPool.DiagnosePreflight(family, p.modelID)
	reason := diag.Reason
	threshold := 5
	if p.relayCfg.CandidateMinPercent >= 1 {
		threshold = p.relayCfg.CandidateMinPercent
	}
	errorMessage := formatPreflightErrorMessage(diag, familyName, p.modelID, threshold)
	errorSource := resolvePreflightErrorSource(diag)
	log.Printf("[ProxyServer] 预检拦截: 账号池无法为 [%s] 分配可用账号 (原因=%s): %s", familyName, reason, errorMessage)

	recorder := s.activityRecorder()
	preReqID := fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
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

	recorder.RecordFailure(terminalActivityParams{
		ReqID:            preReqID,
		Request:          p.r,
		Path:             p.cleanPath,
		BodyBytes:        p.bodyBytes,
		Start:            p.start,
		DurationMs:       time.Since(p.start).Milliseconds(),
		Session:          p.sess,
		ModelID:          p.modelID,
		HostAccountEmail: p.dCtx.HostAccountEmail,
		IsOfficial:       true,
		IsRelayed:        false,
		RoutingStrategy:  p.routingStrategy,
		Attribution:      p.attribution,
		StatusCode:       statusCode,
		ErrorMessage:     errorMessage,
		ErrorSource:      errorSource,
	})
	recorder.EmitTopologyEnd(preReqID, p.modelID, time.Since(p.start).Milliseconds())
}

func resolvePreflightErrorSource(diag pool.PreflightDiagnosis) string {
	if diag.Reason == model.PreflightNoAccountReasonAllCircuitBroken {
		if diag.BreakerTransportInduced {
			return "UPSTREAM_TRANSPORT"
		}
		return "UPSTREAM_RESPONSE"
	}
	return "ACCOUNT_POOL_PREFLIGHT"
}

func formatPreflightModelScopeNote(diag pool.PreflightDiagnosis, modelID string) string {
	unsupported := diag.TotalUsableAccounts - diag.ModelSupportedAccounts
	if modelID == "" || diag.ModelSupportedAccounts <= 0 || unsupported <= 0 {
		return ""
	}
	return fmt.Sprintf("（池内仅 %d 个账号拥有模型 %s 权限，其余 %d 个账号不支持此模型）",
		diag.ModelSupportedAccounts, modelID, unsupported)
}

func formatPreflightErrorMessage(diag pool.PreflightDiagnosis, familyName, modelID string, threshold int) string {
	scopeNote := formatPreflightModelScopeNote(diag, modelID)
	switch diag.Reason {
	case model.PreflightNoAccountReasonNoAccounts:
		return fmt.Sprintf("账号池中没有可用于 %s 的有效账号，请先添加或重新登录账号。", familyName)
	case model.PreflightNoAccountReasonClaudeRestricted:
		return "池内所有账号的 Claude 访问权限均被上游限制，已停止重试（非 Studio 故障）。"
	case model.PreflightNoAccountReasonModelUnsupported:
		return fmt.Sprintf("账号池中没有拥有模型 %s 权限的账号（如套餐等级不支持或权限未同步），请切换模型或刷新账号额度。", modelID)
	case model.PreflightNoAccountReasonAllTrulyExhausted:
		return fmt.Sprintf("支持 %s 的可用账号官方额度已耗尽%s，已停止重试。若页面仍显示有余量，请刷新额度同步最新状态。", familyName, scopeNote)
	case model.PreflightNoAccountReasonAllRateLimited:
		return fmt.Sprintf("支持 %s 的可用账号当前均处于 Google 官方 429 限流冷却中%s，请稍后重试（非 Studio 故障）。", familyName, scopeNote)
	case model.PreflightNoAccountReasonAllCircuitBroken:
		if diag.BreakerTransportInduced {
			return fmt.Sprintf("[外部网络异常] 支持 %s 的可用账号连接 Google 官方接口时连续断开（如本机代理/VPN 闪断）%s，当前处于熔断保护中并自动重连恢复，请检查网络或稍后重试（非 Studio 故障）。", familyName, scopeNote)
		}
		return fmt.Sprintf("[Google 上游异常] Google 官方接口针对 %s 连续返回服务端异常%s，当前处于熔断保护中，请稍后重试（非 Studio 故障）。", familyName, scopeNote)
	case model.PreflightNoAccountReasonAllBelowThreshold:
		return fmt.Sprintf("支持 %s 的可用账号剩余额度均低于设定安全门槛（当前 %d%%）%s，已停止重试。", familyName, threshold, scopeNote)
	case model.PreflightNoAccountReasonPolicyRestricted:
		return fmt.Sprintf("当前启用了「模型优先账号」且关闭了不可用时借用其他账号，模型 %s 的指定优先账号均不可用，已停止重试。", modelID)
	default:
		return fmt.Sprintf("账号池中暂无符合 %s 调度条件的账号%s，已停止重试。若页面仍显示有余量，请刷新额度后再试。", familyName, scopeNote)
	}
}

func (p *officialPipeline) writePreflightRejection(reason, errorMessage string) int {
	isStreaming := strings.Contains(p.r.Header.Get("Accept"), "text/event-stream") ||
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
		p.w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		p.w.Header().Set("Cache-Control", "no-cache")
		p.w.Header().Set("X-Accel-Buffering", "no")
		p.w.WriteHeader(http.StatusOK)
		// Cloud Code 逐帧按 protobuf JSON 解析，不能混入 OpenAI 的 [DONE] 标记。
		encoder := codec.NewGeminiStreamEncoder(codec.IsCloudCodeEnvelope(p.r.URL.Path) || codec.IsCloudCodeEnvelope(p.cleanPath))
		for _, frame := range encoder.Encode(codec.NeutralChunk{
			Kind: codec.NeutralChunkError, ErrMessage: errorMessage, ErrStatus: statusCode,
		}) {
			_, _ = io.WriteString(p.w, frame)
		}
		if f, ok := p.w.(http.Flusher); ok {
			f.Flush()
		}
	} else {
		p.w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if retryablePreflight {
			retryAfterSec := int((retryWait + time.Second - 1) / time.Second)
			if retryAfterSec < 5 {
				retryAfterSec = 5
			} else if retryAfterSec > 30 {
				retryAfterSec = 30
			}
			p.w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfterSec))
		}
		p.w.WriteHeader(statusCode)
		_ = json.NewEncoder(p.w).Encode(map[string]any{
			"error": map[string]any{
				"code":     statusCode,
				"status":   rpcStatus,
				"category": category,
				"message":  errorMessage,
			},
		})
	}
	return statusCode
}
