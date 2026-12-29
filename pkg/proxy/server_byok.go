package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
)

func isCLIGeminiGateway(r *http.Request) bool {
	if r == nil || r.URL == nil || (r.URL.Path != "/v1beta/models" && !strings.HasPrefix(r.URL.Path, "/v1beta/models/")) {
		return false
	}
	ua := r.UserAgent()
	return strings.HasPrefix(ua, "antigravity/cli/") &&
		(strings.HasSuffix(ua, " auth_method=gateway)") || strings.Contains(ua, " auth_method=gateway;"))
}

// CLI Gateway 不发送 Cloud Code 的 checkpoint 请求标记。只认最后一条独立摘要指令，
// 避免历史里引用的指令或被 <USER_REQUEST> 包裹的用户消息触发压缩记录。
func isGatewayCheckpoint(body []byte) bool {
	if !bytes.Contains(body, []byte("Write a continuation summary")) {
		return false
	}
	root, ok := jsonwire.IndexObject(body, 0)
	if !ok {
		return false
	}
	var last []byte
	jsonwire.ScanArray(root["contents"].Raw, 0, func(_, _ int, raw []byte) {
		last = raw
	})
	var msg struct {
		Role  string
		Parts []struct{ Text string }
	}
	if len(last) > 64<<10 || json.Unmarshal(last, &msg) != nil || msg.Role != "user" || len(msg.Parts) != 1 {
		return false
	}
	text := strings.TrimSpace(msg.Parts[0].Text)
	return strings.HasPrefix(text, "You have been working on the task") &&
		strings.Contains(text, "Write a continuation summary") && strings.HasSuffix(text, "<summary></summary> tags.")
}

type preparedBYOKDispatch struct {
	w                 http.ResponseWriter
	r                 *http.Request
	start             time.Time
	bodyBytes         []byte
	modelID           string
	requestedModelID  string
	isStream          bool
	sess              requestSessionContext
	cfg               model.AppConfig
	officialIDs       map[string]bool
	prepared          byokPrepared
	deferFailureWrite bool
}

func isBYOKStreamRequest(r *http.Request, bodyBytes []byte) bool {
	if r != nil {
		if strings.Contains(strings.ToLower(r.URL.Path), "streamgeneratecontent") ||
			strings.Contains(strings.ToLower(r.Header.Get(model.HeaderAccept)), model.ContentTypeEventStream) {
			return true
		}
	}
	if !bytes.Contains(bodyBytes, []byte(`"stream"`)) {
		return false
	}
	var meta struct {
		Stream bool `json:"stream"`
	}
	return json.Unmarshal(bodyBytes, &meta) == nil && meta.Stream
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if !isPromptPredictionRequest(r) {
		s.activeReqs.Add(1)
		defer s.activeReqs.Add(-1)
	}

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
		strings.Contains(strings.ToLower(r.Header.Get(model.HeaderAccept)), model.ContentTypeEventStream)

	sess := s.resolveRequestSessionContext(r, bodyBytes, r.URL.Path, reqMeta.SessionID, requestedModelID)

	// 入口冻结单份只读配置快照，子代理策略、路由解析、拓扑标签与转发阶段共用，避免请求内配置漂移。
	var cfg model.AppConfig
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			cfg = *snap
		}
	}
	if s.configStore != nil && !alreadyRewritten && !sess.IsAuxTask {
		if sess.IsSubagent {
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
		} else if sess.SessionID != "" && requestedModelID != "" {
			s.mainSessionModels.Record(sess.SessionID, requestedModelID)
		}
	}

	officialIDs := s.officialRuntimeModelIDs()
	var prepared byokPrepared
	if s.configStore != nil {
		prepared = prepareBYOKRequest(cfg, bodyBytes, modelID, sess.SessionID, officialIDs)
	}
	s.handleBYOKWithPrepared(preparedBYOKDispatch{
		w:                w,
		r:                r,
		start:            start,
		bodyBytes:        bodyBytes,
		modelID:          modelID,
		requestedModelID: requestedModelID,
		isStream:         isStream,
		sess:             sess,
		cfg:              cfg,
		officialIDs:      officialIDs,
		prepared:         prepared,
	})
}

func (s *Server) handleBYOKWithPrepared(d preparedBYOKDispatch) {
	_ = s.handleBYOKWithPreparedResult(d)
}

