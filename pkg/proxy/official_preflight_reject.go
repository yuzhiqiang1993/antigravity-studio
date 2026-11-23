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
	reason := s.accountPool.ResolvePreflightNoAccountReason(family, p.modelID)
	threshold := 5
	if p.relayCfg.CandidateMinPercent >= 1 {
		threshold = p.relayCfg.CandidateMinPercent
	}
	errorMessage := formatPreflightErrorMessage(reason, familyName, p.modelID, threshold)
	log.Printf("[ProxyServer] 预检拦截: 账号池无法为 [%s] 分配可用账号 (原因=%s): %s", familyName, reason, errorMessage)

	recorder := s.activityRecorder()
	preReqID := fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	if s.inFlightRegistry != nil {
		preReqID = s.inFlightRegistry.RegisterSessionWithParams(RegisterSessionParams{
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
		s.inFlightRegistry.CompleteSession(preReqID, 0)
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
		ErrorSource:      "STUDIO_PROXY",
	})
	recorder.EmitTopologyEnd(preReqID, p.modelID, time.Since(p.start).Milliseconds())
}

func formatPreflightErrorMessage(reason, familyName, modelID string, threshold int) string {
	switch reason {
	case model.PreflightNoAccountReasonNoAccounts:
		return fmt.Sprintf("账号池中没有可用于 %s 的有效账号，已停止重试。", familyName)
	case model.PreflightNoAccountReasonClaudeRestricted:
		return "账号池中针对 Claude 的账号均处于受限状态，已停止重试。"
	case model.PreflightNoAccountReasonModelUnsupported:
		return fmt.Sprintf("账号池中没有已确认支持模型 %s 的账号，请刷新账号额度以更新模型权限，已停止重试。", modelID)
	case model.PreflightNoAccountReasonAllTrulyExhausted:
		return fmt.Sprintf("账号池中针对 %s 的账号额度已耗尽，已停止重试。若页面仍显示有余量，请刷新额度查看最新状态。", familyName)
	case model.PreflightNoAccountReasonAllRateLimited:
		return fmt.Sprintf("账号池中针对 %s 的账号当前均处于 429 限流冷却中，已停止重试。若页面仍显示有余量，可刷新额度确认是否已耗尽。", familyName)
	case model.PreflightNoAccountReasonAllCircuitBroken:
		return fmt.Sprintf("上游服务针对 %s 连续返回异常，账号池当前处于熔断保护中，请稍后重试。", familyName)
	case model.PreflightNoAccountReasonAllBelowThreshold:
		return fmt.Sprintf("账号池中针对 %s 的账号额度均低于设定门槛（当前 %d%%），已停止重试。", familyName, threshold)
	case model.PreflightNoAccountReasonPolicyRestricted:
		return fmt.Sprintf("当前启用了「模型优先账号」且关闭了不可用时借用其他账号，模型 %s 的优先账号均不可用，已停止重试。", modelID)
	default:
		return fmt.Sprintf("账号池中没有符合 %s 调度条件的账号，已停止重试。若页面仍显示有余量，请刷新额度后再试。", familyName)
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
		encoder := NewGeminiStreamEncoder(IsCloudCodeEnvelope(p.cleanPath))
		for _, frame := range encoder.Encode(NeutralChunk{
			Kind: NeutralChunkError, ErrMessage: errorMessage, ErrStatus: statusCode,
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
