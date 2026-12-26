package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

// securityMiddleware 本地代理安全拦截。
//
//   - Host 仅允许环回地址（本代理是模型端点，不是通用 HTTP 代理）；
//   - 拒绝 hop 计数超限的请求（防自环）；
//   - Origin 白名单（本地页面 / IDE 扩展 / webview）；
//   - CORS 仅对可信来源回显具体 Origin。
func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedProxyHost(r.Host) {
			http.Error(w,
				"Forbidden: 非法 Host。本服务是本地模型端点，请勿将其配置为系统/编辑器 HTTP 代理。",
				http.StatusForbidden)
			return
		}
		if hop := strings.TrimSpace(r.Header.Get(proxyHopHeader)); hop != "" {
			if count, err := strconv.Atoi(hop); err == nil && count > 1 {
				http.Error(w, "Loop Detected: 代理跳数超限", http.StatusTooManyRequests)
				return
			}
		}
		origin := strings.TrimSpace(r.Header.Get(model.HeaderOrigin))
		if origin != "" && !isTrustedProxyOrigin(origin) {
			http.Error(w, "Forbidden: 不可信的 Origin", http.StatusForbidden)
			return
		}

		applyCORSHeaders(w, origin)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		s.markBusinessTraffic(r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

const proxyHopHeader = "X-Antigravity-Proxy-Hop"

// isAllowedProxyHost 仅放行环回地址与 localhost。
func isAllowedProxyHost(hostHeader string) bool {
	host := strings.TrimSpace(strings.ToLower(hostHeader))
	if host == "" {
		return true
	}
	if strings.HasPrefix(host, "[") {
		end := strings.Index(host, "]")
		if end < 0 {
			return false
		}
		host = host[1:end]
	} else if strings.Count(host, ":") == 1 {
		host = host[:strings.Index(host, ":")]
	}
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// isTrustedProxyOrigin 判定跨域来源是否可信。
func isTrustedProxyOrigin(origin string) bool {
	lower := strings.ToLower(strings.TrimSpace(origin))
	if lower == "" || lower == "null" {
		return true
	}
	if strings.HasPrefix(lower, "vscode-webview://") || strings.HasPrefix(lower, "chrome-extension://") {
		return true
	}
	parsed, err := url.Parse(lower)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	host := parsed.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// applyCORSHeaders 注入 CORS 头：可信来源回显具体 Origin，其余仅放行无 Origin 的非浏览器客户端。
func applyCORSHeaders(w http.ResponseWriter, origin string) {
	if origin != "" && isTrustedProxyOrigin(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", model.HeaderOrigin)
	} else if origin == "" {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, HEAD")
	w.Header().Set("Access-Control-Allow-Headers", "*")
}

// maxRequestBodyBytes 单请求体上限（多模态 base64、长会话历史与 Checkpointer 压缩留足余量）。
const (
	maxUpstreamErrorPrefixBytes = 4 << 10
	maxRequestBodyBytes         = 256 << 20
	largeBodyThresholdBytes     = 32 << 20
	maxConcurrentLargeBodies    = 2
)

// acquireLargeBodySlot 对超过 32 MiB 的超大请求体实施并发闸门保护，避免多张大图 Base64 并发导致峰值 OOM。
func (s *Server) acquireLargeBodySlot(ctx context.Context, contentLength int64) (func(), error) {
	if s == nil || s.largeBodySem == nil || contentLength <= largeBodyThresholdBytes {
		return func() {}, nil
	}
	select {
	case s.largeBodySem <- struct{}{}:
		return func() { <-s.largeBodySem }, nil
	case <-ctx.Done():
		return func() {}, ctx.Err()
	}
}

// readBoundedRequestBody 读取请求体并在未知 ContentLength 超越 32 MiB 时动态补拿大请求信号量。
// 仅在成功时将名额的释放责任交给调用方。
func (s *Server) readBoundedRequestBody(r *http.Request) ([]byte, func(), error) {
	if s == nil {
		b, err := readRequestBody(r)
		return b, func() {}, err
	}
	if r.ContentLength > largeBodyThresholdBytes {
		release, slotErr := s.acquireLargeBodySlot(r.Context(), r.ContentLength)
		if slotErr != nil {
			return nil, func() {}, slotErr
		}
		b, err := readRequestBody(r)
		if err != nil {
			release()
			return nil, func() {}, err
		}
		return b, release, nil
	}
	if r.ContentLength >= 0 {
		b, err := readRequestBody(r)
		return b, func() {}, err
	}

	limited := http.MaxBytesReader(nil, r.Body, maxRequestBodyBytes)
	defer limited.Close()
	head, exceeded, err := limitio.Read(limited, largeBodyThresholdBytes)
	if err != nil {
		return nil, func() {}, err
	}
	if !exceeded {
		return head, func() {}, nil
	}
	release, slotErr := s.acquireLargeBodySlot(r.Context(), largeBodyThresholdBytes+1)
	if slotErr != nil {
		return nil, func() {}, slotErr
	}
	tail, err := io.ReadAll(limited)
	if err != nil {
		release()
		return nil, func() {}, err
	}
	full := make([]byte, len(head)+len(tail))
	copy(full, head)
	copy(full[len(head):], tail)
	return full, release, nil
}

// readRequestBody 读取请求体并施加上限，避免超大报文打爆内存。
func readRequestBody(r *http.Request) ([]byte, error) {
	limited := http.MaxBytesReader(nil, r.Body, maxRequestBodyBytes)
	defer limited.Close()
	return io.ReadAll(limited)
}

const (
	// maxUpstreamBodyBytes 需整体缓冲的上游非流式响应上限（生图 base64 等留足余量，与请求体上限一致）。
	maxUpstreamBodyBytes = maxRequestBodyBytes
	// maxOfficialCatalogBytes 官方模型目录响应上限。
	maxOfficialCatalogBytes = network.MaxCatalogResponseBytes
)

var errUpstreamBodyTooLarge = errors.New("上游响应体超过本地缓冲上限")

// readLimitedBody 读取至多 limit 字节；超限返回错误，不把截断内容当作完整响应。
func readLimitedBody(r io.Reader, limit int64) ([]byte, error) {
	data, exceeded, err := limitio.Read(r, limit)
	if err != nil {
		return data, err
	}
	if exceeded {
		return nil, fmt.Errorf("%w（%d MiB）", errUpstreamBodyTooLarge, limit>>20)
	}
	return data, nil
}

// writeRequestBodyReadError 统一处理请求体读取失败（区分 413 超限、499 取消与 400 传输中断），
// 打印诊断日志并按需写入活动日志，避免超大报文被拒时在控制台与活动列表中静默消失。
func (s *Server) writeRequestBodyReadError(w http.ResponseWriter, r *http.Request, start time.Time, isOfficial bool, err error) {
	statusCode := http.StatusBadRequest
	errorSource := model.ErrorSourceDownstreamTransport
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytesErr):
		statusCode = http.StatusRequestEntityTooLarge
		errorSource = model.ErrorSourceStudioProxy
	case errors.Is(err, context.Canceled) || r.Context().Err() != nil:
		statusCode = model.StatusClientClosedRequest
		errorSource = model.ErrorSourceRequestCancelled
	}

	cleanPath := requestctx.NormalizeProxyPath(r.URL.Path)
	log.Printf("[ProxyServer] 读取请求体失败 status=%d path=%s content_length=%d: %v",
		statusCode, cleanPath, r.ContentLength, requestLogError(r, err))

	msg := "无法读取请求体: " + err.Error()
	http.Error(w, msg, statusCode)

	if s.activityStore != nil && (requestctx.IsGenerationPath(cleanPath) || s.collectNonChatLogsEnabled()) {
		reqID := s.nextRequestID()
		clientSource := s.detectClientSource(r)
		sessionID := requestctx.ExtractSessionID(r, nil)
		modelID := extractExplicitModelID(nil, cleanPath)
		failedLog := &model.ActivityLog{
			ID:                    reqID,
			Timestamp:             start.UnixMilli(),
			Method:                r.Method,
			Path:                  cleanPath,
			StatusCode:            statusCode,
			DurationMs:            time.Since(start).Milliseconds(),
			ModelID:               nonEmptyString(modelID),
			ClientSource:          nonEmptyString(clientSource),
			SessionID:             nonEmptyString(sessionID),
			IsOfficialPassthrough: isOfficial,
			ErrorMessage:          &msg,
			ErrorSource:           &errorSource,
		}
		if isPromptPredictionRequest(r) {
			purpose := resolveRequestPurpose(r, nil, cleanPath, modelID)
			failedLog.CompressionState = new(string(purpose.CompressionState))
			meta := activityMetadata{PurposeMetadata: purpose.Metadata()}
			meta.writeTo(failedLog, model.SessionAttribution{})
		}
		s.enqueueActivity(failedLog, nil)
	}
}

// truncateForLog 截断日志内容，避免把整段上游报文写进日志。
func truncateForLog(body []byte, limit int) string {
	text := strings.TrimSpace(string(body))
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "…"
}

// isHopByHopHeader 判定逐跳头，这类头不应跨代理转发。
func isHopByHopHeader(key string) bool {
	switch strings.ToLower(key) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade":
		return true
	}
	return false
}

// copyUpstreamResponseHeaders 将上游响应头复制至下游，剥离逐跳头与可能发生重编码的 Content-Length。
func copyUpstreamResponseHeaders(dst, src http.Header) {
	for k, vv := range src {
		if isHopByHopHeader(k) || strings.EqualFold(k, model.HeaderContentLength) {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

// responseTransportReader 保留原始传输错误的来源，不改变读取内容或返回值。
// SSE/Copy 的返回错误本身不区分上游 Read 和下游 Write。
type responseTransportReader struct {
	io.Reader
	readErr error
}

func (r *responseTransportReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && err != io.EOF {
		r.readErr = err
	}
	return n, err
}

func (r *responseTransportReader) Close() error {
	if closer, ok := r.Reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (r *responseTransportReader) errorSource(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, sse.ErrIncompleteSSE) || (r.readErr != nil && errors.Is(err, r.readErr)) {
		return model.ErrorSourceUpstreamTransport
	}
	return model.ErrorSourceDownstreamTransport
}
