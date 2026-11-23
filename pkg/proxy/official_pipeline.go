package proxy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
	sess                requestSessionContext
	dCtx                model.AccountDecisionContext

	hostAccount          *model.AccountInfo
	account              *model.AccountInfo
	accountID            string
	accountEmail         string
	isRelayed            bool
	routingStrategy      model.AccountSelectionStrategy
	requestStrategy      model.AccountSelectionStrategy
	requestModelDispatch bool
	decisionReason       string
	strictPoolReq        bool
	attribution          model.SessionAttribution
	reservation          *model.RelayReservation
	pendingDecision      *model.AccountSelectionDecision
	routingDenied        bool

	contextWeights ContextWeights
	metrics        *SSEMetrics
	responseErr    error
	responseFailed bool
	terminalPhase  model.SessionFlowPhase

	finalAccount            *model.AccountInfo
	finalRelayed            bool
	lastErr                 error
	lastStatusCode          int
	tokenRefreshed          bool
	failedAccountIDs        []string
	refreshedAccounts       map[string]bool
	upstreamAttempts            int
	failoverSwitches            int
	accountUnavailableFailovers int
	cachePreservingWaitUsed     bool
	finalAttempt            *pool.RelayAttempt
	attemptStart            time.Time
	inlineMediaStripped     bool
	thoughtSigSanitized     bool
	thoughtScopeKey         string
	rawBodyBytes            []byte
	relayEnvelope           *relayedEnvelope
	lastInspection          relayResponseInspection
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
	releaseLargeBody, slotErr := p.server.acquireLargeBodySlot(p.r.Context(), p.r.ContentLength)
	if slotErr != nil {
		p.server.writeRequestBodyReadError(p.w, p.r, p.start, true, slotErr)
		return
	}
	defer releaseLargeBody()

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
	bodyBytes, err := readRequestBody(p.r)
	if err != nil {
		s.writeRequestBodyReadError(p.w, p.r, p.start, true, err)
		return true
	}
	p.bodyBytes = bodyBytes
	p.cleanPath = NormalizeProxyPath(p.r.URL.Path)

	// 模型目录请求：注入本地自定义模型后返回（内部自行观测 UA）
	if IsOfficialCatalogPath(p.cleanPath) {
		s.handleOfficialCatalog(p.w, p.r, p.bodyBytes, p.cleanPath)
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
	p.isAiChat = IsAiChatOrCompletionPath(p.cleanPath, explicitModelID != "")
	p.sess = s.resolveRequestSessionContext(p.r, p.bodyBytes, p.cleanPath, "", explicitModelID)
	s.observeIncomingCloudCodeUserAgent(p.r, p.sess.ClientSource)

	if s.configStore != nil && p.isAiChat && !p.sess.IsAuxTask {
		if p.sess.IsSubagent {
			if decision := s.resolveSubagentPolicyDecision(p.requestCfg, explicitModelID, p.sess.ParentSessionID); decision.Applied {
				rewrittenBody, rewrittenPath := rewriteSubagentRequest(
					p.bodyBytes, p.r.URL.Path, decision.TargetModelID, decision.BYOKRoute != nil, decision.OfficialModel,
				)
				p.bodyBytes = rewrittenBody
				p.selectorEnv, p.hasSelectorEnv = parseModelSelectorEnvelope(p.bodyBytes)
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
	if p.isAiChat && s.configStore != nil && explicitModelID != "" &&
		len(p.requestCfg.ModelRouteVariants) > 0 &&
		len(p.requestCfg.ProviderModelBindings) > 0 &&
		len(p.requestCfg.Providers) > 0 {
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
	s.observeRequestHostAccount(p.r, p.incomingToken)
	if !p.isAiChat {
		p.hostAccount = s.controlPlaneAccount(p.r, p.incomingToken)
	} else if p.relayDisabled {
		p.hostAccount = s.findHostAccount(p.incomingToken, p.sess.ClientSource)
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
	if initialUpstreamModel := outgoingModelIDFromEnvelope(p.selectorEnv, p.hasSelectorEnv, p.r.URL.Path); initialUpstreamModel != "" {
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
	p.relayEnabled = s.accountPool != nil && s.accountStore != nil && p.relayCfg.Enabled && len(s.accountStore.AccountsSnapshotReadOnly()) >= 2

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

		// 账号池预检快速失败拦截
		if !p.relayDisabled && s.accountPool != nil && (p.routingDenied || p.relayCfg.Enabled || pool.ResolveQuotaFamily(p.modelID) == model.QuotaGroupGeminiArgon) && p.account == nil {
			if p.r.Context().Err() != nil || p.poolPolicyChanged() {
				p.registerInFlightAndPending()
				p.abortBeforeDelivery(http.StatusConflict, "账号调度已变更，请重试", "STUDIO_PROXY")
				p.finalizeInFlight()
				return true
			}
			p.handlePreflightRejected()
			return true
		}
	} else {
		// 控制面请求严格保持宿主自身身份，禁止跨账号切号或借票。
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
		p.contextWeights = AnalyzeRequestContextWeights(p.bodyBytes)
	}
	if p.isAiChat && s.inFlightRegistry != nil {
		p.reqID = s.inFlightRegistry.RegisterSessionWithParams(RegisterSessionParams{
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

func (p *officialPipeline) releaseReservation(token *model.RelayReservation) {
	if token != nil && p.server.accountPool != nil {
		p.server.accountPool.GetCircuitBreaker().ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
	}
}

func (p *officialPipeline) relayModeActive() bool {
	s := p.server
	return s.accountStore != nil && len(s.accountStore.AccountsSnapshotReadOnly()) >= 2 && p.relayPolicyCurrent()
}

func (p *officialPipeline) poolPolicyChanged() bool {
	return p.isAiChat && !p.relayDisabled && p.server.accountPool != nil && !p.relayPolicyCurrent()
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
