package proxy

import (
	"bytes"
	"encoding/json"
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

// officialPipeline 封装官方透传请求的状态机与生命周期，消除长函数中的隐式闭包共享。
type officialPipeline struct {
	server        *Server
	w             http.ResponseWriter
	r             *http.Request
	start         time.Time
	reqID         string
	cleanPath     string
	bodyBytes     []byte
	requestCfg    model.AppConfig
	relayDisabled bool
	relayEnabled  bool
	relayCfg      model.AccountPoolRelayConfig

	isAiChat            bool
	origExplicitModelID string
	modelID             string
	wireUpstreamModelID string
	incomingToken       string
	sess                requestSessionContext
	dCtx                model.AccountDecisionContext

	hostAccount     *model.AccountInfo
	account         *model.AccountInfo
	accountID       string
	accountEmail    string
	isRelayed            bool
	routingStrategy      model.AccountSelectionStrategy
	requestStrategy      model.AccountSelectionStrategy
	requestModelDispatch bool
	decisionReason       string
	strictPoolReq   bool
	attribution     model.SessionAttribution
	reservation     *model.RelayReservation
	pendingDecision *model.AccountSelectionDecision
	routingDenied   bool

	contextWeights ContextWeights
	metrics        *SSEMetrics
	responseErr    error
	responseFailed bool
	terminalPhase  model.SessionFlowPhase

	controlPlaneTokens    []string
	controlPlaneAuthIndex int
	finalAccount          *model.AccountInfo
	finalRelayed          bool
	lastErr               error
	lastStatusCode        int
	tokenRefreshed        bool
	failedAccountIDs      []string
	refreshedAccounts     map[string]bool
	upstreamAttempts      int
	finalAttempt          *pool.RelayAttempt
	attemptStart          time.Time
	inlineMediaStripped   bool
	thoughtSigSanitized   bool
	thoughtScopeKey       string
	lastInspection        relayResponseInspection
}

func newOfficialPipeline(s *Server, w http.ResponseWriter, r *http.Request) *officialPipeline {
	return &officialPipeline{
		server:            s,
		w:                 w,
		r:                 r,
		start:             time.Now(),
		terminalPhase:     model.PhaseFailed,
		refreshedAccounts: make(map[string]bool),
	}
}

func (p *officialPipeline) run() {
	if handled := p.prepareRequest(); handled {
		return
	}
	if handled := p.selectInitialAccount(); handled {
		return
	}

	p.registerInFlightAndPending()
	defer p.finalizeInFlight()

	p.initUpstreamState()
	defer func() {
		p.finalAttempt.Cancel()
		p.releaseReservation(p.reservation)
	}()

	upstreamResp, aborted := p.executeRetryLoop()
	if aborted {
		return
	}
	if upstreamResp == nil {
		p.writeNoUpstreamResponse()
		return
	}
	defer upstreamResp.Body.Close()

	p.deliverAndRecord(upstreamResp)
}

func (p *officialPipeline) prepareRequest() bool {
	s := p.server
	bodyBytes, err := readRequestBody(p.r)
	if err != nil {
		s.writeRequestBodyReadError(p.w, p.r, p.start, true, err)
		return true
	}
	p.bodyBytes = bodyBytes
	p.cleanPath = NormalizeProxyPath(p.r.URL.Path)
	s.observeIncomingCloudCodeUserAgent(p.r)

	// 模型目录请求：注入本地自定义模型后返回（1:1 对齐 CMP 目录处理链路）
	if IsOfficialCatalogPath(p.cleanPath) {
		s.handleOfficialCatalog(p.w, p.r, p.bodyBytes, p.cleanPath)
		return true
	}

	p.origExplicitModelID = extractExplicitModelID(p.bodyBytes, p.cleanPath)
	explicitModelID := p.origExplicitModelID

	if s.configStore != nil {
		p.requestCfg = s.configStore.Get()
	}
	p.relayDisabled = s.configStore != nil && !p.requestCfg.AccountPoolRelayConfig.Enabled
	p.isAiChat = IsAiChatOrCompletionPath(p.cleanPath, explicitModelID != "")
	p.sess = s.resolveRequestSessionContext(p.r, p.bodyBytes, p.cleanPath, "", explicitModelID)

	if s.configStore != nil && p.isAiChat && !p.sess.IsAuxTask {
		if p.sess.IsSubagent {
			if decision := s.resolveSubagentPolicyDecision(p.requestCfg, explicitModelID, p.sess.ParentSessionID); decision.Applied {
				rewrittenBody, rewrittenPath := rewriteSubagentRequest(
					p.bodyBytes, p.r.URL.Path, decision.TargetModelID, decision.BYOKRoute != nil, decision.OfficialModel,
				)
				p.bodyBytes = rewrittenBody
				if rewrittenPath != p.r.URL.Path {
					p.r.URL.Path = rewrittenPath
					p.cleanPath = NormalizeProxyPath(p.r.URL.Path)
				}
				explicitModelID = decision.TargetModelID
				p.r = withOriginalRequestedModel(p.r, p.origExplicitModelID)
			}
		} else if p.sess.SessionID != "" && explicitModelID != "" {
			s.mainSessionModels.Record(p.sess.SessionID, explicitModelID)
		}
	}

	// 若生效模型命中已配置的 BYOK 自定义模型变体，转交 BYOK 转发链路处理
	if s.configStore != nil && explicitModelID != "" {
		if _, ok := ResolveBYOKRouteWithIntent(p.requestCfg, explicitModelID, RequestWantsImageOutput(p.bodyBytes), s.officialRuntimeModelIDs()); ok {
			p.r.Body = io.NopCloser(bytes.NewReader(p.bodyBytes))
			s.handleChatCompletions(p.w, p.r)
			return true
		}
	}

	p.modelID = explicitModelID
	if p.modelID == "" && p.isAiChat {
		p.modelID = s.resolveOfficialDefaultModelID(&p.requestCfg)
		if p.modelID == "" {
			http.Error(p.w, "model is required", http.StatusBadRequest)
			return true
		}
	}
	return false
}

func (p *officialPipeline) selectInitialAccount() bool {
	s := p.server
	p.dCtx = model.AccountDecisionContext{
		ModelID:         p.modelID,
		SessionID:       p.sess.SessionID,
		IsSubagent:      p.sess.IsSubagent,
		ParentSessionID: p.sess.ParentSessionID,
		ClientSource:    p.sess.ClientSource,
		IsAuxiliaryTask: p.sess.IsAuxTask,
	}
	p.incomingToken = extractBearerToken(p.r.Header.Get("Authorization"))
	if p.relayDisabled {
		p.hostAccount = s.findHostAccount(p.incomingToken, p.sess.ClientSource)
	} else {
		p.hostAccount = s.findHostOrActiveAccount(p.incomingToken, p.sess.ClientSource)
	}
	if p.hostAccount != nil {
		p.dCtx.HostAccountEmail = p.hostAccount.Profile.Email
		p.dCtx.HostAccountID = p.hostAccount.ID
	} else if p.relayDisabled {
		p.dCtx.HostAccountEmail = s.resolveDisplayHostEmail(p.incomingToken, p.sess.ClientSource)
	}
	if !p.relayDisabled {
		p.dCtx.ActiveHostIDs = s.resolveActiveHostIDs()
	}

	p.attribution = model.SessionAttribution{
		RequestedModelID: originalRequestedModelFromRequest(p.r, p.origExplicitModelID),
		HostAccountEmail: p.dCtx.HostAccountEmail,
	}
	p.wireUpstreamModelID = outgoingModelID(p.bodyBytes, p.cleanPath)
	if initialUpstreamModel := outgoingModelID(p.bodyBytes, p.r.URL.Path); initialUpstreamModel != "" {
		p.attribution.UpstreamModelID = initialUpstreamModel
	} else if p.modelID != "" {
		p.attribution.UpstreamModelID = p.modelID
	}

	p.relayCfg = model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 5}
	if s.configStore != nil {
		p.relayCfg = p.requestCfg.AccountPoolRelayConfig
	}
	p.requestStrategy = p.relayCfg.Strategy
	if p.requestStrategy == model.StrategyModelDispatch {
		p.requestStrategy = p.relayCfg.EffectiveModelDispatchFallbackStrategy()
	}
	if !p.relayDisabled && p.requestStrategy == "" && s.accountPool != nil {
		p.requestStrategy = s.accountPool.GetStrategy()
	}
	p.requestModelDispatch = p.relayCfg.IsModelDispatchActive() || (p.relayCfg.Enabled && p.relayCfg.Strategy == model.StrategyModelDispatch)
	p.relayEnabled = s.accountPool != nil && s.accountStore != nil && p.relayCfg.Enabled && len(s.accountStore.GetAccounts()) >= 2

	if p.isAiChat {
		if p.relayDisabled {
			p.account = p.hostAccount
			p.decisionReason = "Relay disabled; keep host account"
		} else if s.accountPool != nil {
			decision, err := s.accountPool.SelectAccountWithContext(p.r.Context(), p.dCtx)
			p.routingDenied = errors.Is(err, pool.ErrRoutingDenied)
			if err == nil && (decision == nil || decision.SelectedAccount == nil) && !p.routingDenied {
				decision, err = s.waitAndReselectTransientRateLimited(p.r.Context(), p.dCtx)
				p.routingDenied = errors.Is(err, pool.ErrRoutingDenied)
			}
			if err == nil && decision != nil {
				p.reservation = decision.Reservation
				p.account = decision.SelectedAccount
				p.isRelayed = decision.IsRelayed
				if p.relayEnabled {
					p.routingStrategy = decision.Strategy
				}
				p.decisionReason = decision.Reason
				p.requestStrategy = decision.Strategy
			}
		}

		p.attribution.RoutingStrategy = p.routingStrategy
		p.attribution.DecisionReason = p.decisionReason
		p.attribution.IsRelayed = p.isRelayed

		// 账号池预检快速失败拦截（1:1 对齐 CMP OfficialPassthroughPreflight）
		if !p.relayDisabled && s.accountPool != nil && (p.routingDenied || p.relayCfg.Enabled || pool.ResolveQuotaFamily(p.modelID) == model.QuotaGroupGeminiArgon) && p.account == nil {
			p.handlePreflightRejected()
			return true
		}
	} else {
		// 关闭调度只使用真实宿主；启用时保留控制面复用当前代跑账号的行为。
		p.account = p.hostAccount
		if !p.relayDisabled && s.accountPool != nil {
			if cpAccount, cpRelayed := s.accountPool.SelectControlPlaneAccount(p.dCtx); cpAccount != nil {
				p.account = cpAccount
				p.isRelayed = cpRelayed
			}
		}
	}

	if p.account != nil {
		p.accountEmail = p.account.Profile.Email
		p.accountID = p.account.ID
	}
	return false
}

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
		preReqID = s.inFlightRegistry.RegisterSession(p.r, p.sess.SessionID, p.sess.ClientSource, "", p.modelID, p.sess.IsSubagent, true, p.attribution)
	}
	recorder.RecordPending(preReqID, p.r, p.cleanPath, p.sess, p.modelID, p.start.UnixMilli(), true, nil)

	isStreaming := strings.Contains(p.r.Header.Get("Accept"), "text/event-stream") ||
		strings.Contains(p.cleanPath, "streamGenerateContent")

	statusCode := http.StatusTooManyRequests
	if isStreaming && !p.dCtx.IsAuxiliaryTask {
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
		p.w.WriteHeader(statusCode)
		_ = json.NewEncoder(p.w).Encode(map[string]any{
			"error": map[string]any{
				"code":     429,
				"category": "resource_exhausted",
				"message":  errorMessage,
			},
		})
	}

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
	case model.PreflightNoAccountReasonAllBelowThreshold:
		return fmt.Sprintf("账号池中针对 %s 的账号额度均低于设定门槛（当前 %d%%），已停止重试。", familyName, threshold)
	case model.PreflightNoAccountReasonPolicyRestricted:
		return fmt.Sprintf("当前启用了「模型优先账号」且关闭了不可用时借用其他账号，模型 %s 的优先账号均不可用，已停止重试。", modelID)
	default:
		return fmt.Sprintf("账号池中没有符合 %s 调度条件的账号，已停止重试。若页面仍显示有余量，请刷新额度后再试。", familyName)
	}
}

