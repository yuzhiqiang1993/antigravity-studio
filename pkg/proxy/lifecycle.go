package proxy

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

// requestSessionContext 聚合官方透传与 BYOK 链路共享的会话、客户端来源、意图与子代理上下文。
type requestSessionContext struct {
	SessionID          string
	ClientSource       string
	Purpose            requestctx.RequestPurposeInfo
	CompressionState   requestctx.ContextCompressionState
	CheckpointIndex    *int
	IsAuxTask          bool
	IsSubagent         bool
	ParentSessionID    string
	SubagentTypeName   string
	SubagentRole       string
	SubagentRoleBucket string
}

func readSubagentHeaderMeta(r *http.Request) (typeName, role string) {
	if r == nil {
		return "", ""
	}
	for _, h := range []string{"X-Subagent-Type", "X-Antigravity-Subagent-Type"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			typeName = v
			break
		}
	}
	for _, h := range []string{"X-Subagent-Role", "X-Antigravity-Subagent-Role"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			role = v
			break
		}
	}
	return typeName, role
}

func (s *Server) resolveRequestSessionContext(
	r *http.Request,
	bodyBytes []byte,
	pathForPurpose string,
	explicitSessionID string,
	modelForPurpose string,
) requestSessionContext {
	sessionID := explicitSessionID
	if sessionID == "" {
		sessionID = requestctx.ExtractSessionID(r, bodyBytes)
	}

	var purpose requestctx.RequestPurposeInfo
	purposeOverridden := false
	if r != nil {
		switch strings.TrimSpace(r.Header.Get("X-Studio-Request-Purpose")) {
		case string(requestctx.CompressionStatePromptOptimize):
			purpose = requestctx.RequestPurposeInfo{
				CompressionState: requestctx.CompressionStatePromptOptimize,
				PurposeSubtype:   "prompt_optimize",
				OperationID:      strings.TrimSpace(r.Header.Get("X-Studio-Operation-Id")),
			}
			purposeOverridden = true
		case string(requestctx.CompressionStateTitleGeneration):
			purpose = requestctx.RequestPurposeInfo{
				CompressionState: requestctx.CompressionStateTitleGeneration,
				PurposeSubtype:   requestctx.StudioSessionTitlePurposeSubtype,
				OperationID:      strings.TrimSpace(r.Header.Get("X-Studio-Operation-Id")),
			}
			purposeOverridden = true
		}
	}
	if !purposeOverridden {
		purpose = requestctx.DetectRequestPurpose(bodyBytes, pathForPurpose, modelForPurpose)
		if isCLIGeminiGateway(r) && isGatewayCheckpoint(bodyBytes) {
			purpose = requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressionTask, PurposeSubtype: gatewayCheckpointSubtype}
		}
	}
	compressionState := purpose.CompressionState
	isAuxTask := requestctx.IsAuxiliaryTask(compressionState) || requestctx.IsBackgroundNonAgentRequest(bodyBytes)

	clientSource := ""
	if requestctx.IsStudioAuxiliaryPurposeInfo(purpose) && r != nil {
		clientSource = requestctx.NormalizeClientName(r.Header.Get("X-Client-Source"))
	}
	if clientSource == "" {
		clientSource = s.detectClientSource(r, sessionID)
	}
	isMonitoring := compressionState == requestctx.CompressionStateAgentMonitoring
	isSubagent := !isMonitoring && s.detectIsSubagent(r, sessionID, bodyBytes)
	parentSessionID := ""
	subTypeName, subRole := readSubagentHeaderMeta(r)
	if sessionID != "" && !isMonitoring {
		ident := s.resolveSubagentIdentity(sessionID)
		parentSessionID = ident.ParentSessionID
		if ident.IsSubagent {
			isSubagent = true
		}
		if subTypeName == "" {
			subTypeName = ident.TypeName
		}
		if subRole == "" {
			subRole = ident.Role
		}
	}
	if parentSessionID != "" && !isMonitoring {
		isSubagent = true
	}
	subRoleBucket := ""
	if isSubagent {
		subRoleBucket = model.ClassifySubagentRoleBucket(subTypeName, subRole)
		if purpose.ParentSessionID == "" && parentSessionID != "" {
			purpose.ParentSessionID = parentSessionID
		}
		if purpose.SubagentTask == "" {
			purpose.SubagentTask = requestctx.ExtractSubagentTask(bodyBytes)
		}
		if purpose.SubagentTypeName == "" && subTypeName != "" {
			purpose.SubagentTypeName = subTypeName
		}
		if purpose.SubagentRole == "" && subRole != "" {
			purpose.SubagentRole = subRole
		}
		if purpose.SubagentRoleBucket == "" && subRoleBucket != "" {
			purpose.SubagentRoleBucket = subRoleBucket
		}
	}

	return requestSessionContext{
		SessionID:          sessionID,
		ClientSource:       clientSource,
		Purpose:            purpose,
		CompressionState:   compressionState,
		CheckpointIndex:    purpose.CheckpointIndex,
		IsAuxTask:          isAuxTask,
		IsSubagent:         isSubagent,
		ParentSessionID:    parentSessionID,
		SubagentTypeName:   subTypeName,
		SubagentRole:       subRole,
		SubagentRoleBucket: subRoleBucket,
	}
}

