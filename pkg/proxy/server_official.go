package proxy

import (
	"bytes"
	"context"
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

func (s *Server) handleOfficialRequest(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	start := time.Now()
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		s.writeRequestBodyReadError(w, r, start, true, err)
		return
	}

	cleanPath := NormalizeProxyPath(r.URL.Path)

	// 模型目录请求：注入本地自定义模型后返回（1:1 对齐 CMP 目录处理链路）
	if IsOfficialCatalogPath(cleanPath) {
		s.handleOfficialCatalog(w, r, bodyBytes, cleanPath)
		return
	}

	origExplicitModelID := extractExplicitModelID(bodyBytes, cleanPath)
	explicitModelID := origExplicitModelID

	var requestCfg model.AppConfig
	if s.configStore != nil {
		requestCfg = s.configStore.Get()
	}
	relayDisabledForRequest := s.configStore != nil && !requestCfg.AccountPoolRelayConfig.Enabled

	isAiChat := IsAiChatOrCompletionPath(cleanPath, explicitModelID != "")
	sessionID := ExtractSessionID(r, bodyBytes)
	purpose := DetectRequestPurpose(bodyBytes, cleanPath, explicitModelID)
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

	if s.configStore != nil && isAiChat && !isAuxTask {
		if isSubagent {
			if decision := s.resolveSubagentPolicyDecision(requestCfg, explicitModelID, parentSessionID); decision.Applied {
				rewrittenBody, rewrittenPath := rewriteSubagentRequest(
					bodyBytes, r.URL.Path, decision.TargetModelID, decision.BYOKRoute != nil, decision.OfficialModel,
				)
				bodyBytes = rewrittenBody
				if rewrittenPath != r.URL.Path {
					r.URL.Path = rewrittenPath
					cleanPath = NormalizeProxyPath(r.URL.Path)
				}
				explicitModelID = decision.TargetModelID
				r = withOriginalRequestedModel(r, origExplicitModelID)
			}
		} else if sessionID != "" && explicitModelID != "" {
			s.mainSessionModels.Record(sessionID, explicitModelID)
		}
	}

	// 若生效模型命中已配置的 BYOK 自定义模型变体，转交 BYOK 转发链路处理
	if s.configStore != nil && explicitModelID != "" {
		if _, ok := ResolveBYOKRouteWithIntent(requestCfg, explicitModelID, RequestWantsImageOutput(bodyBytes), s.officialRuntimeModelIDs()); ok {
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			s.handleChatCompletions(w, r)
			return
		}
	}

	modelID := explicitModelID
	if modelID == "" && isAiChat {
		modelID = s.resolveOfficialDefaultModelID(&requestCfg)
		if modelID == "" {
			http.Error(w, "model is required", http.StatusBadRequest)
			return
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
	var account *model.AccountInfo
	var isRelayed bool
	var routingStrategy model.AccountSelectionStrategy
	var decisionReason string
	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	var hostAccount *model.AccountInfo
	if relayDisabledForRequest {
		hostAccount = s.findHostAccount(incomingToken, clientSource)
	} else {
		hostAccount = s.findHostOrActiveAccount(incomingToken, clientSource)
	}
	if hostAccount != nil {
		dCtx.HostAccountEmail = hostAccount.Profile.Email
		dCtx.HostAccountID = hostAccount.ID
	} else if relayDisabledForRequest {
		dCtx.HostAccountEmail = s.resolveDisplayHostEmail(incomingToken, clientSource)
	}
	if !relayDisabledForRequest {
		dCtx.ActiveHostIDs = s.resolveActiveHostIDs()
	}
	attribution := model.SessionAttribution{
		RequestedModelID: originalRequestedModelFromRequest(r, origExplicitModelID),
		HostAccountEmail: dCtx.HostAccountEmail,
	}
	wireUpstreamModelID := outgoingModelID(bodyBytes, cleanPath)
	if initialUpstreamModel := outgoingModelID(bodyBytes, r.URL.Path); initialUpstreamModel != "" {
		attribution.UpstreamModelID = initialUpstreamModel
	} else if modelID != "" {
		attribution.UpstreamModelID = modelID
	}
	requestRelayConfig := model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 5}
	if s.configStore != nil {
		requestRelayConfig = requestCfg.AccountPoolRelayConfig
	}
	requestStrategy := requestRelayConfig.Strategy
	if !relayDisabledForRequest && requestStrategy == "" && s.accountPool != nil {
		requestStrategy = s.accountPool.GetStrategy()
	}
	relayEnabledForRequest := s.accountPool != nil && s.accountStore != nil && requestRelayConfig.Enabled && len(s.accountStore.GetAccounts()) >= 2
	var reservation *model.RelayReservation
	routingDenied := false

	if isAiChat {
		if relayDisabledForRequest {
			account = hostAccount
			decisionReason = "Relay disabled; keep host account"
		} else if s.accountPool != nil {
			decision, err := s.accountPool.SelectAccountWithContext(r.Context(), dCtx)
			routingDenied = errors.Is(err, pool.ErrRoutingDenied)
			if err == nil && (decision == nil || decision.SelectedAccount == nil) && !routingDenied {
				decision, err = s.waitAndReselectTransientRateLimited(r.Context(), dCtx)
				routingDenied = errors.Is(err, pool.ErrRoutingDenied)
			}
			if err == nil && decision != nil {
				reservation = decision.Reservation
				account = decision.SelectedAccount
				isRelayed = decision.IsRelayed
				if relayEnabledForRequest {
					routingStrategy = decision.Strategy
				}
				decisionReason = decision.Reason
				requestStrategy = decision.Strategy
			}
		}

		attribution.RoutingStrategy = routingStrategy
		attribution.DecisionReason = decisionReason
		attribution.IsRelayed = isRelayed

		// 账号池预检快速失败拦截（1:1 对齐 CMP OfficialPassthroughPreflight）
		// 当开启账号池调度且经多级流水线后全池无可用账号时，直接返回友好错误，杜绝无效向上游重试空耗
		if !relayDisabledForRequest && s.accountPool != nil && (routingDenied || requestRelayConfig.Enabled || pool.ResolveQuotaFamily(modelID) == model.QuotaGroupGeminiArgon) && account == nil {
			family := pool.ResolveModelFamily(modelID)
			familyName := family
			if pool.ResolveQuotaFamily(modelID) == model.QuotaGroupGeminiArgon {
				familyName = "Gemini Argon"
			}
			if familyName == "" {
				familyName = "Gemini"
			} else {
				familyName = strings.ToUpper(familyName[:1]) + familyName[1:]
			}
			reason := s.accountPool.ResolvePreflightNoAccountReason(family, modelID)
			threshold := 5
			if requestRelayConfig.CandidateMinPercent >= 1 {
				threshold = requestRelayConfig.CandidateMinPercent
			}
			var errorMessage string
			switch reason {
			case model.PreflightNoAccountReasonNoAccounts:
				errorMessage = fmt.Sprintf("账号池中没有可用于 %s 的有效账号，已停止重试。", familyName)
			case model.PreflightNoAccountReasonClaudeRestricted:
				errorMessage = "账号池中针对 Claude 的账号均处于受限状态，已停止重试。"
			case model.PreflightNoAccountReasonModelUnsupported:
				errorMessage = fmt.Sprintf("账号池中没有已确认支持模型 %s 的账号，请刷新账号额度以更新模型权限，已停止重试。", modelID)
			case model.PreflightNoAccountReasonAllTrulyExhausted:
				errorMessage = fmt.Sprintf("账号池中针对 %s 的账号额度已耗尽，已停止重试。若页面仍显示有余量，请刷新额度查看最新状态。", familyName)
			case model.PreflightNoAccountReasonAllRateLimited:
				errorMessage = fmt.Sprintf("账号池中针对 %s 的账号当前均处于 429 限流冷却中，已停止重试。若页面仍显示有余量，可刷新额度确认是否已耗尽。", familyName)
			case model.PreflightNoAccountReasonAllBelowThreshold:
				errorMessage = fmt.Sprintf("账号池中针对 %s 的账号额度均低于设定门槛（当前 %d%%），已停止重试。", familyName, threshold)
			default:
				errorMessage = fmt.Sprintf("账号池中没有符合 %s 调度条件的账号，已停止重试。若页面仍显示有余量，请刷新额度后再试。", familyName)
			}

			log.Printf("[ProxyServer] 预检拦截: 账号池无法为 [%s] 分配可用账号 (原因=%s): %s", familyName, reason, errorMessage)

			preReqID := fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
			if s.inFlightRegistry != nil {
				preReqID = s.inFlightRegistry.RegisterSession(r, sessionID, clientSource, "", modelID, isSubagent, true, attribution)
			}
			s.recordPendingActivity(preReqID, r.Method, cleanPath, sessionID, clientSource, modelID, start.UnixMilli(), isSubagent, true, compressionState, checkpointIndex, nil, &purpose)

			isStreaming := strings.Contains(r.Header.Get("Accept"), "text/event-stream") ||
				strings.Contains(cleanPath, "streamGenerateContent")

			statusCode := http.StatusTooManyRequests
			if isStreaming && !dCtx.IsAuxiliaryTask {
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("X-Accel-Buffering", "no")
				w.WriteHeader(http.StatusOK)
				// Cloud Code 逐帧按 protobuf JSON 解析，不能混入 OpenAI 的 [DONE] 标记。
				encoder := NewGeminiStreamEncoder(IsCloudCodeEnvelope(cleanPath))
				for _, frame := range encoder.Encode(NeutralChunk{
					Kind: NeutralChunkError, ErrMessage: errorMessage, ErrStatus: statusCode,
				}) {
					_, _ = io.WriteString(w, frame)
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			} else {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(statusCode)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"code":     429,
						"category": "resource_exhausted",
						"message":  errorMessage,
					},
				})
			}

			if s.inFlightRegistry != nil {
				attribution.StatusCode = statusCode
				s.inFlightRegistry.UpdateAttribution(preReqID, "", "", true, attribution)
				s.inFlightRegistry.FailSession(preReqID, model.PhaseFailed)
				s.inFlightRegistry.CompleteSession(preReqID, 0)
			}

			if s.activityStore != nil {
				errorSource := "STUDIO_PROXY"
				errMsg := errorMessage
				failedLog := &model.ActivityLog{
					ID:                    preReqID,
					Timestamp:             start.UnixMilli(),
					Method:                r.Method,
					Path:                  cleanPath,
					StatusCode:            statusCode,
					DurationMs:            time.Since(start).Milliseconds(),
					ModelID:               nonEmptyString(modelID),
					ClientSource:          nonEmptyString(clientSource),
					IsOfficialPassthrough: true,
					RoutedAccountID:       nil,
					RoutedAccountEmail:    nil,
					IsRelayed:             false,
					IsSubagent:            isSubagent,
					ErrorMessage:          &errMsg,
					ErrorSource:           &errorSource,
				}
				state := string(compressionState)
				failedLog.CompressionState = &state
				failedLog.CheckpointIndex = checkpointIndex
				purposeMeta := make(map[string]any)
				ApplyPurposeToMetadata(purposeMeta, purpose)
				if len(purposeMeta) > 0 {
					if raw, err := json.Marshal(purposeMeta); err == nil {
						s := string(raw)
						failedLog.ExtraMetadataJSON = &s
					}
				}
				if sessionID != "" {
					failedLog.SessionID = &sessionID
				}
				if dCtx.HostAccountEmail != "" {
					failedLog.HostAccountEmail = &dCtx.HostAccountEmail
				}
				if routingStrategy != "" {
					st := string(routingStrategy)
					failedLog.RoutingStrategy = &st
				}
				payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
				applyOfficialActivityAttribution(failedLog, attribution)
				s.enqueueActivity(failedLog, payload)
			}

			if s.onEvent != nil {
				s.onEvent(model.TopologyEvent{
					Type:       "request_end",
					RequestID:  preReqID,
					ModelID:    modelID,
					DurationMs: time.Since(start).Milliseconds(),
				})
			}
			return
		}
	} else {
		// 关闭调度只使用真实宿主；启用时保留控制面复用当前代跑账号的行为。
		account = hostAccount
		if !relayDisabledForRequest && s.accountPool != nil {
			if cpAccount, cpRelayed := s.accountPool.SelectControlPlaneAccount(dCtx); cpAccount != nil {
				account = cpAccount
				isRelayed = cpRelayed
			}
		}
	}
	accountEmail := ""
	accountID := ""
	if account != nil {
		accountEmail = account.Profile.Email
		accountID = account.ID
	}

	var contextWeights ContextWeights
	if isAiChat {
		contextWeights = AnalyzeRequestContextWeights(bodyBytes)
	}

	var reqID string
	if isAiChat && s.inFlightRegistry != nil {
		reqID = s.inFlightRegistry.RegisterSession(r, sessionID, clientSource, accountEmail, modelID, isSubagent, true, accountID, attribution)
		s.inFlightRegistry.SetContextWeights(reqID, contextWeights)
		badgeEmail := accountEmail
		if badgeEmail == "" {
			badgeEmail = attribution.HostAccountEmail
		}
		if badge := s.resolveQuotaBadgeText(accountID, badgeEmail, modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(reqID, badge)
		}
		s.inFlightRegistry.UpdatePhase(reqID, model.PhaseThinking, 0, 0)
	} else {
		reqID = fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	}

	// 在途半成品日志：AI 会话请求进入转发即刻落库，前端立即呈现 pending 行
	// （1:1 对齐 CMP ActivityRecorder.startActivity）。终态日志复用同一个 reqID，
	// 落库的 INSERT OR REPLACE 会覆盖该行，不会产生两条记录。
	if isAiChat {
		s.recordPendingActivity(reqID, r.Method, cleanPath, sessionID, clientSource, modelID, start.UnixMilli(), isSubagent, true, compressionState, checkpointIndex, nil, &purpose)
	}

	publishAttribution := func() {
		if isAiChat && s.inFlightRegistry != nil {
			s.inFlightRegistry.UpdateAttribution(reqID, accountID, accountEmail, true, attribution)
		}
	}
	onResponseModel := func(modelID string) {
		if attribution.ResponseModelID == "" {
			attribution.ResponseModelID = modelID
			publishAttribution()
		}
	}
	var metrics *SSEMetrics
	var responseErr error
	var responseFailed bool
	terminalPhase := model.PhaseFailed
	defer func() {
		if isAiChat && s.inFlightRegistry != nil {
			tokens := int64(0)
			ctxTokens := int64(0)
			if metrics != nil {
				tokens = int64(metrics.TotalTokens)
				ctxTokens = int64(metrics.InputTokens) + int64(metrics.CacheReadTokens) + int64(metrics.CacheWriteTokens)
			}
			if r.Context().Err() != nil {
				terminalPhase = model.PhaseCancelled
			} else if responseErr != nil && terminalPhase == model.PhaseCompleted {
				terminalPhase = model.PhaseInterrupted
			} else if responseFailed {
				terminalPhase = model.PhaseFailed
			}
			publishAttribution()
			s.inFlightRegistry.UpdatePhase(reqID, terminalPhase, 0, 0)
			s.inFlightRegistry.CompleteSession(reqID, tokens, ctxTokens)
		}
	}()

	if isAiChat && s.onEvent != nil {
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

	// 真实上游透传：原地指数退避重试 + 429/5xx 智能切号接力
	fullURL := officialUpstreamURL(r, cleanPath)

	// 控制面请求（fetchUserInfo / loadCodeAssist 等）鉴权候选：
	// 宿主 Token 与账号 Token 都可能有效（宿主可能刚刷新过，账号库可能是切号前残留），
	// 依次尝试，遇到 403 PERMISSION_DENIED 自动换下一个，避免宿主报「Error Loading Models」。
	controlPlaneTokens := []string{}
	if !isAiChat && !relayDisabledForRequest {
		controlPlaneTokens = s.controlPlaneAuthTokens(r.Context(), incomingToken, account)
	}
	controlPlaneAuthIndex := 0

	var (
		upstreamResp   *http.Response
		finalAccount   = account
		finalRelayed   = isRelayed
		lastErr        error
		lastStatusCode int
		tokenRefreshed bool
	)

	strictPoolRequest := isAiChat && relayEnabledForRequest && (requestStrategy == model.StrategyFailoverRelay || requestStrategy == model.StrategyResetFirst)
	var failedAccountIDs []string
	refreshedAccounts := make(map[string]bool)
	releaseReservation := func(token *model.RelayReservation) {
		if token != nil && s.accountPool != nil {
			s.accountPool.GetCircuitBreaker().ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
		}
	}
	var pendingDecision *model.AccountSelectionDecision
	onRelayDecision := func(decision *model.AccountSelectionDecision) {
		reservation = decision.Reservation
		pendingDecision = decision
	}
	// 池 API 尚不接受请求级策略快照；若全局配置已切换，则失败关闭，不能接受放宽后的决策。
	relayModeActive := func() bool {
		if s.accountStore == nil || len(s.accountStore.GetAccounts()) < 2 {
			return false
		}
		if s.configStore != nil {
			cfg := s.configStore.Get().AccountPoolRelayConfig
			if !cfg.Enabled || (cfg.Strategy != "" && cfg.Strategy != requestStrategy) {
				return false
			}
		}
		return true
	}
	selectPoolRetry := func(failed *model.AccountInfo) *model.AccountSelectionDecision {
		if relayDisabledForRequest || r.Context().Err() != nil || !relayModeActive() {
			return nil
		}
		var decision *model.AccountSelectionDecision
		var err error
		retryContext := dCtx
		retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
		retryContext.FailedAccountIDs = slices.Clone(failedAccountIDs)
		if failed == nil {
			decision, err = s.accountPool.SelectAccountWithContext(r.Context(), retryContext)
		} else {
			decision, err = s.accountPool.SelectNextAfterFailure(r.Context(), failed.ID, retryContext)
		}
		if err != nil || decision == nil || decision.SelectedAccount == nil || decision.Strategy != requestStrategy ||
			r.Context().Err() != nil || !relayModeActive() || slices.Contains(failedAccountIDs, decision.SelectedAccount.ID) {
			if decision != nil {
				releaseReservation(decision.Reservation)
			}
			return nil
		}
		return decision
	}
	selectRetryAccount := func(failed *model.AccountInfo) (*model.AccountInfo, bool) {
		// 控制面故障仅原地退避，不创建生成 serving 映射或占用生成探针。
		// 401/403 的凭据候选与刷新仍由下方独立鉴权路径处理。
		if !isAiChat || !relayEnabledForRequest || r.Context().Err() != nil {
			return nil, false
		}
		if failed != nil && !slices.Contains(failedAccountIDs, failed.ID) {
			failedAccountIDs = append(failedAccountIDs, failed.ID)
		}
		if decision := selectPoolRetry(failed); decision != nil {
			onRelayDecision(decision)
			return decision.SelectedAccount, decision.IsRelayed
		}
		return nil, false
	}
	// 只在实际尝试前推进账号归因，避免把尚未发送的候选当作最后承载账号。
	// 控制面 401 自愈仍可在池外换号，不能继承上一账号的策略和决策原因。
	syncAttemptAttribution := func() {
		nextID, nextEmail := "", ""
		if finalAccount != nil {
			nextID, nextEmail = finalAccount.ID, finalAccount.Profile.Email
		}
		accountChanged := accountID != nextID || accountEmail != nextEmail
		if accountChanged {
			routingStrategy, decisionReason = "", ""
			finalRelayed = pool.IsRelayedAccount(finalAccount, hostAccount)
		}
		if pendingDecision != nil && pendingDecision.SelectedAccount != nil && pendingDecision.SelectedAccount.ID == nextID {
			routingStrategy = pendingDecision.Strategy
			decisionReason = pendingDecision.Reason
			finalRelayed = pendingDecision.IsRelayed
		}
		pendingDecision = nil
		accountID, accountEmail = nextID, nextEmail
		isRelayed = finalRelayed
		attribution.RoutingStrategy = routingStrategy
		attribution.DecisionReason = decisionReason
		attribution.IsRelayed = isRelayed
		publishAttribution()
		if accountChanged && isAiChat && s.inFlightRegistry != nil {
			badgeEmail := accountEmail
			if badgeEmail == "" {
				badgeEmail = attribution.HostAccountEmail
			}
			s.inFlightRegistry.SetQuotaBadge(reqID, s.resolveQuotaBadgeText(accountID, badgeEmail, modelID))
		}
	}

	// 实际向上游发起的尝试次数；重试次数 = 尝试次数 - 1（首次请求为 0）。
	upstreamAttempts := 0
	recordFailure := func(statusCode int, message, source string) {
		if s.activityStore == nil || (!isAiChat && (s.configStore == nil || !s.configStore.Get().CollectNonChatLogs)) {
			return
		}
		failedLog := &model.ActivityLog{
			ID: reqID, Timestamp: start.UnixMilli(), Method: r.Method, Path: cleanPath,
			StatusCode: statusCode, DurationMs: time.Since(start).Milliseconds(),
			ModelID: nonEmptyString(modelID), ClientSource: nonEmptyString(clientSource),
			IsOfficialPassthrough: true, RoutedAccountID: nonEmptyString(accountID),
			RoutedAccountEmail: nonEmptyString(accountEmail), IsRelayed: isRelayed,
			SessionID: nonEmptyString(sessionID), HostAccountEmail: nonEmptyString(dCtx.HostAccountEmail),
			IsSubagent: isSubagent, ErrorMessage: &message, ErrorSource: &source,
			RetryCount: max(0, upstreamAttempts-1),
		}
		state := string(compressionState)
		failedLog.CompressionState = &state
		failedLog.CheckpointIndex = checkpointIndex
		purposeMeta := make(map[string]any)
		ApplyPurposeToMetadata(purposeMeta, purpose)
		if len(purposeMeta) > 0 {
			if raw, err := json.Marshal(purposeMeta); err == nil {
				s := string(raw)
				failedLog.ExtraMetadataJSON = &s
			}
		}
		applyOfficialActivityAttribution(failedLog, attribution)
		payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
		s.enqueueActivity(failedLog, payload)
	}

	acquireInPlaceRetry := func() bool {
		if r.Context().Err() != nil {
			return false
		}
		if relayDisabledForRequest || !isAiChat || finalAccount == nil || s.accountPool == nil {
			return true
		}
		if relayEnabledForRequest && !relayModeActive() {
			return false
		}
		retryContext := dCtx
		retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
		// 跨号重选已无合格候选时，原地重试只临时豁免本号；不清除跨号失败历史。
		retryContext.FailedAccountIDs = slices.DeleteFunc(slices.Clone(failedAccountIDs), func(id string) bool {
			return id == finalAccount.ID
		})
		var admitted bool
		reservation, admitted = s.accountPool.AcquireRetryLease(finalAccount.ID, retryContext)
		if r.Context().Err() != nil || (relayEnabledForRequest && !relayModeActive()) {
			releaseReservation(reservation)
			reservation = nil
			return false
		}
		return admitted
	}
	var finalAttempt *pool.RelayAttempt
	var attemptStart time.Time
	var inlineMediaStripped bool
	var thoughtSigSanitized bool
	thoughtScopeKey := ""
	if isAiChat {
		thoughtScopeKey = "official:" + modelID
		bodyBytes, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, bodyBytes)
	}
	defer func() {
		finalAttempt.Cancel()
		releaseReservation(reservation)
	}()
