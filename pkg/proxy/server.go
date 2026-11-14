package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var reqCounter atomic.Int64

type Server struct {
	mu                       sync.RWMutex
	configStore              *store.ConfigStore
	accountStore             *store.AccountStore
	activityStore            *store.ActivityStore
	accountPool              *pool.AccountPool
	inFlightRegistry         *InFlightRegistry
	pricingCatalog           *store.PricingCatalog
	catalogProbe             *catalog.Probe
	clientRegistry           *network.Registry
	hostActiveEmailProvider  func(clientSource string) string
	activeHostEmailsProvider func() []string
	parentSessionResolver    func(sessionID string) string
	quotaRefreshTrigger        func(accountID string, since time.Time)
	onOfficialCatalogUpdated   func(rawBody string, accountID string)
	onOfficialHostBuildUpdated func(version string, buildCL string)
	officialCatalogHostProvider func() model.HostType
	listener                   net.Listener
	httpServer               *http.Server
	httpClient               *http.Client
	refreshAccessToken       func(context.Context, string, *model.AccountInfo, *network.Registry) (string, int64, error)
	actualPort               int
	isRunning                atomic.Bool
	onEvent                  func(event model.TopologyEvent) // 拓扑图事件回调
	activeReqs               atomic.Int64
	historyReplay            historyReplayCache
	mainSessionModels        mainSessionModelTracker
	thoughtSignatures        geminiThoughtSignatureCache
	sessionCompressions      sessionCompressionTracker
	unsupportedBYOKParams    sync.Map
}

func NewServer(
	configStore *store.ConfigStore,
	accountStore *store.AccountStore,
	activityStore *store.ActivityStore,
	accountPool *pool.AccountPool,
	pricingCatalog *store.PricingCatalog,
	onEvent func(event model.TopologyEvent),
) *Server {
	inFlight := NewInFlightRegistry()

	srv := &Server{
		configStore:      configStore,
		accountStore:     accountStore,
		activityStore:    activityStore,
		accountPool:      accountPool,
		inFlightRegistry: inFlight,
		pricingCatalog:   pricingCatalog,
		onEvent:          onEvent,
	}
	inFlight.SetQuotaResolver(func(accID, accEmail, modelName string) string {
		return srv.resolveQuotaBadgeText(accID, accEmail, modelName)
	})
	inFlight.SetContextLimitResolver(func(modelCandidates ...string) int64 {
		return srv.ResolveModelContextLimit(modelCandidates...)
	})
	inFlight.SetContextProfileResolver(func(modelCandidates ...string) ModelContextProfile {
		return srv.ResolveModelContextProfile(modelCandidates...)
	})
	return srv
}

// ResolveModelContextLimit 按动态优先级从真实数据源（压缩策略与物理窗口）解析模型上下文工作上限。
func (s *Server) ResolveModelContextLimit(modelCandidates ...string) int64 {
	return s.ResolveModelContextProfile(modelCandidates...).WorkingLimit
}

// ResolveBYOKModelContextLimit 按动态优先级解析上下文工作上限；当命中特定 BYOKRoute 时优先消费其真实绑定与策略。
func (s *Server) ResolveBYOKModelContextLimit(byokRoute *BYOKRoute, modelCandidates ...string) int64 {
	return s.ResolveBYOKModelContextProfile(byokRoute, modelCandidates...).WorkingLimit
}

// ResolveModelContextProfile 按动态优先级解析方案 A 完整上下文画像（WorkingLimit / PhysicalLimit / CompressionThreshold / LimitKind）。
func (s *Server) ResolveModelContextProfile(modelCandidates ...string) ModelContextProfile {
	return s.ResolveBYOKModelContextProfile(nil, modelCandidates...)
}

// ResolveBYOKModelContextProfile 按动态优先级解析方案 A 上下文画像；当命中特定 BYOKRoute 时优先消费其真实绑定与压缩策略。
func (s *Server) ResolveBYOKModelContextProfile(byokRoute *BYOKRoute, modelCandidates ...string) ModelContextProfile {
	if s == nil {
		return ModelContextProfile{}
	}
	s.mu.RLock()
	var cfg *model.AppConfig
	if s.configStore != nil {
		c := s.configStore.Get()
		cfg = &c
	}
	probe := s.catalogProbe
	s.mu.RUnlock()
	if byokRoute != nil {
		return ResolveModelContextProfile(modelCandidates, cfg, probe, byokRoute)
	}
	return ResolveModelContextProfile(modelCandidates, cfg, probe)
}