// ActivityRecorder 统一封装官方与 BYOK 链路的拓扑事件、在途登记与活动日志落库。
type ActivityRecorder struct {
	server *Server
}

func (s *Server) activityRecorder() ActivityRecorder {
	return ActivityRecorder{server: s}
}

type terminalActivityParams struct {
	ReqID               string
	Request             *http.Request
	Path                string
	BodyBytes           []byte
	Start               time.Time
	DurationMs          int64
	Session             requestSessionContext
	ModelID             string
	PricingModelID      string
	AccountID           string
	AccountEmail        string
	HostAccountEmail    string
	IsOfficial          bool
	IsRelayed           bool
	RoutingStrategy     model.AccountSelectionStrategy
	DecisionReason      string
	Attribution         model.SessionAttribution
	Identity            *model.ActivityModelIdentity
	ByokProviderName    string
	ByokRelayCategory   string
	ByokDiagnostics     *byokDiagnostics
	StatusCode          int
	Metrics             *sse.SSEMetrics
	UsageComplete       bool
	RequestSucceeded    bool
	RecordedTTFT        int64
	RetryCount          int
	ContextWeights      requestctx.ContextWeights
	ContextProfile      requestctx.ModelContextProfile
	ErrorMessage        string
	ErrorSource         string
	ResponseErrorSource string
	ResponseErrorMsg    string
	FailureKind         string
	ContextLimitTokens  int64
	RetryAfterMs        int64
}

func (ar ActivityRecorder) EmitTopologyStart(reqID, modelID, accountID, accountEmail, clientSource string, isRelayed bool) {
	if ar.server == nil || ar.server.onEvent == nil {
		return
	}
	ar.server.onEvent(model.TopologyEvent{
		Type:        "request_start",
		RequestID:   reqID,
		ModelID:     modelID,
		AccountID:   accountID,
		AccountName: accountEmail,
		Client:      clientSource,
		IsRelayed:   isRelayed,
	})
}

func (ar ActivityRecorder) EmitTopologyEnd(reqID, modelID string, durationMs int64) {
	if ar.server == nil || ar.server.onEvent == nil {
		return
	}
	ar.server.onEvent(model.TopologyEvent{
		Type:       "request_end",
		RequestID:  reqID,
		ModelID:    modelID,
		DurationMs: durationMs,
	})
}

func (ar ActivityRecorder) RecordPending(
	reqID string,
	r *http.Request,
	cleanPath string,
	sess requestSessionContext,
	modelID string,
	ts int64,
	isOfficial bool,
	byokRoute *byok.BYOKRoute,
) {
	if ar.server == nil {
		return
	}
	ar.server.recordPendingActivity(
		reqID,
		r.Method,
		cleanPath,
		sess.SessionID,
		sess.ClientSource,
		modelID,
		ts,
		sess.IsSubagent,
		isOfficial,
		sess.CompressionState,
		sess.CheckpointIndex,
		byokRoute,
		&sess.Purpose,
	)
}

