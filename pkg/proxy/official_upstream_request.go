package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

func officialUpstreamBaseURL() string {
	return network.EffectiveCloudCodeBaseURL()
}

func officialUpstreamURL(r *http.Request, cleanPath string) string {
	fullURL := officialUpstreamBaseURL() + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}
	return fullURL
}

func newOfficialUpstreamRequest(r *http.Request, fullURL string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, values := range r.Header {
		if isHopByHopHeader(name) || isProxyForwardHeader(name) {
			continue
		}
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	req.Host = upstreamHostOf(fullURL)
	req.Header.Del("Content-Length")
	stripInternalRequestHeaders(req.Header)
	return req, nil
}

func isProxyForwardHeader(key string) bool {
	switch strings.ToLower(key) {
	case "proxy-connection", "x-forwarded-for", "x-forwarded-host", "x-forwarded-proto", "x-real-ip", "forwarded":
		return true
	}
	return false
}

// stripProxyForwardHeaders 清理本地反代与转发链产生的特征头，避免暴露代理痕迹。
func stripProxyForwardHeaders(header http.Header) {
	for key := range header {
		if isProxyForwardHeader(key) {
			delete(header, key)
		}
	}
}

// stripInternalRequestHeaders 保留网关内的日志归属，禁止将内部用途及会话头发送给上游。
func stripInternalRequestHeaders(header http.Header) {
	for key := range header {
		switch strings.ToLower(key) {
		case "x-session-id", "x-client-source", "x-studio-request-purpose", "x-studio-operation-id":
			delete(header, key)
		}
	}
}

// stripCrossAccountTraceHeaders 在跨账号接力发送前剥离调用端跨号追踪、会话绑定与客户端实验指纹头。
func stripCrossAccountTraceHeaders(header http.Header) {
	for key := range header {
		switch strings.ToLower(key) {
		case "traceparent", "tracestate", "x-cloud-trace-context", "x-request-id", "x-client-data",
			"x-goog-user-project", "x-goog-visitor-id", "cookie",
			"x-forwarded-for", "x-real-ip", "forwarded":
			delete(header, key)
		}
	}
}

func upstreamHostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return network.DefaultCloudCodeHost
	}
	return parsed.Host
}

// scopeRelayedUpstreamBody 按接力目标账号隔离顶层 project、requestId 中的 UUID 段及 request.sessionId，
// 并在命中跨订阅层级同义变体时同步改写模型选择器，避免向 Google 暴露宿主旧 project 或跨套餐不兼容模型标识。
func scopeRelayedUpstreamBody(env *relayedEnvelope, accountID, targetProjectID string, targetWireModelOpt ...string) ([]byte, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, fmt.Errorf("无法确认接力账号")
	}
	targetWireModel := ""
	if len(targetWireModelOpt) > 0 {
		targetWireModel = strings.TrimSpace(targetWireModelOpt[0])
	}
	body := env.body
	hasProject := env.fields["project"] != nil
	hasReqID := bytes.Contains(body, []byte(`"requestId"`))
	hasSessionID := bytes.Contains(body, []byte(`"sessionId"`))
	if !hasProject && !hasReqID && !hasSessionID && targetWireModel == "" {
		return body, nil
	}
	top := maps.Clone(env.fields)
	changed := false
	if hasProject {
		targetProjectID = strings.TrimSpace(targetProjectID)
		if targetProjectID == "" || !utf8.ValidString(targetProjectID) {
			return nil, fmt.Errorf("无法确认接力账号的 project")
		}
		encoded, err := marshalJSONNoEscapeHTML(targetProjectID)
		if err != nil {
			return nil, err
		}
		top["project"] = encoded
		changed = true
	}
	if hasReqID {
		if rawID, ok := top["requestId"]; ok {
			var reqID string
			if json.Unmarshal(rawID, &reqID) == nil && reqID != "" {
				if scoped := scopeRequestIDForAccount(reqID, accountID); scoped != reqID {
					if encoded, err := marshalJSONNoEscapeHTML(scoped); err == nil {
						top["requestId"] = encoded
						changed = true
					}
				}
			}
		}
	}
	if hasSessionID || targetWireModel != "" {
		if applyRelayedRequestScoping(top, accountID, hasSessionID, targetWireModel) {
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return marshalJSONNoEscapeHTML(top)
}

func applyRelayedRequestScoping(top map[string]json.RawMessage, accountID string, hasSessionID bool, targetWireModel string) bool {
	changed := false
	if targetWireModel != "" {
		if rewriteModelSelectorsPreservingPrefix(top, targetWireModel) {
			changed = true
		}
	}
	reqRaw, ok := top["request"]
	if !ok || len(reqRaw) == 0 {
		return changed
	}
	if !hasSessionID && targetWireModel == "" {
		return changed
	}
	var reqObj map[string]json.RawMessage
	if json.Unmarshal(reqRaw, &reqObj) != nil || reqObj == nil {
		return changed
	}
	reqChanged := false
	if hasSessionID {
		if sessRaw, ok := reqObj["sessionId"]; ok {
			var sessID string
			if json.Unmarshal(sessRaw, &sessID) == nil && strings.TrimSpace(sessID) != "" {
				if scoped := deriveScopedSessionID(accountID, sessID); scoped != sessID {
					if encoded, err := marshalJSONNoEscapeHTML(scoped); err == nil {
						reqObj["sessionId"] = encoded
						reqChanged = true
					}
				}
			}
		}
	}
	if targetWireModel != "" && rewriteModelSelectorsPreservingPrefix(reqObj, targetWireModel) {
		reqChanged = true
	}
	if reqChanged {
		if reqEncoded, err := marshalJSONNoEscapeHTML(reqObj); err == nil {
			top["request"] = reqEncoded
			changed = true
		}
	}
	return changed
}

func rewriteModelSelectorsPreservingPrefix(obj map[string]json.RawMessage, targetWireModel string) bool {
	rewrote := false
	for _, key := range modelSelectorKeys {
		raw, exists := obj[key]
		if !exists {
			continue
		}
		var prev string
		if json.Unmarshal(raw, &prev) != nil {
			continue
		}
		next := targetWireModel
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(prev)), "models/") &&
			!strings.HasPrefix(strings.ToLower(next), "models/") {
			next = "models/" + next
		}
		if prev == next {
			continue
		}
		if encoded, err := marshalJSONNoEscapeHTML(next); err == nil {
			obj[key] = encoded
			rewrote = true
		}
	}
	return rewrote
}