// GetInFlightRegistry 获取在途请求注册表
func (s *Server) GetInFlightRegistry() *InFlightRegistry {
	return s.inFlightRegistry
}

// GetPricingCatalog 获取模型计价目录
func (s *Server) GetPricingCatalog() *store.PricingCatalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pricingCatalog
}

// SetPricingCatalog shares the catalog managed by the configuration reload owner.
// Pass nil when its configured source is unavailable; missing prices are not free.
func (s *Server) SetPricingCatalog(catalog *store.PricingCatalog) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pricingCatalog = catalog
}

// SetClientRegistry 注入账号专属网络客户端注册表
func (s *Server) SetClientRegistry(cr *network.Registry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clientRegistry = cr
}

func (s *Server) getClientRegistry() *network.Registry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.clientRegistry
}

// SetHostActiveEmailProvider 注入宿主活跃邮箱提供者，用于控制面请求按来源匹配真实登录账号。
func (s *Server) SetHostActiveEmailProvider(provider func(clientSource string) string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hostActiveEmailProvider = provider
}

// SetActiveHostEmailsProvider 注入全部宿主活跃邮箱提供者（IDE + App/CLI）。
// 调度时会排除这些宿主账号作为备用号，避免抢占另一个客户端的登录号。
func (s *Server) SetActiveHostEmailsProvider(provider func() []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeHostEmailsProvider = provider
}

// SetParentSessionResolver 注入宿主层父会话解析器（如 host.GetDefaultParentSessionResolver().ResolveParentSessionID）
func (s *Server) SetParentSessionResolver(resolver func(string) string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parentSessionResolver = resolver
	SetDefaultParentSessionResolver(resolver)
}

func (s *Server) resolveParentSessionID(sessionID string) string {
	s.mu.RLock()
	resolver := s.parentSessionResolver
	s.mu.RUnlock()
	if resolver != nil {
		if res := strings.TrimSpace(resolver(sessionID)); res != "" {
			return res
		}
	}
	return resolveGlobalParentSession(sessionID)
}

// SetCatalogProbe 注入官方模型目录探针，用于 fetchAvailableModels 缓存更新与降级兜底
func (s *Server) SetCatalogProbe(cp *catalog.Probe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalogProbe = cp
}

// SetQuotaRefreshTrigger 注入账号配额按需刷新回调，供上游返回 429 且本地快照仍显示有余量时触发。
func (s *Server) SetQuotaRefreshTrigger(trigger func(accountID string, since time.Time)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotaRefreshTrigger = trigger
}