// RecordFailure 记录尚未进入响应流前的快速失败或预检拦截日志。
func (ar ActivityRecorder) RecordFailure(p terminalActivityParams) {
	s := ar.server
	if s == nil || s.activityStore == nil {
		return
	}
	duration := p.DurationMs
	if duration == 0 && !p.Start.IsZero() {
		duration = time.Since(p.Start).Milliseconds()
	}
	errMsg := p.ErrorMessage
	errSrc := p.ErrorSource

	failedLog := &model.ActivityLog{
		ID:                    p.ReqID,
		Timestamp:             p.Start.UnixMilli(),
		Method:                p.Request.Method,
		Path:                  p.Path,
		StatusCode:            p.StatusCode,
		DurationMs:            duration,
		ModelID:               nonEmptyString(p.ModelID),
		ClientSource:          nonEmptyString(p.Session.ClientSource),
		IsOfficialPassthrough: p.IsOfficial,
		RoutedAccountID:       nonEmptyString(p.AccountID),
		RoutedAccountEmail:    nonEmptyString(p.AccountEmail),
		IsRelayed:             p.IsRelayed,
		SessionID:             nonEmptyString(p.Session.SessionID),
		HostAccountEmail:      nonEmptyString(p.HostAccountEmail),
		IsSubagent:            p.Session.IsSubagent,
		ErrorMessage:          nonEmptyString(errMsg),
		ErrorSource:           nonEmptyString(errSrc),
		RetryCount:            p.RetryCount,
	}
	state := string(p.Session.CompressionState)
	failedLog.CompressionState = &state
	failedLog.CheckpointIndex = p.Session.CheckpointIndex
	if p.RoutingStrategy != "" {
		st := string(p.RoutingStrategy)
		failedLog.RoutingStrategy = &st
	}

	purposeMeta := make(map[string]any)
	requestctx.ApplyPurposeToMetadata(purposeMeta, p.Session.Purpose)
	if len(purposeMeta) > 0 {
		if raw, err := json.Marshal(purposeMeta); err == nil {
			encoded := string(raw)
			failedLog.ExtraMetadataJSON = &encoded
		}
	}

	if p.IsOfficial {
		applyOfficialActivityAttribution(failedLog, p.Attribution)
	}
	payload := s.captureActivityPayload(s.developerModeEnabled(), p.Request, p.BodyBytes, nil, nil)
	s.enqueueActivity(failedLog, payload)
}

// RecordTerminal 组装并异步落库终态活动日志（含用量、计价、上下文分解与压缩任务补丁）。
func (ar ActivityRecorder) RecordTerminal(p terminalActivityParams) {
	s := ar.server
	if s == nil || s.activityStore == nil {
		return
	}

	metaMap := s.terminalActivityMetadata(p)
	compressionPatch := s.applySessionCompressionMetadata(
		metaMap,
		p.ReqID,
		p.Session.Purpose,
		p.Session.SessionID,
		p.Session.IsAuxTask,
		p.Session.IsSubagent,
		p.Metrics,
		p.RequestSucceeded,
	)

	finalLog := buildTerminalActivityLog(p, metaMap)
	payload := s.captureActivityPayload(s.developerModeEnabled(), p.Request, p.BodyBytes, nil, nil)
	if p.IsOfficial {
		applyOfficialActivityAttribution(finalLog, p.Attribution)
	}
	s.enqueueActivity(finalLog, payload)
	s.commitCompressionTaskPatch(compressionPatch)
}

