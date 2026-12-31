package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/promptcache"
)

func collectConnectionHopHeaders(header http.Header) map[string]struct{} {
	vals := header.Values(model.HeaderConnection)
	if len(vals) == 0 {
		return nil
	}
	var extra map[string]struct{}
	for _, raw := range vals {
		for part := range strings.SplitSeq(raw, ",") {
			token := strings.ToLower(strings.TrimSpace(part))
			if token == "" {
				continue
			}
			if extra == nil {
				extra = make(map[string]struct{})
			}
			extra[token] = struct{}{}
		}
	}
	return extra
}

func isBYOKGatewayInternalHeader(key string) bool {
	lower := strings.ToLower(key)
	switch lower {
	case "x-antigravity-tool-loss-policy", "x-antigravity-client", "x-antigravity-session-id",
		"x-is-subagent", "x-subagent", "x-antigravity-subagent":
		return true
	}
	return strings.HasPrefix(lower, "x-subagent-") ||
		strings.HasPrefix(lower, "x-antigravity-subagent-") ||
		strings.HasPrefix(lower, "x-forwarded-")
}

func stripBYOKGatewayInternalHeaders(header http.Header) {
	for key := range header {
		if isBYOKGatewayInternalHeader(key) {
			delete(header, key)
		}
	}
}

func isBYOKNonIdentityReplayHeader(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	switch lower {
	case "accept", "accept-encoding", "accept-language", "content-type", "user-agent",
		"cache-control", "pragma", "origin", "referer", "dnt", "priority", "date",
		"x-request-id", "request-id", "x-client-request-id", "client-request-id",
		"x-correlation-id", "correlation-id", "x-trace-id", "trace-id",
		"traceparent", "tracestate", "baggage", "x-cloud-trace-context", "x-amzn-trace-id",
		"idempotency-key", "x-idempotency-key":
		return true
	}
	return strings.HasPrefix(lower, "sec-") ||
		strings.HasPrefix(lower, "x-b3-") ||
		strings.HasPrefix(lower, "x-stainless-") ||
		strings.HasPrefix(lower, "if-")
}

func isBYOKInboundCredentialHeader(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "authorization", "proxy-authorization", "x-api-key", "x-goog-api-key", "cookie":
		return true
	}
	return false
}

func isLocalOrPrivateTargetURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return false
	}
	if model.IsLoopbackHost(host) || strings.HasSuffix(host, ".local") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}

func applyBYOKLoopGuardHeader(inbound, outbound *http.Request) {
	if outbound == nil {
		return
	}
	incomingHop := 0
	hasIncomingHop := false
	if inbound != nil {
		if raw := strings.TrimSpace(inbound.Header.Get(proxyHopHeader)); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				incomingHop = n
				hasIncomingHop = true
			}
		}
	}
	if hasIncomingHop || isLocalOrPrivateTargetURL(outbound.URL) {
		outbound.Header.Set(proxyHopHeader, strconv.Itoa(incomingHop+1))
	}
}

// buildBYOKOutboundHeaders 按统一规则合成发往 BYOK 上游的基础头，供实际发送与回放身份摘要共用。
func buildBYOKOutboundHeaders(r *http.Request, route *byok.BYOKRoute, applyDefaults, stream bool) http.Header {
	header := make(http.Header)
	if r != nil {
		extraHopHeaders := collectConnectionHopHeaders(r.Header)
		// 透传客户端头（无条件剥离逐跳头、代理转发头、网关内部头以及入站客户端凭据/Cookie），
		// 再仅由目标 Provider 的鉴权配置与自定义头重新写入，杜绝跨协议 Key 或官方 OAuth Token 外泄。
		for k, vv := range r.Header {
			if isHopByHopHeader(k) || isProxyForwardHeader(k) || isBYOKGatewayInternalHeader(k) ||
				isBYOKInboundCredentialHeader(k) ||
				strings.EqualFold(k, "Host") || strings.EqualFold(k, model.HeaderContentLength) ||
				strings.EqualFold(k, proxyHopHeader) {
				continue
			}
			if _, isConnHop := extraHopHeaders[strings.ToLower(k)]; isConnHop {
				continue
			}
			for _, v := range vv {
				header.Add(k, v)
			}
		}
	}
	if applyDefaults {
		header.Set(model.HeaderContentType, model.ContentTypeJSON)
		if stream {
			header.Set(model.HeaderAccept, model.ContentTypeEventStream)
		}
	}
	if route != nil {
		byok.ApplyProviderAuth(header, route.Provider)
		if route.Variant != nil && route.Variant.Fast {
			// 仅用请求体声明档位，避免 fast 和 priority 两个别名在头与正文之间冲突。
			header.Del(model.HeaderOpenAIServiceTier)
		}
	}
	stripInternalRequestHeaders(header)
	stripProxyForwardHeaders(header)
	stripBYOKGatewayInternalHeaders(header)
	return header
}