// SetOnOfficialCatalogUpdated 注入代理透传更新全局官方模型目录探针后的回调，供持久化和前端通知消费。
func (s *Server) SetOnOfficialCatalogUpdated(callback func(rawBody string, accountID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onOfficialCatalogUpdated = callback
}

// SetOnOfficialHostBuildUpdated 注入观测到更高官方宿主版本或构建 CL 时的回调。
func (s *Server) SetOnOfficialHostBuildUpdated(callback func(version string, buildCL string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onOfficialHostBuildUpdated = callback
}

// SetOfficialCatalogHostProvider 注入当前生效的官方宿主解析函数，用于决定允许哪个宿主的目录透传权威更新本地缓存。
func (s *Server) SetOfficialCatalogHostProvider(provider func() model.HostType) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.officialCatalogHostProvider = provider
}

func (s *Server) effectiveOfficialCatalogHost() model.HostType {
	if s == nil {
		return model.HostTypeApp
	}
	s.mu.RLock()
	provider := s.officialCatalogHostProvider
	s.mu.RUnlock()
	if provider != nil {
		if resolved := model.NormalizeOfficialCatalogHostType(provider()); resolved != "" {
			return resolved
		}
	}
	return model.HostTypeApp
}

func (s *Server) observeIncomingCloudCodeUserAgent(r *http.Request) {
	if r == nil {
		return
	}
	detectedHost := model.NormalizeOfficialCatalogHostType(DetectClientSource(r))
	hostKey, profile, changed := network.ObserveCloudCodeUserAgentForHost(detectedHost, r.UserAgent())
	if !changed {
		return
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		reg.RecordCloudCodeHostBuildForHost(hostKey, profile.Subclient, profile.Version, profile.BuildCL)
	}
	if s == nil {
		return
	}
	s.mu.RLock()
	cb := s.onOfficialHostBuildUpdated
	s.mu.RUnlock()
	if cb != nil {
		cb(profile.Version, profile.BuildCL)
	}
}

func (s *Server) officialRuntimeModelIDs() map[string]bool {
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil {
		return nil
	}
	return probe.OfficialRuntimeModelIDs()
}

func (s *Server) recordOfficialRuntimeModelIDs(rawBody string, cfg *model.AppConfig) map[string]bool {
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil {
		return nil
	}
	probe.RecordOfficialRuntimeIDsFromRaw(rawBody, catalog.ExcludedCustomModelIDs(cfg)...)
	return probe.OfficialRuntimeModelIDs()
}

// buildHttpClient 构造无账号上下文时的上游客户端（官方目录拉取等控制面链路）。
//
// 出站代理选路统一由 network.Registry 的动态 Proxy 函数负责：优先复用注册表
// 注入的全局客户端，保证用户在设置页保存的出站代理对控制面同样生效；
// 注册表缺失时（测试或极简装配）回退到仅遵循环境代理的独立连接池。
func (s *Server) buildHttpClient() *http.Client {
	return s.buildHttpClientWithRegistry(s.getClientRegistry())
}

func (s *Server) buildHttpClientWithRegistry(cr *network.Registry) *http.Client {
	if cr != nil {
		return cr.GlobalAPIClient()
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   network.APITimeout,
	}
}

func (s *Server) apiHTTPClient(account *model.AccountInfo) *http.Client {
	if cr := s.getClientRegistry(); cr != nil {
		return cr.GetAPIClient(account)
	}
	s.mu.RLock()
	client := s.httpClient
	s.mu.RUnlock()
	if client != nil {
		return client
	}
	return s.buildHttpClientWithRegistry(nil)
}

// generationHTTPClient 的长请求超时不依赖账号是否匹配；无注册表时也不修改共享短请求客户端。
func (s *Server) generationHTTPClient(account *model.AccountInfo) *http.Client {
	if cr := s.getClientRegistry(); cr != nil {
		return cr.GetGatewayClient(account)
	}
	s.mu.RLock()
	client := s.httpClient
	s.mu.RUnlock()
	if client == nil {
		client = s.buildHttpClientWithRegistry(nil)
	}
	gatewayClient := *client
	gatewayClient.Timeout = network.GatewayTimeout
	return &gatewayClient
}

// Start 启动本地代理服务，支持指定端口与自动顺延容错 (最多顺延 20 个端口: desiredPort ~ desiredPort+20)
func (s *Server) Start(desiredPort int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.isRunning.Load() {
		return s.actualPort, nil
	}

	if desiredPort < 1024 || desiredPort > 65535 {
		desiredPort = 8321
	}

	var listener net.Listener
	var err error
	var boundPort int

	maxPort := desiredPort + 20
	if maxPort > 65535 {
		maxPort = 65535
	}

	for port := desiredPort; port <= maxPort; port++ {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		listener, err = net.Listen("tcp", addr)
		if err == nil {
			boundPort = port
			break
		}

		if port == desiredPort && IsStudioProxyServing(desiredPort) {
			log.Printf("[ProxyServer] 默认代理端口 %d 已有存活的 Antigravity Studio 服务", desiredPort)
		}
	}

	if listener == nil {
		return 0, fmt.Errorf("无法绑定代理端口 (%d..%d): %w", desiredPort, maxPort, err)
	}

	s.listener = listener
	s.actualPort = boundPort
	s.httpClient = s.buildHttpClientWithRegistry(s.clientRegistry)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("GET /v1beta/models", s.handleModels)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChatCompletions)
	mux.HandleFunc("POST /v1/responses", s.handleChatCompletions)
	// Anthropic Messages 协议入口：供 Claude Code 等客户端直连本地代理
	mux.HandleFunc("POST /v1/messages", s.handleChatCompletions)
	mux.HandleFunc("/", s.handleFallback)

	s.httpServer = &http.Server{
		Handler:      s.securityMiddleware(mux),
		ReadTimeout:  120 * time.Second,
		WriteTimeout: 600 * time.Second, // 适应长上下文思考模型的输出耗时
	}

	s.isRunning.Store(true)

	go func() {
		if serveErr := s.httpServer.Serve(listener); serveErr != nil && serveErr != http.ErrServerClosed {
			log.Printf("[ProxyServer] 服务异常退出: %v", serveErr)
			s.isRunning.Store(false)
		}
	}()

	if boundPort != desiredPort {
		log.Printf("⚠️ [ProxyServer] 默认代理端口 %d 已被外部占用，本地代理已自动顺延绑定至端口 %d", desiredPort, boundPort)
	} else {
		log.Printf("[ProxyServer] 本地代理启动成功，监听: 127.0.0.1:%d", boundPort)
	}
	return boundPort, nil
}

