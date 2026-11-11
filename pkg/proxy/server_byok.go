package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	start := time.Now()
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

	sessionID := reqMeta.SessionID
	if sessionID == "" {
		sessionID = ExtractSessionID(r, bodyBytes)
	}

	purpose := DetectRequestPurpose(bodyBytes, r.URL.Path, requestedModelID)
	compressionState := purpose.CompressionState
	checkpointIndex := purpose.CheckpointIndex
	isAuxTask := IsAuxiliaryTask(compressionState) || isBackgroundNonAgentRequest(bodyBytes)

	clientSource := DetectClientSource(r, sessionID)
	isMonitoring := compressionState == CompressionStateAgentMonitoring
	isSubagent := !isMonitoring && DetectIsSubagent(r, sessionID, bodyBytes)
	parentSessionID := ""
	if sessionID != "" && !isMonitoring {
		parentSessionID = s.resolveParentSessionID(sessionID)
	}
	if parentSessionID != "" && !isMonitoring {
		isSubagent = true
	}
	if isSubagent {
		if purpose.ParentSessionID == "" && parentSessionID != "" {
			purpose.ParentSessionID = parentSessionID
		}
		if purpose.SubagentTask == "" {
			purpose.SubagentTask = ExtractSubagentTask(bodyBytes)
		}
	}

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	hostAccount := s.findHostOrActiveAccount(incomingToken, clientSource)

	if s.configStore != nil && !alreadyRewritten && !isAuxTask {
		cfg := s.configStore.Get()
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
	var byokRoute *BYOKRoute
	officialIDs := s.officialRuntimeModelIDs()
	if s.configStore != nil {
		cfg := s.configStore.Get()
		byokRoute, _ = ResolveBYOKRouteWithIntent(cfg, modelID, RequestWantsImageOutput(bodyBytes), officialIDs)
	}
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
			topologyLabel = ResolveTopologyModelLabel(s.configStore.Get(), modelID, bodyBytes, officialIDs)
		}
		reqID = s.inFlightRegistry.RegisterSession(r, sessionID, clientSource, accountEmail, topologyLabel, isSubagent, !isBYOK, accountID, attribution)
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

	if s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:        "request_start",
			RequestID:   reqID,
			ModelID:     modelID,
			AccountID:   accountID,
			AccountName: accountEmail,
			Client:      clientSource,
			IsRelayed:   isRelayed,
		})
	}

	// 在途半成品日志：请求一进入转发即刻落库，前端立即呈现 pending 行
	// （1:1 对齐 CMP ActivityRecorder.startActivity）
	s.recordPendingActivity(reqID, r.Method, r.URL.Path, sessionID, clientSource, modelID, start.UnixMilli(), isSubagent, false, compressionState, checkpointIndex, byokRoute, &purpose)

	// 真实 BYOK 转发链路：解析路由 -> 组装上游请求 -> 流式/非流式回写
	resolvedBYOKRoute := byokRoute
	var statusCode int
	var upstreamErrorSource, upstreamErrorMessage *string
	statusCode, metrics = s.forwardBYOK(w, r, bodyBytes, modelID, isStream, reqID, clientSource, &upstreamErrorSource, &upstreamErrorMessage, start, byokObservation{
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
	})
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
		// 切号原因类别：用于中枢调度条区分「429 限流冷却」与「额度告急」
		// （对齐 CMP `DecisionCategory.FAILOVER_RATE_LIMIT / FAILOVER_EXHAUSTED` 的展示口径）
		relayCategory := ""
		if isRelayed {
			relayCategory = s.classifyRelayCategory(dCtx.HostAccountEmail)
		}

		var extraMetaJSON *string
		// Keep the executed upstream namespace. A canonical identity is not evidence
		// that another provider's price applies; an unmatched upstream stays unpriced.
		metaMap := s.activityUsageMetadata(attribution.UpstreamModelID, metrics, upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil, false)
		ApplyPurposeToMetadata(metaMap, purpose)
		if metrics != nil {
			if metrics.OutputText != "" {
				ExtractResponsePurpose(metrics.OutputText, purpose, metaMap)
			}
			if ctxTokens := int64(metrics.InputTokens) + int64(metrics.CacheReadTokens) + int64(metrics.CacheWriteTokens); ctxTokens > 0 {
				if cb := BuildContextBreakdownWithProfile(
					contextWeights,
					ctxTokens,
					s.ResolveBYOKModelContextProfile(resolvedBYOKRoute, attribution.UpstreamModelID, attribution.RuntimeModelID, attribution.ResponseModelID, attribution.RequestedModelID, modelID),
				); cb != nil {
					metaMap["context_breakdown"] = cb
				}
			}
		}
		if relayCategory != "" {
			metaMap["relay_category"] = relayCategory
		}
		if decisionReason != "" {
			metaMap["decision_reason"] = decisionReason
		}
		requestSucceeded := upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil && (metrics == nil || !metrics.ResponseError)
		compressionPatch := s.applySessionCompressionMetadata(metaMap, reqID, purpose, sessionID, isAuxTask, isSubagent, metrics, requestSucceeded)
		if len(metaMap) > 0 {
			meta, _ := json.Marshal(metaMap)
			mStr := string(meta)
			extraMetaJSON = &mStr
		}

		var identityJSON *string
		if identity != nil {
			if raw, err := json.Marshal(identity); err == nil {
				encoded := string(raw)
				identityJSON = &encoded
			}
		}

		finalLog := &model.ActivityLog{
			ID:                    reqID,
			Timestamp:             start.UnixMilli(),
			Method:                r.Method,
			Path:                  r.URL.Path,
			StatusCode:            statusCode,
			DurationMs:            duration,
			ModelID:               &modelID,
			ModelIdentityJSON:     identityJSON,
			ClientSource:          &clientSource,
			IsOfficialPassthrough: false,
			RoutedAccountID:       &accountID,
			RoutedAccountEmail:    &accountEmail,
			IsRelayed:             isRelayed,
			ExtraMetadataJSON:     extraMetaJSON,
			IsSubagent:            isSubagent,
		}
		applyActivityMetrics(finalLog, metrics)
		state := string(compressionState)
		finalLog.CompressionState = &state
		finalLog.CheckpointIndex = checkpointIndex

		// 录制字段补全（对齐 CMP ActivityRecorder 的 finishActivity 字段集）：
		// 会话、调度策略、BYOK 供应商、流式性能细分与缓存 Token 维度
		if sessionID != "" {
			sid := sessionID
			finalLog.SessionID = &sid
		}
		if routingStrategy != "" {
			st := string(routingStrategy)
			finalLog.RoutingStrategy = &st
		}
		if isBYOK {
			provider := attribution.ProviderName
			finalLog.ProviderName = nonEmptyString(provider)
		}
		if statusCode >= 400 || upstreamErrorSource != nil {
			msg := fmt.Sprintf("上游返回状态码 %d", statusCode)
			src := "UPSTREAM_RESPONSE"
			if upstreamErrorMessage != nil {
				msg = *upstreamErrorMessage
			}
			if upstreamErrorSource != nil {
				src = *upstreamErrorSource
			}
			finalLog.ErrorMessage = &msg
			finalLog.ErrorSource = &src
		}
		responseErrorSource, responseErrorMessage := "", ""
		if metrics != nil && metrics.ResponseError {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游流返回错误事件"
		}
		applyTerminalActivityError(finalLog, r.Context().Err(), responseErrorSource, responseErrorMessage)

		payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
		s.enqueueActivity(finalLog, payload)
		s.commitCompressionTaskPatch(compressionPatch)
	}

	if s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:       "request_end",
			RequestID:  reqID,
			ModelID:    modelID,
			DurationMs: duration,
		})
	}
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