retryLoop:
	for attempt := 0; attempt <= maxOfficialRetries; attempt++ {
		attemptStart = time.Now()
		finalAttempt = nil
		if !relayDisabledForRequest && isAiChat && finalAccount != nil && s.accountPool != nil {
			finalAttempt = s.accountPool.BeginRelayAttempt(finalAccount.ID, modelID, reservation)
			reservation = nil
		}
		if r.Context().Err() != nil {
			break
		}
		upstreamReq, buildErr := newOfficialUpstreamRequest(r, fullURL, bodyBytes)
		if buildErr != nil {
			attribution.StatusCode = http.StatusInternalServerError
			recordFailure(http.StatusInternalServerError, "无法创建上游请求: "+buildErr.Error(), "STUDIO_PROXY")
			http.Error(w, "无法创建上游请求", http.StatusInternalServerError)
			return
		}
		upstreamReq.Header.Set("Host", upstreamReq.Host)

		if !isAiChat && len(controlPlaneTokens) > 0 {
			upstreamReq.Header.Set("Authorization", "Bearer "+controlPlaneTokens[controlPlaneAuthIndex])
		} else {
			overrideToken := s.resolveUpstreamBearerToken(r.Context(), finalAccount, hostAccount, incomingToken, isAiChat && !relayDisabledForRequest, finalRelayed, tokenRefreshed)
			if (relayDisabledForRequest || (isAiChat && finalAccount != nil)) && overrideToken == "" {
				// 尚未发送请求：只释放 reservation，不伪造该账号的上游失败反馈。
				statusCode, source := http.StatusBadGateway, "STUDIO_PROXY"
				message := "无法获取所选账号的上游凭据，已停止转发"
				if relayDisabledForRequest {
					message = "宿主未提供可用凭据，已停止转发"
				}
				if r.Context().Err() != nil {
					statusCode, source = 499, "REQUEST_CANCELLED"
					message = "客户端取消了请求"
				}
				attribution.StatusCode = statusCode
				recordFailure(statusCode, message, source)
				http.Error(w, message, statusCode)
				if s.onEvent != nil {
					s.onEvent(model.TopologyEvent{
						Type: "request_end", RequestID: reqID, ModelID: modelID,
						DurationMs: time.Since(start).Milliseconds(),
					})
				}
				return
			}
			if overrideToken != "" {
				upstreamReq.Header.Set("Authorization", "Bearer "+overrideToken)
				if relayDisabledForRequest && overrideToken != incomingToken {
					tokenRefreshed = true
				}
			}
		}

		client := s.httpClient
		if isAiChat {
			client = s.generationHTTPClient(finalAccount)
		} else if s.clientRegistry != nil {
			client = s.clientRegistry.GetAPIClient(finalAccount)
		}
		attribution.UpstreamModelID = wireUpstreamModelID
		syncAttemptAttribution()
		upstreamAttempts++
		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			code, kind := http.StatusBadGateway, "upstream_transport"
			if r.Context().Err() != nil {
				code, kind = 499, "client_cancelled"
			}
			finalAttempt.Complete(&model.RelayResult{StatusCode: code,
				DurationMs: time.Since(attemptStart).Milliseconds(), FailureKind: kind})
			lastErr = doErr
			if r.Context().Err() != nil {
				break
			}
			if attempt < maxOfficialRetries {
				// 尚未交付响应，传输失败可按相同准入规则换号；已交付流不会回到此循环。
				if nextAccount, nextRelayed := selectRetryAccount(finalAccount); nextAccount != nil {
					finalAccount, finalRelayed = nextAccount, nextRelayed
					tokenRefreshed = false
					continue
				}
				select {
				case <-r.Context().Done():
					break retryLoop
				case <-time.After(time.Duration(CalculateBackoffMs(attempt, 0, false)) * time.Millisecond):
				}
				if !acquireInPlaceRetry() {
					break
				}
				continue
			}
			break
		}

		// 上游返回 413（或 400 请求体超限）时，被动剥离早期历史轮次的内联媒体并原地重试一次。
		// 413 属于请求体过大而非账号异常，重试前 Cancel 释放本次租约而不记账号失败。
		if isAiChat && !inlineMediaStripped && attempt < maxOfficialRetries && isPayloadTooLargeResponse(resp) {
			inlineMediaStripped = true
			if strippedBody, strippedCount := tryStripHistoricalInlineMedia(bodyBytes); strippedCount > 0 {
				finalAttempt.Cancel()
				if acquireInPlaceRetry() {
					log.Printf("[ProxyServer] 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并原地重试",
						resp.StatusCode, strippedCount, len(bodyBytes), len(strippedBody))
					_ = resp.Body.Close()
					bodyBytes = strippedBody
					continue
				}
			}
		}

		// 上游返回 400 Invalid thought signature 时，被动清洗异源历史思考签名并原地重试一次。
		if isAiChat && !thoughtSigSanitized && attempt < maxOfficialRetries && isInvalidThoughtSignatureResponse(resp) {
			thoughtSigSanitized = true
			if sanitizedBody, sanitizedCount := s.thoughtSignatures.SanitizeOnError(sessionID, thoughtScopeKey, bodyBytes); sanitizedCount > 0 {
				finalAttempt.Cancel()
				if acquireInPlaceRetry() {
					log.Printf("[ProxyServer] 官方上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并原地重试", sanitizedCount)
					_ = resp.Body.Close()
					bodyBytes = sanitizedBody
					continue
				}
			}
		}

		if resp.StatusCode >= 400 {
			kind := ""
			errMsg := ""
			if finalAttempt != nil {
				kind, errMsg = inspectRelayResponse(resp)
			}
			finalAttempt.Complete(&model.RelayResult{StatusCode: resp.StatusCode,
				DurationMs: time.Since(attemptStart).Milliseconds(), FailureKind: kind})
			if kind == "account_unavailable" && finalAccount != nil && s.accountStore != nil {
				if strings.TrimSpace(errMsg) == "" {
					errMsg = "账号服务已被封禁或暂停使用 (ToS Violation / Account Suspended)"
				}
				_ = s.accountStore.MarkAccountStatus(finalAccount.ID, model.AccountStatusError, &errMsg)
			}
			if isAiChat && resp.StatusCode == http.StatusTooManyRequests && finalAccount != nil {
				s.triggerQuotaRefreshOn429(finalAccount.ID, modelID, attemptStart)
			}
		}
		lastStatusCode = resp.StatusCode
		if isAiChat {
			if headerModel := sniffModelFromHeaders(resp.Header); headerModel != "" {
				onResponseModel(headerModel)
			}
		}

		// 控制面 403：换用下一个候选 Token 重试（宿主 Token ↔ 账号 Token）
		if !isAiChat && resp.StatusCode == http.StatusForbidden {
			log.Printf("[ProxyServer] 控制面 403 path=%s auth_index=%d/%d account=%s",
				cleanPath, controlPlaneAuthIndex+1, len(controlPlaneTokens), accountEmail)
		}
		if !isAiChat && resp.StatusCode == http.StatusForbidden && controlPlaneAuthIndex+1 < len(controlPlaneTokens) {
			_ = resp.Body.Close()
			controlPlaneAuthIndex++
			continue
		}

		// 401 凭据失效自愈：控制面先尝试下一个候选 Token（宿主 Token → 账号 Token），
		// 再走强制刷新；避免宿主 Token 失效时直接刷新而错过已缓存的账号 Token。
		if resp.StatusCode == http.StatusUnauthorized && attempt < maxOfficialRetries {
			if !isAiChat && controlPlaneAuthIndex+1 < len(controlPlaneTokens) {
				_ = resp.Body.Close()
				controlPlaneAuthIndex++
				log.Printf("[ProxyServer] 控制面 401 path=%s，切换候选 Token %d/%d",
					cleanPath, controlPlaneAuthIndex+1, len(controlPlaneTokens))
				continue
			}
			if (!isAiChat && !relayDisabledForRequest) || (finalAccount != nil && !refreshedAccounts[finalAccount.ID]) {
				if isAiChat || relayDisabledForRequest {
					refreshedAccounts[finalAccount.ID] = true
				}
				if refreshedAcc, ok := s.recoverFromUnauthorized(r.Context(), finalAccount, !isAiChat && !relayDisabledForRequest); ok {
					if isAiChat && relayEnabledForRequest {
						// 首次自愈不排除原号，但刷新凭据后仍须按当前资格重新准入。
						if decision := selectPoolRetry(nil); decision != nil {
							tokenRefreshed = decision.SelectedAccount.ID == refreshedAcc.ID
							if tokenRefreshed {
								decision.SelectedAccount.Tokens = refreshedAcc.Tokens
							}
							onRelayDecision(decision)
							_ = resp.Body.Close()
							finalAccount, finalRelayed = decision.SelectedAccount, decision.IsRelayed
							continue
						}
					}
					// 复用同号重试入口：调度启用时重新准入，关闭时只检查请求取消。
					if isAiChat && !acquireInPlaceRetry() {
						upstreamResp = resp
						break
					}
					_ = resp.Body.Close()
					finalAccount = refreshedAcc
					tokenRefreshed = true
					// 控制面重试必须使用刚刷新出的 Token；否则会继续拿旧候选反复 401。
					if !isAiChat && controlPlaneAuthIndex < len(controlPlaneTokens) {
						if refreshedToken := s.ensureAccountAccessToken(r.Context(), refreshedAcc, false); refreshedToken != "" {
							controlPlaneTokens[controlPlaneAuthIndex] = refreshedToken
						}
					}
					continue
				}
			}
			if isAiChat {
				if nextAccount, nextRelayed := selectRetryAccount(finalAccount); nextAccount != nil && (finalAccount == nil || nextAccount.ID != finalAccount.ID) {
					_ = resp.Body.Close()
					finalAccount = nextAccount
					finalRelayed = nextRelayed
					tokenRefreshed = false
					continue
				}
			}
		}

		// 成功或不可重试的错误：直接进入响应写出
		if !ShouldRetryUpstream(resp.StatusCode) {
			// 403 权限失败：与 CMP 一致，先记录长冷却，再尝试接力到其它合格账号。
			if isAiChat && finalAccount != nil && resp.StatusCode == http.StatusForbidden {
				if attempt < maxOfficialRetries {
					if nextAccount, nextRelayed := selectRetryAccount(finalAccount); nextAccount != nil && nextAccount.ID != finalAccount.ID {
						log.Printf("[ProxyServer] 账号 %s 遭遇 403，切换接力至 %s",
							accountEmailOf(finalAccount), nextAccount.Profile.Email)
						_ = resp.Body.Close()
						finalAccount = nextAccount
						finalRelayed = nextRelayed
						tokenRefreshed = false
						continue
					}
				}
			}

			upstreamResp = resp
			break
		}

		retryAfterMs, hasRetryAfter := ParseRetryAfterMs(resp.Header)

		if attempt >= maxOfficialRetries {
			upstreamResp = resp
			break
		}

		// 429 且池内有其它候选账号时，切换账号接力，而不是无限等待同一账号
		nextAccount, nextRelayed := selectRetryAccount(finalAccount)
		if nextAccount == nil && resp.StatusCode == http.StatusTooManyRequests && isAiChat && relayEnabledForRequest {
			retryCtx := dCtx
			retryCtx.ActiveHostIDs = s.resolveActiveHostIDs()
			retryCtx.FailedAccountIDs = slices.Clone(failedAccountIDs)
			if decision, err := s.waitAndReselectTransientRateLimited(r.Context(), retryCtx); err == nil && decision != nil && decision.SelectedAccount != nil &&
				decision.Strategy == requestStrategy && !slices.Contains(failedAccountIDs, decision.SelectedAccount.ID) && relayModeActive() {
				onRelayDecision(decision)
				nextAccount, nextRelayed = decision.SelectedAccount, decision.IsRelayed
			} else if decision != nil {
				releaseReservation(decision.Reservation)
			}
		}
		if nextAccount != nil && (finalAccount == nil || nextAccount.ID != finalAccount.ID) {
			log.Printf("[ProxyServer] 账号 %s 遭遇 %d，切换接力至 %s",
				accountEmailOf(finalAccount), resp.StatusCode, nextAccount.Profile.Email)
			_ = resp.Body.Close()
			finalAccount = nextAccount
			finalRelayed = nextRelayed
			tokenRefreshed = false
			continue
		}

		if !relayDisabledForRequest && (strictPoolRequest || (isAiChat && pool.ResolveQuotaFamily(modelID) == model.QuotaGroupGeminiArgon)) && resp.StatusCode == http.StatusTooManyRequests {
			// 429 已进入冷却；严格策略无合格替代号时保留原始错误，不退守冷却账号。
			upstreamResp = resp
			break
		}

		// 非严格策略或非 429：保留原地指数退避行为
		backoffMs := CalculateBackoffMs(attempt, retryAfterMs, hasRetryAfter)
		log.Printf("[ProxyServer] 上游返回 %d，%dms 后原地重试 (第 %d/%d 次)",
			resp.StatusCode, backoffMs, attempt+1, maxOfficialRetries)
		select {
		case <-r.Context().Done():
			_ = resp.Body.Close()
			break retryLoop
		case <-time.After(time.Duration(backoffMs) * time.Millisecond):
		}
		if !acquireInPlaceRetry() {
			upstreamResp = resp
			break
		}
		_ = resp.Body.Close()
	}

	if upstreamResp == nil {
		msg := "上游服务不可达"
		statusCode := http.StatusBadGateway
		errorSource := "UPSTREAM_TRANSPORT"
		if r.Context().Err() != nil {
			msg = "客户端取消了请求"
			statusCode = 499
			errorSource = "REQUEST_CANCELLED"
		} else if lastErr != nil {
			msg += ": " + lastErr.Error()
		}
		attribution.StatusCode = statusCode
		log.Printf("[ProxyServer] 上游请求转发异常: %v (lastStatus=%d)", lastErr, lastStatusCode)
		http.Error(w, msg, statusCode)
		if lastErr == nil && r.Context().Err() == nil {
			errorSource = "STUDIO_PROXY"
		}
		recordFailure(statusCode, msg, errorSource)

		if isAiChat && s.onEvent != nil {
			s.onEvent(model.TopologyEvent{
				Type:       "request_end",
				RequestID:  reqID,
				ModelID:    modelID,
				DurationMs: time.Since(start).Milliseconds(),
			})
		}
		return
	}
	defer upstreamResp.Body.Close()

	// 账号与决策已经在最后一次实际尝试前同步，不再用待重试候选覆盖归因。
	attribution.StatusCode = upstreamResp.StatusCode
	publishAttribution()
	// 续签自愈全部失败后的 401 才代表凭据确已失效：触发一次配额刷新，
	// 由配额链路落失效快照并标记账号，避免卡片继续展示上一份有效余量。
	if isAiChat && upstreamResp.StatusCode == http.StatusUnauthorized && finalAccount != nil {
		s.emitQuotaRefresh(finalAccount.ID, attemptStart)
	}
	if upstreamResp.StatusCode < 400 {
		terminalPhase = model.PhaseCompleted
	}

	if isAiChat && upstreamResp.StatusCode == http.StatusTooManyRequests && finalAccount != nil {
		// 429 已由 ReportRelayResult 按模型族写入智能冷却与配额版本锁，此处不再重复全局冷却。
		log.Printf("[ProxyServer] 账号 %s 遭遇 429 限流，已标记冷却", finalAccount.Profile.Email)
	}

	// 回写上游响应头，剔除逐跳头与长度头以保证流式不被截断
	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(upstreamResp.StatusCode)

	isStreaming := strings.Contains(upstreamResp.Header.Get("Content-Type"), "event-stream") ||
		IsGenerationPath(cleanPath) && strings.Contains(strings.ToLower(cleanPath), "stream")

	var recordedTTFT int64
	var errorCapture *officialErrorCapture
	var upstreamBody io.Reader = upstreamResp.Body
	if isAiChat && s.activityStore != nil && upstreamResp.StatusCode >= 400 {
		errorCapture = &officialErrorCapture{reader: upstreamBody}
		upstreamBody = errorCapture
	}
	responseBody := &responseTransportReader{Reader: upstreamBody}
	if isStreaming {
		var onContext func(int64)
		if isAiChat && s.inFlightRegistry != nil {
			onContext = func(ctxTokens int64) {
				s.inFlightRegistry.SetContextTokens(reqID, ctxTokens)
			}
		}
		metrics, responseErr = StreamSSEThroughWithContext(w, responseBody, start, func(tokens int, isFirst bool) {
			elapsed := time.Since(start).Milliseconds()
			if elapsed <= 0 {
				elapsed = 1
			}
			if isFirst && recordedTTFT == 0 {
				recordedTTFT = elapsed
			}
			if isAiChat && s.inFlightRegistry != nil {
				s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
			}
			if isAiChat && isFirst && s.onEvent != nil {
				s.onEvent(model.TopologyEvent{
					Type:      "token_chunk",
					RequestID: reqID,
					ModelID:   modelID,
					Tokens:    tokens,
				})
			}
		}, onContext, onResponseModel)
	} else {
		metrics, responseErr = copyResponseWithUsageObservation(w, responseBody, onResponseModel)
	}
	responseFailed = metrics != nil && metrics.ResponseError
	if isAiChat && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
		s.thoughtSignatures.RecordIssued(thoughtScopeKey, metrics.ThoughtSignatures)
	}

	duration := time.Since(start).Milliseconds()

	shouldRecordLog := isAiChat || (s.configStore != nil && s.configStore.Get().CollectNonChatLogs)
	if s.activityStore != nil && shouldRecordLog {
		// Earlier attempts may have consumed tokens but their usage is not retained.
		// Conservatively mark all retried requests incomplete, including transport retries.
		metaMap := s.activityUsageMetadata(modelID, metrics, upstreamAttempts == 1 && responseErr == nil && upstreamResp.StatusCode < 400 && r.Context().Err() == nil, true)
		ApplyPurposeToMetadata(metaMap, purpose)
		if metrics != nil {
			if metrics.OutputText != "" {
				ExtractResponsePurpose(metrics.OutputText, purpose, metaMap)
			}
			if ctxTokens := int64(metrics.InputTokens) + int64(metrics.CacheReadTokens) + int64(metrics.CacheWriteTokens); ctxTokens > 0 {
				if cb := BuildContextBreakdownWithProfile(
					contextWeights,
					ctxTokens,
					s.ResolveModelContextProfile(attribution.UpstreamModelID, attribution.RuntimeModelID, attribution.ResponseModelID, attribution.RequestedModelID, modelID),
				); cb != nil {
					metaMap["context_breakdown"] = cb
				}
			}
		}
		requestSucceeded := upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 400 && !responseFailed && responseErr == nil && r.Context().Err() == nil
		compressionPatch := s.applySessionCompressionMetadata(metaMap, reqID, purpose, sessionID, isAuxTask, isSubagent, metrics, requestSucceeded)
		meta, _ := json.Marshal(metaMap)
		mStr := string(meta)
		extraMetaJSON := &mStr

		var loggedModelID *string
		if modelID != "" {
			loggedModelID = &modelID
		}
		finalLog := &model.ActivityLog{
			ID:                    reqID,
			Timestamp:             start.UnixMilli(),
			Method:                r.Method,
			Path:                  cleanPath,
			StatusCode:            upstreamResp.StatusCode,
			DurationMs:            duration,
			ModelID:               loggedModelID,
			ClientSource:          &clientSource,
			IsOfficialPassthrough: true,
			RoutedAccountID:       nonEmptyString(accountID),
			RoutedAccountEmail:    nonEmptyString(accountEmail),
			IsRelayed:             isRelayed,
			ExtraMetadataJSON:     extraMetaJSON,
			IsSubagent:            isSubagent,
			// 重试次数按 CMP 口径 = 实际尝试次数 - 1（首次请求为 0）。
			RetryCount: max(0, upstreamAttempts-1),
		}
		applyActivityMetrics(finalLog, metrics)
		if recordedTTFT > 0 && finalLog.FirstTokenMs == nil {
			finalLog.FirstTokenMs = &recordedTTFT
		}
		state := string(compressionState)
		finalLog.CompressionState = &state
		finalLog.CheckpointIndex = checkpointIndex

		// 录制字段补全（对齐 CMP ActivityRecorder 的 finishActivity 字段集）：
		// 会话、调度策略、宿主登录账号、流式性能细分与缓存 Token 维度
		if sessionID != "" {
			sid := sessionID
			finalLog.SessionID = &sid
		}
		if isAiChat && routingStrategy != "" {
			st := string(routingStrategy)
			finalLog.RoutingStrategy = &st
		}
		if dCtx.HostAccountEmail != "" {
			hostEmail := dCtx.HostAccountEmail
			finalLog.HostAccountEmail = &hostEmail
		}
		if upstreamResp.StatusCode >= 400 {
			msg := fmt.Sprintf("上游返回状态码 %d", upstreamResp.StatusCode)
			if errorCapture != nil && r.Context().Err() == nil {
				if summary := errorCapture.message(); summary != "" {
					msg = summary
				}
			}
			finalLog.ErrorMessage = &msg
			src := "UPSTREAM_RESPONSE"
			finalLog.ErrorSource = &src
		}
		responseErrorSource, responseErrorMessage := "", ""
		if responseErr != nil {
			responseErrorSource = responseBody.errorSource(responseErr)
			responseErrorMessage = responseErr.Error()
		} else if responseFailed {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游响应包含错误"
			if isStreaming {
				responseErrorMessage = "上游流返回错误事件"
			}
		}
		applyTerminalActivityError(finalLog, r.Context().Err(), responseErrorSource, responseErrorMessage)

		payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
		applyOfficialActivityAttribution(finalLog, attribution)
		s.enqueueActivity(finalLog, payload)
		s.commitCompressionTaskPatch(compressionPatch)
	}

	failureKind := ""
	if r.Context().Err() != nil {
		failureKind = "client_cancelled"
	} else if responseErr != nil {
		if responseBody.errorSource(responseErr) == "UPSTREAM_TRANSPORT" {
			failureKind = "upstream_transport"
		} else {
			failureKind = "downstream_error"
		}
	}
	// 保留线上 HTTP 状态；只给真实上游传输中断反馈熔断信号，不重放已交付流。
	finalAttempt.Complete(&model.RelayResult{
		StatusCode:  upstreamResp.StatusCode,
		DurationMs:  time.Since(attemptStart).Milliseconds(),
		IsSuccess:   upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && !responseFailed && responseErr == nil && r.Context().Err() == nil,
		FailureKind: failureKind,
	})

	if isAiChat && s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:       "request_end",
			RequestID:  reqID,
			ModelID:    modelID,
			DurationMs: duration,
		})
	}
}