// Stop 优雅关闭代理服务
func (s *Server) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.isRunning.Load() {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	s.isRunning.Store(false)
	if s.inFlightRegistry != nil {
		s.inFlightRegistry.Close()
	}
	if s.httpServer != nil {
		_ = s.httpServer.Shutdown(ctx)
	}
	s.historyReplay.Clear()
	s.mainSessionModels.Clear()
	s.thoughtSignatures.Clear()
	return nil
}

func (s *Server) GetActualPort() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.actualPort
}

func (s *Server) IsRunning() bool {
	return s.isRunning.Load()
}

func (s *Server) GetActiveRequestsCount() int {
	if s.inFlightRegistry != nil {
		return s.inFlightRegistry.ActiveCount()
	}
	return int(s.activeReqs.Load())
}

// securityMiddleware 本地代理安全拦截。
//
// 1:1 对齐 CMP `ProxySecurityInterceptor`：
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
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" && !isTrustedProxyOrigin(origin) {
			http.Error(w, "Forbidden: 不可信的 Origin", http.StatusForbidden)
			return
		}

		applyCORSHeaders(w, origin)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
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
		w.Header().Add("Vary", "Origin")
	} else if origin == "" {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, HEAD")
	w.Header().Set("Access-Control-Allow-Headers", "*")
}

// maxRequestBodyBytes 单请求体上限（多模态 base64、长会话历史与 Checkpointer 压缩留足余量）。
const maxRequestBodyBytes = 256 << 20

// readRequestBody 读取请求体并施加上限，避免超大报文打爆内存。
func readRequestBody(r *http.Request) ([]byte, error) {
	limited := http.MaxBytesReader(nil, r.Body, maxRequestBodyBytes)
	defer limited.Close()
	return io.ReadAll(limited)
}

const (
	// maxUpstreamBodyBytes 需整体缓冲的上游非流式响应上限（生图 base64 等留足余量，与请求体上限一致）。
	maxUpstreamBodyBytes = 256 << 20
	// maxOfficialCatalogBytes 官方模型目录响应上限。
	maxOfficialCatalogBytes = 8 << 20
)

var errUpstreamBodyTooLarge = errors.New("上游响应体超过本地缓冲上限")

// readLimitedBody 读取至多 limit 字节；超限返回错误，不把截断内容当作完整响应。
func readLimitedBody(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return data, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w（%d MiB）", errUpstreamBodyTooLarge, limit>>20)
	}
	return data, nil
}

// writeRequestBodyReadError 统一处理请求体读取失败（区分 413 超限、499 取消与 400 传输中断），
// 打印诊断日志并按需写入活动日志，避免超大报文被拒时在控制台与活动列表中静默消失。
func (s *Server) writeRequestBodyReadError(w http.ResponseWriter, r *http.Request, start time.Time, isOfficial bool, err error) {
	statusCode := http.StatusBadRequest
	errorSource := "DOWNSTREAM_TRANSPORT"
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytesErr):
		statusCode = http.StatusRequestEntityTooLarge
		errorSource = "STUDIO_PROXY"
	case errors.Is(err, context.Canceled) || r.Context().Err() != nil:
		statusCode = 499
		errorSource = "REQUEST_CANCELLED"
	}

	cleanPath := NormalizeProxyPath(r.URL.Path)
	log.Printf("[ProxyServer] 读取请求体失败 status=%d path=%s content_length=%d: %v",
		statusCode, cleanPath, r.ContentLength, err)

	msg := "无法读取请求体: " + err.Error()
	http.Error(w, msg, statusCode)

	if s.activityStore != nil && (IsGenerationPath(cleanPath) || (s.configStore != nil && s.configStore.Get().CollectNonChatLogs)) {
		reqID := fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
		clientSource := DetectClientSource(r)
		sessionID := ExtractSessionID(r, nil)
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
	if errors.Is(err, errIncompleteSSE) || (r.readErr != nil && errors.Is(err, r.readErr)) {
		return "UPSTREAM_TRANSPORT"
	}
	return "DOWNSTREAM_TRANSPORT"
}