// forwardBYOK 执行真实的 BYOK 上游转发，返回上游状态码与流式性能指标。
func (s *Server) forwardBYOK(
	w http.ResponseWriter,
	r *http.Request,
	bodyBytes []byte,
	requestedModelID string,
	stream bool,
	reqID string,
	clientSource string,
	errorSource **string,
	errorMessage **string,
	start time.Time,
	observations ...byokObservation,
) (int, *SSEMetrics) {
	onResponseModel := func(modelID string) {
		for _, observation := range observations {
			if observation.onResponseModel != nil {
				observation.onResponseModel(modelID)
			}
		}
	}
	markFailure := func(source string, err error) {
		if err == nil {
			return
		}
		message := err.Error()
		if errorSource != nil {
			*errorSource = &source
		}
		if errorMessage != nil {
			*errorMessage = &message
		}
	}
	cfg := s.configStore.Get()

	// 请求体已在入参中给出：据此判断显式生图意图，
	// 使未配置的官方生图模型 ID 能重定向到已配置的 BYOK 生图模型
	// （1:1 对齐 Kotlin RouteResolver.resolveImageGenerationVariant）
	wantsImageOutput := RequestWantsImageOutput(bodyBytes)
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, wantsImageOutput, s.officialRuntimeModelIDs())
	if !ok {
		markFailure("STUDIO_PROXY", fmt.Errorf("模型未配置可用的 Provider 路由: %s", requestedModelID))
		http.Error(w, fmt.Sprintf("模型未配置可用的 Provider 路由: %s", requestedModelID), http.StatusNotFound)
		return http.StatusNotFound, nil
	}

	upstreamURL, err := BuildUpstreamURL(route.Provider, route.ProviderModelID, stream)
	if err != nil {
		log.Printf("[ProxyServer] Provider 上游地址组装失败: %v", err)
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "上游地址组装失败: "+err.Error(), http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}

	// 诊断收集器：记录有损改写（参数清洗 / 预算钳位），
	// 最终按 ToolLossPolicy 门禁并在响应头回传
	// （1:1 对齐 CMP ConversionDiagnosticCollector + X-Antigravity-Diagnostics）
	diag := model.NewDiagnosticCollector()

	// 解析完整执行参数：推理档位映射 + 参数覆盖 + 受保护 extra_body 剔除
	// （1:1 对齐 Kotlin RouteResolver.buildResolvedRoute）
	if route.Variant == nil || route.Binding == nil {
		markFailure("STUDIO_PROXY", fmt.Errorf("路由上下文不完整，无法解析执行参数"))
		http.Error(w, "路由上下文不完整，无法解析执行参数", http.StatusInternalServerError)
		return http.StatusInternalServerError, nil
	}
	root := decodeJSONObject(bodyBytes)
	exec, err := ResolveExecution(cfg, route.Variant, extractParameterOverridesFromRoot(root, wantsImageOutput))
	if err != nil {
		log.Printf("[ProxyServer] 执行参数解析失败 variant=%s: %v", route.VariantID, err)
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "执行参数解析失败: "+err.Error(), http.StatusBadRequest)
		return http.StatusBadRequest, nil
	}

	for _, observation := range observations {
		if observation.onResolved != nil {
			observation.onResolved(route, exec, exec.TargetUpstreamModelID)
		}
	}

	// 输入 Token 本地预检：超出模型声明上限时直接以 400 拒绝，
	// 避免上游返回难以归因的上下文超限错误
	// （1:1 对齐 Kotlin RouteResolver.validateInputTokenBudget）
	if budgetErr := ValidateInputTokenBudget(
		route.Provider, *route.Binding, root, exec.ExtraBody,
	); budgetErr != nil {
		log.Printf("[ProxyServer] 输入 Token 预检拒绝 provider=%s: %v", route.Provider.Name, budgetErr)
		markFailure("STUDIO_PROXY", budgetErr)
		http.Error(w, budgetErr.Error(), http.StatusBadRequest)
		return http.StatusBadRequest, nil
	}

	// 协议转换判定：上下游协议不同且已具备该方向实现时，走 Neutral 中转链路。
	// （1:1 对齐 CMP ByokForwardHandler：入站归一 -> Provider 适配 -> 下游编码）
	downstream := DetectDownstreamProtocol(r.URL.Path)
	convertProtocol := NeedsConversion(downstream, route.Provider.Protocol) &&
		CanConvert(downstream, route.Provider.Protocol)

	sessionID := ExtractSessionID(r, bodyBytes)
	releaseReplay, replayGeneration, replayErr := s.historyReplay.Acquire(r.Context(), sessionID)
	if replayErr != nil {
		status, source := http.StatusServiceUnavailable, "STUDIO_PROXY"
		if r.Context().Err() != nil {
			status, source = 499, "REQUEST_CANCELLED"
		}
		markFailure(source, replayErr)
		http.Error(w, replayErr.Error(), status)
		return status, nil
	}
	defer releaseReplay()
	scopeJSON, _ := json.Marshal(struct {
		Provider  model.Provider
		Execution *ResolvedExecution
	}{route.Provider, exec})
	replayScope := sha256.Sum256(scopeJSON)
	thoughtScopeKey := "byok:" + route.Provider.ID + ":" + exec.TargetUpstreamModelID
	var upstreamBody []byte
	imageIntent := false
	if convertProtocol {
		_, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, nil)
		neutralReq, parseErr := ParseInboundRequestWithDiagnostics(bodyBytes, stream, diag, downstream)
		if parseErr != nil {
			log.Printf("[ProxyServer] 入站请求归一失败 variant=%s: %v", route.VariantID, parseErr)
			markFailure("STUDIO_ADAPTER", parseErr)
			status := http.StatusBadRequest
			if json.Valid(bodyBytes) {
				status = http.StatusUnprocessableEntity
				diag.RecordError(model.DiagnosticUnsupportedInputContent, parseErr.Error(), route.Provider.Protocol)
				emitDiagnostics(w, diag)
			}
			http.Error(w, "请求格式无法转换为上游协议: "+parseErr.Error(), status)
			return status, nil
		}
		neutralReq.TargetModelID = exec.TargetUpstreamModelID
		if neutralReq.TargetModelID == "" {
			neutralReq.TargetModelID = route.ProviderModelID
		}
		neutralReq.Stream = stream
		if route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			s.historyReplay.Allow(neutralReq, sessionID, replayScope)
		} else {
			s.historyReplay.Store(sessionID, replayScope, nil, replayGeneration)
		}

		// 生图意图：改写为 OpenAI /images/generations（仅 OpenAI Chat Provider 支持）
		if IsImageIntent(neutralReq) && route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			if imageURL, urlErr := BuildOpenAIImageEndpoint(route.Provider); urlErr == nil {
				upstreamURL = imageURL
				imageIntent = true
			}
		}

		if imageIntent {
			upstreamBody, err = BuildOpenAIImageRequest(neutralReq, route.ProviderModelID)
		} else {
			upstreamBody, err = BuildUpstreamBody(route.Provider.Protocol, neutralReq, exec, diag)
			if err == nil && route.Provider.Protocol == model.ProtocolGeminiGenerateContent {
				upstreamBody, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, upstreamBody)
			}
		}
		if err != nil {
			log.Printf("[ProxyServer] 上游请求体构造失败 variant=%s: %v", route.VariantID, err)
			markFailure("STUDIO_ADAPTER", err)
			http.Error(w, "上游请求体构造失败: "+err.Error(), http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
	} else {
		s.historyReplay.Store(sessionID, replayScope, nil, replayGeneration)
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
		upstreamBody = applyParamOverrides(upstreamBody, exec, diag)
	}

	// 工具/参数丢失门禁：出现 ERROR 级诊断（STRICT 下任意诊断）时以 422 拒绝
	if policyErr := diag.CheckLossPolicy(model.ParseToolLossPolicy(
		r.Header.Get("X-Antigravity-Tool-Loss-Policy"))); policyErr != nil {
		log.Printf("[ProxyServer] 工具丢失门禁拒绝 variant=%s: %v", route.VariantID, policyErr)
		markFailure("STUDIO_ADAPTER", policyErr)
		http.Error(w, policyErr.Error(), http.StatusUnprocessableEntity)
		return http.StatusUnprocessableEntity, nil
	}

	upstreamBody = s.stripCachedUnsupportedBYOKParams(route.Provider.ID, exec.TargetUpstreamModelID, upstreamBody)
	client := s.generationHTTPClient(nil)
	// 服务账号 JSON 鉴权：换取 access token，并把 Vertex 地址补全为项目级路径
	upstreamURL, googleToken, err := network.ResolveGoogleServiceAccountAuth(r.Context(), client, route.Provider, upstreamURL)
	if err != nil {
		log.Printf("[ProxyServer] Provider 服务账号鉴权失败 provider=%s: %v", route.Provider.Name, err)
		markFailure("UPSTREAM_AUTH", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}
	var resolvedNotified bool
	sendUpstream := func(bodyBytes []byte) (*http.Response, error, error) {
		req, reqErr := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return nil, reqErr, nil
		}
		if !resolvedNotified {
			resolvedNotified = true
			for _, observation := range observations {
				if observation.onResolved != nil {
					observation.onResolved(route, exec, outgoingModelID(bodyBytes, req.URL.Path))
				}
			}
		}
		// 透传客户端头，再覆盖协议鉴权与 Provider 自定义头
		for k, vv := range r.Header {
			for _, v := range vv {
				req.Header.Add(k, v)
			}
		}
		req.Header.Set("Content-Type", "application/json")
		if stream {
			req.Header.Set("Accept", "text/event-stream")
		}
		// 逐跳头不向上游透传
		req.Header.Del("Host")
		req.Header.Del("Content-Length")
		req.Header.Del("Connection")
		// /v1internal 入站携带的是宿主访问官方 Cloud Code 的 OAuth 令牌，禁止透传给 BYOK 上游
		if IsCloudCodeEnvelope(r.URL.Path) {
			req.Header.Del("Authorization")
		}
		ApplyProviderAuth(req.Header, route.Provider)
		network.ApplyGoogleBearer(req.Header, route.Provider, googleToken)
		// 网关需要解析响应，不能沿用客户端（或自定义头）的压缩协商。
		// 优先请求明文，仍兼容不遵循 identity、主动返回 gzip 的上游。
		req.Header.Set("Accept-Encoding", "identity")

		resp, doErr := client.Do(req)
		if doErr != nil {
			return nil, nil, doErr
		}
		encoding := strings.ToLower(strings.TrimSpace(strings.Join(resp.Header.Values("Content-Encoding"), ",")))
		switch encoding {
		case "", "identity":
		case "gzip", "x-gzip":
			decoded, gzErr := gzip.NewReader(resp.Body)
			if gzErr != nil {
				_ = resp.Body.Close()
				return nil, fmt.Errorf("上游响应解压失败: %w", gzErr), nil
			}
			origBody := resp.Body
			resp.Body = &gzipReadCloser{Reader: decoded, underlying: origBody}
			resp.Uncompressed = true
			resp.ContentLength = -1
			resp.Header.Del("Content-Length")
		default:
			_ = resp.Body.Close()
			return nil, fmt.Errorf("上游响应解压失败: 不支持的上游 Content-Encoding: %s", encoding), nil
		}
		// 解析与转码后回写的是明文，绝不能保留上游压缩标记。
		resp.Header.Del("Content-Encoding")
		return resp, nil, nil
	}

	upstreamResp, reqOrDecodeErr, transportErr := sendUpstream(upstreamBody)
	if reqOrDecodeErr != nil && upstreamResp == nil && transportErr == nil {
		if strings.HasPrefix(reqOrDecodeErr.Error(), "上游响应解压失败:") {
			markFailure("UPSTREAM_PROTOCOL", reqOrDecodeErr)
			http.Error(w, reqOrDecodeErr.Error(), http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
		markFailure("STUDIO_PROXY", reqOrDecodeErr)
		http.Error(w, "无法创建上游请求: "+reqOrDecodeErr.Error(), http.StatusInternalServerError)
		return http.StatusInternalServerError, nil
	}
	if transportErr != nil {
		log.Printf("[ProxyServer] BYOK 上游请求失败 provider=%s: %v", route.Provider.Name, transportErr)
		source := "UPSTREAM_TRANSPORT"
		statusCode := http.StatusBadGateway
		message := "上游服务不可达: " + transportErr.Error()
		if r.Context().Err() == context.Canceled {
			source = "REQUEST_CANCELLED"
			statusCode = 499
			message = "客户端取消了请求"
		}
		if errorSource != nil {
			*errorSource = &source
		}
		if errorMessage != nil {
			*errorMessage = &message
		}
		http.Error(w, message, statusCode)
		return statusCode, nil
	}

	// 当上游返回 413（或 400 请求体体积超限）时，被动剥离早期历史轮次的内联媒体并原地重试一次。
	if isPayloadTooLargeResponse(upstreamResp) {
		if strippedBody, strippedCount := tryStripHistoricalInlineMedia(upstreamBody); strippedCount > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并重试 provider=%s model=%s",
				upstreamResp.StatusCode, strippedCount, len(upstreamBody), len(strippedBody), route.Provider.Name, exec.TargetUpstreamModelID)
			retryResp, retryReqErr, retryTransportErr := sendUpstream(strippedBody)
			if retryReqErr == nil && retryTransportErr == nil && retryResp != nil {
				_ = upstreamResp.Body.Close()
				upstreamResp = retryResp
				upstreamBody = strippedBody
			} else if retryResp != nil {
				_ = retryResp.Body.Close()
			}
		}
	}

	// 当 Gemini / Vertex AI 上游返回 400 Invalid thought signature 时，自动清洗异源历史思考签名并原地重试一次。
	if route.Provider.Protocol == model.ProtocolGeminiGenerateContent && isInvalidThoughtSignatureResponse(upstreamResp) {
		if sanitizedBody, sanitizedTurns := s.thoughtSignatures.SanitizeOnError(sessionID, thoughtScopeKey, upstreamBody); sanitizedTurns > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并重试 provider=%s model=%s",
				sanitizedTurns, route.Provider.Name, exec.TargetUpstreamModelID)
			retryResp, retryReqErr, retryTransportErr := sendUpstream(sanitizedBody)
			if retryReqErr == nil && retryTransportErr == nil && retryResp != nil {
				_ = upstreamResp.Body.Close()
				upstreamResp = retryResp
				upstreamBody = sanitizedBody
			} else if retryResp != nil {
				_ = retryResp.Body.Close()
			}
		}
	}

	// 当上游返回 400 / 422 且明确指认拒绝了某个可选参数（如 reasoning_effort / temperature 等）时，
	// 记录到缓存、自动剥离该参数并原地重试一次。
	if upstreamResp.StatusCode == http.StatusBadRequest || upstreamResp.StatusCode == http.StatusUnprocessableEntity {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		if strippedBody, strippedKeys := s.tryStripUnsupportedBYOKParams(route.Provider.ID, exec.TargetUpstreamModelID, upstreamBody, snippet); len(strippedKeys) > 0 {
			_ = upstreamResp.Body.Close()
			log.Printf("[ProxyServer] BYOK 上游拒绝可选参数 %v，自动剥离并重试 provider=%s model=%s",
				strippedKeys, route.Provider.Name, exec.TargetUpstreamModelID)
			retryResp, retryReqErr, retryTransportErr := sendUpstream(strippedBody)
			if retryReqErr == nil && retryTransportErr == nil && retryResp != nil {
				upstreamResp = retryResp
				upstreamBody = strippedBody
			} else {
				if retryResp != nil {
					_ = retryResp.Body.Close()
				}
				upstreamResp.Body = io.NopCloser(bytes.NewReader(snippet))
			}
		} else {
			upstreamResp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(snippet), upstreamResp.Body))
		}
	}
	defer upstreamResp.Body.Close()

	for _, observation := range observations {
		if observation.onStatusCode != nil {
			observation.onStatusCode(upstreamResp.StatusCode)
		}
	}
	if headerModel := sniffModelFromHeaders(upstreamResp.Header); headerModel != "" {
		for _, observation := range observations {
			if observation.onResponseModel != nil {
				observation.onResponseModel(headerModel)
			}
		}
	}

	// 上游错误可诊断：把响应体片段写入日志（同时保留给下游透传）
	if upstreamResp.StatusCode >= 400 {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		log.Printf("[ProxyServer] BYOK 上游错误 provider=%s model=%s status=%d body=%s",
			route.Provider.Name, exec.TargetUpstreamModelID, upstreamResp.StatusCode, truncateForLog(snippet, 800))
		if payload, ok := parseOfficialErrorPayload(snippet); ok && strings.TrimSpace(payload.Error.Message) != "" {
			markFailure("UPSTREAM_RESPONSE", errors.New(strings.TrimSpace(payload.Error.Message)))
		}
		upstreamResp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(snippet), upstreamResp.Body))
	}

	// 回写上游响应头（剔除逐跳与长度相关头，避免流式截断）
	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	contentType := upstreamResp.Header.Get("Content-Type")
	isStreaming := strings.Contains(contentType, "event-stream")

	// 生图响应：解析 b64_json 后按下游协议编码为内联图片
	if imageIntent && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		rawBody, readErr := io.ReadAll(upstreamResp.Body)
		if readErr != nil {
			markFailure("UPSTREAM_TRANSPORT", readErr)
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)
			return upstreamResp.StatusCode, nil
		}
		observeResponseModel(rawBody, onResponseModel)
		chunks, decodeErr := DecodeOpenAIImageResponse(rawBody)
		if decodeErr != nil {
			markFailure("UPSTREAM_PROTOCOL", decodeErr)
			log.Printf("[ProxyServer] 生图响应解析失败: %v", decodeErr)
			w.Header().Set("Content-Type", "application/json")
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)
			_, _ = w.Write(rawBody)
			return upstreamResp.StatusCode, nil
		}
		payload, metrics, encodeErr := EncodeNeutralNonStream(
			chunks, downstream, IsCloudCodeEnvelope(r.URL.Path), requestedModelID)
		metrics = observeNonStreamUsage(rawBody, metrics)
		if encodeErr != nil {
			markFailure("STUDIO_ADAPTER", encodeErr)
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)
			return upstreamResp.StatusCode, nil
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Del("Content-Length")
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		_, writeErr := w.Write(payload)
		markFailure("DOWNSTREAM_TRANSPORT", writeErr)
		return upstreamResp.StatusCode, metrics
	}

	// 协议转换回写：上游响应先解码为中立分片，再按客户端协议编码。
	// 仅在上游 2xx 时转换；错误响应保持原样透传，便于客户端看到上游原始报错。
	if convertProtocol && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		cloudCode := IsCloudCodeEnvelope(r.URL.Path)
		if isStreaming {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Accel-Buffering", "no")
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)

			var recordedTTFT int64
			usageObserver := NewStreamObserverWithStartTime(start, nil)
			if s.inFlightRegistry != nil {
				usageObserver.onContext = func(ctxTokens int64) {
					s.inFlightRegistry.SetContextTokens(reqID, ctxTokens)
				}
			}
			metrics, convertErr := ConvertStreamWithStart(
				w,
				io.TeeReader(upstreamResp.Body, usageObserver),
				route.Provider.Protocol,
				downstream,
				cloudCode,
				requestedModelID,
				start,
				func(tokens int, isFirst bool) {
					elapsed := time.Since(start).Milliseconds()
					if elapsed <= 0 {
						elapsed = 1
					}
					if isFirst && recordedTTFT == 0 {
						recordedTTFT = elapsed
					}
					if s.inFlightRegistry != nil {
						s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
					}
					if isFirst && s.onEvent != nil {
						s.onEvent(model.TopologyEvent{
							Type:      "token_chunk",
							RequestID: reqID,
							ModelID:   requestedModelID,
							Tokens:    tokens,
						})
					}
				},
				onResponseModel,
			)
			usageObserver.Finalize(time.Since(start).Milliseconds(), upstreamResp.StatusCode)
			metrics = usageObserver.applyUsage(metrics, convertErr == nil)
			if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
				metrics.FirstTokenMs = recordedTTFT
			}
			if convertErr != nil {
				log.Printf("[ProxyServer] 下游协议编码失败 variant=%s: %v", route.VariantID, convertErr)
				source := conversionFailureSource(convertErr)
				if r.Context().Err() == context.Canceled {
					source = "REQUEST_CANCELLED"
				}
				markFailure(source, convertErr)
			}
			if convertErr == nil {
				s.historyReplay.Store(sessionID, replayScope, metrics.historyReplay, replayGeneration)
			}
			return upstreamResp.StatusCode, metrics
		}

		rawBody, readErr := io.ReadAll(upstreamResp.Body)
		if readErr != nil {
			log.Printf("[ProxyServer] 读取上游非流式响应失败 variant=%s: %v", route.VariantID, readErr)
			source := "UPSTREAM_TRANSPORT"
			if r.Context().Err() == context.Canceled {
				source = "REQUEST_CANCELLED"
			}
			markFailure(source, readErr)
			emitDiagnostics(w, diag)
			http.Error(w, "读取上游响应失败", http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
		converted, metrics, convertErr := ConvertNonStream(rawBody, route.Provider.Protocol, downstream, cloudCode, requestedModelID, onResponseModel)
		metrics = observeNonStreamUsage(rawBody, metrics)
		if convertErr != nil {
			log.Printf("[ProxyServer] 非流式协议转换失败 variant=%s: %v", route.VariantID, convertErr)
			markFailure(conversionFailureSource(convertErr), convertErr)
			emitDiagnostics(w, diag)
			http.Error(w, "上游响应无法转换为客户端协议: "+convertErr.Error(), http.StatusBadGateway)
			metrics.ResponseError = true
			metrics.UsageComplete = false
			return http.StatusBadGateway, metrics
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Del("Content-Length")
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		_, writeErr := w.Write(converted)
		markFailure("DOWNSTREAM_TRANSPORT", writeErr)
		if writeErr == nil {
			s.historyReplay.Store(sessionID, replayScope, metrics.historyReplay, replayGeneration)
		}
		return upstreamResp.StatusCode, metrics
	}

	needsCloudCodeWrap := route.Provider.Protocol == model.ProtocolGeminiGenerateContent &&
		IsCloudCodeEnvelope(r.URL.Path) &&
		upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300
	if needsCloudCodeWrap {
		w.Header().Del("Content-Length")
	}
	emitDiagnostics(w, diag)
	w.WriteHeader(upstreamResp.StatusCode)

	responseBody := &responseTransportReader{Reader: upstreamResp.Body}
	var streamSource io.Reader = responseBody
	if needsCloudCodeWrap {
		if isStreaming {
			streamSource = newCloudCodeSSEWrapReader(responseBody)
		} else {
			streamSource = newCloudCodeJSONWrapReader(responseBody)
		}
	}
	if isStreaming {
		var recordedTTFT int64
		var onContext func(int64)
		if s.inFlightRegistry != nil {
			onContext = func(ctxTokens int64) {
				s.inFlightRegistry.SetContextTokens(reqID, ctxTokens)
			}
		}
		metrics, streamErr := StreamSSEThroughWithContext(w, streamSource, start, func(tokens int, isFirst bool) {
			elapsed := time.Since(start).Milliseconds()
			if elapsed <= 0 {
				elapsed = 1
			}
			if isFirst && recordedTTFT == 0 {
				recordedTTFT = elapsed
			}
			if s.inFlightRegistry != nil {
				s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
			}
			if isFirst && s.onEvent != nil {
				s.onEvent(model.TopologyEvent{
					Type:      "token_chunk",
					RequestID: reqID,
					ModelID:   requestedModelID,
					Tokens:    tokens,
				})
			}
		}, onContext, onResponseModel)
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
			s.thoughtSignatures.RecordIssued(thoughtScopeKey, metrics.ThoughtSignatures)
		}
		if !(upstreamResp.StatusCode >= 400 && errors.Is(streamErr, errIncompleteSSE)) {
			markFailure(responseBody.errorSource(streamErr), streamErr)
		}
		return upstreamResp.StatusCode, metrics
	}

	metrics, copyErr := copyResponseWithUsageObservation(w, streamSource, onResponseModel)
	if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
		s.thoughtSignatures.RecordIssued(thoughtScopeKey, metrics.ThoughtSignatures)
	}
	markFailure(responseBody.errorSource(copyErr), copyErr)
	if metrics.ResponseError {
		markFailure("UPSTREAM_RESPONSE", fmt.Errorf("上游响应包含错误"))
	}
	return upstreamResp.StatusCode, metrics
}

