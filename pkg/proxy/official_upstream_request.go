package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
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
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	req.Host = upstreamHostOf(fullURL)
	req.Header.Del("Content-Length")
	stripInternalRequestHeaders(req.Header)
	return req, nil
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

func upstreamHostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return network.DefaultCloudCodeHost
	}
	return parsed.Host
}

// scopeRelayedUpstreamBody 按接力目标账号隔离顶层 requestId 中的 UUID 段及 request.sessionId，
// 避免同一对话会话在多账号接力或故障转移时向 Google 暴露相同的跨账号追踪标识。
func scopeRelayedUpstreamBody(body []byte, accountID string) []byte {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || len(body) == 0 {
		return body
	}
	hasReqID := bytes.Contains(body, []byte(`"requestId"`))
	hasSessionID := bytes.Contains(body, []byte(`"sessionId"`))
	if !hasReqID && !hasSessionID {
		return body
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil || top == nil {
		return body
	}
	changed := false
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
	if hasSessionID {
		if reqRaw, ok := top["request"]; ok && bytes.Contains(reqRaw, []byte(`"sessionId"`)) {
			var reqObj map[string]json.RawMessage
			if json.Unmarshal(reqRaw, &reqObj) == nil && reqObj != nil {
				if sessRaw, ok := reqObj["sessionId"]; ok {
					var sessID string
					if json.Unmarshal(sessRaw, &sessID) == nil && strings.TrimSpace(sessID) != "" {
						if scoped := deriveScopedSessionID(accountID, sessID); scoped != sessID {
							if encoded, err := marshalJSONNoEscapeHTML(scoped); err == nil {
								reqObj["sessionId"] = encoded
								if reqEncoded, err := marshalJSONNoEscapeHTML(reqObj); err == nil {
									top["request"] = reqEncoded
									changed = true
								}
							}
						}
					}
				}
			}
		}
	}
	if !changed {
		return body
	}
	if out, err := marshalJSONNoEscapeHTML(top); err == nil {
		return out
	}
	return body
}

func scopeRequestIDForAccount(requestID, accountID string) string {
	parts := strings.Split(requestID, "/")
	if len(parts) < 2 {
		return requestID
	}
	changed := false
	for i := 1; i < len(parts); i++ {
		if isStandardUUID(parts[i]) {
			parts[i] = deriveScopedUUID(accountID, parts[i])
			changed = true
		}
	}
	if !changed {
		return requestID
	}
	return strings.Join(parts, "/")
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
	cleanPath := NormalizeProxyPath(r.URL.Path)
	if IsOfficialCatalogFetchPath(r.URL.Path) || IsOfficialCatalogFetchPath(cleanPath) {
		s.handleOfficialCatalogRequest(w, r, cleanPath)
		return
	}
	if IsOfficialPassthroughPath(r.URL.Path) || IsOfficialPassthroughPath(cleanPath) {
		s.handleOfficialRequest(w, r)
		return
	}

	targetURL, err := url.Parse(officialUpstreamBaseURL())
	if err != nil || targetURL.Host == "" {
		targetURL, _ = url.Parse(network.DefaultCloudCodeBaseURL)
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	if client := s.apiHTTPClient(nil); client != nil && client.Transport != nil {
		proxy.Transport = client.Transport
	}
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = cleanPath
		req.Host = targetURL.Host
		req.Header.Set("Host", targetURL.Host)
	}
	proxy.ServeHTTP(w, r)
}
