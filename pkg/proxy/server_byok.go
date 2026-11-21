package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	start := time.Now()
	releaseLargeBody, slotErr := s.acquireLargeBodySlot(r.Context(), r.ContentLength)
	if slotErr != nil {
		s.writeRequestBodyReadError(w, r, start, false, slotErr)
		return
	}
	defer releaseLargeBody()

	bodyBytes, err := readRequestBody(r)
	if err != nil {
		s.writeRequestBodyReadError(w, r, start, false, err)
		return
	}

	var reqMeta struct {
		Model     string `json:"model"`
		Stream    bool   `json:"stream"`
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(bodyBytes, &reqMeta)

	modelID := reqMeta.Model
	if modelID == "" {
		modelID = extractExplicitModelID(bodyBytes, NormalizeProxyPath(r.URL.Path))
	}
	alreadyRewritten := r != nil && r.Context().Value(originalRequestedModelKey{}) != nil
	requestedModelID := originalRequestedModelFromRequest(r, modelID)
	if modelID == "" {
		http.Error(w, "model is required", http.StatusBadRequest)
		return
	}
	isStream := reqMeta.Stream ||
		strings.Contains(strings.ToLower(r.URL.Path), "streamgeneratecontent") ||
		strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream")

	sess := s.resolveRequestSessionContext(r, bodyBytes, r.URL.Path, reqMeta.SessionID, requestedModelID)
	sessionID := sess.SessionID
	clientSource := sess.ClientSource
	isAuxTask := sess.IsAuxTask
	isSubagent := sess.IsSubagent
	parentSessionID := sess.ParentSessionID

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	hostAccount := s.findHostOrActiveAccount(incomingToken, clientSource)

	// 入口冻结单份配置快照，子代理策略、路由解析、拓扑标签与转发阶段共用，避免请求内配置漂移。
	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	if s.configStore != nil && !alreadyRewritten && !isAuxTask {
		if isSubagent {
			if decision := s.resolveSubagentPolicyDecision(cfg, modelID, parentSessionID); decision.Applied && decision.BYOKRoute != nil {
				rewrittenBody, rewrittenPath := rewriteSubagentRequest(bodyBytes, r.URL.Path, decision.TargetModelID, true, nil)
				bodyBytes = rewrittenBody
				if rewrittenPath != r.URL.Path {
					r.URL.Path = rewrittenPath
				}
				modelID = decision.TargetModelID
			}
		} else if sessionID != "" && requestedModelID != "" {
			s.mainSessionModels.Record(sessionID, requestedModelID)
		}
	}

	dCtx := model.AccountDecisionContext{
		ModelID:         modelID,
		SessionID:       sessionID,
		IsSubagent:      isSubagent,
		ParentSessionID: parentSessionID,
		ClientSource:    clientSource,
		IsAuxiliaryTask: isAuxTask,
	}
	if hostAccount != nil {
		dCtx.HostAccountEmail = hostAccount.Profile.Email
		dCtx.HostAccountID = hostAccount.ID
	}
	dCtx.ActiveHostIDs = s.resolveActiveHostIDs()
	officialIDs := s.officialRuntimeModelIDs()
	var prepared byokPrepared
	if s.configStore != nil {
		prepared = prepareBYOKRequest(cfg, bodyBytes, modelID, sessionID, officialIDs)
	}
	byokRoute := prepared.route
	isBYOK := byokRoute != nil

	var isRelayed bool
	var routingStrategy model.AccountSelectionStrategy
	var decisionReason string
	accountEmail := ""
	accountID := ""

	if isBYOK {
		// BYOK 没有选中 Google 账号，供应商归因在实际执行路由解析后单独发布。
		accountID = ""
		isRelayed = false
	}
	// This handler only executes BYOK routes. A missing route is not a Google
	// account attempt and must not reserve a pool lease or create a binding.

	attribution := model.SessionAttribution{
		RequestedModelID: requestedModelID,
		HostAccountEmail: dCtx.HostAccountEmail,
		RoutingStrategy:  routingStrategy,
		DecisionReason:   decisionReason,
		IsRelayed:        isRelayed,
	}
	if isBYOK && byokRoute != nil {
		if byokRoute.Variant != nil {
			attribution.RuntimeModelID = byokRoute.Variant.RuntimeModelID
		}
		attribution.ProviderName = strings.TrimSpace(byokRoute.Provider.Name)
		if byokRoute.Binding != nil {
			attribution.UpstreamModelID = model.StripContextWindowSuffix(byokRoute.Binding.ProviderModelID)
		}
	} else {
		if initialUpstreamModel := outgoingModelID(bodyBytes, r.URL.Path); initialUpstreamModel != "" {
			attribution.UpstreamModelID = initialUpstreamModel
		} else if modelID != "" {
			attribution.UpstreamModelID = modelID
		}
	}
	contextWeights := AnalyzeRequestContextWeights(bodyBytes)
	var reqID string
	if s.inFlightRegistry != nil {
		// 拓扑卡片展示可读模型名（含推理档位），而不是内部 variant/catalog ID
		topologyLabel := modelID
		if s.configStore != nil {
			topologyLabel = ResolveTopologyModelLabel(cfg, modelID, bodyBytes, officialIDs)
		}
		reqID = s.inFlightRegistry.RegisterSessionWithParams(RegisterSessionParams{
			Request:     r,
			SessionID:   sessionID,
			Host:        clientSource,
			Email:       accountEmail,
			ModelName:   topologyLabel,
			IsSubagent:  isSubagent,
			IsOfficial:  !isBYOK,
			AccountID:   accountID,
			Attribution: attribution,
			Purpose:     sess.Purpose,
		})
		s.inFlightRegistry.SetContextWeights(reqID, contextWeights)
		if byokRoute != nil {
			s.inFlightRegistry.SetContextProfile(reqID, s.ResolveBYOKModelContextProfile(byokRoute, attribution.UpstreamModelID, attribution.RuntimeModelID, attribution.RequestedModelID, modelID))
		}
		if isBYOK {
			s.inFlightRegistry.SetQuotaBadge(reqID, "BYOK")
		} else if badge := s.resolveQuotaBadgeText(accountID, accountEmail, modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(reqID, badge)
		}
		s.inFlightRegistry.UpdatePhase(reqID, model.PhaseThinking, 0, 0)
		s.seedInFlightLiveAction(reqID, sess)
	} else {
		reqID = fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	}

	publishAttribution := func() {
		if s.inFlightRegistry != nil {
			s.inFlightRegistry.UpdateAttribution(reqID, accountID, accountEmail, !isBYOK, attribution)
		}
	}
	var identity *model.ActivityModelIdentity
	onResponseModel := func(modelID string) {
		if attribution.ResponseModelID == "" {
			attribution.ResponseModelID = modelID
			if identity != nil {
				identity.ResponseModelID = nonEmptyString(modelID)
			}
			publishAttribution()
		}
	}
	var metrics *SSEMetrics
	terminalPhase := model.PhaseFailed
	defer func() {
		if s.inFlightRegistry != nil {
			tokens := int64(0)
			ctxTokens := int64(0)
			if metrics != nil {
				tokens = int64(metrics.TotalTokens)
				ctxTokens = int64(metrics.InputTokens) + int64(metrics.CacheReadTokens) + int64(metrics.CacheWriteTokens)
			}
			publishAttribution()
			s.inFlightRegistry.UpdatePhase(reqID, terminalPhase, 0, 0)
			s.inFlightRegistry.CompleteSession(reqID, tokens, ctxTokens)
		}
	}()

	recorder := s.activityRecorder()
	recorder.EmitTopologyStart(reqID, modelID, accountID, accountEmail, clientSource, isRelayed)

	// 在途半成品日志：请求一进入转发即刻落库，前端立即呈现 pending 行
	recorder.RecordPending(reqID, r, r.URL.Path, sess, modelID, start.UnixMilli(), false, byokRoute)

	// 真实 BYOK 转发链路：解析路由 -> 组装上游请求 -> 流式/非流式回写
	resolvedBYOKRoute := byokRoute
	forwardRes := s.runBYOKPipeline(byokForwardInput{
		w: w, r: r, bodyBytes: bodyBytes, requestedModelID: modelID, stream: isStream,
		reqID: reqID, clientSource: clientSource, start: start, prepared: prepared,
		observations: []byokObservation{{
			onResolved: func(route *BYOKRoute, exec *ResolvedExecution, upstreamModelID string) {
				resolvedBYOKRoute = route
				isBYOK = true
				isRelayed, routingStrategy, decisionReason = false, "", ""
				accountID, accountEmail = "", ""
				attribution.RuntimeModelID = route.Variant.RuntimeModelID
				if upstreamModelID != "" {
					attribution.UpstreamModelID = upstreamModelID
				} else if exec != nil && exec.TargetUpstreamModelID != "" {
					attribution.UpstreamModelID = exec.TargetUpstreamModelID
				}
				attribution.ProviderName = strings.TrimSpace(route.Provider.Name)
				attribution.RoutingStrategy, attribution.DecisionReason = "", ""
				attribution.IsRelayed = false
				identity = resolvedBYOKModelIdentity(route, exec, requestedModelID)
				if s.inFlightRegistry != nil {
					s.inFlightRegistry.SetContextProfile(reqID, s.ResolveBYOKModelContextProfile(route, attribution.UpstreamModelID, attribution.RuntimeModelID, attribution.ResponseModelID, attribution.RequestedModelID, modelID))
				}
				publishAttribution()
			},
			onResponseModel: onResponseModel,
			onStatusCode: func(code int) {
				attribution.StatusCode = code
				publishAttribution()
			},
		}},
	})
	statusCode := forwardRes.statusCode
	metrics = forwardRes.metrics
	upstreamErrorSource := forwardRes.errorSource
	upstreamErrorMessage := forwardRes.errorMessage
	attribution.StatusCode = statusCode
	if r.Context().Err() == context.Canceled {
		terminalPhase = model.PhaseCancelled
	} else if statusCode < 400 {
		if upstreamErrorSource == nil && (metrics == nil || !metrics.ResponseError) {
			terminalPhase = model.PhaseCompleted
		} else if upstreamErrorSource != nil && (*upstreamErrorSource == "UPSTREAM_TRANSPORT" || *upstreamErrorSource == "DOWNSTREAM_TRANSPORT") {
			terminalPhase = model.PhaseInterrupted
		}
	}
	duration := time.Since(start).Milliseconds()

	if s.activityStore != nil {
		relayCategory := ""
		if isRelayed {
			relayCategory = s.classifyRelayCategory(dCtx.HostAccountEmail)
		}
		byokProviderName := ""
		if isBYOK {
			byokProviderName = attribution.ProviderName
		}
		errMsg, errSrc := "", ""
		if statusCode >= 400 || upstreamErrorSource != nil {
			errMsg = fmt.Sprintf("上游返回状态码 %d", statusCode)
			errSrc = "UPSTREAM_RESPONSE"
			if upstreamErrorMessage != nil {
				errMsg = *upstreamErrorMessage
			}
			if upstreamErrorSource != nil {
				errSrc = *upstreamErrorSource
			}
		}
		responseErrorSource, responseErrorMessage := "", ""
		if metrics != nil && metrics.ResponseError {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游流返回错误事件"
		}
		recorder.RecordTerminal(terminalActivityParams{
			ReqID:               reqID,
			Request:             r,
			Path:                r.URL.Path,
			BodyBytes:           bodyBytes,
			Start:               start,
			DurationMs:          duration,
			Session:             sess,
			ModelID:             modelID,
			PricingModelID:      attribution.UpstreamModelID,
			AccountID:           accountID,
			AccountEmail:        accountEmail,
			IsOfficial:          false,
			IsRelayed:           isRelayed,
			RoutingStrategy:     routingStrategy,
			DecisionReason:      decisionReason,
			Attribution:         attribution,
			Identity:            identity,
			ByokProviderName:    byokProviderName,
			ByokRelayCategory:   relayCategory,
			StatusCode:          statusCode,
			Metrics:             metrics,
			UsageComplete:       upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil,
			RequestSucceeded:    upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil && (metrics == nil || !metrics.ResponseError),
			ContextWeights:      contextWeights,
			ContextProfile:      s.ResolveBYOKModelContextProfile(resolvedBYOKRoute, attribution.UpstreamModelID, attribution.RuntimeModelID, attribution.ResponseModelID, attribution.RequestedModelID, modelID),
			ErrorMessage:        errMsg,
			ErrorSource:         errSrc,
			ResponseErrorSource: responseErrorSource,
			ResponseErrorMsg:    responseErrorMessage,
		})
	}

	recorder.EmitTopologyEnd(reqID, modelID, duration)
}