func (p *byokPipeline) sendBYOKUpstreamRequest(req *http.Request, stream bool) (*http.Response, *byokSendError) {
	r, route := p.in.r, p.route
	for k, vv := range buildBYOKOutboundHeaders(r, route, true, stream) {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}
	network.ApplyGoogleBearer(req.Header, route.Provider, p.googleToken)
	stripInternalRequestHeaders(req.Header)
	stripProxyForwardHeaders(req.Header)
	stripBYOKGatewayInternalHeaders(req.Header)
	applyBYOKLoopGuardHeader(r, req)
	p.applyVendorCacheAffinityHeadersForRequest(r, req, route.Provider, p.in.prepared.sessionID, p.in.isAuxTask)
	// 网关需要解析响应，不能沿用客户端（或自定义头）的压缩协商。
	// 优先请求明文，仍兼容不遵循 identity、主动返回 gzip 的上游。
	req.Header.Set(model.HeaderAcceptEncoding, "identity")

	resp, doErr, recorded := p.result.trace.do(p.client, req, p.in.start, model.ActivityAttempt{})
	if doErr != nil {
		return nil, &byokSendError{kind: upstreamErrTransport, err: doErr}
	}
	bodyReader, uncompressed, gzErr := decodeGzipResponseBody(resp)
	if gzErr != nil {
		recorded.Failure = model.ErrorSourceUpstreamProtocol
		_ = resp.Body.Close()
		return nil, &byokSendError{kind: upstreamErrDecompress, err: gzErr}
	}
	resp.Body = bodyReader
	if uncompressed {
		resp.Uncompressed = true
		resp.ContentLength = -1
		resp.Header.Del(model.HeaderContentLength)
	}
	// 解析与转码后回写的是明文，绝不能保留上游压缩标记。
	resp.Header.Del(model.HeaderContentEncoding)
	return resp, nil
}

func (s *Server) executeBYOKWithRetries(
	r *http.Request, upstreamResp *http.Response, upstreamBody []byte, route *byok.BYOKRoute,
	targetUpstreamModelID, sessionID, thoughtScopeKey string,
	sendUpstream func([]byte, string) (*http.Response, *byokSendError),
) (*http.Response, []byte) {
	// 自动预测每轮只发一次，不能因为参数或媒体兼容性问题再次消耗额度。
	if isPromptPredictionRequest(r) {
		return upstreamResp, upstreamBody
	}
	attemptRetry := func(nextBody []byte, reason string) bool {
		// 有界保存错误正文供失败回退；必须先释放旧连接，再发送重试请求。
		restoreBody, readErr := readLimitedBody(upstreamResp.Body, maxOfficialErrorBodyBytes)
		_ = upstreamResp.Body.Close()
		retryResp, retryErr := sendUpstream(nextBody, reason)
		if retryErr == nil && retryResp != nil {
			upstreamResp = retryResp
			upstreamBody = nextBody
			return retryResp.StatusCode >= 200 && retryResp.StatusCode < 300
		}
		if retryResp != nil {
			_ = retryResp.Body.Close()
		}
		log.Printf("[ProxyServer] BYOK 重试失败 provider=%s model=%s status=%d retry_error=%v original_body_error=%v",
			route.Provider.Name, targetUpstreamModelID, upstreamResp.StatusCode, requestLogError(r, retryErr), requestLogError(r, readErr))
		if readErr != nil {
			message := fmt.Sprintf("BYOK 重试失败，原始上游 HTTP %d 错误正文读取失败或超过 %d 字节，无法完整恢复", upstreamResp.StatusCode, maxOfficialErrorBodyBytes)
			restoreBody, _ = json.Marshal(gatewayErrorEnvelope{Error: gatewayErrorDetail{Message: message}})
			upstreamResp = &http.Response{
				StatusCode:    http.StatusBadGateway,
				Header:        http.Header{model.HeaderContentType: {model.ContentTypeJSON}},
				ContentLength: int64(len(restoreBody)),
			}
		}
		upstreamResp.Body = io.NopCloser(bytes.NewReader(restoreBody))
		return false
	}

	if strippedBody, strippedCount := tryStripMediaOnTooLarge(upstreamResp, upstreamBody); strippedCount > 0 {
		log.Printf("[ProxyServer] BYOK 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并重试 provider=%s model=%s",
			upstreamResp.StatusCode, strippedCount, len(upstreamBody), len(strippedBody), route.Provider.Name, targetUpstreamModelID)
		attemptRetry(strippedBody, "historical_media")
	}

	// 当 Gemini / Vertex AI 上游返回 400 Invalid thought signature 时，自动清洗异源历史思考签名并原地重试一次。
	if route.Provider.Protocol == model.ProtocolGeminiGenerateContent {
		if sanitizedBody, sanitizedTurns := s.trySanitizeThoughtSignatureOn400(upstreamResp, sessionID, thoughtScopeKey, upstreamBody); sanitizedTurns > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并重试 provider=%s model=%s",
				sanitizedTurns, route.Provider.Name, targetUpstreamModelID)
			attemptRetry(sanitizedBody, "thought_signature")
		}
	}

	// 明确拒绝可选参数时只重试一次，上游接受新请求后才发布缓存。
	if upstreamResp.StatusCode == http.StatusBadRequest || upstreamResp.StatusCode == http.StatusUnprocessableEntity {
		snippet, err := io.ReadAll(io.LimitReader(upstreamResp.Body, maxUpstreamErrorPrefixBytes))
		prependResponseBody(upstreamResp, snippet)
		if err != nil {
			return upstreamResp, upstreamBody
		}
		if strippedBody, strippedKeys, rules := tryStripUnsupportedBYOKParams(upstreamBody, snippet); len(strippedKeys) > 0 {
			log.Printf("[ProxyServer] BYOK 上游拒绝可选参数 %v，自动剥离并重试 provider=%s model=%s",
				requestLogValue(r, fmt.Sprint(strippedKeys)), route.Provider.Name, targetUpstreamModelID)
			if attemptRetry(strippedBody, "unsupported_parameters") {
				s.cacheUnsupportedBYOKParams(route.Provider, targetUpstreamModelID, rules)
			}
		}
	}
	return upstreamResp, upstreamBody
}