// extractBearerToken 从 Authorization 头提取 Bearer Token。
func extractBearerToken(authHeader string) string {
	trimmed := strings.TrimSpace(authHeader)
	if strings.HasPrefix(strings.ToLower(trimmed), "bearer ") {
		return strings.TrimSpace(trimmed[7:])
	}
	return ""
}

func extractEmailFromJWT(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payloadSegment := parts[1]
	decoded, err := base64.RawURLEncoding.DecodeString(payloadSegment)
	if err != nil {
		decoded, err = base64.URLEncoding.DecodeString(payloadSegment)
		if err != nil {
			return ""
		}
	}
	var payload struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(decoded, &payload); err == nil && payload.Email != "" {
		return strings.TrimSpace(payload.Email)
	}
	return ""
}

// resolveActiveHostIDs 将宿主当前活跃邮箱（IDE 与 App/CLI）解析为账号 ID。
// 用于调度时排除其它客户端正在登录的宿主账号。
func (s *Server) resolveActiveHostIDs() []string {
	s.mu.RLock()
	provider := s.activeHostEmailsProvider
	s.mu.RUnlock()
	if provider == nil || s.accountStore == nil {
		return nil
	}

	emails := provider()
	if len(emails) == 0 {
		return nil
	}

	accounts := s.accountStore.GetAccounts()
	seen := make(map[string]bool, len(emails))
	ids := make([]string, 0, len(emails))
	for _, email := range emails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		for i := range accounts {
			if strings.EqualFold(accounts[i].Profile.Email, email) && !seen[accounts[i].ID] {
				seen[accounts[i].ID] = true
				ids = append(ids, accounts[i].ID)
			}
		}
	}
	return ids
}

// findHostAccount 非空 Token 只精确匹配；仅无 Token 时按来源取真实宿主，不猜测凭据身份。
func (s *Server) findHostAccount(incomingToken string, clientSourceOpt ...string) *model.AccountInfo {
	if s.accountStore == nil {
		return nil
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return nil
	}
	if incomingToken != "" {
		// 1. 匹配 AccessToken
		for i := range accounts {
			if strings.TrimSpace(accounts[i].Tokens.AccessToken) == incomingToken {
				cp := accounts[i]
				return &cp
			}
		}
		// 2. 匹配 IDToken
		for i := range accounts {
			if accounts[i].Tokens.IDToken != nil && strings.TrimSpace(*accounts[i].Tokens.IDToken) == incomingToken {
				cp := accounts[i]
				return &cp
			}
		}
		return nil
	}

	// 按客户端来源使用宿主真实活跃账号（IDE 与 App/CLI 账号可能不同）。
	s.mu.RLock()
	provider := s.hostActiveEmailProvider
	s.mu.RUnlock()
	if provider != nil && len(clientSourceOpt) > 0 {
		if email := strings.TrimSpace(provider(clientSourceOpt[0])); email != "" {
			for i := range accounts {
				if strings.EqualFold(accounts[i].Profile.Email, email) {
					cp := accounts[i]
					return &cp
				}
			}
		}
	}

	return nil
}

// resolveDisplayHostEmail 仅用于中枢/日志观测展示：当关闭调度且请求携带宿主自行刷新的未知 Token 时，
// 优先从 JWT 或宿主活跃邮箱探测当前正在使用的账号邮箱；绝不用于替换透传 Bearer Token 或绑定凭据账户。
func (s *Server) resolveDisplayHostEmail(incomingToken string, clientSource string) string {
	if jwtEmail := extractEmailFromJWT(incomingToken); jwtEmail != "" {
		return jwtEmail
	}
	s.mu.RLock()
	provider := s.hostActiveEmailProvider
	s.mu.RUnlock()
	if provider != nil && strings.TrimSpace(clientSource) != "" {
		if email := strings.TrimSpace(provider(clientSource)); email != "" {
			return email
		}
	}
	return ""
}