func (p *officialPipeline) registerInFlightAndPending() {
	s := p.server
	if p.isAiChat {
		p.contextWeights = AnalyzeRequestContextWeights(p.bodyBytes)
	}
	if p.isAiChat && s.inFlightRegistry != nil {
		p.reqID = s.inFlightRegistry.RegisterSession(
			p.r, p.sess.SessionID, p.sess.ClientSource, p.accountEmail, p.modelID, p.sess.IsSubagent, true, p.accountID, p.attribution,
		)
		s.inFlightRegistry.SetContextWeights(p.reqID, p.contextWeights)
		badgeEmail := p.accountEmail
		if badgeEmail == "" {
			badgeEmail = p.attribution.HostAccountEmail
		}
		if badge := s.resolveQuotaBadgeText(p.accountID, badgeEmail, p.modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(p.reqID, badge)
		}
		s.inFlightRegistry.UpdatePhase(p.reqID, model.PhaseThinking, 0, 0)
		s.seedInFlightLiveAction(p.reqID, p.sess)
	} else {
		p.reqID = fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	}

	if p.isAiChat {
		recorder := s.activityRecorder()
		recorder.RecordPending(p.reqID, p.r, p.cleanPath, p.sess, p.modelID, p.start.UnixMilli(), true, nil)
		recorder.EmitTopologyStart(p.reqID, p.modelID, p.accountID, p.accountEmail, p.sess.ClientSource, p.isRelayed)
	}
}