type byokObservation struct {
	onResolved      func(*BYOKRoute, *ResolvedExecution, string)
	onResponseModel func(string)
	onStatusCode    func(int)
}

func resolvedBYOKModelIdentity(route *BYOKRoute, exec *ResolvedExecution, requestedModelID string) *model.ActivityModelIdentity {
	identity := &model.ActivityModelIdentity{
		RequestedModelID: nonEmptyString(requestedModelID),
		VariantID:        nonEmptyString(route.Variant.VariantID),
		CatalogModelID:   nonEmptyString(route.Variant.CatalogModelID),
		RuntimeModelID:   nonEmptyString(route.Variant.RuntimeModelID),
		BindingID:        nonEmptyString(route.Binding.BindingID),
		ProviderConfigID: nonEmptyString(route.Provider.ID),
		ProviderModelID:  nonEmptyString(route.Binding.ProviderModelID),
		ProviderVendor:   nonEmptyString(route.Binding.ProviderVendor),
		CanonicalModelID: nonEmptyString(route.CanonicalModelID),
		DisplayName:      nonEmptyString(route.DisplayName),
	}
	if exec != nil && exec.FinalReasoningLevel != nil {
		level := *exec.FinalReasoningLevel
		identity.ReasoningProfile = &model.ActivityReasoningProfile{Level: &level}
	}
	return identity
}