// decodeJSONObject 解析请求体为 JSON 对象；非对象或解析失败时返回 nil，
// 由调用方按"放行"处理（与 CMP 的失败即放行语义一致）。
func decodeJSONObject(body []byte) map[string]any {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	return root
}

// emitDiagnostics 把转换诊断写入响应头
// （1:1 对齐 Kotlin ByokForwardHandler 的 X-Antigravity-Diagnostics 回写）。
func emitDiagnostics(w http.ResponseWriter, diag *model.DiagnosticCollector) {
	encoded := model.EncodeDiagnosticsHeader(diag.GetAll())
	if encoded != "" {
		w.Header().Set("X-Antigravity-Diagnostics", encoded)
	}
}

// rewriteModelField 将请求体中的 model 字段改写为 Provider 侧真实模型 ID。
func rewriteModelField(body []byte, providerModelID string) []byte {
	if providerModelID == "" {
		return body
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return body
	}
	if _, ok := root["model"]; !ok {
		return body
	}
	root["model"] = providerModelID
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
}

// geminiStandardRequestFields 是标准 Gemini / Vertex GenerateContentRequest 支持的顶层字段，
// 当外层请求将这些字段放在 request 包装层同级时，解包时在内部未定义的情况下予以保留。
var geminiStandardRequestFields = []string{
	"contents",
	"systemInstruction", "system_instruction",
	"tools",
	"toolConfig", "tool_config",
	"safetySettings", "safety_settings",
	"cachedContent", "cached_content",
	"generationConfig", "generation_config",
	"labels",
}

