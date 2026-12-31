package proxy

import (
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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

	isAiChat                bool
	selectorEnv             modelSelectorEnvelope
	hasSelectorEnv          bool
	origExplicitModelID     string
	modelID                 string
	wireUpstreamModelID     string
	baseWireUpstreamModelID string
	incomingToken           string
	sess                    requestSessionContext
	dCtx                    model.AccountDecisionContext

	hostAccount        *model.AccountInfo
	account            *model.AccountInfo
	accountID          string
	accountEmail       string
	isRelayed          bool
	routingStrategy    model.AccountSelectionStrategy
	requestStrategy    model.AccountSelectionStrategy
	decisionReasonCode model.SelectionReasonCode
	decisionReason     string
	strictPoolReq      bool
	attribution        model.SessionAttribution
	reservation        *model.RelayReservation
	pendingDecision    *model.AccountSelectionDecision
	routingDenied      bool

	contextWeights requestctx.ContextWeights
	metrics        *sse.SSEMetrics
	responseErr    error
	responseFailed bool
	terminalPhase  model.SessionFlowPhase

	finalAccount                *model.AccountInfo
	finalRelayed                bool
	lastErr                     error
	lastStatusCode              int
	tokenRefreshed              bool
	softBreakerBypass           bool
	failedAccountIDs            []string
	refreshedAccounts           map[string]bool
	breakerPenalizedAccounts    map[string]bool
	trace                       requestTrace
	upstreamAttempts            int
	failoverSwitches            int
	accountUnavailableFailovers int
	cachePreservingWaitUsed     bool
	finalAttempt                *pool.RelayAttempt
	attemptStart                time.Time
	inlineMediaStripped         bool
	thoughtSigSanitized         bool
	thoughtScopeKey             string
	rawBodyBytes                []byte
	relayEnvelope               *relayedEnvelope
	lastInspection              relayResponseInspection
}

func newOfficialPipeline(s *Server, w http.ResponseWriter, r *http.Request) *officialPipeline {
	return &officialPipeline{
		server:                   s,
		w:                        w,
		r:                        r,
		start:                    time.Now(),
		terminalPhase:            model.PhaseFailed,
		refreshedAccounts:        make(map[string]bool),
		breakerPenalizedAccounts: make(map[string]bool),
	}
}

func (p *officialPipeline) run() {
	bodyBytes, releaseLargeBody, readErr := p.server.readBoundedRequestBody(p.r)
	if readErr != nil {
		p.server.writeRequestBodyReadError(p.w, p.r, p.start, true, readErr)
		return
	}
	defer releaseLargeBody()
	p.bodyBytes = bodyBytes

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
	if upstreamResp != nil {
		defer upstreamResp.Body.Close()
	}
	if upstreamResp == nil || p.r.Context().Err() != nil {
		p.writeNoUpstreamResponse()
		return
	}

	p.deliverAndRecord(upstreamResp)
}

func (p *officialPipeline) prepareRequest() bool {
	s := p.server
	p.cleanPath = requestctx.NormalizeProxyPath(p.r.URL.Path)

	// 模型目录请求：注入本地自定义模型后返回（内部自行观测 UA）
	if IsOfficialCatalogPath(p.cleanPath) {
		s.handleOfficialCatalog(p.w, p.r, p.bodyBytes, p.cleanPath)
		return true
	}

	extractedSessionID := requestctx.ExtractSessionID(p.r, p.bodyBytes)
	if _, directBypass := s.observeAndShouldDirectPassthrough(p.r, extractedSessionID); directBypass {
		preferStream := requestctx.IsGenerationPath(p.cleanPath) ||
			strings.Contains(strings.ToLower(p.cleanPath), "stream") ||
			strings.Contains(strings.ToLower(p.r.Header.Get(model.HeaderAccept)), model.ContentTypeEventStream)
		s.serveHostDirectPassthrough(p.w, p.r, p.cleanPath, p.bodyBytes, preferStream)
		return true
	}

	if requestctx.IsOfficialExperimentsPath(p.cleanPath) {
		s.handleOfficialExperiments(p.w, p.r, p.bodyBytes, p.cleanPath)
		return true
	}

	p.selectorEnv, p.hasSelectorEnv = parseModelSelectorEnvelope(p.bodyBytes)
	p.origExplicitModelID = extractExplicitModelIDFromEnvelope(p.selectorEnv, p.cleanPath)
	explicitModelID := p.origExplicitModelID

	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			p.requestCfg = *snap
		}
	}
	p.relayDisabled = s.configStore != nil && !p.requestCfg.AccountPoolRelayConfig.Enabled
	p.isAiChat = requestctx.IsAiChatOrCompletionPath(p.cleanPath, explicitModelID != "")
	p.sess = s.resolveRequestSessionContext(p.r, p.bodyBytes, p.cleanPath, extractedSessionID, explicitModelID)
	s.observeIncomingCloudCodeUserAgent(p.r, p.sess.ClientSource)

	if s.configStore != nil && p.isAiChat && !p.sess.IsAuxTask {
		if p.sess.IsSubagent {
			rewrittenBody, rewrittenPath, nextModelID, nextReq, applied := s.applySubagentPolicyRewrite(
				p.r, p.bodyBytes, p.r.URL.Path, p.requestCfg, explicitModelID, &p.sess, false,
			)
			if applied {
				p.bodyBytes = rewrittenBody
				p.selectorEnv, p.hasSelectorEnv = parseModelSelectorEnvelope(p.bodyBytes)
				if rewrittenPath != p.r.URL.Path {
					nextReq.URL.Path = rewrittenPath
					p.cleanPath = requestctx.NormalizeProxyPath(nextReq.URL.Path)
				}
				explicitModelID = nextModelID
				p.r = nextReq
			}
		} else if p.sess.SessionID != "" && explicitModelID != "" {
			s.mainSessionModels.Record(p.sess.SessionID, explicitModelID)
		}
	}

	if nextModelID, handled := p.tryRoutePolicyGuardian(explicitModelID); handled {
		return true
	} else {
		explicitModelID = nextModelID
	}

	// 若生效模型命中已配置的 BYOK 自定义模型变体，转交 BYOK 转发链路处理；
	// 若命中已停用或已删除的历史 BYOK 槽位（且未被官方占用），直接返回 404，绝不流入官方账号池与 Google 上游。
	if p.tryDispatchOrRejectBYOK(explicitModelID) {
		return true
	}

	p.modelID = explicitModelID
	if p.modelID == "" && p.isAiChat {
		p.modelID = s.resolveOfficialDefaultModelID(&p.requestCfg)
		if p.modelID == "" {
			http.Error(p.w, "model is required", http.StatusBadRequest)
			return true
		}
	}
	if p.isAiChat && !p.sess.IsAuxTask && p.sess.SessionID != "" {
		s.responsesReasoning.Begin(p.sess.SessionID, [32]byte{}, false)
	}
	return false
}