// byokPrepared 是入口一次性解析的 BYOK 请求上下文，转发阶段直接复用，
// 避免同一请求内重复读取配置、解析生图意图、路由与会话 ID。
type byokPrepared struct {
	cfg              model.AppConfig
	route            *BYOKRoute
	wantsImageOutput bool
	sessionID        string
}

func prepareBYOKRequest(cfg model.AppConfig, bodyBytes []byte, modelID, sessionID string, officialIDs map[string]bool) byokPrepared {
	// 请求体中的显式生图意图使未配置的官方生图模型 ID 能重定向到已配置的 BYOK 生图模型
	wantsImageOutput := RequestWantsImageOutput(bodyBytes)
	route, _ := ResolveBYOKRouteWithIntent(cfg, modelID, wantsImageOutput, officialIDs)
	return byokPrepared{cfg: cfg, route: route, wantsImageOutput: wantsImageOutput, sessionID: sessionID}
}

// buildBYOKPassthroughBody 构造同协议直通的上游请求体：剥壳或改写模型名，再应用生效参数。
func (s *Server) buildBYOKPassthroughBody(
	bodyBytes []byte,
	route *BYOKRoute,
	exec *ResolvedExecution,
	diag *model.DiagnosticCollector,
	sessionID, thoughtScopeKey string,
) []byte {
	var upstreamBody []byte
	if route.Provider.Protocol == model.ProtocolGeminiGenerateContent {
		// Gemini / Vertex AI 标准 generateContent 仅接收 GenerateContentRequest 本体，
		// 需剥离 Cloud Code (/v1internal) 外壳及网关路由字段，同时无损保留内层 thoughtSignature 等字段。
		upstreamBody = unwrapGeminiRequestBody(bodyBytes)
		upstreamBody, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, upstreamBody)
	} else {
		_, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, nil)
		// 重写请求体中的模型标识，让上游按真实 Provider 模型名执行
		upstreamBody = rewriteModelField(bodyBytes, exec.TargetUpstreamModelID)
	}
	// 应用生效参数（温度 / topP / topK / maxTokens / extraBody）
	return applyParamOverrides(upstreamBody, exec, diag)
}
