package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

// BYOK requests never reserve a Google account. A missing route is logged without a pool attempt.
type byokActivity struct {
	s              *Server
	reqID, modelID string
	sess           requestSessionContext
	start          time.Time
	route          *byok.BYOKRoute
	attribution    model.SessionAttribution
	identity       *model.ActivityModelIdentity
	weights        requestctx.ContextWeights
	profile        requestctx.ModelContextProfile
	metrics        *sse.SSEMetrics
	phase          model.SessionFlowPhase
}

func (a *byokActivity) register(r *http.Request, bodyBytes []byte, requestedModelID, hostEmail string, cfg model.AppConfig, officialIDs map[string]bool) {
	s, byokRoute, modelID, sess := a.s, a.route, a.modelID, a.sess
	isBYOK := byokRoute != nil
	a.attribution = model.SessionAttribution{RequestedModelID: requestedModelID, HostAccountEmail: hostEmail}
	if isBYOK {
		if byokRoute.Variant != nil {
			a.attribution.RuntimeModelID = byokRoute.Variant.RuntimeModelID
		}
		a.attribution.ProviderName = strings.TrimSpace(byokRoute.Provider.Name)
		// 在途和终态沿用本次路由的配置，避免请求中途修改压缩策略后重算历史水位。
		a.profile = resolveModelContextProfile(s.identities, nil, &cfg, nil, byokRoute)
		if isCLIGeminiGateway(r) && byokRoute.Binding != nil {
			if _, limit := byokRoute.Binding.TokenLimits.CLIGatewayWindow(a.profile.WorkingLimit); limit > 0 {
				if limit < a.profile.WorkingLimit {
					a.profile.LimitKind = requestctx.LimitKindOfficialCompression
				}
				a.profile.WorkingLimit = limit
				// 此入口不消费独立预备线，不能把目录实验值当作已生效阈值。
				a.profile.CompressionThreshold = 0
			}
		}
	}
	a.weights = requestctx.AnalyzeRequestContextWeights(bodyBytes)
	if s.inFlightRegistry != nil {
		// 拓扑卡片展示可读模型名（含推理档位），而不是内部 variant/catalog ID
		topologyLabel := modelID
		if s.configStore != nil {
			topologyLabel = byok.ResolveTopologyModelLabel(cfg, modelID, bodyBytes, officialIDs)
		}
		a.reqID = s.inFlightRegistry.RegisterSessionWithParams(inflight.RegisterSessionParams{
			Request:     r,
			SessionID:   sess.SessionID,
			Host:        sess.ClientSource,
			Email:       "",
			ModelName:   topologyLabel,
			IsSubagent:  sess.IsSubagent,
			IsOfficial:  !isBYOK,
			AccountID:   "",
			Attribution: a.attribution,
			Purpose:     sess.Purpose,
		})
		s.inFlightRegistry.SetContextWeights(a.reqID, a.weights)
		if isBYOK {
			s.inFlightRegistry.SetContextProfile(a.reqID, a.profile)
			s.inFlightRegistry.SetQuotaBadge(a.reqID, "BYOK")
		} else if badge := s.resolveQuotaBadgeText("", "", modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(a.reqID, badge)
		}
		s.seedInFlightLiveAction(a.reqID, sess)
	} else {
		a.reqID = s.nextRequestID()
	}
}

func (a *byokActivity) publish() {
	if registry := a.s.inFlightRegistry; registry != nil && a.reqID != "" {
		registry.UpdateAttribution(a.reqID, "", "", a.route == nil, a.attribution)
	}
}

func (a *byokActivity) observation() byokObservation {
	return byokObservation{
		onResolved: func(route *byok.BYOKRoute, exec *codec.ResolvedExecution, upstreamModelID string) {
			a.route = route
			a.attribution.RuntimeModelID = route.Variant.RuntimeModelID
			a.attribution.UpstreamModelID = upstreamModelID
			a.attribution.ProviderName = strings.TrimSpace(route.Provider.Name)
			a.identity = resolvedBYOKModelIdentity(route, exec, a.attribution.RequestedModelID)
			a.identity.UpstreamModelID = nonEmptyString(upstreamModelID)
			a.publish()
		},
		onResponseModel: func(modelID string) {
			if a.attribution.ResponseModelID == "" {
				a.attribution.ResponseModelID = modelID
				if a.identity != nil {
					a.identity.ResponseModelID = nonEmptyString(modelID)
				}
				a.publish()
			}
		},
		onStatusCode: func(code int) {
			a.attribution.StatusCode = code
			a.publish()
		},
	}
}