func (p *officialPipeline) publishAttribution() {
	if p.isAiChat && p.server.inFlightRegistry != nil {
		p.server.inFlightRegistry.UpdateAttribution(p.reqID, p.accountID, p.accountEmail, true, p.attribution)
	}
}

func (p *officialPipeline) onResponseModel(modelID string) {
	if p.attribution.ResponseModelID == "" {
		p.attribution.ResponseModelID = modelID
		p.publishAttribution()
	}
}

func (p *officialPipeline) finalizeInFlight() {
	if !p.isAiChat || p.server.inFlightRegistry == nil {
		return
	}
	tokens := int64(0)
	ctxTokens := int64(0)
	if p.metrics != nil {
		tokens = int64(p.metrics.TotalTokens)
		ctxTokens = int64(p.metrics.InputTokens) + int64(p.metrics.CacheReadTokens) + int64(p.metrics.CacheWriteTokens)
	}
	if p.r.Context().Err() != nil {
		p.terminalPhase = model.PhaseCancelled
	} else if p.responseErr != nil && p.terminalPhase == model.PhaseCompleted {
		p.terminalPhase = model.PhaseInterrupted
	} else if p.responseFailed {
		p.terminalPhase = model.PhaseFailed
	}
	p.publishAttribution()
	p.server.inFlightRegistry.UpdatePhase(p.reqID, p.terminalPhase, 0, 0)
	p.server.inFlightRegistry.CompleteSession(p.reqID, tokens, ctxTokens)
}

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

