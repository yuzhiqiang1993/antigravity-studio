package proxy

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"weak"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

func collectConnectionHopHeaders(header http.Header) map[string]struct{} {
	vals := header.Values("Connection")
	if len(vals) == 0 {
		return nil
	}
	var extra map[string]struct{}
	for _, raw := range vals {
		for _, part := range strings.Split(raw, ",") {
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

// buildBYOKOutboundHeaders 按统一规则合成发往 BYOK 上游的基础头，供实际发送与回放身份摘要共用。
func buildBYOKOutboundHeaders(r *http.Request, route *byok.BYOKRoute, applyDefaults, stream bool) http.Header {
	header := make(http.Header)
	if r != nil {
		extraHopHeaders := collectConnectionHopHeaders(r.Header)
		// 透传客户端头（剥离逐跳头、代理转发头与网关内部头），再覆盖协议鉴权与 Provider 自定义头
		for k, vv := range r.Header {
			if isHopByHopHeader(k) || isProxyForwardHeader(k) || isBYOKGatewayInternalHeader(k) ||
				strings.EqualFold(k, "Host") || strings.EqualFold(k, "Content-Length") {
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
		header.Set("Content-Type", "application/json")
		if stream {
			header.Set("Accept", "text/event-stream")
		}
	}
	// /v1internal 入站携带的是宿主访问官方 Cloud Code 的 OAuth 令牌，禁止透传给 BYOK 上游
	if r != nil && r.URL != nil && codec.IsCloudCodeEnvelope(r.URL.Path) {
		header.Del("Authorization")
	}
	if route != nil {
		byok.ApplyProviderAuth(header, route.Provider)
		if route.Variant != nil && route.Variant.Fast {
			// 仅用请求体声明档位，避免 fast 和 priority 两个别名在头与正文之间冲突。
			header.Del("OpenAI-Service-Tier")
		}
	}
	stripInternalRequestHeaders(header)
	stripProxyForwardHeaders(header)
	stripBYOKGatewayInternalHeaders(header)
	return header
}

func sendBYOKUpstreamRequest(
	client *http.Client, r, req *http.Request, route *byok.BYOKRoute, stream bool, googleToken string, sessionID string, isAuxTask bool,
) (*http.Response, *byokSendError) {
	for k, vv := range buildBYOKOutboundHeaders(r, route, true, stream) {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}
	network.ApplyGoogleBearer(req.Header, route.Provider, googleToken)
	stripInternalRequestHeaders(req.Header)
	stripProxyForwardHeaders(req.Header)
	stripBYOKGatewayInternalHeaders(req.Header)
	applyVendorCacheAffinityHeadersForRequest(r, req, route.Provider, sessionID, isAuxTask)
	// 网关需要解析响应，不能沿用客户端（或自定义头）的压缩协商。
	// 优先请求明文，仍兼容不遵循 identity、主动返回 gzip 的上游。
	req.Header.Set("Accept-Encoding", "identity")

	resp, doErr := client.Do(req)
	if doErr != nil {
		return nil, &byokSendError{kind: upstreamErrTransport, err: doErr}
	}
	encoding := strings.ToLower(strings.TrimSpace(strings.Join(resp.Header.Values("Content-Encoding"), ",")))
	switch encoding {
	case "", "identity":
	case "gzip", "x-gzip":
		decoded, gzErr := gzip.NewReader(resp.Body)
		if gzErr != nil {
			_ = resp.Body.Close()
			return nil, &byokSendError{kind: upstreamErrDecompress, err: fmt.Errorf("上游响应解压失败: %w", gzErr)}
		}
		origBody := resp.Body
		resp.Body = &gzipReadCloser{Reader: decoded, underlying: origBody}
		resp.Uncompressed = true
		resp.ContentLength = -1
		resp.Header.Del("Content-Length")
	default:
		_ = resp.Body.Close()
		return nil, &byokSendError{kind: upstreamErrDecompress, err: fmt.Errorf("上游响应解压失败: 不支持的上游 Content-Encoding: %s", encoding)}
	}
	// 解析与转码后回写的是明文，绝不能保留上游压缩标记。
	resp.Header.Del("Content-Encoding")
	return resp, nil
}

func (s *Server) executeBYOKWithRetries(
	r *http.Request, upstreamResp *http.Response, upstreamBody []byte, route *byok.BYOKRoute,
	targetUpstreamModelID, sessionID, thoughtScopeKey string,
	sendUpstream func([]byte, string) (*http.Response, *byokSendError),
) (*http.Response, []byte) {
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
			route.Provider.Name, targetUpstreamModelID, upstreamResp.StatusCode, requestLogValue(r, retryErr), requestLogValue(r, readErr))
		if readErr != nil {
			message := fmt.Sprintf("BYOK 重试失败，原始上游 HTTP %d 错误正文读取失败或超过 %d 字节，无法完整恢复", upstreamResp.StatusCode, maxOfficialErrorBodyBytes)
			restoreBody, _ = json.Marshal(map[string]any{"error": map[string]any{"message": message}})
			upstreamResp = &http.Response{
				StatusCode:    http.StatusBadGateway,
				Header:        http.Header{"Content-Type": {"application/json"}},
				ContentLength: int64(len(restoreBody)),
			}
		}
		upstreamResp.Body = io.NopCloser(bytes.NewReader(restoreBody))
		return false
	}

	// 当上游返回 413（或 400 请求体体积超限）时，被动剥离早期历史轮次的内联媒体并原地重试一次。
	if requestctx.IsPayloadTooLargeResponse(upstreamResp) {
		if strippedBody, strippedCount := requestctx.TryStripHistoricalInlineMedia(upstreamBody); strippedCount > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并重试 provider=%s model=%s",
				upstreamResp.StatusCode, strippedCount, len(upstreamBody), len(strippedBody), route.Provider.Name, targetUpstreamModelID)
			attemptRetry(strippedBody, "historical_media")
		}
	}

	// 当 Gemini / Vertex AI 上游返回 400 Invalid thought signature 时，自动清洗异源历史思考签名并原地重试一次。
	if route.Provider.Protocol == model.ProtocolGeminiGenerateContent && isInvalidThoughtSignatureResponse(upstreamResp) {
		if sanitizedBody, sanitizedTurns := s.thoughtSignatures.SanitizeOnError(sessionID, thoughtScopeKey, upstreamBody); sanitizedTurns > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并重试 provider=%s model=%s",
				sanitizedTurns, route.Provider.Name, targetUpstreamModelID)
			attemptRetry(sanitizedBody, "thought_signature")
		}
	}

	// 明确拒绝可选参数时只重试一次，上游接受新请求后才发布缓存。
	if upstreamResp.StatusCode == http.StatusBadRequest || upstreamResp.StatusCode == http.StatusUnprocessableEntity {
		snippet, err := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		prependResponseBody(upstreamResp, snippet)
		if err != nil {
			return upstreamResp, upstreamBody
		}
		if strippedBody, strippedKeys, rules := tryStripUnsupportedBYOKParams(upstreamBody, snippet); len(strippedKeys) > 0 {
			log.Printf("[ProxyServer] BYOK 上游拒绝可选参数 %v，自动剥离并重试 provider=%s model=%s",
				requestLogValue(r, strippedKeys), route.Provider.Name, targetUpstreamModelID)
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
	return "agy-studio-" + codec.DigestShortHex(providerID, modelID)
}

func providerSessionPromptCacheKey(providerID, modelID, sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return providerPromptCacheKey(providerID, modelID)
	}
	return "agy-studio-" + codec.DigestShortHex(providerID, modelID, sessionID)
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

var anonOpenCodeSessionTokens sync.Map // map[weak.Pointer[http.Request]]string

func anonOpenCodeSessionToken(r *http.Request, provider model.Provider, targetURL string) string {
	if r == nil {
		return "agy-studio-" + uuid.NewString()
	}
	if reqID := strings.TrimSpace(r.Header.Get("X-Request-Id")); reqID != "" {
		return "agy-studio-" + codec.DigestShortHex(provider.ID, vendorScopeURL(targetURL), "req", reqID)
	}
	key := weak.Make(r)
	if existing, ok := anonOpenCodeSessionTokens.Load(key); ok {
		if token, ok := existing.(string); ok && token != "" {
			return token
		}
	}
	generated := "agy-studio-" + uuid.NewString()
	actual, loaded := anonOpenCodeSessionTokens.LoadOrStore(key, generated)
	if !loaded {
		runtime.AddCleanup(r, func(k weak.Pointer[http.Request]) {
			anonOpenCodeSessionTokens.Delete(k)
		}, key)
	}
	if token, ok := actual.(string); ok && token != "" {
		return token
	}
	return generated
}

func applyVendorCacheAffinityHeadersForRequest(r, req *http.Request, provider model.Provider, sessionID string, isAuxTask bool) {
	if req == nil {
		return
	}
	targetURL := effectiveProviderEndpointURL(provider)
	if req.URL != nil && strings.TrimSpace(req.URL.String()) != "" {
		targetURL = req.URL.String()
	}
	applyVendorCacheAffinityHeadersForTarget(req.Header, provider, targetURL, sessionID, r, isAuxTask)
}

func applyVendorCacheAffinityHeadersForTarget(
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
		sessionToken = "agy-studio-" + codec.DigestShortHex(provider.ID, vendorScopeURL(targetURL), sessionID)
	}
	switch kind {
	case "xai":
		if sessionToken != "" && !hasCustomOrInbound("x-grok-conv-id") {
			header.Set("x-grok-conv-id", sessionToken)
		}
	case "opencode":
		if !hasCustomOrInbound("x-opencode-session") {
			if sessionToken == "" {
				sessionToken = anonOpenCodeSessionToken(inboundReq, provider, targetURL)
			}
			header.Set("x-opencode-session", sessionToken)
		}
	}
}