func (a *byokActivity) complete() {
	if a.s.inFlightRegistry != nil {
		tokens := int64(0)
		ctxTokens := int64(0)
		if a.metrics != nil {
			tokens = int64(a.metrics.TotalTokens)
			ctxTokens = a.metrics.ContextTokens()
		}
		a.publish()
		a.s.inFlightRegistry.UpdatePhase(a.reqID, a.phase, 0, 0)
		a.s.inFlightRegistry.CompleteSession(a.reqID, tokens, ctxTokens)
	}
}

func (a *byokActivity) settle(r *http.Request, bodyBytes []byte, forwardRes byokForwardResult) {
	s, recorder := a.s, a.s.activityRecorder()
	statusCode := forwardRes.statusCode
	metrics := forwardRes.metrics
	upstreamErrorSource := forwardRes.errorSource
	upstreamErrorMessage := forwardRes.errorMessage
	a.metrics = metrics
	if a.identity != nil && forwardRes.requestedServiceTier != "" && a.identity.RequestedServiceTier == "" {
		a.identity.RequestedServiceTier = forwardRes.requestedServiceTier
	}
	if a.identity != nil && metrics != nil {
		a.identity.Generations = metrics.Generations
	}
	if metrics != nil && a.identity != nil && (a.route.Variant.Fast || a.identity.RequestedServiceTier != "" ||
		(metrics.ServiceTier != "" && metrics.ServiceTier != "default" && a.route.Binding.CanOfferFast(a.route.Provider.Protocol))) {
		a.identity.ResponseServiceTier = metrics.ServiceTier
	}
	a.attribution.StatusCode = statusCode
	if errors.Is(r.Context().Err(), context.Canceled) {
		a.phase = model.PhaseCancelled
	} else if statusCode < 400 {
		if upstreamErrorSource == nil && (metrics == nil || !metrics.ResponseError) {
			a.phase = model.PhaseCompleted
		} else if upstreamErrorSource != nil && (*upstreamErrorSource == model.ErrorSourceUpstreamTransport || *upstreamErrorSource == model.ErrorSourceDownstreamTransport) {
			a.phase = model.PhaseInterrupted
		}
	}
	duration := time.Since(a.start).Milliseconds()

	if s.activityStore != nil {
		logID := a.reqID
		if logID == "" {
			logID = s.nextRequestID()
		}
		errMsg, errSrc := "", ""
		if statusCode >= 400 || upstreamErrorSource != nil {
			errMsg = fmt.Sprintf("上游返回状态码 %d", statusCode)
			errSrc = model.ErrorSourceUpstreamResponse
			if upstreamErrorMessage != nil {
				errMsg = *upstreamErrorMessage
			}
			if upstreamErrorSource != nil {
				errSrc = *upstreamErrorSource
			}
		}
		responseErrorSource, responseErrorMessage := "", ""
		if metrics != nil && metrics.ResponseError {
			responseErrorSource = model.ErrorSourceUpstreamResponse
			responseErrorMessage = "上游流返回错误事件"
		}
		recorder.RecordTerminal(terminalActivityParams{
			ReqID:               logID,
			Request:             r,
			Path:                r.URL.Path,
			BodyBytes:           bodyBytes,
			Start:               a.start,
			DurationMs:          duration,
			Session:             a.sess,
			ModelID:             a.modelID,
			PricingModelID:      a.attribution.UpstreamModelID,
			IsOfficial:          false,
			Attribution:         a.attribution,
			Identity:            a.identity,
			ByokProviderName:    a.attribution.ProviderName,
			ByokDiagnostics:     &forwardRes.diagnostics,
			Trace:               forwardRes.trace.summary(),
			RetryCount:          len(forwardRes.diagnostics.RetryReasons),
			StatusCode:          statusCode,
			Metrics:             metrics,
			UsageComplete:       upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil,
			RequestSucceeded:    upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil && (metrics == nil || !metrics.ResponseError),
			ContextWeights:      a.weights,
			ContextProfile:      a.profile,
			ErrorMessage:        errMsg,
			ErrorSource:         errSrc,
			ResponseErrorSource: responseErrorSource,
			ResponseErrorMsg:    responseErrorMessage,
		})
	}
	if a.reqID != "" {
		recorder.EmitTopologyEnd(a.reqID, a.modelID, duration)
	}
}