// geminiEnvelopeAndRoutingFields 是 Cloud Code (/v1internal) 外壳及网关路由扩展字段，
// 标准 Gemini API 与 Vertex AI generateContent 会对未知顶层字段直接返回 400 INVALID_ARGUMENT。
var geminiEnvelopeAndRoutingFields = []string{
	"model", "requestedModel", "requested_model", "planModel", "plan_model", "modelId", "model_id",
	"project", "request", "requestId", "request_id", "requestType", "request_type",
	"userAgent", "user_agent", "enabledCreditTypes", "enabled_credit_types",
	"session_id", "sessionId", "stream", "streaming",
}

// unwrapGeminiRequestBody 解包 Cloud Code (/v1internal) 的 request 外壳并剥离非标准顶层字段，
// 使用 json.RawMessage 保持 contents（含 thoughtSignature、inlineData 等）字节级无损。
func unwrapGeminiRequestBody(body []byte) []byte {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil || root == nil {
		return body
	}
	if rawReq, ok := root["request"]; ok && len(bytes.TrimSpace(rawReq)) > 0 {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rawReq, &inner); err == nil && inner != nil {
			for _, key := range geminiStandardRequestFields {
				if val, exists := root[key]; exists {
					if _, innerExists := inner[key]; !innerExists {
						inner[key] = val
					}
				}
			}
			root = inner
		}
	}
	for _, key := range geminiEnvelopeAndRoutingFields {
		delete(root, key)
	}
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
}