func buildTerminalActivityLog(p terminalActivityParams, metaMap map[string]any) *model.ActivityLog {
	var extraMetaJSON *string
	if p.IsOfficial || len(metaMap) > 0 {
		if meta, err := json.Marshal(metaMap); err == nil {
			mStr := string(meta)
			extraMetaJSON = &mStr
		}
	}
	var identityJSON *string
	if !p.IsOfficial && p.Identity != nil {
		if raw, err := json.Marshal(p.Identity); err == nil {
			encoded := string(raw)
			identityJSON = &encoded
		}
	}

	routedID := nonEmptyString(p.AccountID)
	routedEmail := nonEmptyString(p.AccountEmail)
	if !p.IsOfficial {
		routedID = &p.AccountID
		routedEmail = &p.AccountEmail
	}

	clientSource := p.Session.ClientSource
	finalLog := &model.ActivityLog{
		ID:                    p.ReqID,
		Timestamp:             p.Start.UnixMilli(),
		Method:                p.Request.Method,
		Path:                  p.Path,
		StatusCode:            p.StatusCode,
		DurationMs:            p.DurationMs,
		ModelID:               nonEmptyString(p.ModelID),
		ModelIdentityJSON:     identityJSON,
		ClientSource:          &clientSource,
		IsOfficialPassthrough: p.IsOfficial,
		RoutedAccountID:       routedID,
		RoutedAccountEmail:    routedEmail,
		IsRelayed:             p.IsRelayed,
		ExtraMetadataJSON:     extraMetaJSON,
		IsSubagent:            p.Session.IsSubagent,
		RetryCount:            p.RetryCount,
	}
	state := string(p.Session.CompressionState)
	finalLog.CompressionState = &state
	applyActivityMetrics(finalLog, p.Metrics)
	// BYOK 未返回缓存用量时保留未知，避免把缺报计入命中率分母。
	if p.ByokDiagnostics != nil && p.Metrics != nil && (p.Metrics.UpstreamUsage == nil || p.Metrics.UpstreamUsage.CacheReadTokens == nil) {
		finalLog.CacheReadTokens = nil
	}
	if p.RecordedTTFT > 0 && finalLog.FirstTokenMs == nil {
		ttft := p.RecordedTTFT
		finalLog.FirstTokenMs = &ttft
	}
	finalLog.CheckpointIndex = p.Session.CheckpointIndex
	if p.Session.SessionID != "" {
		sid := p.Session.SessionID
		finalLog.SessionID = &sid
	}
	if p.RoutingStrategy != "" {
		st := string(p.RoutingStrategy)
		finalLog.RoutingStrategy = &st
	}
	if p.IsOfficial && p.HostAccountEmail != "" {
		hostEmail := p.HostAccountEmail
		finalLog.HostAccountEmail = &hostEmail
	}
	if !p.IsOfficial && p.ByokProviderName != "" {
		finalLog.ProviderName = nonEmptyString(strings.TrimSpace(p.ByokProviderName))
	}
	if p.ErrorMessage != "" || p.ErrorSource != "" {
		msg, src := p.ErrorMessage, p.ErrorSource
		if msg == "" {
			msg = "上游返回错误"
		}
		if src == "" {
			src = model.ErrorSourceUpstreamResponse
		}
		finalLog.ErrorMessage = &msg
		finalLog.ErrorSource = &src
	}
	applyTerminalActivityError(finalLog, p.Request.Context().Err(), p.ResponseErrorSource, p.ResponseErrorMsg)
	return finalLog
}

// newStreamChunkCallback 构造流式分片回调：记录首包 TTFT，并在 observe 为真时登记在途分片与首包拓扑事件。
func (s *Server) newStreamChunkCallback(reqID, modelID string, start time.Time, observe bool, recordedTTFT *int64) func(tokens int, isFirst bool) {
	return func(tokens int, isFirst bool) {
		elapsed := time.Since(start).Milliseconds()
		if elapsed <= 0 {
			elapsed = 1
		}
		if isFirst && *recordedTTFT == 0 {
			*recordedTTFT = elapsed
		}
		if !observe {
			return
		}
		if s.inFlightRegistry != nil {
			s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
		}
		if isFirst && s.onEvent != nil {
			s.onEvent(model.TopologyEvent{
				Type:      "token_chunk",
				RequestID: reqID,
				ModelID:   modelID,
				Tokens:    tokens,
			})
		}
	}
}

