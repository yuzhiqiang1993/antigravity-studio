package proxy

import (
	"bytes"
	"net/http"
	"net/http/httputil"
	"net/url"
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