func effectiveProviderEndpointURL(provider model.Provider) string {
	if provider.GenerateEndpoint != nil {
		if raw := strings.TrimSpace(*provider.GenerateEndpoint); raw != "" && strings.Contains(raw, "://") {
			return raw
		}
	}
	return strings.TrimSpace(provider.BaseURL)
}

func isOfficialOpenAIProvider(provider model.Provider) bool {
	parsed, err := url.Parse(effectiveProviderEndpointURL(provider))
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https") && strings.EqualFold(parsed.Hostname(), "api.openai.com")
}

func providerPromptCacheKey(providerID, modelID string) string {
	return "agy-studio-" + promptcache.DigestShortHex(providerID, modelID)
}

func providerSessionPromptCacheKey(providerID, modelID, sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return providerPromptCacheKey(providerID, modelID)
	}
	return "agy-studio-" + promptcache.DigestShortHex(providerID, modelID, sessionID)
}

func providerHostKind(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	switch {
	case host == "api.x.ai":
		return "xai"
	case host == "opencode.ai" || strings.HasSuffix(host, ".opencode.ai"):
		return "opencode"
	default:
		return ""
	}
}

func vendorScopeURL(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return trimmed
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
}

// 同一请求的重试共用匿名会话，结束时随管线释放。
func (p *byokPipeline) anonOpenCodeSessionToken(r *http.Request, provider model.Provider, targetURL string) string {
	if r != nil {
		if reqID := strings.TrimSpace(r.Header.Get(model.HeaderXRequestID)); reqID != "" {
			return "agy-studio-" + promptcache.DigestShortHex(provider.ID, vendorScopeURL(targetURL), "req", reqID)
		}
	}
	if p.anonymousSession == "" {
		p.anonymousSession = "agy-studio-" + uuid.NewString()
	}
	return p.anonymousSession
}

func (p *byokPipeline) applyVendorCacheAffinityHeadersForRequest(r, req *http.Request, provider model.Provider, sessionID string, isAuxTask bool) {
	if req == nil {
		return
	}
	targetURL := effectiveProviderEndpointURL(provider)
	if req.URL != nil && strings.TrimSpace(req.URL.String()) != "" {
		targetURL = req.URL.String()
	}
	p.applyVendorCacheAffinityHeadersForTarget(req.Header, provider, targetURL, sessionID, r, isAuxTask)
}

func (p *byokPipeline) applyVendorCacheAffinityHeadersForTarget(
	header http.Header, provider model.Provider, targetURL string, sessionID string, inboundReq *http.Request, isAuxTask bool,
) {
	if isAuxTask || header == nil {
		return
	}
	kind := providerHostKind(targetURL)
	if kind == "" {
		return
	}
	hasCustomOrInbound := func(target string) bool {
		if strings.TrimSpace(header.Get(target)) != "" {
			return true
		}
		for k := range provider.Headers {
			if strings.EqualFold(k, target) {
				return true
			}
		}
		for k := range provider.HeaderOverrides {
			if strings.EqualFold(k, target) {
				return true
			}
		}
		return false
	}
	sessionToken := ""
	if sessionID != "" {
		sessionToken = "agy-studio-" + promptcache.DigestShortHex(provider.ID, vendorScopeURL(targetURL), sessionID)
	}
	switch kind {
	case "xai":
		if sessionToken != "" && !hasCustomOrInbound("x-grok-conv-id") {
			header.Set("x-grok-conv-id", sessionToken)
		}
	case "opencode":
		if !hasCustomOrInbound("x-opencode-session") {
			if sessionToken == "" {
				sessionToken = p.anonOpenCodeSessionToken(inboundReq, provider, targetURL)
			}
			header.Set("x-opencode-session", sessionToken)
		}
	}
}