// seedInFlightLiveAction 根据请求意图初始化在途动作语义，并锁定辅助任务身份防止被正文流覆盖。
func (s *Server) seedInFlightLiveAction(reqID string, sess requestSessionContext) {
	if s == nil || s.inFlightRegistry == nil || reqID == "" {
		return
	}
	if sess.ParentSessionID != "" || sess.Purpose.SubagentTask != "" {
		s.inFlightRegistry.SetSessionHierarchy(reqID, sess.ParentSessionID, sess.Purpose.SubagentTask)
	}
	switch sess.CompressionState {
	case requestctx.CompressionStateCompressionTask:
		s.inFlightRegistry.SetLiveAction(reqID, "compression_task", "", "", true)
	case requestctx.CompressionStateAgentMonitoring:
		actionKind := "agent_monitoring"
		if sess.Purpose.IsSecondReview {
			actionKind = "agent_review"
		}
		s.inFlightRegistry.SetLiveAction(reqID, actionKind, sess.Purpose.PendingTool, sess.Purpose.PendingTarget, true)
	case requestctx.CompressionStateWebSearch:
		s.inFlightRegistry.SetLiveAction(reqID, "web_search", "", "", true)
	case requestctx.CompressionStateTerminalClassifier:
		s.inFlightRegistry.SetLiveAction(reqID, "terminal_classifier", "", "", true)
	case requestctx.CompressionStateChapterTitle:
		s.inFlightRegistry.SetLiveAction(reqID, "chapter_title", "", "", true)
	case requestctx.CompressionStateTitleGeneration:
		s.inFlightRegistry.SetLiveAction(reqID, "title_generation", "", "", true)
	case requestctx.CompressionStatePromptOptimize:
		s.inFlightRegistry.SetLiveAction(reqID, "prompt_optimize", "", "", true)
	default:
		s.inFlightRegistry.SetLiveAction(reqID, "thinking", "", "", false)
	}
}

// newStreamContextCallback 构造流式上下文 Token 水位观测回调，实时更新在途注册表。
func (s *Server) newStreamContextCallback(reqID string, observe bool) func(int64) {
	if !observe || s == nil || s.inFlightRegistry == nil || reqID == "" {
		return nil
	}
	return func(ctxTokens int64) {
		s.inFlightRegistry.SetContextTokens(reqID, ctxTokens)
	}
}

// newStreamActivityCallback 构造流式实时动作观测回调，将 SSE 帧中的思考/工具调用/正文生成同步至在途注册表。
func (s *Server) newStreamActivityCallback(reqID string, observe bool) func(kind, toolName, target string) {
	if !observe || s == nil || s.inFlightRegistry == nil || reqID == "" {
		return nil
	}
	return func(kind, toolName, target string) {
		s.inFlightRegistry.SetLiveAction(reqID, kind, toolName, target, false)
	}
}

func (s *Server) terminalActivityMetadata(p terminalActivityParams) map[string]any {
	pricingModelID := p.PricingModelID
	if pricingModelID == "" {
		pricingModelID = p.ModelID
	}
	pricingIdentity := p.Identity
	if pricingIdentity == nil && p.IsOfficial &&
		(p.Attribution.RequestedModelID != "" || p.Attribution.UpstreamModelID != "" || p.Attribution.ResponseModelID != "") {
		pricingIdentity = &model.ActivityModelIdentity{
			RequestedModelID: nonEmptyString(p.Attribution.RequestedModelID),
			RuntimeModelID:   nonEmptyString(p.Attribution.UpstreamModelID),
			ResponseModelID:  nonEmptyString(p.Attribution.ResponseModelID),
		}
	}
	metaMap := s.activityUsageMetadataWithIdentity(pricingModelID, pricingIdentity, p.Metrics, p.UsageComplete, p.IsOfficial, p.Session.Purpose)
	requestctx.ApplyPurposeToMetadata(metaMap, p.Session.Purpose)
	if p.Metrics != nil {
		if p.Metrics.OutputText != "" {
			requestctx.ExtractResponsePurpose(p.Metrics.OutputText, p.Session.Purpose, metaMap)
		}
		if ctxTokens := p.Metrics.ContextTokens(); ctxTokens > 0 {
			if cb := requestctx.BuildContextBreakdownWithProfile(p.ContextWeights, ctxTokens, p.ContextProfile); cb != nil {
				metaMap["context_breakdown"] = cb
			}
		}
	}
	if !p.IsOfficial {
		if d := p.ByokDiagnostics; d != nil && d.PostAttempts > 0 {
			metaMap["byok_diagnostics"] = d
		}
		if p.ByokProviderName != "" {
			metaMap["relay_category"] = p.ByokRelayCategory
		}
		if p.DecisionReason != "" {
			metaMap["decision_reason"] = p.DecisionReason
		}
	}
	if p.FailureKind != "" {
		metaMap["failure_kind"] = p.FailureKind
	}
	if p.ContextLimitTokens > 0 {
		metaMap["context_limit_tokens"] = p.ContextLimitTokens
	}
	if p.RetryAfterMs > 0 {
		metaMap["retry_after_ms"] = p.RetryAfterMs
	}
	return metaMap
}