// wrapCloudCodeJSONBody 将标准 Gemini / Vertex GenerateContentResponse 包装为
// Cloud Code (/v1internal) 期望的 {"response": ..., "traceId": "", "metadata": {}} 结构。
func wrapCloudCodeJSONBody(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return raw
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return raw
	}
	if _, hasResp := probe["response"]; hasResp {
		return raw
	}
	if _, hasErr := probe["error"]; hasErr {
		return raw
	}
	wrapped, err := json.Marshal(struct {
		Response json.RawMessage `json:"response"`
		TraceID  string          `json:"traceId"`
		Metadata map[string]any  `json:"metadata"`
	}{
		Response: json.RawMessage(trimmed),
		TraceID:  "",
		Metadata: map[string]any{},
	})
	if err != nil {
		return raw
	}
	return wrapped
}

type cloudCodeSSEWrapReader struct {
	reader *bufio.Reader
	buf    bytes.Buffer
	eof    bool
}

func newCloudCodeSSEWrapReader(r io.Reader) io.Reader {
	return &cloudCodeSSEWrapReader{
		reader: bufio.NewReaderSize(r, 64*1024),
	}
}

func (c *cloudCodeSSEWrapReader) Read(p []byte) (int, error) {
	for c.buf.Len() == 0 {
		if c.eof {
			return 0, io.EOF
		}
		payload, event, done, err := readSSEEvent(c.reader)
		if err != nil {
			if err == io.EOF {
				c.eof = true
				if done || strings.TrimSpace(payload) == "" {
					return 0, io.EOF
				}
			} else {
				return 0, err
			}
		}
		if done {
			continue
		}
		trimmed := strings.TrimSpace(payload)
		if trimmed == "" {
			continue
		}
		wrapped := wrapCloudCodeJSONBody([]byte(trimmed))
		if event != "" {
			c.buf.WriteString("event: ")
			c.buf.WriteString(event)
			c.buf.WriteByte('\n')
		}
		c.buf.WriteString("data: ")
		c.buf.Write(wrapped)
		c.buf.WriteString("\n\n")
	}
	return c.buf.Read(p)
}