func (p *officialPipeline) tryDispatchOrRejectBYOK(explicitModelID string) bool {
	s := p.server
	if !p.isAiChat || s.configStore == nil || explicitModelID == "" {
		return false
	}
	hasBYOKConfig := len(p.requestCfg.ModelRouteVariants) > 0 &&
		len(p.requestCfg.ProviderModelBindings) > 0 &&
		len(p.requestCfg.Providers) > 0
	if !hasBYOKConfig && len(p.requestCfg.CustomRuntimeModelSlots) == 0 {
		return false
	}
	officialIDs := s.officialRuntimeModelIDs()
	if hasBYOKConfig {
		wantsImage := byok.RequestWantsImageOutput(p.bodyBytes)
		if route, ok := byok.ResolveBYOKRouteWithIntent(p.requestCfg, explicitModelID, wantsImage, officialIDs); ok {
			requestedModelID := originalRequestedModelFromRequest(p.r, explicitModelID)
			s.handleBYOKWithPrepared(preparedBYOKDispatch{
				w:                p.w,
				r:                p.r,
				start:            p.start,
				bodyBytes:        p.bodyBytes,
				modelID:          explicitModelID,
				requestedModelID: requestedModelID,
				isStream:         isBYOKStreamRequest(p.r, p.bodyBytes),
				sess:             p.sess,
				cfg:              p.requestCfg,
				officialIDs:      officialIDs,
				prepared: byokPrepared{
					cfg:              p.requestCfg,
					route:            route,
					wantsImageOutput: wantsImage,
					sessionID:        p.sess.SessionID,
				},
			})
			return true
		}
	}
	if len(p.requestCfg.CustomRuntimeModelSlots) > 0 {
		strippedID := model.StripContextWindowSuffix(model.NormalizeModelID(explicitModelID))
		if _, reserved := p.requestCfg.CustomRuntimeModelSlots[strippedID]; reserved && !officialIDs[strippedID] {
			http.Error(p.w, "自定义模型已停用或删除，请重新选择可用模型", http.StatusNotFound)
			return true
		}
	}
	return false
}