// findHostOrActiveAccount 保留启用调度时的历史推断与默认主号回退。
func (s *Server) findHostOrActiveAccount(incomingToken string, clientSourceOpt ...string) *model.AccountInfo {
	if host := s.findHostAccount(incomingToken); host != nil {
		return host
	}
	if s.accountStore == nil {
		return nil
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return nil
	}
	if jwtEmail := extractEmailFromJWT(incomingToken); jwtEmail != "" {
		for i := range accounts {
			if strings.EqualFold(accounts[i].Profile.Email, jwtEmail) {
				cp := accounts[i]
				return &cp
			}
		}
	}
	if host := s.findHostAccount("", clientSourceOpt...); host != nil {
		return host
	}
	for i := range accounts {
		if accounts[i].IsActive && accounts[i].Status != model.AccountStatusError {
			cp := accounts[i]
			return &cp
		}
	}
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].Status == "" {
			cp := accounts[i]
			return &cp
		}
	}
	cp := accounts[0]
	return &cp
}

// ensureAccountAccessToken 确保账号持有未过期的有效 AccessToken；过期或为空时用 RefreshToken 自动续期。
func (s *Server) ensureAccountAccessToken(ctx context.Context, acc *model.AccountInfo, forceRefresh bool) string {
	if ctx.Err() != nil || acc == nil {
		return ""
	}
	access := strings.TrimSpace(acc.Tokens.AccessToken)
	isPlaceholder := strings.HasPrefix(access, "host:")
	if !forceRefresh && access != "" && !isPlaceholder && !store.IsOAuthTokenExpired(acc.Tokens) {
		return access
	}
	refresh := strings.TrimSpace(acc.Tokens.RefreshToken)
	if refresh == "" {
		if !isPlaceholder {
			return access
		}
		return ""
	}
	accountID := acc.ID
	expected := acc.Tokens
	if expected.IDToken != nil {
		idToken := *expected.IDToken
		expected.IDToken = &idToken
	}
	var newToken string
	var expiresAt int64
	var err error
	cr := s.getClientRegistry()
	if s.refreshAccessToken != nil {
		newToken, expiresAt, err = s.refreshAccessToken(ctx, refresh, acc, cr)
	} else {
		newToken, expiresAt, err = auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, refresh, acc, cr)
	}
	if ctx.Err() != nil {
		return ""
	}
	if err != nil || strings.TrimSpace(newToken) == "" {
		if !forceRefresh && !isPlaceholder && access != "" {
			return access
		}
		return ""
	}
	if s.accountStore != nil {
		updated := expected
		updated.AccessToken = newToken
		updated.ExpiryTimestamp = expiresAt
		committed, err := s.accountStore.UpdateTokensIfUnchanged(accountID, expected, updated)
		if err != nil {
			log.Printf("[ProxyServer] 账号 %s 的续签凭据保存失败: %v", accountID, err)
			return ""
		}
		if !committed {
			// 并发请求或后台轮询以相同授权抢先提交续签时，回读并复用最新有效令牌；若已重新授权或删号则返回空以拒绝旧凭据。
			if latest, getErr := s.accountStore.GetAccount(ctx, accountID); getErr == nil && latest != nil &&
				strings.TrimSpace(latest.Tokens.RefreshToken) == refresh &&
				equalOptionalString(latest.Tokens.IDToken, expected.IDToken) {
				latestAccess := strings.TrimSpace(latest.Tokens.AccessToken)
				if latestAccess != "" && !strings.HasPrefix(latestAccess, "host:") && !store.IsOAuthTokenExpired(latest.Tokens) {
					acc.Tokens = latest.Tokens
					return latestAccess
				}
			}
			return ""
		}
	}
	acc.Tokens.AccessToken = newToken
	acc.Tokens.ExpiryTimestamp = expiresAt
	return newToken
}

// resolveUpstreamBearerToken 解析发往官方上游的最终 Bearer Token。
// 控制面请求（如 loadCodeAssist）在未强制刷新时优先保留宿主自带的合法 Token，防止被池内过期账号覆盖。
func (s *Server) resolveUpstreamBearerToken(
	ctx context.Context,
	finalAccount *model.AccountInfo,
	hostAccount *model.AccountInfo,
	incomingToken string,
	isAiChat bool,
	isRelayed bool,
	tokenRefreshed bool,
) string {
	if ctx.Err() != nil {
		return ""
	}
	// 生成请求必须使用选号账号的凭据；取不到时由调用方失败关闭，不能借用宿主 Token。
	if isAiChat && finalAccount != nil {
		return s.ensureAccountAccessToken(ctx, finalAccount, false)
	}
	if !isAiChat && !tokenRefreshed && incomingToken != "" {
		// 控制面请求：宿主自带的 Token 若确属本地已知账号且已过期，先原地刷新；否则原样放行。
		// （宿主 Token 未知时的兜底由 controlPlaneAuthTokens 的候选重试承担）
		if hostAccount != nil && strings.TrimSpace(hostAccount.Tokens.AccessToken) == incomingToken &&
			store.IsOAuthTokenExpired(hostAccount.Tokens) {
			if refreshed := s.ensureAccountAccessToken(ctx, hostAccount, true); refreshed != "" {
				return refreshed
			}
		}
		return incomingToken
	}
	if finalAccount == nil {
		return incomingToken
	}
	if tokenRefreshed || isRelayed || incomingToken == "" {
		if tok := s.ensureAccountAccessToken(ctx, finalAccount, false); tok != "" {
			return tok
		}
	}
	return incomingToken
}