type cloudCodeJSONWrapReader struct {
	source io.Reader
	buf    *bytes.Reader
}

func newCloudCodeJSONWrapReader(r io.Reader) io.Reader {
	return &cloudCodeJSONWrapReader{source: r}
}

func (c *cloudCodeJSONWrapReader) Read(p []byte) (int, error) {
	if c.buf == nil {
		raw, err := io.ReadAll(c.source)
		if err != nil {
			return 0, err
		}
		c.buf = bytes.NewReader(wrapCloudCodeJSONBody(raw))
	}
	return c.buf.Read(p)
}

type gzipReadCloser struct {
	io.Reader
	underlying io.Closer
}

func (g *gzipReadCloser) Close() error {
	if c, ok := g.Reader.(io.Closer); ok {
		_ = c.Close()
	}
	if g.underlying != nil {
		return g.underlying.Close()
	}
	return nil
}

var optionalBYOKStripCandidates = []string{
	"reasoning_effort",
	"temperature",
	"top_p",
	"top_k",
	"stream_options",
	"web_search_options",
}

var unsupportedParamErrorHints = []string{
	"unsupported",
	"unknown",
	"unrecognized",
	"not support",
	"not permitted",
	"not allowed",
	"extra_forbidden",
	"extra inputs are not permitted",
	"invalid_request_error",
}