func rewriteModelInUpstreamURL(fullURL, targetWireModel string) string {
	parsed, err := url.Parse(fullURL)
	if err != nil || parsed.Path == "" {
		return fullURL
	}
	rewritten := rewriteModelInURLPath(parsed.Path, targetWireModel)
	if rewritten == parsed.Path {
		return fullURL
	}
	parsed.Path = rewritten
	parsed.RawPath = ""
	return parsed.String()
}

var standardUUIDPattern = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

func scopeRequestIDForAccount(requestID, accountID string) string {
	if requestID == "" {
		return requestID
	}
	if !standardUUIDPattern.MatchString(requestID) {
		return requestID
	}
	return standardUUIDPattern.ReplaceAllStringFunc(requestID, func(matched string) string {
		return deriveScopedUUID(accountID, matched)
	})
}

func isStandardUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return false
			}
		}
	}
	return true
}

func deriveScopedUUID(accountID, origUUID string) string {
	sum := sha256.Sum256([]byte("antigravity-relay-uuid\x00" + accountID + "\x00" + strings.ToLower(origUUID)))
	sum[6] = (sum[6] & 0x0f) | 0x40
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func deriveScopedSessionID(accountID, origSessionID string) string {
	if isStandardUUID(origSessionID) {
		return deriveScopedUUID(accountID, origSessionID)
	}
	sum := sha256.Sum256([]byte("antigravity-relay-session\x00" + accountID + "\x00" + origSessionID))
	if _, err := strconv.ParseInt(origSessionID, 10, 64); err == nil {
		return strconv.FormatInt(int64(binary.BigEndian.Uint64(sum[:8])), 10)
	}
	return hex.EncodeToString(sum[:8])
}

func marshalJSONNoEscapeHTML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func (s *Server) handleFallback(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		s.handleHealth(w, r)
		return
	}
	cleanPath := requestctx.NormalizeProxyPath(r.URL.Path)
	if requestctx.IsOfficialCatalogFetchPath(r.URL.Path) || requestctx.IsOfficialCatalogFetchPath(cleanPath) {
		s.handleOfficialCatalogRequest(w, r, cleanPath)
		return
	}
	if requestctx.IsOfficialPassthroughPath(r.URL.Path) || requestctx.IsOfficialPassthroughPath(cleanPath) || requestctx.IsOfficialExperimentsPath(cleanPath) {
		s.handleOfficialRequest(w, r)
		return
	}
	_, directBypass := s.observeAndShouldDirectPassthrough(r, "")

	targetURL, err := url.Parse(officialUpstreamBaseURL())
	if err != nil || targetURL.Host == "" {
		targetURL, _ = url.Parse(network.DefaultCloudCodeBaseURL)
	}
	var client *http.Client
	if directBypass {
		client = s.apiHTTPClient(nil)
	} else {
		incomingToken := extractBearerToken(r.Header.Get("Authorization"))
		client = s.apiHTTPClient(s.controlPlaneAccount(r, incomingToken))
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	if client != nil && client.Transport != nil {
		proxy.Transport = client.Transport
	}
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		stripInternalRequestHeaders(req.Header)
		stripProxyForwardHeaders(req.Header)
		// 显式置 nil 抑制 httputil.ReverseProxy 自动追加 X-Forwarded-For: 127.0.0.1。
		req.Header["X-Forwarded-For"] = nil
		req.URL.Path = cleanPath
		req.Host = targetURL.Host
		req.Header.Set("Host", targetURL.Host)
	}
	proxy.ServeHTTP(w, r)
}