// controlPlaneAuthTokens 返回控制面请求的鉴权候选（宿主 Token 优先，账号 Token 兜底）。
func (s *Server) controlPlaneAuthTokens(ctx context.Context, incomingToken string, account *model.AccountInfo) []string {
	tokens := make([]string, 0, 2)
	if t := strings.TrimSpace(incomingToken); t != "" {
		tokens = append(tokens, t)
	}
	if account != nil {
		if t := s.ensureAccountAccessToken(ctx, account, false); t != "" && !containsString(tokens, t) {
			tokens = append(tokens, t)
		}
	}
	return tokens
}

// containsString 判断字符串切片是否已包含目标值。
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func equalOptionalString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// recoverFromUnauthorized 刷新 401 凭据；allowAlternate=false 时绝不遍历其它账号。
// AI 池请求和单号直通由调用方分别执行选择器准入或保持同号。
func (s *Server) recoverFromUnauthorized(ctx context.Context, current *model.AccountInfo, allowAlternate ...bool) (*model.AccountInfo, bool) {
	if current != nil && strings.TrimSpace(current.Tokens.RefreshToken) != "" {
		cp := *current
		if tok := s.ensureAccountAccessToken(ctx, &cp, true); tok != "" {
			return &cp, true
		}
	}
	if ctx.Err() != nil || (len(allowAlternate) > 0 && !allowAlternate[0]) || s.accountStore == nil {
		return nil, false
	}
	for _, acc := range s.accountStore.GetAccounts() {
		if current != nil && acc.ID == current.ID {
			continue
		}
		if acc.Status == model.AccountStatusError || strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			continue
		}
		cp := acc
		if tok := s.ensureAccountAccessToken(ctx, &cp, true); tok != "" {
			return &cp, true
		}
	}
	return nil, false
}

// ResolveQuotaBadgeText 对外暴露账号模型组实时配额余量徽章查询，供宿主 HUD 只读展示。
func (s *Server) ResolveQuotaBadgeText(accountID, accountEmail, modelID string) string {
	if s == nil {
		return ""
	}
	return s.resolveQuotaBadgeText(accountID, accountEmail, modelID)
}

// resolveQuotaBadgeText 从账号配额快照中提取目标模型（含 Argon 独立/共享池）的剩余百分比徽章。
// 支持 accountID 与 accountEmail 双向查找，确保账号标识不完整时仍能命中配额。
func (s *Server) resolveQuotaBadgeText(accountID, accountEmail, modelID string) string {
	if s.accountStore == nil {
		return ""
	}
	accID := accountID
	if accID == "" && accountEmail != "" {
		for _, acc := range s.accountStore.GetAccounts() {
			if strings.EqualFold(acc.Profile.Email, accountEmail) {
				accID = acc.ID
				break
			}
		}
	}
	if accID == "" {
		return ""
	}
	snap, ok := s.accountStore.GetQuotaSnapshot(accID)
	if !ok {
		return ""
	}
	family := pool.ResolveQuotaFamily(modelID)
	weekly, fiveHour := pool.ExtractFamilyQuotaInfo(&snap, family)
	if pctText, ok := formatQuotaBadgePercent(fiveHour); ok {
		return "5h " + pctText
	}
	if pctText, ok := formatQuotaBadgePercent(weekly); ok {
		return "周 " + pctText
	}
	return ""
}