func (p *officialPipeline) releaseReservation(token *model.RelayReservation) {
	if token != nil && p.server.accountPool != nil {
		p.server.accountPool.GetCircuitBreaker().ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
	}
}

func (p *officialPipeline) onRelayDecision(decision *model.AccountSelectionDecision) {
	p.reservation = decision.Reservation
	p.pendingDecision = decision
}

func (p *officialPipeline) relayModeActive() bool {
	s := p.server
	if s.accountStore == nil || len(s.accountStore.GetAccounts()) < 2 {
		return false
	}
	if s.configStore != nil {
		cfg := s.configStore.Get().AccountPoolRelayConfig
		activeStrategy := cfg.Strategy
		if activeStrategy == model.StrategyModelDispatch {
			activeStrategy = cfg.EffectiveModelDispatchFallbackStrategy()
		}
		activeDispatch := cfg.IsModelDispatchActive() || (cfg.Enabled && cfg.Strategy == model.StrategyModelDispatch)
		if !cfg.Enabled || (activeStrategy != "" && activeStrategy != p.requestStrategy) || activeDispatch != p.requestModelDispatch {
			return false
		}
	}
	return true
}

func (p *officialPipeline) selectPoolRetry(failed *model.AccountInfo) *model.AccountSelectionDecision {
	s := p.server
	if p.relayDisabled || p.r.Context().Err() != nil || !p.relayModeActive() {
		return nil
	}
	var decision *model.AccountSelectionDecision
	var err error
	retryContext := p.dCtx
	retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.Clone(p.failedAccountIDs)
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

func (p *officialPipeline) selectRetryAccount(failed *model.AccountInfo) (*model.AccountInfo, bool) {
	if !p.isAiChat || !p.relayEnabled || p.r.Context().Err() != nil {
		return nil, false
	}
	if failed != nil && !slices.Contains(p.failedAccountIDs, failed.ID) {
		p.failedAccountIDs = append(p.failedAccountIDs, failed.ID)
	}
	if decision := p.selectPoolRetry(failed); decision != nil {
		p.onRelayDecision(decision)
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
			if p.isAiChat && p.finalAccount != nil && resp.StatusCode == http.StatusForbidden && attempt < maxOfficialRetries {
				if nextAccount, nextRelayed := p.selectRetryAccount(p.finalAccount); nextAccount != nil && nextAccount.ID != p.finalAccount.ID {
					log.Printf("[ProxyServer] 账号 %s 遭遇 403，切换接力至 %s",
						accountEmailOf(p.finalAccount), nextAccount.Profile.Email)
					_ = resp.Body.Close()
					p.finalAccount = nextAccount
					p.finalRelayed = nextRelayed
					p.tokenRefreshed = false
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
		p.finalAccount, p.finalRelayed = nextAccount, nextRelayed
		p.tokenRefreshed = false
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
		inspection.FailureKind != "context_overflow" && inspection.FailureKind != "client_cancelled" {
		s.triggerQuotaRefreshOn429(p.finalAccount.ID, p.modelID, p.attemptStart)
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
				p.finalAccount = nextAccount
				p.finalRelayed = nextRelayed
				p.tokenRefreshed = false
				return true, nil
			}
		}
	}
	return false, nil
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
		p.finalAccount = nextAccount
		p.finalRelayed = nextRelayed
		p.tokenRefreshed = false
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
	log.Printf("[ProxyServer] 上游请求转发异常: %v (lastStatus=%d)", p.lastErr, p.lastStatusCode)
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

	isStreaming := strings.Contains(upstreamResp.Header.Get("Content-Type"), "event-stream") ||
		IsGenerationPath(p.cleanPath) && strings.Contains(strings.ToLower(p.cleanPath), "stream")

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
