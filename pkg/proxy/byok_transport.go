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
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

func sendBYOKUpstreamRequest(
	client *http.Client, r, req *http.Request, route *byok.BYOKRoute, stream bool, googleToken string, sessionID string, isAuxTask bool,
) (*http.Response, *byokSendError) {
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
	if codec.IsCloudCodeEnvelope(r.URL.Path) {
		req.Header.Del("Authorization")
	}
	byok.ApplyProviderAuth(req.Header, route.Provider)
	network.ApplyGoogleBearer(req.Header, route.Provider, googleToken)
	stripInternalRequestHeaders(req.Header)
	applyVendorCacheAffinityHeaders(req.Header, route.Provider, sessionID, isAuxTask)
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
	sendUpstream func([]byte) (*http.Response, *byokSendError),
) (*http.Response, []byte) {
	attemptRetry := func(nextBody []byte) {
		// 有界保存错误正文供失败回退；必须先释放旧连接，再发送重试请求。
		restoreBody, readErr := readLimitedBody(upstreamResp.Body, maxOfficialErrorBodyBytes)
		_ = upstreamResp.Body.Close()
		retryResp, retryErr := sendUpstream(nextBody)
		if retryErr == nil && retryResp != nil {
			upstreamResp = retryResp
			upstreamBody = nextBody
			return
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
	}

	// 当上游返回 413（或 400 请求体体积超限）时，被动剥离早期历史轮次的内联媒体并原地重试一次。
	if requestctx.IsPayloadTooLargeResponse(upstreamResp) {
		if strippedBody, strippedCount := requestctx.TryStripHistoricalInlineMedia(upstreamBody); strippedCount > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并重试 provider=%s model=%s",
				upstreamResp.StatusCode, strippedCount, len(upstreamBody), len(strippedBody), route.Provider.Name, targetUpstreamModelID)
			attemptRetry(strippedBody)
		}
	}

	// 当 Gemini / Vertex AI 上游返回 400 Invalid thought signature 时，自动清洗异源历史思考签名并原地重试一次。
	if route.Provider.Protocol == model.ProtocolGeminiGenerateContent && isInvalidThoughtSignatureResponse(upstreamResp) {
		if sanitizedBody, sanitizedTurns := s.thoughtSignatures.SanitizeOnError(sessionID, thoughtScopeKey, upstreamBody); sanitizedTurns > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并重试 provider=%s model=%s",
				sanitizedTurns, route.Provider.Name, targetUpstreamModelID)
			attemptRetry(sanitizedBody)
		}
	}

	// 当上游返回 400 / 422 且明确指认拒绝了某个可选参数（如 reasoning_effort / temperature 等）时，
	// 记录到缓存、自动剥离该参数并原地重试一次。
	if upstreamResp.StatusCode == http.StatusBadRequest || upstreamResp.StatusCode == http.StatusUnprocessableEntity {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		prependResponseBody(upstreamResp, snippet)
		if strippedBody, strippedKeys := s.tryStripUnsupportedBYOKParams(route.Provider.ID, targetUpstreamModelID, upstreamBody, snippet); len(strippedKeys) > 0 {
			log.Printf("[ProxyServer] BYOK 上游拒绝可选参数 %v，自动剥离并重试 provider=%s model=%s",
				requestLogValue(r, strippedKeys), route.Provider.Name, targetUpstreamModelID)
			attemptRetry(strippedBody)
		}
	}
	return upstreamResp, upstreamBody
}

func isOfficialOpenAIProvider(provider model.Provider) bool {
	parsed, err := url.Parse(strings.TrimSpace(provider.BaseURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https") && strings.EqualFold(parsed.Hostname(), "api.openai.com")
}

func providerPromptCacheKey(providerID, modelID string) string {
	return "agy-studio-" + codec.DigestShortHex(providerID, modelID)
}

func providerHostKind(baseURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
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

func applyVendorCacheAffinityHeaders(header http.Header, provider model.Provider, sessionID string, isAuxTask bool) {
	if isAuxTask || header == nil {
		return
	}
	kind := providerHostKind(provider.BaseURL)
	if kind == "" {
		return
	}
	hasCustom := func(target string) bool {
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
		sessionToken = "agy-studio-" + codec.DigestShortHex(provider.ID, provider.BaseURL, sessionID)
	}
	switch kind {
	case "xai":
		if sessionToken != "" && !hasCustom("x-grok-conv-id") {
			header.Set("x-grok-conv-id", sessionToken)
		}
	case "opencode":
		if !hasCustom("x-opencode-session") {
			if sessionToken == "" {
				sessionToken = "agy-studio-" + uuid.NewString()
			}
			header.Set("x-opencode-session", sessionToken)
		}
	}
}