// applyOfficialActivityAttribution 复用执行时捕获的身份，不在终态重新解析路由。
// 空串显式表示未知/已清除，防止前端合并同一请求时沿用上一账号的决策。
func applyOfficialActivityAttribution(log *model.ActivityLog, attribution model.SessionAttribution) {
	identity, _ := json.Marshal(map[string]string{
		"requested_model_id": attribution.RequestedModelID,
		"upstream_model_id":  attribution.UpstreamModelID,
		"response_model_id":  attribution.ResponseModelID,
	})
	identityJSON := string(identity)
	log.ModelIdentityJSON = &identityJSON
	log.RoutingStrategy = nonEmptyString(attribution.RoutingStrategy)

	var metadata map[string]any
	if log.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*log.ExtraMetadataJSON), &metadata)
	}
	if metadata == nil {
		metadata = make(map[string]any)
	}
	if _, ok := metadata["usage_complete"]; !ok {
		metadata["usage_complete"] = false
		metadata["usage_semantics_version"] = 1
		metadata["pricing_matched"] = false
		metadata["cost_lower_bound"] = true
	}
	metadata["requested_model_id"] = attribution.RequestedModelID
	metadata["upstream_model_id"] = attribution.UpstreamModelID
	metadata["response_model_id"] = attribution.ResponseModelID
	metadata["routing_strategy"] = attribution.RoutingStrategy
	metadata["decision_reason"] = attribution.DecisionReason
	delete(metadata, "relay_category")
	raw, _ := json.Marshal(metadata)
	metadataJSON := string(raw)
	log.ExtraMetadataJSON = &metadataJSON
}