func (p *officialPipeline) resolveHostAccountContext() {
	s := p.server
	p.dCtx = model.AccountDecisionContext{
		ModelID:         p.modelID,
		SessionID:       p.sess.SessionID,
		IsSubagent:      p.sess.IsSubagent,
		ParentSessionID: p.sess.ParentSessionID,
		ClientSource:    p.sess.ClientSource,
		IsAuxiliaryTask: p.sess.IsAuxTask,
	}
	p.incomingToken = extractBearerToken(p.r.Header.Get(model.HeaderAuthorization))
	s.observeRequestHostAccount(p.r, p.incomingToken)
	if !p.isAiChat || p.relayDisabled {
		p.hostAccount = s.controlPlaneAccount(p.r, p.incomingToken)
	} else {
		p.hostAccount = s.findHostOrActiveAccount(p.incomingToken, p.sess.ClientSource)
	}
	if p.hostAccount == nil && p.incomingToken != "" && s.accountStore != nil {
		if observedEmail := s.lookupObservedTokenEmail(p.incomingToken); observedEmail != "" {
			for _, acc := range s.accountStore.AccountsSnapshotReadOnly() {
				if strings.EqualFold(acc.Profile.Email, observedEmail) {
					cp := store.SnapshotAccount(acc)
					p.hostAccount = &cp
					break
				}
			}
		}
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
	p.wireUpstreamModelID = outgoingModelIDFromEnvelope(p.selectorEnv, p.hasSelectorEnv, p.cleanPath)
}

func (p *officialPipeline) selectInitialAccount() bool {
	s := p.server
	p.resolveHostAccountContext()

	p.relayCfg = model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: model.DefaultCandidateMinPercent}
	if s.configStore != nil {
		p.relayCfg = p.requestCfg.AccountPoolRelayConfig
	}
	p.requestStrategy = p.relayCfg.Strategy
	if !p.relayDisabled && p.requestStrategy == "" && s.accountPool != nil {
		p.requestStrategy = s.accountPool.GetStrategy()
	}
	p.relayEnabled = s.accountPool != nil && s.accountStore != nil && p.relayCfg.Enabled && len(s.accountStore.AccountsSnapshotReadOnly()) >= minAccountsForFailover

	if p.isAiChat {
		if p.relayDisabled {
			p.account = p.hostAccount
			p.decisionReasonCode = model.ReasonRelayDisabledKeepHost
			p.decisionReason = "Relay disabled; keep host account"
		} else if s.accountPool != nil {
			selection := time.Now()
			p.selectPoolInitialAccount()
			p.trace.SelectionAtMs = traceOffset(p.start, selection)
			p.trace.SelectionMs = new(time.Since(selection).Milliseconds())
		}

		p.attribution.RoutingStrategy = p.routingStrategy
		p.attribution.DecisionReasonCode = p.decisionReasonCode
		p.attribution.DecisionReason = p.decisionReason
		p.attribution.IsRelayed = p.isRelayed

		if !p.relayDisabled && s.accountPool != nil && (p.routingDenied || p.relayCfg.Enabled) && p.account == nil {
			if p.r.Context().Err() != nil || p.poolPolicyChanged() {
				p.registerInFlightAndPending()
				p.abortPoolPolicyChange()
				p.finalizeInFlight()
				return true
			}
			p.handlePreflightRejected()
			return true
		}
	} else {
		p.account = p.hostAccount
		p.isRelayed = false
	}

	if p.account != nil {
		p.accountEmail = p.account.Profile.Email
		p.accountID = p.account.ID
	}
	return false
}

func (p *officialPipeline) registerInFlightAndPending() {
	s := p.server
	if p.isAiChat {
		p.contextWeights = requestctx.AnalyzeRequestContextWeights(p.bodyBytes)
	}
	if p.isAiChat && s.inFlightRegistry != nil {
		p.reqID = s.inFlightRegistry.RegisterSessionWithParams(inflight.RegisterSessionParams{
			Request:     p.r,
			SessionID:   p.sess.SessionID,
			Host:        p.sess.ClientSource,
			Email:       p.accountEmail,
			ModelName:   p.modelID,
			IsSubagent:  p.sess.IsSubagent,
			IsOfficial:  true,
			AccountID:   p.accountID,
			Attribution: p.attribution,
			Purpose:     p.sess.Purpose,
		})
		s.inFlightRegistry.SetContextWeights(p.reqID, p.contextWeights)
		badgeEmail := p.accountEmail
		if badgeEmail == "" {
			badgeEmail = p.attribution.HostAccountEmail
		}
		if badge := s.resolveQuotaBadgeText(p.accountID, badgeEmail, p.modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(p.reqID, badge)
		}
		s.seedInFlightLiveAction(p.reqID, p.sess)
	} else {
		p.reqID = s.nextRequestID()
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

func (p *officialPipeline) releaseReservation(token *model.RelayReservation) {
	if token != nil && p.server.accountPool != nil {
		p.server.accountPool.GetCircuitBreaker().ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
	}
}

func (p *officialPipeline) relayModeActive() bool {
	s := p.server
	return s.accountStore != nil && len(s.accountStore.AccountsSnapshotReadOnly()) >= minAccountsForFailover && p.relayPolicyCurrent()
}

func (p *officialPipeline) poolPolicyChanged() bool {
	if !p.isAiChat || p.relayDisabled || p.server.accountPool == nil {
		return false
	}
	// 选号后可能还要等待重试、续签或查项目。发出生成请求前复核本机禁用状态。
	return !p.relayPolicyCurrent() || p.finalAccount != nil && p.server.accountStore != nil && p.server.accountStore.IsAccountDisabled(p.finalAccount.ID)
}

func (p *officialPipeline) relayPolicyCurrent() bool {
	s := p.server
	if s.configStore != nil {
		snap := s.configStore.ReadOnlySnapshot()
		if snap == nil {
			return true
		}
		cfg := snap.AccountPoolRelayConfig
		activeStrategy := cfg.Strategy
		if !cfg.Enabled || (activeStrategy != "" && activeStrategy != p.requestStrategy) {
			return false
		}
	}
	return true
}