func byokUnsupportedCacheKey(providerID, modelID string) string {
	return providerID + "\x00" + modelID
}

func (s *Server) stripCachedUnsupportedBYOKParams(providerID, modelID string, body []byte) []byte {
	if s == nil || providerID == "" || modelID == "" || len(body) == 0 {
		return body
	}
	val, ok := s.unsupportedBYOKParams.Load(byokUnsupportedCacheKey(providerID, modelID))
	if !ok {
		return body
	}
	paramSet, ok := val.(*sync.Map)
	if !ok {
		return body
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return body
	}
	changed := false
	paramSet.Range(func(k, _ any) bool {
		if key, ok := k.(string); ok {
			if _, exists := root[key]; exists {
				delete(root, key)
				changed = true
			}
		}
		return true
	})
	if !changed {
		return body
	}
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
}

func (s *Server) tryStripUnsupportedBYOKParams(providerID, modelID string, body, errorSnippet []byte) ([]byte, []string) {
	if len(body) == 0 || len(errorSnippet) == 0 {
		return nil, nil
	}
	errLower := strings.ToLower(string(errorSnippet))
	hasRejectionHint := false
	for _, hint := range unsupportedParamErrorHints {
		if strings.Contains(errLower, hint) {
			hasRejectionHint = true
			break
		}
	}
	if !hasRejectionHint {
		return nil, nil
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, nil
	}
	var stripped []string
	for _, candidate := range optionalBYOKStripCandidates {
		if _, exists := root[candidate]; !exists {
			continue
		}
		if strings.Contains(errLower, strings.ToLower(candidate)) {
			delete(root, candidate)
			stripped = append(stripped, candidate)
		}
	}
	if len(stripped) == 0 {
		return nil, nil
	}
	rewritten, err := json.Marshal(root)
	if err != nil {
		return nil, nil
	}
	if s != nil && providerID != "" && modelID != "" {
		actual, _ := s.unsupportedBYOKParams.LoadOrStore(byokUnsupportedCacheKey(providerID, modelID), &sync.Map{})
		if paramSet, ok := actual.(*sync.Map); ok {
			for _, key := range stripped {
				paramSet.Store(key, true)
			}
		}
	}
	return rewritten, stripped
}