func (s *Server) handleBYOKWithPreparedResult(d preparedBYOKDispatch) byokForwardResult {
	activity := byokActivity{s: s, modelID: d.modelID, sess: d.sess, route: d.prepared.route, start: d.start, phase: model.PhaseFailed}
	if d.sess.CompressionState == requestctx.CompressionStatePromptPrediction {
		// 预测仅在结算时生成日志 ID，不登记在途，也不改动主会话的思考签名。
		activity.attribution.RequestedModelID = d.requestedModelID
		d.prepared.sessionID = ""
	} else {
		var hostAccountEmail string
		if d.r != nil {
			incomingToken := extractBearerToken(d.r.Header.Get(model.HeaderAuthorization))
			if hostAccount := s.findHostOrActiveAccount(incomingToken, d.sess.ClientSource); hostAccount != nil {
				hostAccountEmail = hostAccount.Profile.Email
			}
		}
		activity.register(d.r, d.bodyBytes, d.requestedModelID, hostAccountEmail, d.cfg, d.officialIDs)
		defer activity.complete()
		recorder := s.activityRecorder()
		recorder.EmitTopologyStart(activity.reqID, d.modelID, "", "", d.sess.ClientSource, false)
		recorder.RecordPending(activity.reqID, d.r, d.r.URL.Path, d.sess, d.modelID, d.start.UnixMilli(), false, activity.route)
	}
	result := s.runBYOKPipeline(byokForwardInput{
		w: d.w, r: d.r, bodyBytes: d.bodyBytes, requestedModelID: d.modelID, stream: d.isStream,
		reqID: activity.reqID, clientSource: d.sess.ClientSource, isAuxTask: d.sess.IsAuxTask, start: d.start,
		prepared: d.prepared, deferFailureWrite: d.deferFailureWrite,
		observations: []byokObservation{activity.observation()},
	})
	activity.settle(d.r, d.bodyBytes, result)
	return result
}

type byokObservation struct {
	onResolved      func(*byok.BYOKRoute, *codec.ResolvedExecution, string)
	onResponseModel func(string)
	onStatusCode    func(int)
}

func resolvedBYOKModelIdentity(route *byok.BYOKRoute, exec *codec.ResolvedExecution, requestedModelID string) *model.ActivityModelIdentity {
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
	if route.Variant.Fast {
		identity.RequestedServiceTier = model.OpenAIFastTier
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
	route            *byok.BYOKRoute
	wantsImageOutput bool
	sessionID        string
}

func prepareBYOKRequest(cfg model.AppConfig, bodyBytes []byte, modelID, sessionID string, officialIDs map[string]bool) byokPrepared {
	// 请求体中的显式生图意图使未配置的官方生图模型 ID 能重定向到已配置的 BYOK 生图模型
	wantsImageOutput := byok.RequestWantsImageOutput(bodyBytes)
	route, _ := byok.ResolveBYOKRouteWithIntent(cfg, modelID, wantsImageOutput, officialIDs)
	return byokPrepared{cfg: cfg, route: route, wantsImageOutput: wantsImageOutput, sessionID: sessionID}
}

// buildBYOKPassthroughBody 构造同协议直通的上游请求体：剥壳或改写模型名，再应用生效参数。
func (p *byokPipeline) buildBYOKPassthroughBody() []byte {
	s, bodyBytes, provider := p.server, p.in.bodyBytes, p.route.Provider
	sessionID, thoughtScopeKey := p.in.prepared.sessionID, p.thoughtScopeKey
	var upstreamBody []byte
	if provider.Protocol == model.ProtocolGeminiGenerateContent {
		// Gemini / Vertex AI 标准 generateContent 仅接收 GenerateContentRequest 本体，
		// 需剥离 Cloud Code (/v1internal) 外壳及网关路由字段，同时无损保留内层 thoughtSignature 等字段。
		upstreamBody = unwrapGeminiRequestBody(bodyBytes)
		upstreamBody, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, upstreamBody)
	} else {
		_, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, nil)
		var cacheKey string
		if !p.in.isAuxTask && provider.SendPromptCacheKey && model.SupportsPromptCacheKey(provider.Protocol) {
			cacheKey = providerSessionPromptCacheKey(provider.ID, p.exec.TargetUpstreamModelID, sessionID)
		}
		upstreamBody = rewritePassthroughFields(bodyBytes, p.exec.TargetUpstreamModelID, cacheKey)
	}
	// 应用生效参数（温度 / topP / topK / maxTokens / extraBody）
	return byok.ApplyParamOverrides(upstreamBody, p.exec, p.diag)
}
