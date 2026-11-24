package proxy

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	start := time.Now()
	bodyBytes, releaseLargeBody, err := s.readBoundedRequestBody(r)
	if err != nil {
		s.writeRequestBodyReadError(w, r, start, false, err)
		return
	}
	defer releaseLargeBody()

	var reqMeta struct {
		Model     string `json:"model"`
		Stream    bool   `json:"stream"`
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(bodyBytes, &reqMeta)

	modelID := reqMeta.Model
	if modelID == "" {
		modelID = extractExplicitModelID(bodyBytes, requestctx.NormalizeProxyPath(r.URL.Path))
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
			rewrittenBody, rewrittenPath, nextModelID, _, applied := s.applySubagentPolicyRewrite(
				r, bodyBytes, r.URL.Path, cfg, modelID, &sess, true,
			)
			if applied {
				bodyBytes = rewrittenBody
				if rewrittenPath != r.URL.Path {
					r.URL.Path = rewrittenPath
				}
				modelID = nextModelID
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
	activity := byokActivity{s: s, modelID: modelID, sess: sess, route: prepared.route, start: start, phase: model.PhaseFailed}
	activity.register(r, bodyBytes, requestedModelID, dCtx.HostAccountEmail, cfg, officialIDs)
	defer activity.complete()
	recorder := s.activityRecorder()
	recorder.EmitTopologyStart(activity.reqID, modelID, "", "", clientSource, false)
	recorder.RecordPending(activity.reqID, r, r.URL.Path, sess, modelID, start.UnixMilli(), false, activity.route)
	result := s.runBYOKPipeline(byokForwardInput{
		w: w, r: r, bodyBytes: bodyBytes, requestedModelID: modelID, stream: isStream,
		reqID: activity.reqID, clientSource: clientSource, start: start, prepared: prepared,
		observations: []byokObservation{activity.observation()},
	})
	activity.settle(r, bodyBytes, result)
}

type byokObservation struct {
	onResolved      func(*BYOKRoute, *codec.ResolvedExecution, string)
	onResponseModel func(string)
	onStatusCode    func(int)
}

func resolvedBYOKModelIdentity(route *BYOKRoute, exec *codec.ResolvedExecution, requestedModelID string) *model.ActivityModelIdentity {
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
	wantsImageOutput := byok.RequestWantsImageOutput(bodyBytes)
	route, _ := ResolveBYOKRouteWithIntent(cfg, modelID, wantsImageOutput, officialIDs)
	return byokPrepared{cfg: cfg, route: route, wantsImageOutput: wantsImageOutput, sessionID: sessionID}
}

// buildBYOKPassthroughBody 构造同协议直通的上游请求体：剥壳或改写模型名，再应用生效参数。
func (s *Server) buildBYOKPassthroughBody(
	bodyBytes []byte,
	route *BYOKRoute,
	exec *codec.ResolvedExecution,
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
	return byok.ApplyParamOverrides(upstreamBody, exec, diag)
}
