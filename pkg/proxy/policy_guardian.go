package proxy

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
)

func isPolicyGuardianSession(sess requestSessionContext) bool {
	return sess.Purpose.PurposeSubtype == requestctx.PolicyGuardianPurposeSubtype
}

// resolvePolicyGuardianDecision 解析工具调用安全审查（PolicyGuardian）的独立模型路由策略。
// 与普通子代理策略隔离：默认保持官方默认模型；仅当配置为 inherit / custom 且目标模型有效时改写。
func (s *Server) resolvePolicyGuardianDecision(
	cfg model.AppConfig,
	currentModelID string,
	sess *requestSessionContext,
) subagentPolicyDecision {
	policy := cfg.PolicyGuardianModelPolicy
	mode := policy.Mode
	if mode == "" {
		mode = model.SubagentModelModeOfficialDefault
	}
	cand := subagentPolicyCandidate{
		Mode:        mode,
		ModelID:     policy.ModelID,
		MatchSource: "guardian:" + mode,
	}
	mainSessionID := ""
	if sess != nil {
		mainSessionID = sess.SessionID
	}
	dec, stop := s.evaluateSubagentPolicyCandidate(cfg, currentModelID, mainSessionID, cand)
	if stop {
		return dec
	}
	return subagentPolicyDecision{PolicyMatch: cand.MatchSource}
}

type committedTrackingWriter struct {
	http.ResponseWriter
	committed bool
}

func (w *committedTrackingWriter) WriteHeader(statusCode int) {
	w.committed = true
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *committedTrackingWriter) Write(p []byte) (int, error) {
	w.committed = true
	return w.ResponseWriter.Write(p)
}

func (w *committedTrackingWriter) Flush() {
	w.committed = true
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *committedTrackingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func snapshotResponseHeaders(h http.Header) http.Header {
	if len(h) == 0 {
		return nil
	}
	return h.Clone()
}

func restoreResponseHeaders(dst, saved http.Header) {
	for k := range dst {
		delete(dst, k)
	}
	for k, vv := range saved {
		cp := make([]string, len(vv))
		copy(cp, vv)
		dst[k] = cp
	}
}

func formatPolicyGuardianFallbackReason(res byokForwardResult) string {
	msg := ""
	if res.errorMessage != nil {
		msg = strings.TrimSpace(*res.errorMessage)
	}
	if res.statusCode >= 400 {
		if msg != "" {
			return truncateGuardianReason(fmt.Sprintf("HTTP %d: %s", res.statusCode, msg), 160)
		}
		return fmt.Sprintf("HTTP %d", res.statusCode)
	}
	if msg != "" {
		return truncateGuardianReason(msg, 160)
	}
	if res.errorSource != nil && strings.TrimSpace(*res.errorSource) != "" {
		return strings.TrimSpace(*res.errorSource)
	}
	return "byok_unavailable"
}

func truncateGuardianReason(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}

// tryRoutePolicyGuardian 处理新版 PolicyGuardian 安全审查的独立路由与安全回退（Fail-Closed）。
// 仅在配置命中时生效；当路由到 BYOK 且在尚未向宿主提交响应头前发生故障时，
// 自动恢复原始请求并回退官方模型完成安全审查，同时保留 BYOK 失败与回退审计记录。
func (p *officialPipeline) tryRoutePolicyGuardian(explicitModelID string) (string, bool) {
	s := p.server
	if s.configStore == nil || !p.isAiChat || !isPolicyGuardianSession(p.sess) {
		return explicitModelID, false
	}
	decision := s.resolvePolicyGuardianDecision(p.requestCfg, explicitModelID, &p.sess)
	if decision.PolicyMatch != "" && p.sess.Purpose.SubagentPolicyMatch == "" {
		p.sess.Purpose.SubagentPolicyMatch = decision.PolicyMatch
	}
	if !decision.Applied {
		return explicitModelID, false
	}

	if decision.BYOKRoute == nil {
		rewrittenBody, rewrittenPath := rewriteSubagentRequest(
			p.server.identities,
			p.bodyBytes, p.r.URL.Path, decision.TargetModelID, false, decision.OfficialModel,
		)
		p.bodyBytes = rewrittenBody
		p.selectorEnv, p.hasSelectorEnv = parseModelSelectorEnvelope(p.bodyBytes)
		nextReq := withOriginalRequestedModel(p.r, explicitModelID)
		if rewrittenPath != p.r.URL.Path {
			nextReq.URL.Path = rewrittenPath
			p.cleanPath = requestctx.NormalizeProxyPath(nextReq.URL.Path)
		}
		p.r = nextReq
		if decision.PolicyMatch != "" {
			p.sess.Purpose.SubagentPolicyMatch = decision.PolicyMatch
		}
		return decision.TargetModelID, false
	}

	return p.dispatchPolicyGuardianBYOK(explicitModelID, decision)
}

func (p *officialPipeline) dispatchPolicyGuardianBYOK(explicitModelID string, decision subagentPolicyDecision) (string, bool) {
	s := p.server
	savedHeaders := snapshotResponseHeaders(p.w.Header())
	rewrittenBody, rewrittenPath := rewriteSubagentRequest(
		p.server.identities,
		p.bodyBytes, p.r.URL.Path, decision.TargetModelID, true, nil,
	)

	reqCopy := p.r.Clone(p.r.Context())
	if rewrittenPath != "" {
		reqCopy.URL.Path = rewrittenPath
	}
	reqCopy = withOriginalRequestedModel(reqCopy, explicitModelID)

	byokSess := p.sess
	if decision.PolicyMatch != "" {
		byokSess.Purpose.SubagentPolicyMatch = decision.PolicyMatch
	}

	tw := &committedTrackingWriter{ResponseWriter: p.w}
	officialIDs := s.officialRuntimeModelIDs()
	res := s.handleBYOKWithPreparedResult(preparedBYOKDispatch{
		w:                 tw,
		r:                 reqCopy,
		start:             p.start,
		bodyBytes:         rewrittenBody,
		modelID:           decision.TargetModelID,
		requestedModelID:  originalRequestedModelFromRequest(p.r, explicitModelID),
		isStream:          isBYOKStreamRequest(reqCopy, rewrittenBody),
		sess:              byokSess,
		cfg:               p.requestCfg,
		officialIDs:       officialIDs,
		deferFailureWrite: true,
		prepared: byokPrepared{
			cfg:              p.requestCfg,
			route:            decision.BYOKRoute,
			wantsImageOutput: false,
			sessionID:        p.sess.Purpose.GuardianCascadeID,
		},
	})

	if !tw.committed && res.fallbackEligible && p.r.Context().Err() == nil {
		restoreResponseHeaders(p.w.Header(), savedHeaders)
		reason := formatPolicyGuardianFallbackReason(res)
		log.Printf("[ProxyServer] PolicyGuardian BYOK 失败，自动回退官方模型 from=%s to=%s status=%d reason=%s",
			decision.TargetModelID, explicitModelID, res.statusCode, reason)
		p.sess.Purpose.PolicyGuardianFallback = true
		p.sess.Purpose.PolicyGuardianFallbackFrom = decision.TargetModelID
		p.sess.Purpose.PolicyGuardianFallbackReason = reason
		if decision.PolicyMatch != "" {
			p.sess.Purpose.SubagentPolicyMatch = decision.PolicyMatch + ":fallback_official"
		}
		return explicitModelID, false
	}
	return "", true
}
