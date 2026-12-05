package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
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
		if byokRoute.Binding != nil {
			a.attribution.UpstreamModelID = model.StripContextWindowSuffix(byokRoute.Binding.ProviderModelID)
		}
	} else {
		if initialUpstreamModel := outgoingModelID(bodyBytes, r.URL.Path); initialUpstreamModel != "" {
			a.attribution.UpstreamModelID = initialUpstreamModel
		} else if modelID != "" {
			a.attribution.UpstreamModelID = modelID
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
			s.inFlightRegistry.SetContextProfile(a.reqID, s.ResolveBYOKModelContextProfile(byokRoute, a.attribution.UpstreamModelID, a.attribution.RuntimeModelID, a.attribution.RequestedModelID, modelID))
			s.inFlightRegistry.SetQuotaBadge(a.reqID, "BYOK")
		} else if badge := s.resolveQuotaBadgeText("", "", modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(a.reqID, badge)
		}
		s.inFlightRegistry.UpdatePhase(a.reqID, model.PhaseThinking, 0, 0)
		s.seedInFlightLiveAction(a.reqID, sess)
	} else {
		a.reqID = fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	}
}

func (a *byokActivity) publish() {
	if registry := a.s.inFlightRegistry; registry != nil {
		registry.UpdateAttribution(a.reqID, "", "", a.route == nil, a.attribution)
	}
}

func (a *byokActivity) observation() byokObservation {
	return byokObservation{
		onResolved: func(route *byok.BYOKRoute, exec *codec.ResolvedExecution, upstreamModelID string) {
			a.route = route
			a.attribution.RuntimeModelID = route.Variant.RuntimeModelID
			if upstreamModelID != "" {
				a.attribution.UpstreamModelID = upstreamModelID
			} else if exec != nil && exec.TargetUpstreamModelID != "" {
				a.attribution.UpstreamModelID = exec.TargetUpstreamModelID
			}
			a.attribution.ProviderName = strings.TrimSpace(route.Provider.Name)
			a.identity = resolvedBYOKModelIdentity(route, exec, a.attribution.RequestedModelID)
			if registry := a.s.inFlightRegistry; registry != nil {
				registry.SetContextProfile(a.reqID, a.contextProfile())
			}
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

func (a *byokActivity) contextProfile() requestctx.ModelContextProfile {
	v := a.attribution
	return a.s.ResolveBYOKModelContextProfile(a.route, v.UpstreamModelID, v.RuntimeModelID, v.ResponseModelID, v.RequestedModelID, a.modelID)
}

func (a *byokActivity) complete() {
	if a.s.inFlightRegistry != nil {
		tokens := int64(0)
		ctxTokens := int64(0)
		if a.metrics != nil {
			tokens = int64(a.metrics.TotalTokens)
			ctxTokens = int64(a.metrics.InputTokens) + int64(a.metrics.CacheReadTokens) + int64(a.metrics.CacheWriteTokens)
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
	a.attribution.StatusCode = statusCode
	if errors.Is(r.Context().Err(), context.Canceled) {
		a.phase = model.PhaseCancelled
	} else if statusCode < 400 {
		if upstreamErrorSource == nil && (metrics == nil || !metrics.ResponseError) {
			a.phase = model.PhaseCompleted
		} else if upstreamErrorSource != nil && (*upstreamErrorSource == "UPSTREAM_TRANSPORT" || *upstreamErrorSource == "DOWNSTREAM_TRANSPORT") {
			a.phase = model.PhaseInterrupted
		}
	}
	duration := time.Since(a.start).Milliseconds()

	if s.activityStore != nil {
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
			ReqID:               a.reqID,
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
			StatusCode:          statusCode,
			Metrics:             metrics,
			UsageComplete:       upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil,
			RequestSucceeded:    upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil && (metrics == nil || !metrics.ResponseError),
			ContextWeights:      a.weights,
			ContextProfile:      a.contextProfile(),
			ErrorMessage:        errMsg,
			ErrorSource:         errSrc,
			ResponseErrorSource: responseErrorSource,
			ResponseErrorMsg:    responseErrorMessage,
		})
	}

	recorder.EmitTopologyEnd(a.reqID, a.modelID, duration)
}