func formatQuotaBadgePercent(q *model.ModelQuotaInfo) (string, bool) {
	if q == nil || q.Disabled {
		return "", false
	}
	if q.IsExhausted {
		return "0%", true
	}
	frac := q.RemainingFraction
	if math.IsNaN(frac) || math.IsInf(frac, 0) || frac < 0 || frac > 1 {
		return "", false
	}
	if frac <= 0 {
		return "0%", true
	}
	if frac >= 1 {
		return "100%", true
	}
	pct := math.Round(frac*10000) / 100
	if pct < 0.01 {
		pct = 0.01
	} else if pct > 99.99 {
		pct = 99.99
	}
	return fmt.Sprintf("%.2f%%", pct), true
}

func officialUpstreamBaseURL() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/")
	if base == "" {
		return "https://daily-cloudcode-pa.googleapis.com"
	}
	return base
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
	return req, nil
}

func upstreamHostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return "daily-cloudcode-pa.googleapis.com"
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
		targetURL, _ = url.Parse("https://daily-cloudcode-pa.googleapis.com")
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

type modelSelectorFields struct {
	Model               string `json:"model"`
	ModelID             string `json:"model_id"`
	RequestedModel      string `json:"requestedModel"`
	RequestedModelUnder string `json:"requested_model"`
	PlanModel           string `json:"planModel"`
	PlanModelUnder      string `json:"plan_model"`
}

func (f *modelSelectorFields) candidates() []string {
	if f == nil {
		return nil
	}
	return []string{
		f.Model,
		f.RequestedModel,
		f.RequestedModelUnder,
		f.PlanModel,
		f.PlanModelUnder,
		f.ModelID,
	}
}

type modelSelectorEnvelope struct {
	modelSelectorFields
	Request *modelSelectorFields `json:"request"`
}

// outgoingModelID 检查真正发出的请求，不将默认模型或配置别名当作 wire selector。
// 多个已知 selector 不一致时保留未知，避免在 URL 与 body 之间擅自选择。
// 使用轻量结构体解析顶层与 request 标量字段，避免将几十 MB 的 contents 反序列化为 map[string]any。
func outgoingModelID(body []byte, path string) string {
	selected := ""
	conflict := false
	add := func(value string) {
		value = strings.TrimPrefix(strings.TrimSpace(value), "models/")
		if value == "" {
			return
		}
		if selected != "" && selected != value {
			conflict = true
		}
		selected = value
	}
	if len(body) > 0 {
		var env modelSelectorEnvelope
		if json.Unmarshal(body, &env) == nil {
			for _, candidate := range env.candidates() {
				add(candidate)
			}
			for _, candidate := range env.Request.candidates() {
				add(candidate)
			}
		}
	}
	if seg := extractPathModelSegment(path); seg != "" && !strings.Contains(seg, "/") {
		add(seg)
	}
	if conflict {
		return ""
	}
	return selected
}

func extractPathModelSegment(path string) string {
	index := strings.Index(path, "/models/")
	if index < 0 {
		return ""
	}
	value := path[index+len("/models/"):]
	if colon := strings.IndexByte(value, ':'); colon >= 0 {
		value = value[:colon]
	}
	return value
}

func sniffModelFromHeaders(header http.Header) string {
	candidates := []string{
		"x-goog-model",
		"x-goog-model-id",
		"openai-model",
		"x-model-id",
		"anthropic-model",
		"model",
	}
	for _, key := range candidates {
		if val := strings.TrimSpace(header.Get(key)); val != "" {
			return strings.TrimPrefix(val, "models/")
		}
	}
	return ""
}

func extractExplicitModelID(bodyBytes []byte, path string) string {
	var m modelSelectorEnvelope
	if len(bodyBytes) > 0 {
		_ = json.Unmarshal(bodyBytes, &m)
	}
	for _, candidate := range m.candidates() {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	for _, candidate := range m.Request.candidates() {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	if seg := extractPathModelSegment(path); seg != "" {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(seg), "models/"); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// classifyRelayCategory 判定本次切号的原因类别。
//
// 优先看宿主主号当前状态：处于 RATE_LIMITED 视为 429 限流冷却，否则归为额度告急。
// 仅用于展示文案，不参与调度决策。
func (s *Server) classifyRelayCategory(hostEmail string) string {
	if s.accountStore == nil || strings.TrimSpace(hostEmail) == "" {
		return ""
	}
	for _, acc := range s.accountStore.GetAccounts() {
		if !strings.EqualFold(acc.Profile.Email, hostEmail) {
			continue
		}
		if acc.GeminiStatus == model.ProviderStatusRateLimited || acc.ClaudeStatus == model.ProviderStatusRateLimited {
			return "rate_limit"
		}
		return "exhausted"
	}
	return ""
}