func accountEmailOf(acc *model.AccountInfo) string {
	if acc == nil {
		return "官方直连"
	}
	return acc.Profile.Email
}

const (
	maxTransientCooldownHorizon = 16 * time.Second
	maxPreflightRateLimitWait   = 5 * time.Second
	transientRateLimitPollStep  = 200 * time.Millisecond
)

// waitAndReselectTransientRateLimited 在池中合格账号仅因瞬时 429 冷却或断路器退避暂不可用时，
// 执行有上界的短窗口等待并重选，使有真实额度的账号在冷却解冻后继续完成请求，
// 或在后台 429 配额刷新确认真实耗尽后立即退出等待。
func (s *Server) waitAndReselectTransientRateLimited(ctx context.Context, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	if s.accountPool == nil || ctx.Err() != nil {
		return nil, nil
	}
	wait := s.accountPool.TransientRateLimitWait(dCtx)
	if wait <= 0 || wait > maxTransientCooldownHorizon {
		return nil, nil
	}
	budget := min(wait+50*time.Millisecond, maxPreflightRateLimitWait)
	deadline := time.Now().Add(budget)

	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return s.accountPool.SelectAccountWithContext(ctx, dCtx)
		}
		step := min(transientRateLimitPollStep, remaining)
		timer := time.NewTimer(step)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, nil
		case <-timer.C:
		}
		decision, err := s.accountPool.SelectAccountWithContext(ctx, dCtx)
		if err != nil || (decision != nil && decision.SelectedAccount != nil) {
			return decision, err
		}
		nextWait := s.accountPool.TransientRateLimitWait(dCtx)
		if nextWait <= 0 || nextWait > maxTransientCooldownHorizon {
			return nil, nil
		}
	}
}

func (s *Server) triggerQuotaRefreshOn429(accountID, modelID string, since time.Time) {
	if strings.TrimSpace(accountID) == "" {
		return
	}
	// 配额已确认耗尽时无需再刷，避免每轮 429 都打一次配额接口。
	if s.accountStore != nil {
		if snap, ok := s.accountStore.GetQuotaSnapshot(accountID); ok {
			if pool.IsQuotaZero(&snap, pool.ResolveQuotaFamily(modelID)) {
				return
			}
		}
	}
	s.emitQuotaRefresh(accountID, since)
}

func (s *Server) emitQuotaRefresh(accountID string, since time.Time) {
	if strings.TrimSpace(accountID) == "" {
		return
	}
	s.mu.RLock()
	trigger := s.quotaRefreshTrigger
	s.mu.RUnlock()
	if trigger != nil {
		trigger(accountID, since)
	}
}
