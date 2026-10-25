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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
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
	listener                 net.Listener
	httpServer               *http.Server
	httpClient               *http.Client
	refreshAccessToken       func(string, *model.AccountInfo, *network.Registry) (string, int64, error)
	actualPort               int
	isRunning                atomic.Bool
	onEvent                  func(event model.TopologyEvent) // 拓扑图事件回调
	activeReqs               atomic.Int64
}

func NewServer(
	configStore *store.ConfigStore,
	accountStore *store.AccountStore,
	activityStore *store.ActivityStore,
	accountPool *pool.AccountPool,
	onEvent func(event model.TopologyEvent),
) *Server {
	inFlight := NewInFlightRegistry()
	catalog := store.NewPricingCatalog()

	srv := &Server{
		configStore:      configStore,
		accountStore:     accountStore,
		activityStore:    activityStore,
		accountPool:      accountPool,
		inFlightRegistry: inFlight,
		pricingCatalog:   catalog,
		onEvent:          onEvent,
	}
	inFlight.SetQuotaResolver(func(accID, accEmail, modelName string) string {
		return srv.resolveQuotaBadgeText(accID, accEmail, modelName)
	})
	return srv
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

// recordPendingActivity 在请求进入转发前即时投递一条半成品日志（status_code=0），
// 让前端列表立刻出现"在途"行；终态由同一 reqID 的 INSERT OR REPLACE 覆盖写回。
//
// 1:1 对齐 CMP ActivityRecorder.startActivity 的 pending 发布语义。
func (s *Server) recordPendingActivity(reqID, method, path, sessionID, clientSource, modelID string, ts int64, isSubagent, isOfficial bool, compressionState ContextCompressionState, byokRoute *BYOKRoute) {
	if s.activityStore == nil {
		return
	}
	if !s.activityPersistenceEnabled() {
		return
	}
	pending := &model.ActivityLog{
		ID:                    reqID,
		Timestamp:             ts,
		Method:                method,
		Path:                  path,
		StatusCode:            0, // 0 = 在途挂起
		IsSubagent:            isSubagent,
		IsOfficialPassthrough: isOfficial,
	}
	if modelID != "" {
		m := modelID
		pending.ModelID = &m
	}
	if clientSource != "" {
		c := clientSource
		pending.ClientSource = &c
	}
	if sessionID != "" {
		sid := sessionID
		pending.SessionID = &sid
	}
	if compressionState != "" {
		state := string(compressionState)
		pending.CompressionState = &state
	}
	if byokRoute != nil {
		pending.ProviderName = nonEmptyString(strings.TrimSpace(byokRoute.Provider.Name))
		if byokRoute.Variant != nil && byokRoute.Binding != nil {
			identity, _ := json.Marshal(resolvedBYOKModelIdentity(byokRoute, nil, modelID))
			pending.ModelIdentityJSON = nonEmptyString(string(identity))
		}
	}
	metadata, _ := json.Marshal(s.activityUsageMetadata(modelID, nil, false, false))
	encoded := string(metadata)
	pending.ExtraMetadataJSON = &encoded
	s.enqueueActivity(pending, nil)
}

// captureActivityPayload 按开发者模式决定是否采集请求/响应原文
// （1:1 对齐 CMP `developerMode` 门控的 payload 落盘策略）。
//
// 体积上限与 CMP ActivityRecorder 一致：单侧 16KB，超出截断。
func (s *Server) captureActivityPayload(enabled bool, request *http.Request, reqBody []byte, respHeaders map[string]string, respBody []byte) *model.ActivityPayload {
	if !enabled || s.activityStore == nil {
		return nil
	}
	const maxCapture = 16 * 1024
	truncate := func(v []byte) string {
		// 先截断再复制，避免异步日志继续引用完整报文。
		return string(v[:min(len(v), maxCapture)])
	}
	reqHeaders := collectRequestHeaders(request)
	payload := &model.ActivityPayload{}
	if len(reqHeaders) > 0 {
		if b, err := json.Marshal(reqHeaders); err == nil {
			h := string(b)
			payload.RequestHeadersJSON = &h
		}
	}
	if len(reqBody) > 0 {
		b := truncate(reqBody)
		payload.RequestBody = &b
	}
	if len(respHeaders) > 0 {
		if b, err := json.Marshal(respHeaders); err == nil {
			h := string(b)
			payload.ResponseHeadersJSON = &h
		}
	}
	if len(respBody) > 0 {
		b := truncate(respBody)
		payload.ResponseBody = &b
	}
	if payload.RequestHeadersJSON == nil && payload.RequestBody == nil &&
		payload.ResponseHeadersJSON == nil && payload.ResponseBody == nil {
		return nil
	}
	return payload
}

// collectRequestHeaders 提取需要落库的请求头（过滤敏感与噪音头）。
func collectRequestHeaders(r *http.Request) map[string]string {
	headers := make(map[string]string)
	for key, values := range r.Header {
		if len(values) == 0 {
			continue
		}
		lower := strings.ToLower(key)
		if lower == "authorization" || lower == "cookie" || lower == "proxy-authorization" {
			continue
		}
		headers[key] = values[0]
	}
	return headers
}

// developerModeEnabled 读取配置的开发者模式开关，控制请求/响应原文落库。
func (s *Server) developerModeEnabled() bool {
	if s.configStore == nil {
		return false
	}
	return s.configStore.Get().DeveloperMode
}

// activityPersistenceEnabled 读取配置的活动日志持久化开关。
// 关闭时仅保留内存事件流，不再写入 SQLite（1:1 对齐 CMP configurePersistence 门控）。
func (s *Server) activityPersistenceEnabled() bool {
	if s.configStore == nil {
		return true
	}
	cfg := s.configStore.Get()
	if !cfg.ActivityPersistenceEnabled {
		return false
	}
	return true
}

// enqueueActivity 统一的日志落库入口：受持久化开关门控。
func (s *Server) enqueueActivity(log *model.ActivityLog, payload *model.ActivityPayload) {
	if s.activityStore == nil || log == nil {
		return
	}
	if !s.activityPersistenceEnabled() {
		return
	}
	s.activityStore.Enqueue(log, payload)
}

// SetCatalogProbe 注入官方模型目录探针，用于 fetchAvailableModels 缓存更新与降级兜底
func (s *Server) SetCatalogProbe(cp *catalog.Probe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalogProbe = cp
}

// buildHttpClient 构造无账号上下文时的上游客户端（官方目录拉取等控制面链路）。
//
// 出站代理选路统一由 network.Registry 的动态 Proxy 函数负责：优先复用注册表
// 注入的全局客户端，保证用户在设置页保存的出站代理对控制面同样生效；
// 注册表缺失时（测试或极简装配）回退到仅遵循环境代理的独立连接池。
func (s *Server) buildHttpClient() *http.Client {
	if s.clientRegistry != nil {
		return s.clientRegistry.GlobalAPIClient()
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
	s.httpClient = s.buildHttpClient()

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
	return nil
}

func (s *Server) GetActualPort() int {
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

// maxRequestBodyBytes 单请求体上限（图片 base64 与长上下文留足余量）。
const maxRequestBodyBytes = 64 << 20

// readRequestBody 读取请求体并施加上限，避免超大报文打爆内存。
func readRequestBody(r *http.Request) ([]byte, error) {
	limited := http.MaxBytesReader(nil, r.Body, maxRequestBodyBytes)
	defer limited.Close()
	return io.ReadAll(limited)
}

// IsOfficialCatalogPath 判定是否为宿主拉取模型目录的请求。
//
// 1:1 对齐 CMP `ProxyRouteRegistry.isOfficialCatalogFetchPath`。
func IsOfficialCatalogPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "fetchavailablemodels") ||
		strings.Contains(lower, "getavailablemodels") ||
		strings.Contains(lower, "listavailablemodels")
}

// handleOfficialCatalog 转发宿主目录请求并注入本地自定义模型。
//
// 对齐 CMP `OfficialPassthroughCatalogHandler`：
//   - 上游 2xx：剔除禁用模型 → 应用压缩策略 → 注入 BYOK 变体 → 重写官方地址为本地代理；
//   - 上游异常：若存在自定义模型则返回本地兜底目录（200），否则透传上游错误。
func (s *Server) handleOfficialCatalog(w http.ResponseWriter, r *http.Request, bodyBytes []byte, cleanPath string) {
	cfg := model.AppConfig{}
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	proxyPort := 0
	if s.actualPort != 0 {
		proxyPort = s.actualPort
	}

	writeCatalog := func(payload string, status int) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, payload)
	}

	fallback := func(reason string) {
		log.Printf("[ProxyServer] 官方目录降级 path=%s: %s", cleanPath, reason)
		if !catalog.HasCustomModels(&cfg) {
			http.Error(w, reason, http.StatusBadGateway)
			return
		}
		payload, err := catalog.BuildFallbackCatalog(&cfg, IsCloudCodeEnvelope(cleanPath))
		if err != nil {
			http.Error(w, "本地目录拼装失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		writeCatalog(payload, http.StatusOK)
	}

	upstreamBase := os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")
	if upstreamBase == "" {
		upstreamBase = "https://daily-cloudcode-pa.googleapis.com"
	}
	fullURL := strings.TrimRight(upstreamBase, "/") + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	account := s.findHostOrActiveAccount(incomingToken, DetectClientSource(r))
	tokens := s.controlPlaneAuthTokens(incomingToken, account)
	if len(tokens) == 0 {
		fallback("宿主未提供可用凭据")
		return
	}

	var lastStatus int
	var lastBody []byte
	for _, token := range tokens {
		req, err := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(bodyBytes))
		if err != nil {
			fallback("构造上游请求失败: " + err.Error())
			return
		}
		for k, vv := range r.Header {
			for _, v := range vv {
				req.Header.Add(k, v)
			}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Del("Content-Length")
		req.Host = upstreamHostOf(fullURL)

		client := s.httpClient
		if s.clientRegistry != nil && account != nil {
			client = s.clientRegistry.GetGatewayClient(account)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastStatus = 0
			lastBody = []byte(err.Error())
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			lastStatus = resp.StatusCode
			lastBody = []byte(readErr.Error())
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = body
			// 403 时换下一个候选 Token 再试
			if resp.StatusCode == http.StatusForbidden {
				continue
			}
			break
		}

		modified, buildErr := catalog.BuildModifiedCatalog(string(body), &cfg, proxyPort)
		if buildErr != nil {
			fallback("目录注入失败: " + buildErr.Error())
			return
		}
		writeCatalog(modified, http.StatusOK)
		return
	}

	fallback(fmt.Sprintf("上游目录不可用 (HTTP %d): %s", lastStatus, truncateForLog(lastBody, 200)))
}

// truncateForLog 截断日志内容，避免把整段上游报文写进日志。
func truncateForLog(body []byte, limit int) string {
	text := strings.TrimSpace(string(body))
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "…"
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// 真实目录拼装：在空本地目录上注入 BYOK 路由变体条目、
	// 角色引用与分层档位引用，并按需覆写子代理模型档位。
	// 1:1 对齐 Kotlin `ProxyRouteRegistry.respondModelCatalog` ->
	// `CatalogInjector.injectCustomModels(localCatalog, config, includeTiered = false)`。
	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}

	body, err := catalog.BuildLocalCatalogResponse(&cfg)
	if err != nil {
		log.Printf("[ProxyServer] 本地模型目录拼装失败: %v", err)
		http.Error(w, "模型目录生成失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	_, _ = w.Write([]byte(body))
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	start := time.Now()
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		http.Error(w, "无法读取请求体: "+err.Error(), http.StatusRequestEntityTooLarge)
		return
	}

	var reqMeta struct {
		Model     string `json:"model"`
		Stream    bool   `json:"stream"`
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(bodyBytes, &reqMeta)

	modelID := reqMeta.Model
	if modelID == "" {
		modelID = extractExplicitModelID(bodyBytes, NormalizeProxyPath(r.URL.Path))
	}
	requestedModelID := modelID
	if modelID == "" {
		modelID = "gemini-2.5-pro"
	}
	isStream := reqMeta.Stream ||
		strings.Contains(strings.ToLower(r.URL.Path), "streamgeneratecontent") ||
		strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream")

	sessionID := reqMeta.SessionID
	if sessionID == "" {
		sessionID = ExtractSessionID(r, bodyBytes)
	}

	clientSource := DetectClientSource(r, sessionID)
	isSubagent := DetectIsSubagent(r, sessionID, bodyBytes)
	parentSessionID := ""
	if sessionID != "" {
		parentSessionID = host.GetDefaultParentSessionResolver().ResolveParentSessionID(sessionID)
	}
	if parentSessionID != "" {
		isSubagent = true
	}

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	hostAccount := s.findHostOrActiveAccount(incomingToken, clientSource)
	compressionState := DetectContextCompressionState(bodyBytes)

	dCtx := model.AccountDecisionContext{
		ModelID:         modelID,
		SessionID:       sessionID,
		IsSubagent:      isSubagent,
		ParentSessionID: parentSessionID,
		ClientSource:    clientSource,
		IsAuxiliaryTask: IsAuxiliaryTask(compressionState),
	}
	if hostAccount != nil {
		dCtx.HostAccountEmail = hostAccount.Profile.Email
		dCtx.HostAccountID = hostAccount.ID
	}
	dCtx.ActiveHostIDs = s.resolveActiveHostIDs()
	var byokRoute *BYOKRoute
	if s.configStore != nil {
		cfg := s.configStore.Get()
		byokRoute, _ = ResolveBYOKRouteWithIntent(cfg, modelID, RequestWantsImageOutput(bodyBytes))
	}
	isBYOK := byokRoute != nil

	var isRelayed bool
	var routingStrategy model.AccountSelectionStrategy
	var decisionReason string
	accountEmail := ""
	accountID := ""

	if isBYOK {
		// BYOK 没有选中 Google 账号，供应商归因在实际执行路由解析后单独发布。
		accountID = ""
		isRelayed = false
	}
	// This handler only executes BYOK routes. A missing route is not a Google
	// account attempt and must not reserve a pool lease or create a binding.

	attribution := model.SessionAttribution{
		RequestedModelID: requestedModelID,
		HostAccountEmail: dCtx.HostAccountEmail,
		RoutingStrategy:  routingStrategy,
		DecisionReason:   decisionReason,
		IsRelayed:        isRelayed,
	}
	if isBYOK && byokRoute != nil {
		if byokRoute.Variant != nil {
			attribution.RuntimeModelID = byokRoute.Variant.RuntimeModelID
		}
		attribution.ProviderName = strings.TrimSpace(byokRoute.Provider.Name)
		if byokRoute.Binding != nil {
			attribution.UpstreamModelID = model.StripContextWindowSuffix(byokRoute.Binding.ProviderModelID)
		}
	} else {
		if initialUpstreamModel := outgoingModelID(bodyBytes, r.URL.Path); initialUpstreamModel != "" {
			attribution.UpstreamModelID = initialUpstreamModel
		} else if modelID != "" {
			attribution.UpstreamModelID = modelID
		}
	}
	var reqID string
	if s.inFlightRegistry != nil {
		// 拓扑卡片展示可读模型名（含推理档位），而不是内部 variant/catalog ID
		topologyLabel := modelID
		if s.configStore != nil {
			topologyLabel = ResolveTopologyModelLabel(s.configStore.Get(), modelID, bodyBytes)
		}
		reqID = s.inFlightRegistry.RegisterSession(r, sessionID, clientSource, accountEmail, topologyLabel, isSubagent, !isBYOK, accountID, attribution)
		if isBYOK {
			s.inFlightRegistry.SetQuotaBadge(reqID, "BYOK")
		} else if badge := s.resolveQuotaBadgeText(accountID, accountEmail, modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(reqID, badge)
		}
		s.inFlightRegistry.UpdatePhase(reqID, model.PhaseThinking, 0, 0)
	} else {
		reqID = fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	}

	publishAttribution := func() {
		if s.inFlightRegistry != nil {
			s.inFlightRegistry.UpdateAttribution(reqID, accountID, accountEmail, !isBYOK, attribution)
		}
	}
	var identity *model.ActivityModelIdentity
	onResponseModel := func(modelID string) {
		if attribution.ResponseModelID == "" {
			attribution.ResponseModelID = modelID
			if identity != nil {
				identity.ResponseModelID = nonEmptyString(modelID)
			}
			publishAttribution()
		}
	}
	var metrics *SSEMetrics
	terminalPhase := model.PhaseFailed
	defer func() {
		if s.inFlightRegistry != nil {
			tokens := int64(0)
			if metrics != nil {
				tokens = int64(metrics.TotalTokens)
			}
			publishAttribution()
			s.inFlightRegistry.UpdatePhase(reqID, terminalPhase, 0, 0)
			s.inFlightRegistry.CompleteSession(reqID, tokens)
		}
	}()

	if s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:        "request_start",
			RequestID:   reqID,
			ModelID:     modelID,
			AccountID:   accountID,
			AccountName: accountEmail,
			Client:      clientSource,
			IsRelayed:   isRelayed,
		})
	}

	// 在途半成品日志：请求一进入转发即刻落库，前端立即呈现 pending 行
	// （1:1 对齐 CMP ActivityRecorder.startActivity）
	s.recordPendingActivity(reqID, r.Method, r.URL.Path, sessionID, clientSource, modelID, start.UnixMilli(), isSubagent, false, compressionState, byokRoute)

	// 真实 BYOK 转发链路：解析路由 -> 组装上游请求 -> 流式/非流式回写
	var statusCode int
	var upstreamErrorSource, upstreamErrorMessage *string
	statusCode, metrics = s.forwardBYOK(w, r, bodyBytes, modelID, isStream, reqID, clientSource, &upstreamErrorSource, &upstreamErrorMessage, start, byokObservation{
		onResolved: func(route *BYOKRoute, exec *ResolvedExecution, upstreamModelID string) {
			isBYOK = true
			isRelayed, routingStrategy, decisionReason = false, "", ""
			accountID, accountEmail = "", ""
			attribution.RuntimeModelID = route.Variant.RuntimeModelID
			if upstreamModelID != "" {
				attribution.UpstreamModelID = upstreamModelID
			} else if exec != nil && exec.TargetUpstreamModelID != "" {
				attribution.UpstreamModelID = exec.TargetUpstreamModelID
			}
			attribution.ProviderName = strings.TrimSpace(route.Provider.Name)
			attribution.RoutingStrategy, attribution.DecisionReason = "", ""
			attribution.IsRelayed = false
			identity = resolvedBYOKModelIdentity(route, exec, requestedModelID)
			publishAttribution()
		},
		onResponseModel: onResponseModel,
		onStatusCode: func(code int) {
			attribution.StatusCode = code
			publishAttribution()
		},
	})
	attribution.StatusCode = statusCode
	if r.Context().Err() == context.Canceled {
		terminalPhase = model.PhaseCancelled
	} else if statusCode < 400 {
		if upstreamErrorSource == nil && (metrics == nil || !metrics.ResponseError) {
			terminalPhase = model.PhaseCompleted
		} else if upstreamErrorSource != nil && (*upstreamErrorSource == "UPSTREAM_TRANSPORT" || *upstreamErrorSource == "DOWNSTREAM_TRANSPORT") {
			terminalPhase = model.PhaseInterrupted
		}
	}
	duration := time.Since(start).Milliseconds()

	if s.activityStore != nil {
		totalTokens := 0
		var firstTokenMs, firstTextMs, lastTokenMs *int64
		var tps *float64
		var genDurationMs *int64
		var inputTokens, outputTokens *int
		if metrics != nil {
			totalTokens = metrics.TotalTokens
			if metrics.FirstTokenMs > 0 {
				firstTokenMs = &metrics.FirstTokenMs
			}
			if metrics.FirstTextMs > 0 {
				firstTextMs = &metrics.FirstTextMs
			}
			lastTokenMs = &metrics.LastTokenMs
			tps = &metrics.TokensPerSecond
			genDurationMs = &metrics.GenerationDurationMs
			inputTokens = &metrics.InputTokens
			outputTokens = &metrics.OutputTokens
		}

		// 切号原因类别：用于中枢调度条区分「429 限流冷却」与「额度告急」
		// （对齐 CMP `DecisionCategory.FAILOVER_RATE_LIMIT / FAILOVER_EXHAUSTED` 的展示口径）
		relayCategory := ""
		if isRelayed {
			relayCategory = s.classifyRelayCategory(dCtx.HostAccountEmail)
		}

		var extraMetaJSON *string
		// Keep the executed upstream namespace. A canonical identity is not evidence
		// that another provider's price applies; an unmatched upstream stays unpriced.
		metaMap := s.activityUsageMetadata(attribution.UpstreamModelID, metrics, upstreamErrorSource == nil && statusCode < 400 && r.Context().Err() == nil, false)
		if relayCategory != "" {
			metaMap["relay_category"] = relayCategory
		}
		if decisionReason != "" {
			metaMap["decision_reason"] = decisionReason
		}
		if len(metaMap) > 0 {
			meta, _ := json.Marshal(metaMap)
			mStr := string(meta)
			extraMetaJSON = &mStr
		}

		var identityJSON *string
		if identity != nil {
			if raw, err := json.Marshal(identity); err == nil {
				encoded := string(raw)
				identityJSON = &encoded
			}
		}

		finalLog := &model.ActivityLog{
			ID:                    reqID,
			Timestamp:             start.UnixMilli(),
			Method:                r.Method,
			Path:                  r.URL.Path,
			StatusCode:            statusCode,
			DurationMs:            duration,
			FirstTokenMs:          firstTokenMs,
			FirstTextMs:           firstTextMs,
			LastTokenMs:           lastTokenMs,
			GenerationDurationMs:  genDurationMs,
			TokensPerSecond:       tps,
			TotalTokens:           &totalTokens,
			InputTokens:           inputTokens,
			OutputTokens:          outputTokens,
			ModelID:               &modelID,
			ModelIdentityJSON:     identityJSON,
			ClientSource:          &clientSource,
			IsOfficialPassthrough: false,
			RoutedAccountID:       &accountID,
			RoutedAccountEmail:    &accountEmail,
			IsRelayed:             isRelayed,
			ExtraMetadataJSON:     extraMetaJSON,
			IsSubagent:            isSubagent,
		}
		state := string(compressionState)
		finalLog.CompressionState = &state

		// 录制字段补全（对齐 CMP ActivityRecorder 的 finishActivity 字段集）：
		// 会话、调度策略、BYOK 供应商、流式性能细分与缓存 Token 维度
		if sessionID != "" {
			sid := sessionID
			finalLog.SessionID = &sid
		}
		if routingStrategy != "" {
			st := string(routingStrategy)
			finalLog.RoutingStrategy = &st
		}
		if isBYOK {
			provider := attribution.ProviderName
			finalLog.ProviderName = nonEmptyString(provider)
		}
		if metrics != nil {
			if metrics.ToolCallName != "" {
				name := metrics.ToolCallName
				finalLog.ToolCallName = &name
			}
			finalLog.CacheWriteTokens = &metrics.CacheWriteTokens
			cacheRead := metrics.CacheReadTokens
			finalLog.CacheReadTokens = &cacheRead
			reasoning := metrics.ReasoningTokens
			finalLog.ReasoningTokens = &reasoning
			finalLog.TimePerOutputTokenMs = metrics.TimePerOutputTokenMs
			finalLog.PerformanceOutputTokens = &metrics.PerformanceOutputTokens
			finalLog.FirstChunkPerformanceTokens = &metrics.FirstChunkPerformanceTokens
			finalLog.SpeedMetricsVersion = &metrics.SpeedMetricsVersion
			finalLog.SpeedUnmeasurableReason = metrics.SpeedUnmeasurableReason
			finalLog.MaxChunkGapMs = &metrics.MaxChunkGapMs
			finalLog.StallCount = metrics.StallCount
			finalLog.StallDurationMs = &metrics.StallDurationMs
		}
		if statusCode >= 400 || upstreamErrorSource != nil {
			msg := fmt.Sprintf("上游返回状态码 %d", statusCode)
			src := "UPSTREAM_RESPONSE"
			if upstreamErrorMessage != nil {
				msg = *upstreamErrorMessage
			}
			if upstreamErrorSource != nil {
				src = *upstreamErrorSource
			}
			finalLog.ErrorMessage = &msg
			finalLog.ErrorSource = &src
		}
		responseErrorSource, responseErrorMessage := "", ""
		if metrics != nil && metrics.ResponseError {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游流返回错误事件"
		}
		applyTerminalActivityError(finalLog, r.Context().Err(), responseErrorSource, responseErrorMessage)

		payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
		s.enqueueActivity(finalLog, payload)
	}

	if s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:       "request_end",
			RequestID:  reqID,
			ModelID:    modelID,
			DurationMs: duration,
		})
	}
}

type byokObservation struct {
	onResolved      func(*BYOKRoute, *ResolvedExecution, string)
	onResponseModel func(string)
	onStatusCode    func(int)
}

func resolvedBYOKModelIdentity(route *BYOKRoute, exec *ResolvedExecution, requestedModelID string) *model.ActivityModelIdentity {
	identity := &model.ActivityModelIdentity{
		RequestedModelID: nonEmptyString(requestedModelID),
		VariantID:        nonEmptyString(route.Variant.VariantID),
		CatalogModelID:   nonEmptyString(route.Variant.CatalogModelID),
		RuntimeModelID:   nonEmptyString(route.Variant.RuntimeModelID),
		BindingID:        nonEmptyString(route.Binding.BindingID),
		ProviderConfigID: nonEmptyString(route.Provider.ID),
		ProviderModelID:  nonEmptyString(route.Binding.ProviderModelID),
		ProviderVendor:   nonEmptyString(route.Binding.ProviderVendor),
		CanonicalModelID: nonEmptyString(route.CanonicalModelID),
		DisplayName:      nonEmptyString(route.DisplayName),
	}
	if exec != nil && exec.FinalReasoningLevel != nil {
		level := *exec.FinalReasoningLevel
		identity.ReasoningProfile = &model.ActivityReasoningProfile{Level: &level}
	}
	return identity
}

// forwardBYOK 执行真实的 BYOK 上游转发，返回上游状态码与流式性能指标。
func (s *Server) forwardBYOK(
	w http.ResponseWriter,
	r *http.Request,
	bodyBytes []byte,
	requestedModelID string,
	stream bool,
	reqID string,
	clientSource string,
	errorSource **string,
	errorMessage **string,
	start time.Time,
	observations ...byokObservation,
) (int, *SSEMetrics) {
	onResponseModel := func(modelID string) {
		for _, observation := range observations {
			if observation.onResponseModel != nil {
				observation.onResponseModel(modelID)
			}
		}
	}
	markFailure := func(source string, err error) {
		if err == nil {
			return
		}
		message := err.Error()
		if errorSource != nil {
			*errorSource = &source
		}
		if errorMessage != nil {
			*errorMessage = &message
		}
	}
	cfg := s.configStore.Get()

	// 请求体已在入参中给出：据此判断显式生图意图，
	// 使未配置的官方生图模型 ID 能重定向到已配置的 BYOK 生图模型
	// （1:1 对齐 Kotlin RouteResolver.resolveImageGenerationVariant）
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, RequestWantsImageOutput(bodyBytes))
	if !ok {
		markFailure("STUDIO_PROXY", fmt.Errorf("模型未配置可用的 Provider 路由: %s", requestedModelID))
		http.Error(w, fmt.Sprintf("模型未配置可用的 Provider 路由: %s", requestedModelID), http.StatusNotFound)
		return http.StatusNotFound, nil
	}

	upstreamURL, err := BuildUpstreamURL(route.Provider, route.ProviderModelID, stream)
	if err != nil {
		log.Printf("[ProxyServer] Provider 上游地址组装失败: %v", err)
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "上游地址组装失败: "+err.Error(), http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}

	// 诊断收集器：记录有损改写（参数清洗 / 预算钳位），
	// 最终按 ToolLossPolicy 门禁并在响应头回传
	// （1:1 对齐 CMP ConversionDiagnosticCollector + X-Antigravity-Diagnostics）
	diag := model.NewDiagnosticCollector()

	// 解析完整执行参数：推理档位映射 + 参数覆盖 + 受保护 extra_body 剔除
	// （1:1 对齐 Kotlin RouteResolver.buildResolvedRoute）
	if route.Variant == nil || route.Binding == nil {
		markFailure("STUDIO_PROXY", fmt.Errorf("路由上下文不完整，无法解析执行参数"))
		http.Error(w, "路由上下文不完整，无法解析执行参数", http.StatusInternalServerError)
		return http.StatusInternalServerError, nil
	}
	exec, err := ResolveExecution(cfg, route.Variant, extractParameterOverrides(bodyBytes))
	if err != nil {
		log.Printf("[ProxyServer] 执行参数解析失败 variant=%s: %v", route.VariantID, err)
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "执行参数解析失败: "+err.Error(), http.StatusBadRequest)
		return http.StatusBadRequest, nil
	}

	for _, observation := range observations {
		if observation.onResolved != nil {
			observation.onResolved(route, exec, exec.TargetUpstreamModelID)
		}
	}

	// 输入 Token 本地预检：超出模型声明上限时直接以 400 拒绝，
	// 避免上游返回难以归因的上下文超限错误
	// （1:1 对齐 Kotlin RouteResolver.validateInputTokenBudget）
	if budgetErr := ValidateInputTokenBudget(
		route.Provider, *route.Binding, decodeJSONObject(bodyBytes), exec.ExtraBody,
	); budgetErr != nil {
		log.Printf("[ProxyServer] 输入 Token 预检拒绝 provider=%s: %v", route.Provider.Name, budgetErr)
		markFailure("STUDIO_PROXY", budgetErr)
		http.Error(w, budgetErr.Error(), http.StatusBadRequest)
		return http.StatusBadRequest, nil
	}

	// 协议转换判定：上下游协议不同且已具备该方向实现时，走 Neutral 中转链路。
	// （1:1 对齐 CMP ByokForwardHandler：入站归一 -> Provider 适配 -> 下游编码）
	downstream := DetectDownstreamProtocol(r.URL.Path)
	convertProtocol := NeedsConversion(downstream, route.Provider.Protocol) &&
		CanConvert(downstream, route.Provider.Protocol)

	var upstreamBody []byte
	imageIntent := false
	if convertProtocol {
		neutralReq, parseErr := ParseInboundRequestWithDiagnostics(bodyBytes, stream, diag, downstream)
		if parseErr != nil {
			log.Printf("[ProxyServer] 入站请求归一失败 variant=%s: %v", route.VariantID, parseErr)
			markFailure("STUDIO_ADAPTER", parseErr)
			status := http.StatusBadRequest
			if json.Valid(bodyBytes) {
				status = http.StatusUnprocessableEntity
				diag.RecordError(model.DiagnosticUnsupportedInputContent, parseErr.Error(), route.Provider.Protocol)
				emitDiagnostics(w, diag)
			}
			http.Error(w, "请求格式无法转换为上游协议: "+parseErr.Error(), status)
			return status, nil
		}
		neutralReq.TargetModelID = exec.TargetUpstreamModelID
		if neutralReq.TargetModelID == "" {
			neutralReq.TargetModelID = route.ProviderModelID
		}
		neutralReq.Stream = stream

		// 生图意图：改写为 OpenAI /images/generations（仅 OpenAI Chat Provider 支持）
		if IsImageIntent(neutralReq) && route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			if imageURL, urlErr := BuildOpenAIImageEndpoint(route.Provider); urlErr == nil {
				upstreamURL = imageURL
				imageIntent = true
			}
		}

		if imageIntent {
			upstreamBody, err = BuildOpenAIImageRequest(neutralReq, route.ProviderModelID)
		} else {
			upstreamBody, err = BuildUpstreamBody(route.Provider.Protocol, neutralReq, exec, diag)
		}
		if err != nil {
			log.Printf("[ProxyServer] 上游请求体构造失败 variant=%s: %v", route.VariantID, err)
			markFailure("STUDIO_ADAPTER", err)
			http.Error(w, "上游请求体构造失败: "+err.Error(), http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
	} else {
		// 重写请求体中的模型标识，让上游按真实 Provider 模型名执行
		upstreamBody = rewriteModelField(bodyBytes, exec.TargetUpstreamModelID)

		// 应用生效参数（温度 / topP / topK / maxTokens / extraBody）
		upstreamBody = applyParamOverrides(upstreamBody, exec, diag)
	}

	// 工具/参数丢失门禁：出现 ERROR 级诊断（STRICT 下任意诊断）时以 422 拒绝
	if policyErr := diag.CheckLossPolicy(model.ParseToolLossPolicy(
		r.Header.Get("X-Antigravity-Tool-Loss-Policy"))); policyErr != nil {
		log.Printf("[ProxyServer] 工具丢失门禁拒绝 variant=%s: %v", route.VariantID, policyErr)
		markFailure("STUDIO_ADAPTER", policyErr)
		http.Error(w, policyErr.Error(), http.StatusUnprocessableEntity)
		return http.StatusUnprocessableEntity, nil
	}

	upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(upstreamBody))
	if err != nil {
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "无法创建上游请求: "+err.Error(), http.StatusInternalServerError)
		return http.StatusInternalServerError, nil
	}

	// 透传客户端头，再覆盖协议鉴权与 Provider 自定义头
	for k, vv := range r.Header {
		for _, v := range vv {
			upstreamReq.Header.Add(k, v)
		}
	}
	upstreamReq.Header.Set("Content-Type", "application/json")
	if stream {
		upstreamReq.Header.Set("Accept", "text/event-stream")
	}
	// 逐跳头不向上游透传
	upstreamReq.Header.Del("Host")
	upstreamReq.Header.Del("Content-Length")
	upstreamReq.Header.Del("Connection")
	ApplyProviderAuth(upstreamReq.Header, route.Provider)

	client := s.httpClient
	if client == nil {
		client = s.buildHttpClient()
	}
	for _, observation := range observations {
		if observation.onResolved != nil {
			observation.onResolved(route, exec, outgoingModelID(upstreamBody, upstreamReq.URL.Path))
		}
	}
	upstreamResp, err := client.Do(upstreamReq)
	if err != nil {
		log.Printf("[ProxyServer] BYOK 上游请求失败 provider=%s: %v", route.Provider.Name, err)
		source := "UPSTREAM_TRANSPORT"
		statusCode := http.StatusBadGateway
		message := "上游服务不可达: " + err.Error()
		if r.Context().Err() == context.Canceled {
			source = "REQUEST_CANCELLED"
			statusCode = 499
			message = "客户端取消了请求"
		}
		if errorSource != nil {
			*errorSource = &source
		}
		if errorMessage != nil {
			*errorMessage = &message
		}
		http.Error(w, message, statusCode)
		return statusCode, nil
	}
	defer upstreamResp.Body.Close()
	for _, observation := range observations {
		if observation.onStatusCode != nil {
			observation.onStatusCode(upstreamResp.StatusCode)
		}
	}
	if headerModel := sniffModelFromHeaders(upstreamResp.Header); headerModel != "" {
		for _, observation := range observations {
			if observation.onResponseModel != nil {
				observation.onResponseModel(headerModel)
			}
		}
	}

	// 上游错误可诊断：把响应体片段写入日志（同时保留给下游透传）
	if upstreamResp.StatusCode >= 400 {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		log.Printf("[ProxyServer] BYOK 上游错误 provider=%s model=%s status=%d body=%s",
			route.Provider.Name, exec.TargetUpstreamModelID, upstreamResp.StatusCode, truncateForLog(snippet, 800))
		upstreamResp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(snippet), upstreamResp.Body))
	}

	// 回写上游响应头（剔除逐跳与长度相关头，避免流式截断）
	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	contentType := upstreamResp.Header.Get("Content-Type")
	isStreaming := strings.Contains(contentType, "event-stream")

	// 生图响应：解析 b64_json 后按下游协议编码为内联图片
	if imageIntent && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		rawBody, readErr := io.ReadAll(upstreamResp.Body)
		if readErr != nil {
			markFailure("UPSTREAM_TRANSPORT", readErr)
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)
			return upstreamResp.StatusCode, nil
		}
		observeResponseModel(rawBody, onResponseModel)
		chunks, decodeErr := DecodeOpenAIImageResponse(rawBody)
		if decodeErr != nil {
			markFailure("UPSTREAM_PROTOCOL", decodeErr)
			log.Printf("[ProxyServer] 生图响应解析失败: %v", decodeErr)
			w.Header().Set("Content-Type", "application/json")
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)
			_, _ = w.Write(rawBody)
			return upstreamResp.StatusCode, nil
		}
		payload, metrics, encodeErr := EncodeNeutralNonStream(
			chunks, downstream, IsCloudCodeEnvelope(r.URL.Path), requestedModelID)
		metrics = observeNonStreamUsage(rawBody, metrics)
		if encodeErr != nil {
			markFailure("STUDIO_ADAPTER", encodeErr)
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)
			return upstreamResp.StatusCode, nil
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Del("Content-Length")
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		_, writeErr := w.Write(payload)
		markFailure("DOWNSTREAM_TRANSPORT", writeErr)
		return upstreamResp.StatusCode, metrics
	}

	// 协议转换回写：上游响应先解码为中立分片，再按客户端协议编码。
	// 仅在上游 2xx 时转换；错误响应保持原样透传，便于客户端看到上游原始报错。
	if convertProtocol && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		cloudCode := IsCloudCodeEnvelope(r.URL.Path)
		if isStreaming {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Accel-Buffering", "no")
			emitDiagnostics(w, diag)
			w.WriteHeader(upstreamResp.StatusCode)

			var recordedTTFT int64
			usageObserver := NewStreamObserverWithStartTime(start, nil)
			metrics, convertErr := ConvertStreamWithStart(
				w,
				io.TeeReader(upstreamResp.Body, usageObserver),
				route.Provider.Protocol,
				downstream,
				cloudCode,
				requestedModelID,
				start,
				func(tokens int, isFirst bool) {
					elapsed := time.Since(start).Milliseconds()
					if elapsed <= 0 {
						elapsed = 1
					}
					if isFirst && recordedTTFT == 0 {
						recordedTTFT = elapsed
					}
					if s.inFlightRegistry != nil {
						s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
					}
					if isFirst && s.onEvent != nil {
						s.onEvent(model.TopologyEvent{
							Type:      "token_chunk",
							RequestID: reqID,
							ModelID:   requestedModelID,
							Tokens:    tokens,
						})
					}
				},
				onResponseModel,
			)
			usageObserver.Finalize(time.Since(start).Milliseconds(), upstreamResp.StatusCode)
			metrics = usageObserver.applyUsage(metrics, convertErr == nil)
			if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
				metrics.FirstTokenMs = recordedTTFT
			}
			if convertErr != nil {
				log.Printf("[ProxyServer] 下游协议编码失败 variant=%s: %v", route.VariantID, convertErr)
				source := conversionFailureSource(convertErr)
				if r.Context().Err() == context.Canceled {
					source = "REQUEST_CANCELLED"
				}
				markFailure(source, convertErr)
			}
			return upstreamResp.StatusCode, metrics
		}

		rawBody, readErr := io.ReadAll(upstreamResp.Body)
		if readErr != nil {
			log.Printf("[ProxyServer] 读取上游非流式响应失败 variant=%s: %v", route.VariantID, readErr)
			source := "UPSTREAM_TRANSPORT"
			if r.Context().Err() == context.Canceled {
				source = "REQUEST_CANCELLED"
			}
			markFailure(source, readErr)
			emitDiagnostics(w, diag)
			http.Error(w, "读取上游响应失败", http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
		converted, metrics, convertErr := ConvertNonStream(rawBody, route.Provider.Protocol, downstream, cloudCode, requestedModelID, onResponseModel)
		metrics = observeNonStreamUsage(rawBody, metrics)
		if convertErr != nil {
			log.Printf("[ProxyServer] 非流式协议转换失败 variant=%s: %v", route.VariantID, convertErr)
			markFailure(conversionFailureSource(convertErr), convertErr)
			emitDiagnostics(w, diag)
			http.Error(w, "上游响应无法转换为客户端协议: "+convertErr.Error(), http.StatusBadGateway)
			metrics.ResponseError = true
			metrics.UsageComplete = false
			return http.StatusBadGateway, metrics
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Del("Content-Length")
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		_, writeErr := w.Write(converted)
		markFailure("DOWNSTREAM_TRANSPORT", writeErr)
		return upstreamResp.StatusCode, metrics
	}

	emitDiagnostics(w, diag)
	w.WriteHeader(upstreamResp.StatusCode)

	responseBody := &responseTransportReader{Reader: upstreamResp.Body}
	if isStreaming {
		var recordedTTFT int64
		metrics, streamErr := StreamSSEThroughWithStart(w, responseBody, start, func(tokens int, isFirst bool) {
			elapsed := time.Since(start).Milliseconds()
			if elapsed <= 0 {
				elapsed = 1
			}
			if isFirst && recordedTTFT == 0 {
				recordedTTFT = elapsed
			}
			if s.inFlightRegistry != nil {
				s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
			}
			if isFirst && s.onEvent != nil {
				s.onEvent(model.TopologyEvent{
					Type:      "token_chunk",
					RequestID: reqID,
					ModelID:   requestedModelID,
					Tokens:    tokens,
				})
			}
		}, onResponseModel)
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		markFailure(responseBody.errorSource(streamErr), streamErr)
		return upstreamResp.StatusCode, metrics
	}

	metrics, copyErr := copyResponseWithUsageObservation(w, responseBody, onResponseModel)
	markFailure(responseBody.errorSource(copyErr), copyErr)
	if metrics.ResponseError {
		markFailure("UPSTREAM_RESPONSE", fmt.Errorf("上游响应包含错误"))
	}
	return upstreamResp.StatusCode, metrics
}

// decodeJSONObject 解析请求体为 JSON 对象；非对象或解析失败时返回 nil，
// 由调用方按"放行"处理（与 CMP 的失败即放行语义一致）。
func decodeJSONObject(body []byte) map[string]any {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	return root
}

// emitDiagnostics 把转换诊断写入响应头
// （1:1 对齐 Kotlin ByokForwardHandler 的 X-Antigravity-Diagnostics 回写）。
func emitDiagnostics(w http.ResponseWriter, diag *model.DiagnosticCollector) {
	encoded := model.EncodeDiagnosticsHeader(diag.GetAll())
	if encoded != "" {
		w.Header().Set("X-Antigravity-Diagnostics", encoded)
	}
}

// rewriteModelField 将请求体中的 model 字段改写为 Provider 侧真实模型 ID。
func rewriteModelField(body []byte, providerModelID string) []byte {
	if providerModelID == "" {
		return body
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return body
	}
	if _, ok := root["model"]; !ok {
		return body
	}
	root["model"] = providerModelID
	rewritten, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return rewritten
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

func (s *Server) handleOfficialRequest(w http.ResponseWriter, r *http.Request) {
	s.activeReqs.Add(1)
	defer s.activeReqs.Add(-1)

	start := time.Now()
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		http.Error(w, "无法读取请求体: "+err.Error(), http.StatusRequestEntityTooLarge)
		return
	}

	cleanPath := NormalizeProxyPath(r.URL.Path)

	// 模型目录请求：注入本地自定义模型后返回（1:1 对齐 CMP 目录处理链路）
	if IsOfficialCatalogPath(cleanPath) {
		s.handleOfficialCatalog(w, r, bodyBytes, cleanPath)
		return
	}

	explicitModelID := extractExplicitModelID(bodyBytes, cleanPath)

	// 若请求显式指定了已配置的 BYOK 自定义模型变体，转交 BYOK 转发链路处理
	if s.configStore != nil && explicitModelID != "" {
		cfg := s.configStore.Get()
		if _, ok := ResolveBYOKRouteWithIntent(cfg, explicitModelID, RequestWantsImageOutput(bodyBytes)); ok {
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			s.handleChatCompletions(w, r)
			return
		}
	}

	isAiChat := IsAiChatOrCompletionPath(cleanPath, explicitModelID != "")
	modelID := explicitModelID
	if modelID == "" && isAiChat {
		modelID = "gemini-2.5-pro"
	}
	sessionID := ExtractSessionID(r, bodyBytes)
	clientSource := DetectClientSource(r, sessionID)
	isSubagent := DetectIsSubagent(r, sessionID, bodyBytes)
	parentSessionID := ""
	if sessionID != "" {
		parentSessionID = host.GetDefaultParentSessionResolver().ResolveParentSessionID(sessionID)
	}
	if parentSessionID != "" {
		isSubagent = true
	}

	compressionState := DetectContextCompressionState(bodyBytes)
	dCtx := model.AccountDecisionContext{
		ModelID:         modelID,
		SessionID:       sessionID,
		IsSubagent:      isSubagent,
		ParentSessionID: parentSessionID,
		ClientSource:    clientSource,
		IsAuxiliaryTask: IsAuxiliaryTask(compressionState),
	}
	var account *model.AccountInfo
	var isRelayed bool
	var routingStrategy model.AccountSelectionStrategy
	var decisionReason string
	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	hostAccount := s.findHostOrActiveAccount(incomingToken, clientSource)
	if hostAccount != nil {
		dCtx.HostAccountEmail = hostAccount.Profile.Email
		dCtx.HostAccountID = hostAccount.ID
	}
	dCtx.ActiveHostIDs = s.resolveActiveHostIDs()
	attribution := model.SessionAttribution{
		RequestedModelID: explicitModelID,
		HostAccountEmail: dCtx.HostAccountEmail,
	}
	if initialUpstreamModel := outgoingModelID(bodyBytes, r.URL.Path); initialUpstreamModel != "" {
		attribution.UpstreamModelID = initialUpstreamModel
	} else if modelID != "" {
		attribution.UpstreamModelID = modelID
	}
	requestRelayConfig := model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 5}
	if s.configStore != nil {
		requestRelayConfig = s.configStore.Get().AccountPoolRelayConfig
	}
	requestStrategy := requestRelayConfig.Strategy
	if requestStrategy == "" && s.accountPool != nil {
		requestStrategy = s.accountPool.GetStrategy()
	}
	relayEnabledForRequest := s.accountPool != nil && s.accountStore != nil && requestRelayConfig.Enabled && len(s.accountStore.GetAccounts()) >= 2
	var reservation *model.RelayReservation
	routingDenied := false

	if isAiChat {
		if s.accountPool != nil {
			decision, err := s.accountPool.SelectAccountWithContext(r.Context(), dCtx)
			routingDenied = errors.Is(err, pool.ErrRoutingDenied)
			if err == nil && decision != nil {
				reservation = decision.Reservation
				account = decision.SelectedAccount
				isRelayed = decision.IsRelayed
				routingStrategy = decision.Strategy
				decisionReason = decision.Reason
				requestStrategy = decision.Strategy
			}
		}

		attribution.RoutingStrategy = routingStrategy
		attribution.DecisionReason = decisionReason
		attribution.IsRelayed = isRelayed

		// 账号池预检快速失败拦截（1:1 对齐 CMP OfficialPassthroughPreflight）
		// 当开启账号池调度且经多级流水线后全池无可用账号时，直接返回友好错误，杜绝无效向上游重试空耗
		if s.accountPool != nil && (routingDenied || requestRelayConfig.Enabled || pool.ResolveQuotaFamily(modelID) == model.QuotaGroupGeminiArgon) && account == nil {
			family := pool.ResolveModelFamily(modelID)
			familyName := family
			if pool.ResolveQuotaFamily(modelID) == model.QuotaGroupGeminiArgon {
				familyName = "Gemini Argon"
			}
			if familyName == "" {
				familyName = "Gemini"
			} else {
				familyName = strings.ToUpper(familyName[:1]) + familyName[1:]
			}
			reason := s.accountPool.ResolvePreflightNoAccountReason(family, modelID)
			threshold := 5
			if requestRelayConfig.CandidateMinPercent >= 3 {
				threshold = requestRelayConfig.CandidateMinPercent
			}
			var errorMessage string
			switch reason {
			case model.PreflightNoAccountReasonNoAccounts:
				errorMessage = fmt.Sprintf("账号池中没有可用于 %s 的有效账号，已停止重试。", familyName)
			case model.PreflightNoAccountReasonClaudeRestricted:
				errorMessage = "账号池中针对 Claude 的账号均处于受限状态，已停止重试。"
			case model.PreflightNoAccountReasonModelUnsupported:
				errorMessage = fmt.Sprintf("账号池中没有已确认支持模型 %s 的账号，请刷新账号额度以更新模型权限，已停止重试。", modelID)
			case model.PreflightNoAccountReasonAllTrulyExhausted:
				errorMessage = fmt.Sprintf("账号池中针对 %s 的账号额度已耗尽，已停止重试。", familyName)
			case model.PreflightNoAccountReasonAllRateLimited:
				errorMessage = fmt.Sprintf("账号池中针对 %s 的账号当前均处于 429 限流中，已停止重试。", familyName)
			case model.PreflightNoAccountReasonAllBelowThreshold:
				errorMessage = fmt.Sprintf("账号池中针对 %s 的账号额度均低于设定门槛（当前 %d%%），已停止重试。", familyName, threshold)
			default:
				errorMessage = fmt.Sprintf("账号池中没有符合 %s 调度条件的账号，已停止重试。", familyName)
			}

			log.Printf("[ProxyServer] 预检拦截: 账号池无法为 [%s] 分配可用账号 (原因=%s): %s", familyName, reason, errorMessage)

			preReqID := fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
			if s.inFlightRegistry != nil {
				preReqID = s.inFlightRegistry.RegisterSession(r, sessionID, clientSource, "", modelID, isSubagent, true, attribution)
			}
			s.recordPendingActivity(preReqID, r.Method, cleanPath, sessionID, clientSource, modelID, start.UnixMilli(), isSubagent, true, compressionState, nil)

			isStreaming := strings.Contains(r.Header.Get("Accept"), "text/event-stream") ||
				strings.Contains(cleanPath, "streamGenerateContent")

			statusCode := http.StatusTooManyRequests
			if isStreaming && !dCtx.IsAuxiliaryTask {
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("X-Accel-Buffering", "no")
				w.WriteHeader(http.StatusOK)
				// Cloud Code 逐帧按 protobuf JSON 解析，不能混入 OpenAI 的 [DONE] 标记。
				encoder := NewGeminiStreamEncoder(IsCloudCodeEnvelope(cleanPath))
				for _, frame := range encoder.Encode(NeutralChunk{
					Kind: NeutralChunkError, ErrMessage: errorMessage, ErrStatus: statusCode,
				}) {
					_, _ = io.WriteString(w, frame)
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			} else {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(statusCode)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{
						"code":     429,
						"category": "resource_exhausted",
						"message":  errorMessage,
					},
				})
			}

			if s.inFlightRegistry != nil {
				attribution.StatusCode = statusCode
				s.inFlightRegistry.UpdateAttribution(preReqID, "", "", true, attribution)
				s.inFlightRegistry.FailSession(preReqID, model.PhaseFailed)
				s.inFlightRegistry.CompleteSession(preReqID, 0)
			}

			if s.activityStore != nil {
				errorSource := "STUDIO_PROXY"
				errMsg := errorMessage
				failedLog := &model.ActivityLog{
					ID:                    preReqID,
					Timestamp:             start.UnixMilli(),
					Method:                r.Method,
					Path:                  cleanPath,
					StatusCode:            statusCode,
					DurationMs:            time.Since(start).Milliseconds(),
					ModelID:               nonEmptyString(modelID),
					ClientSource:          nonEmptyString(clientSource),
					IsOfficialPassthrough: true,
					RoutedAccountID:       nil,
					RoutedAccountEmail:    nil,
					IsRelayed:             false,
					IsSubagent:            isSubagent,
					ErrorMessage:          &errMsg,
					ErrorSource:           &errorSource,
				}
				state := string(compressionState)
				failedLog.CompressionState = &state
				if sessionID != "" {
					failedLog.SessionID = &sessionID
				}
				if dCtx.HostAccountEmail != "" {
					failedLog.HostAccountEmail = &dCtx.HostAccountEmail
				}
				if routingStrategy != "" {
					st := string(routingStrategy)
					failedLog.RoutingStrategy = &st
				}
				payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
				applyOfficialActivityAttribution(failedLog, attribution)
				s.enqueueActivity(failedLog, payload)
			}

			if s.onEvent != nil {
				s.onEvent(model.TopologyEvent{
					Type:       "request_end",
					RequestID:  preReqID,
					ModelID:    modelID,
					DurationMs: time.Since(start).Milliseconds(),
				})
			}
			return
		}
	} else {
		// 控制面请求（如 loadCodeAssist）：默认使用宿主自身凭据或当前激活主号；
		// 仅当主号被限流时复用当前代跑账号（对齐 CMP getActiveServingAccountForControlPlane）。
		account = hostAccount
		if s.accountPool != nil {
			if cpAccount, cpRelayed := s.accountPool.SelectControlPlaneAccount(dCtx); cpAccount != nil {
				account = cpAccount
				isRelayed = cpRelayed
			}
		}
	}
	accountEmail := ""
	accountID := ""
	if account != nil {
		accountEmail = account.Profile.Email
		accountID = account.ID
	}

	var reqID string
	if isAiChat && s.inFlightRegistry != nil {
		reqID = s.inFlightRegistry.RegisterSession(r, sessionID, clientSource, accountEmail, modelID, isSubagent, true, accountID, attribution)
		if badge := s.resolveQuotaBadgeText(accountID, accountEmail, modelID); badge != "" {
			s.inFlightRegistry.SetQuotaBadge(reqID, badge)
		}
		s.inFlightRegistry.UpdatePhase(reqID, model.PhaseThinking, 0, 0)
	} else {
		reqID = fmt.Sprintf("req_%d_%d", time.Now().UnixNano(), reqCounter.Add(1))
	}

	// 在途半成品日志：AI 会话请求进入转发即刻落库，前端立即呈现 pending 行
	// （1:1 对齐 CMP ActivityRecorder.startActivity）
	if isAiChat {
		s.recordPendingActivity(reqID, r.Method, cleanPath, sessionID, clientSource, modelID, start.UnixMilli(), isSubagent, true, compressionState, nil)
	}

	publishAttribution := func() {
		if isAiChat && s.inFlightRegistry != nil {
			s.inFlightRegistry.UpdateAttribution(reqID, accountID, accountEmail, true, attribution)
		}
	}
	onResponseModel := func(modelID string) {
		if attribution.ResponseModelID == "" {
			attribution.ResponseModelID = modelID
			publishAttribution()
		}
	}
	var metrics *SSEMetrics
	var responseErr error
	var responseFailed bool
	terminalPhase := model.PhaseFailed
	defer func() {
		if isAiChat && s.inFlightRegistry != nil {
			tokens := int64(0)
			if metrics != nil {
				tokens = int64(metrics.TotalTokens)
			}
			if r.Context().Err() == context.Canceled {
				terminalPhase = model.PhaseCancelled
			} else if responseErr != nil && terminalPhase == model.PhaseCompleted {
				terminalPhase = model.PhaseInterrupted
			} else if responseFailed || (metrics != nil && metrics.ResponseError) {
				terminalPhase = model.PhaseFailed
			}
			publishAttribution()
			s.inFlightRegistry.UpdatePhase(reqID, terminalPhase, 0, 0)
			s.inFlightRegistry.CompleteSession(reqID, tokens)
		}
	}()

	if isAiChat && s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:        "request_start",
			RequestID:   reqID,
			ModelID:     modelID,
			AccountID:   accountID,
			AccountName: accountEmail,
			Client:      clientSource,
			IsRelayed:   isRelayed,
		})
	}

	// 真实上游透传：原地指数退避重试 + 429/5xx 智能切号接力
	upstreamBase := os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")
	if upstreamBase == "" {
		upstreamBase = "https://daily-cloudcode-pa.googleapis.com"
	}
	fullURL := strings.TrimRight(upstreamBase, "/") + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}

	// 控制面请求（fetchUserInfo / loadCodeAssist 等）鉴权候选：
	// 宿主 Token 与账号 Token 都可能有效（宿主可能刚刷新过，账号库可能是切号前残留），
	// 依次尝试，遇到 403 PERMISSION_DENIED 自动换下一个，避免宿主报「Error Loading Models」。
	controlPlaneTokens := []string{}
	if !isAiChat {
		controlPlaneTokens = s.controlPlaneAuthTokens(incomingToken, account)
	}
	controlPlaneAuthIndex := 0

	var (
		upstreamResp   *http.Response
		finalAccount   = account
		finalRelayed   = isRelayed
		lastErr        error
		lastStatusCode int
		tokenRefreshed bool
	)

	strictPoolRequest := isAiChat && relayEnabledForRequest && (requestStrategy == model.StrategyFailoverRelay || requestStrategy == model.StrategyResetFirst)
	var pendingDecision *model.AccountSelectionDecision
	onRelayDecision := func(decision *model.AccountSelectionDecision) {
		reservation = decision.Reservation
		pendingDecision = decision
	}
	// 池 API 尚不接受请求级策略快照；若全局配置已切换，则失败关闭，不能接受放宽后的决策。
	relayModeActive := func() bool {
		if s.accountStore == nil || len(s.accountStore.GetAccounts()) < 2 {
			return false
		}
		if s.configStore != nil {
			cfg := s.configStore.Get().AccountPoolRelayConfig
			if !cfg.Enabled || (cfg.Strategy != "" && cfg.Strategy != requestStrategy) {
				return false
			}
		}
		return true
	}
	selectPoolRetry := func(failed *model.AccountInfo) *model.AccountSelectionDecision {
		if !relayModeActive() {
			return nil
		}
		var decision *model.AccountSelectionDecision
		var err error
		retryContext := dCtx
		retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
		if failed == nil {
			decision, err = s.accountPool.SelectAccountWithContext(r.Context(), retryContext)
		} else {
			decision, err = s.accountPool.SelectNextAfterFailure(r.Context(), failed.ID, retryContext)
		}
		if err != nil || decision == nil || decision.SelectedAccount == nil || decision.Strategy != requestStrategy || !relayModeActive() {
			if decision != nil && decision.SelectedAccount != nil {
				s.accountPool.BeginRelayAttempt(decision.SelectedAccount.ID, retryContext.ModelID, decision.Reservation).Cancel()
			}
			return nil
		}
		return decision
	}
	selectRetryAccount := func(failed *model.AccountInfo) (*model.AccountInfo, bool) {
		if isAiChat && !relayEnabledForRequest {
			return nil, false
		}
		if isAiChat {
			if decision := selectPoolRetry(failed); decision != nil {
				onRelayDecision(decision)
				return decision.SelectedAccount, decision.IsRelayed
			}
			return nil, false
		}
		var decision *model.AccountSelectionDecision
		nextAccount, nextRelayed := s.selectRelayAccount(failed, sessionID, modelID, clientSource, hostAccount, func(selected *model.AccountSelectionDecision) {
			decision = selected
		})
		if decision != nil {
			// Control-plane success is not a generation probe. Release the exact
			// reservation now; this path never completes a RelayAttempt.
			if token := decision.Reservation; token != nil {
				s.accountPool.GetCircuitBreaker().ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
				decision.Reservation = nil
			}
			onRelayDecision(decision)
		}
		return nextAccount, nextRelayed
	}
	// 只在实际尝试前推进账号归因，避免把尚未发送的候选当作最后承载账号。
	// 控制面 401 自愈仍可在池外换号，不能继承上一账号的策略和决策原因。
	syncAttemptAttribution := func() {
		nextID, nextEmail := "", ""
		if finalAccount != nil {
			nextID, nextEmail = finalAccount.ID, finalAccount.Profile.Email
		}
		accountChanged := accountID != nextID || accountEmail != nextEmail
		if accountChanged {
			routingStrategy, decisionReason = "", ""
			finalRelayed = pool.IsRelayedAccount(finalAccount, hostAccount)
		}
		if pendingDecision != nil && pendingDecision.SelectedAccount != nil && pendingDecision.SelectedAccount.ID == nextID {
			routingStrategy = pendingDecision.Strategy
			decisionReason = pendingDecision.Reason
			finalRelayed = pendingDecision.IsRelayed
		}
		pendingDecision = nil
		accountID, accountEmail = nextID, nextEmail
		isRelayed = finalRelayed
		attribution.RoutingStrategy = routingStrategy
		attribution.DecisionReason = decisionReason
		attribution.IsRelayed = isRelayed
		publishAttribution()
		if accountChanged && isAiChat && s.inFlightRegistry != nil {
			s.inFlightRegistry.SetQuotaBadge(reqID, s.resolveQuotaBadgeText(accountID, accountEmail, modelID))
		}
	}

	// 实际向上游发起的尝试次数；重试次数 = 尝试次数 - 1（首次请求为 0）。
	upstreamAttempts := 0
	recordFailure := func(statusCode int, message, source string) {
		if s.activityStore == nil || (!isAiChat && (s.configStore == nil || !s.configStore.Get().CollectNonChatLogs)) {
			return
		}
		failedLog := &model.ActivityLog{
			ID: reqID, Timestamp: start.UnixMilli(), Method: r.Method, Path: cleanPath,
			StatusCode: statusCode, DurationMs: time.Since(start).Milliseconds(),
			ModelID: nonEmptyString(modelID), ClientSource: nonEmptyString(clientSource),
			IsOfficialPassthrough: true, RoutedAccountID: nonEmptyString(accountID),
			RoutedAccountEmail: nonEmptyString(accountEmail), IsRelayed: isRelayed,
			SessionID: nonEmptyString(sessionID), HostAccountEmail: nonEmptyString(dCtx.HostAccountEmail),
			IsSubagent: isSubagent, ErrorMessage: &message, ErrorSource: &source,
			RetryCount: max(0, upstreamAttempts-1),
		}
		state := string(compressionState)
		failedLog.CompressionState = &state
		applyOfficialActivityAttribution(failedLog, attribution)
		payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
		s.enqueueActivity(failedLog, payload)
	}

	acquireInPlaceRetry := func() bool {
		if !isAiChat || finalAccount == nil || s.accountPool == nil {
			return true
		}
		if relayEnabledForRequest && !relayModeActive() {
			return false
		}
		retryContext := dCtx
		retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
		var admitted bool
		reservation, admitted = s.accountPool.AcquireRetryLease(finalAccount.ID, retryContext)
		return admitted
	}
	var finalAttempt *pool.RelayAttempt
	var attemptStart time.Time
	defer func() { finalAttempt.Cancel() }()
retryLoop:
	for attempt := 0; attempt <= maxOfficialRetries; attempt++ {
		attemptStart = time.Now()
		finalAttempt = nil
		if isAiChat && finalAccount != nil && s.accountPool != nil {
			finalAttempt = s.accountPool.BeginRelayAttempt(finalAccount.ID, modelID, reservation)
		}
		upstreamReq, buildErr := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(bodyBytes))
		if buildErr != nil {
			attribution.StatusCode = http.StatusInternalServerError
			recordFailure(http.StatusInternalServerError, "无法创建上游请求: "+buildErr.Error(), "STUDIO_PROXY")
			http.Error(w, "无法创建上游请求", http.StatusInternalServerError)
			return
		}
		for k, vv := range r.Header {
			for _, v := range vv {
				upstreamReq.Header.Add(k, v)
			}
		}
		upstreamReq.Host = upstreamHostOf(fullURL)
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		upstreamReq.Header.Del("Content-Length")

		if !isAiChat && len(controlPlaneTokens) > 0 {
			upstreamReq.Header.Set("Authorization", "Bearer "+controlPlaneTokens[controlPlaneAuthIndex])
		} else {
			overrideToken := s.resolveUpstreamBearerToken(finalAccount, hostAccount, incomingToken, isAiChat, finalRelayed, tokenRefreshed)
			if overrideToken != "" {
				upstreamReq.Header.Set("Authorization", "Bearer "+overrideToken)
			}
		}

		client := s.httpClient
		if s.clientRegistry != nil && finalAccount != nil {
			client = s.clientRegistry.GetGatewayClient(finalAccount)
		}
		attribution.UpstreamModelID = outgoingModelID(bodyBytes, upstreamReq.URL.Path)
		syncAttemptAttribution()
		upstreamAttempts++
		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			code := http.StatusBadGateway
			if r.Context().Err() != nil {
				code = 499
			}
			finalAttempt.Complete(&model.RelayResult{StatusCode: code, DurationMs: time.Since(attemptStart).Milliseconds()})
			lastErr = doErr
			// 传输层异常同样按退避重试处理
			if r.Context().Err() != nil {
				break
			}
			if attempt < maxOfficialRetries {
				select {
				case <-r.Context().Done():
					break retryLoop
				case <-time.After(time.Duration(CalculateBackoffMs(attempt, 0, false)) * time.Millisecond):
				}
				if !acquireInPlaceRetry() {
					break
				}
				continue
			}
			break
		}

		if resp.StatusCode >= 400 {
			kind := ""
			if finalAttempt != nil {
				kind = relayFailureKind(resp)
			}
			finalAttempt.Complete(&model.RelayResult{StatusCode: resp.StatusCode,
				DurationMs: time.Since(attemptStart).Milliseconds(), FailureKind: kind})
		}
		lastStatusCode = resp.StatusCode
		if isAiChat {
			if headerModel := sniffModelFromHeaders(resp.Header); headerModel != "" {
				onResponseModel(headerModel)
			}
		}

		// 控制面 403：换用下一个候选 Token 重试（宿主 Token ↔ 账号 Token）
		if !isAiChat && resp.StatusCode == http.StatusForbidden {
			log.Printf("[ProxyServer] 控制面 403 path=%s auth_index=%d/%d account=%s",
				cleanPath, controlPlaneAuthIndex+1, len(controlPlaneTokens), accountEmail)
		}
		if !isAiChat && resp.StatusCode == http.StatusForbidden && controlPlaneAuthIndex+1 < len(controlPlaneTokens) {
			_ = resp.Body.Close()
			controlPlaneAuthIndex++
			continue
		}

		// 401 凭据失效自愈：控制面先尝试下一个候选 Token（宿主 Token → 账号 Token），
		// 再走强制刷新；避免宿主 Token 失效时直接刷新而错过已缓存的账号 Token。
		if resp.StatusCode == http.StatusUnauthorized && attempt < maxOfficialRetries {
			if !isAiChat && controlPlaneAuthIndex+1 < len(controlPlaneTokens) {
				_ = resp.Body.Close()
				controlPlaneAuthIndex++
				log.Printf("[ProxyServer] 控制面 401 path=%s，切换候选 Token %d/%d",
					cleanPath, controlPlaneAuthIndex+1, len(controlPlaneTokens))
				continue
			}
			if refreshedAcc, ok := s.recoverFromUnauthorized(finalAccount, !isAiChat); ok {
				if isAiChat && relayEnabledForRequest {
					// 刷新凭据不恢复调度资格；所有池策略都按最新状态重新准入。
					// 若选择器不再选择原号，换号统一交给下方失败重选路径。
					if decision := selectPoolRetry(nil); decision != nil {
						tokenRefreshed = decision.SelectedAccount.ID == refreshedAcc.ID
						if tokenRefreshed {
							decision.SelectedAccount.Tokens = refreshedAcc.Tokens
						}
						onRelayDecision(decision)
						_ = resp.Body.Close()
						finalAccount, finalRelayed = decision.SelectedAccount, decision.IsRelayed
						continue
					}
				} else {
					if isAiChat && !acquireInPlaceRetry() {
						upstreamResp = resp
						break
					}
					_ = resp.Body.Close()
					finalAccount = refreshedAcc
					tokenRefreshed = true
					// 控制面重试必须使用刚刷新出的 Token；否则会继续拿旧候选反复 401。
					if !isAiChat && controlPlaneAuthIndex < len(controlPlaneTokens) {
						if refreshedToken := s.ensureAccountAccessToken(refreshedAcc, false); refreshedToken != "" {
							controlPlaneTokens[controlPlaneAuthIndex] = refreshedToken
						}
					}
					continue
				}
			}
			if isAiChat {
				if nextAccount, nextRelayed := selectRetryAccount(finalAccount); nextAccount != nil && (finalAccount == nil || nextAccount.ID != finalAccount.ID) {
					_ = resp.Body.Close()
					finalAccount = nextAccount
					finalRelayed = nextRelayed
					tokenRefreshed = false
					continue
				}
			}
		}

		// 成功或不可重试的错误：直接进入响应写出
		if !ShouldRetryUpstream(resp.StatusCode) {
			// 403 权限失败：与 CMP 一致，先记录长冷却，再尝试接力到其它合格账号。
			if isAiChat && finalAccount != nil && resp.StatusCode == http.StatusForbidden {
				if attempt < maxOfficialRetries {
					if nextAccount, nextRelayed := selectRetryAccount(finalAccount); nextAccount != nil && nextAccount.ID != finalAccount.ID {
						log.Printf("[ProxyServer] 账号 %s 遭遇 403，切换接力至 %s",
							accountEmailOf(finalAccount), nextAccount.Profile.Email)
						_ = resp.Body.Close()
						finalAccount = nextAccount
						finalRelayed = nextRelayed
						continue
					}
				}
			}

			upstreamResp = resp
			break
		}

		retryAfterMs, hasRetryAfter := ParseRetryAfterMs(resp.Header)

		if attempt >= maxOfficialRetries {
			upstreamResp = resp
			break
		}

		// 429 且池内有其它候选账号时，切换账号接力，而不是无限等待同一账号
		nextAccount, nextRelayed := selectRetryAccount(finalAccount)
		if nextAccount != nil && (finalAccount == nil || nextAccount.ID != finalAccount.ID) {
			log.Printf("[ProxyServer] 账号 %s 遭遇 %d，切换接力至 %s",
				accountEmailOf(finalAccount), resp.StatusCode, nextAccount.Profile.Email)
			_ = resp.Body.Close()
			finalAccount = nextAccount
			finalRelayed = nextRelayed
			continue
		}

		if (strictPoolRequest || (isAiChat && pool.ResolveQuotaFamily(modelID) == model.QuotaGroupGeminiArgon)) && resp.StatusCode == http.StatusTooManyRequests {
			// 429 已进入冷却；严格策略无合格替代号时保留原始错误，不退守冷却账号。
			upstreamResp = resp
			break
		}

		// 非严格策略或非 429：保留原地指数退避行为
		backoffMs := CalculateBackoffMs(attempt, retryAfterMs, hasRetryAfter)
		log.Printf("[ProxyServer] 上游返回 %d，%dms 后原地重试 (第 %d/%d 次)",
			resp.StatusCode, backoffMs, attempt+1, maxOfficialRetries)
		select {
		case <-r.Context().Done():
			_ = resp.Body.Close()
			break retryLoop
		case <-time.After(time.Duration(backoffMs) * time.Millisecond):
		}
		if !acquireInPlaceRetry() {
			upstreamResp = resp
			break
		}
		_ = resp.Body.Close()
	}

	if upstreamResp == nil {
		msg := "上游服务不可达"
		statusCode := http.StatusBadGateway
		errorSource := "UPSTREAM_TRANSPORT"
		if r.Context().Err() == context.Canceled {
			msg = "客户端取消了请求"
			statusCode = 499
			errorSource = "REQUEST_CANCELLED"
		} else if lastErr != nil {
			msg += ": " + lastErr.Error()
		}
		attribution.StatusCode = statusCode
		log.Printf("[ProxyServer] 上游请求转发异常: %v (lastStatus=%d)", lastErr, lastStatusCode)
		http.Error(w, msg, statusCode)
		if lastErr == nil && r.Context().Err() == nil {
			errorSource = "STUDIO_PROXY"
		}
		recordFailure(statusCode, msg, errorSource)

		if isAiChat && s.onEvent != nil {
			s.onEvent(model.TopologyEvent{
				Type:       "request_end",
				RequestID:  reqID,
				ModelID:    modelID,
				DurationMs: time.Since(start).Milliseconds(),
			})
		}
		return
	}
	defer upstreamResp.Body.Close()

	// 账号与决策已经在最后一次实际尝试前同步，不再用待重试候选覆盖归因。
	attribution.StatusCode = upstreamResp.StatusCode
	publishAttribution()
	if upstreamResp.StatusCode < 400 {
		terminalPhase = model.PhaseCompleted
	}

	if upstreamResp.StatusCode == http.StatusTooManyRequests && finalAccount != nil {
		// 429 已由 ReportRelayResult 按模型族写入智能冷却与配额版本锁，此处不再重复全局冷却。
		log.Printf("[ProxyServer] 账号 %s 遭遇 429 限流，已标记冷却", finalAccount.Profile.Email)
	}

	// 回写上游响应头，剔除逐跳头与长度头以保证流式不被截断
	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(upstreamResp.StatusCode)

	isStreaming := strings.Contains(upstreamResp.Header.Get("Content-Type"), "event-stream") ||
		IsGenerationPath(cleanPath) && strings.Contains(strings.ToLower(cleanPath), "stream")

	var recordedTTFT int64
	responseBody := &responseTransportReader{Reader: upstreamResp.Body}
	if isStreaming {
		metrics, responseErr = StreamSSEThroughWithStart(w, responseBody, start, func(tokens int, isFirst bool) {
			elapsed := time.Since(start).Milliseconds()
			if elapsed <= 0 {
				elapsed = 1
			}
			if isFirst && recordedTTFT == 0 {
				recordedTTFT = elapsed
			}
			if isAiChat && s.inFlightRegistry != nil {
				s.inFlightRegistry.RecordChunk(reqID, tokens, isFirst, elapsed)
			}
			if isAiChat && isFirst && s.onEvent != nil {
				s.onEvent(model.TopologyEvent{
					Type:      "token_chunk",
					RequestID: reqID,
					ModelID:   modelID,
					Tokens:    tokens,
				})
			}
		}, onResponseModel)
	} else {
		metrics, responseErr = copyResponseWithUsageObservation(w, responseBody, onResponseModel)
		responseFailed = metrics.ResponseError
	}

	duration := time.Since(start).Milliseconds()

	shouldRecordLog := isAiChat || (s.configStore != nil && s.configStore.Get().CollectNonChatLogs)
	if s.activityStore != nil && shouldRecordLog {
		totalTokens := 0
		var firstTokenMs, firstTextMs, lastTokenMs *int64
		var tps *float64
		var genDurationMs *int64
		var inputTokens, outputTokens *int
		if metrics != nil {
			totalTokens = metrics.TotalTokens
			if metrics.FirstTokenMs > 0 {
				firstTokenMs = &metrics.FirstTokenMs
			}
			if metrics.FirstTextMs > 0 {
				firstTextMs = &metrics.FirstTextMs
			}
			lastTokenMs = &metrics.LastTokenMs
			tps = &metrics.TokensPerSecond
			genDurationMs = &metrics.GenerationDurationMs
			inputTokens = &metrics.InputTokens
			outputTokens = &metrics.OutputTokens
		}
		if recordedTTFT > 0 && firstTokenMs == nil {
			firstTokenMs = &recordedTTFT
		}

		// Earlier attempts may have consumed tokens but their usage is not retained.
		// Conservatively mark all retried requests incomplete, including transport retries.
		metaMap := s.activityUsageMetadata(modelID, metrics, upstreamAttempts == 1 && responseErr == nil && upstreamResp.StatusCode < 400 && r.Context().Err() == nil, true)
		meta, _ := json.Marshal(metaMap)
		mStr := string(meta)
		extraMetaJSON := &mStr

		var loggedModelID *string
		if modelID != "" {
			loggedModelID = &modelID
		}
		finalLog := &model.ActivityLog{
			ID:                    reqID,
			Timestamp:             start.UnixMilli(),
			Method:                r.Method,
			Path:                  cleanPath,
			StatusCode:            upstreamResp.StatusCode,
			DurationMs:            duration,
			FirstTokenMs:          firstTokenMs,
			FirstTextMs:           firstTextMs,
			LastTokenMs:           lastTokenMs,
			GenerationDurationMs:  genDurationMs,
			TokensPerSecond:       tps,
			TotalTokens:           &totalTokens,
			InputTokens:           inputTokens,
			OutputTokens:          outputTokens,
			ModelID:               loggedModelID,
			ClientSource:          &clientSource,
			IsOfficialPassthrough: true,
			RoutedAccountID:       &accountID,
			RoutedAccountEmail:    &accountEmail,
			IsRelayed:             isRelayed,
			ExtraMetadataJSON:     extraMetaJSON,
			IsSubagent:            isSubagent,
			// 重试次数按 CMP 口径 = 实际尝试次数 - 1（首次请求为 0）。
			RetryCount: max(0, upstreamAttempts-1),
		}
		state := string(compressionState)
		finalLog.CompressionState = &state

		// 录制字段补全（对齐 CMP ActivityRecorder 的 finishActivity 字段集）：
		// 会话、调度策略、宿主登录账号、流式性能细分与缓存 Token 维度
		if sessionID != "" {
			sid := sessionID
			finalLog.SessionID = &sid
		}
		if isAiChat && routingStrategy != "" {
			st := string(routingStrategy)
			finalLog.RoutingStrategy = &st
		}
		if dCtx.HostAccountEmail != "" {
			hostEmail := dCtx.HostAccountEmail
			finalLog.HostAccountEmail = &hostEmail
		}
		if metrics != nil {
			if metrics.ToolCallName != "" {
				name := metrics.ToolCallName
				finalLog.ToolCallName = &name
			}
			finalLog.CacheWriteTokens = &metrics.CacheWriteTokens
			cacheRead := metrics.CacheReadTokens
			finalLog.CacheReadTokens = &cacheRead
			reasoning := metrics.ReasoningTokens
			finalLog.ReasoningTokens = &reasoning
			finalLog.TimePerOutputTokenMs = metrics.TimePerOutputTokenMs
			finalLog.PerformanceOutputTokens = &metrics.PerformanceOutputTokens
			finalLog.FirstChunkPerformanceTokens = &metrics.FirstChunkPerformanceTokens
			finalLog.SpeedMetricsVersion = &metrics.SpeedMetricsVersion
			finalLog.SpeedUnmeasurableReason = metrics.SpeedUnmeasurableReason
			finalLog.MaxChunkGapMs = &metrics.MaxChunkGapMs
			finalLog.StallCount = metrics.StallCount
			finalLog.StallDurationMs = &metrics.StallDurationMs
		}
		if upstreamResp.StatusCode >= 400 {
			msg := fmt.Sprintf("上游返回状态码 %d", upstreamResp.StatusCode)
			finalLog.ErrorMessage = &msg
			src := "UPSTREAM_RESPONSE"
			finalLog.ErrorSource = &src
		}
		responseErrorSource, responseErrorMessage := "", ""
		if responseErr != nil {
			responseErrorSource = responseBody.errorSource(responseErr)
			responseErrorMessage = responseErr.Error()
		} else if metrics != nil && metrics.ResponseError {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游流返回错误事件"
		} else if responseFailed {
			responseErrorSource = "UPSTREAM_RESPONSE"
			responseErrorMessage = "上游响应包含错误"
		}
		applyTerminalActivityError(finalLog, r.Context().Err(), responseErrorSource, responseErrorMessage)

		payload := s.captureActivityPayload(s.developerModeEnabled(), r, bodyBytes, nil, nil)
		applyOfficialActivityAttribution(finalLog, attribution)
		s.enqueueActivity(finalLog, payload)
	}

	// 真实回执闭环：成功结果同样反馈给断路器与遥测
	finalAttempt.Complete(&model.RelayResult{
		StatusCode: upstreamResp.StatusCode,
		DurationMs: time.Since(attemptStart).Milliseconds(),
		IsSuccess:  upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && !responseFailed && responseErr == nil && r.Context().Err() == nil,
	})

	if isAiChat && s.onEvent != nil {
		s.onEvent(model.TopologyEvent{
			Type:       "request_end",
			RequestID:  reqID,
			ModelID:    modelID,
			DurationMs: duration,
		})
	}
}

// activityUsageMetadata prices one observed attempt, never an aggregate across retries.
func (s *Server) activityUsageMetadata(modelID string, metrics *SSEMetrics, complete, official bool) map[string]any {
	usageComplete := metrics != nil && metrics.UsageComplete && complete
	metadata := map[string]any{
		"usage_semantics_version": 1,
		"usage_complete":          usageComplete,
		"pricing_matched":         false,
		"cost_lower_bound":        true,
	}
	if metrics == nil {
		return metadata
	}
	if len(metrics.ToolCalls) > 0 {
		metadata["tool_calls"] = metrics.ToolCalls
	}
	if id := safeResponseID(metrics.ResponseID); id != "" {
		metadata["response_id"] = id
	}
	if catalog := s.GetPricingCatalog(); catalog != nil {
		// All candidate lookups and the recorded revision must use one immutable snapshot.
		snapshot := catalog.Snapshot()
		metadata["pricing_revision"] = snapshot.Revision()
		keys := []string{modelID}
		if official {
			keys = store.OfficialUsagePriceKeys(modelID)
		}
		var estimate store.PricingEstimate
		for _, key := range keys {
			estimate = snapshot.EstimateCost(key, int64(metrics.InputTokens), int64(metrics.OutputTokens),
				int64(metrics.CacheReadTokens), int64(metrics.CacheWriteTokens), int64(metrics.ReasoningTokens))
			if estimate.Matched {
				break
			}
		}
		metadata["pricing_matched"] = estimate.Matched
		metadata["cost_lower_bound"] = !usageComplete || !estimate.Complete
		if estimate.Matched {
			metadata["pricing_key"] = estimate.Key
			metadata["cost_usd"] = estimate.CostUSD
			metadata["savings_usd"] = estimate.SavingsUSD
		}
	}
	return metadata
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

func (r *responseTransportReader) errorSource(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errIncompleteSSE) || (r.readErr != nil && errors.Is(err, r.readErr)) {
		return "UPSTREAM_TRANSPORT"
	}
	return "DOWNSTREAM_TRANSPORT"
}

// applyTerminalActivityError 不将 HTTP 200 当作响应体成功，也不覆盖已有真实错误。
// 取消优先标识为 REQUEST_CANCELLED，仍保留已捕获的错误原文。
func applyTerminalActivityError(log *model.ActivityLog, requestErr error, source, message string) {
	if errors.Is(requestErr, context.Canceled) {
		source = "REQUEST_CANCELLED"
		log.ErrorSource = &source
		if message == "" {
			message = "客户端取消了请求"
		}
	}
	if source != "" && (log.ErrorSource == nil || *log.ErrorSource == "") {
		log.ErrorSource = &source
	}
	if message != "" && (log.ErrorMessage == nil || *log.ErrorMessage == "") {
		log.ErrorMessage = &message
	}
}

// applyOfficialActivityAttribution 复用执行时捕获的身份，不在终态重新解析路由。
// 空串显式表示未知/已清除，防止前端合并同一请求时沿用上一账号的决策。
func applyOfficialActivityAttribution(log *model.ActivityLog, attribution model.SessionAttribution) {
	identity, _ := json.Marshal(map[string]string{
		"requested_model_id": attribution.RequestedModelID,
		"upstream_model_id":  attribution.UpstreamModelID,
		"response_model_id":  attribution.ResponseModelID,
	})
	identityJSON := string(identity)
	log.ModelIdentityJSON = &identityJSON
	log.RoutingStrategy = nonEmptyString(attribution.RoutingStrategy)

	var metadata map[string]any
	if log.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*log.ExtraMetadataJSON), &metadata)
	}
	if metadata == nil {
		metadata = make(map[string]any)
	}
	if _, ok := metadata["usage_complete"]; !ok {
		metadata["usage_complete"] = false
		metadata["usage_semantics_version"] = 1
		metadata["pricing_matched"] = false
		metadata["cost_lower_bound"] = true
	}
	metadata["requested_model_id"] = attribution.RequestedModelID
	metadata["upstream_model_id"] = attribution.UpstreamModelID
	metadata["response_model_id"] = attribution.ResponseModelID
	metadata["routing_strategy"] = attribution.RoutingStrategy
	metadata["decision_reason"] = attribution.DecisionReason
	delete(metadata, "relay_category")
	raw, _ := json.Marshal(metadata)
	metadataJSON := string(raw)
	log.ExtraMetadataJSON = &metadataJSON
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

// findHostOrActiveAccount 根据请求自带 Token 匹配宿主账号，未命中时回退到当前激活账号。
// 1:1 对齐 CMP AccountPoolManager.findAccountByToken（AccessToken -> IDToken -> JWT Email 解析）。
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

func (s *Server) findHostOrActiveAccount(incomingToken string, clientSourceOpt ...string) *model.AccountInfo {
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
		// 3. 若为 JWT，解码出 email 匹配（解决 Antigravity IDE / VS Code 换发 Token 后的账号归属）
		if jwtEmail := extractEmailFromJWT(incomingToken); jwtEmail != "" {
			for i := range accounts {
				if strings.EqualFold(accounts[i].Profile.Email, jwtEmail) {
					cp := accounts[i]
					return &cp
				}
			}
		}
	}

	// 4. 按客户端来源使用宿主真实活跃账号（IDE 与 App/CLI 账号可能不同）。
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

// findActiveAppAccount 返回 App 侧真实活跃账号（忽略宿主登录态）。
//
// 用于官方目录拉取等「以 App 账号数据为准」的控制面请求：
// IDE 与 App 同时登录时双方账号权限视角可能不同，目录内容须与 App 的
// syncOfficialModels 口径一致。找不到时返回 nil，由调用方自行回落。
func (s *Server) findActiveAppAccount() *model.AccountInfo {
	if s.accountStore == nil {
		return nil
	}
	accounts := s.accountStore.GetAccounts()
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
	return nil
}

// ensureAccountAccessToken 确保账号持有未过期的有效 AccessToken；过期或为空时用 RefreshToken 自动续期。
func (s *Server) ensureAccountAccessToken(acc *model.AccountInfo, forceRefresh bool) string {
	if acc == nil {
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
	var newToken string
	var expiresAt int64
	var err error
	if s.refreshAccessToken != nil {
		newToken, expiresAt, err = s.refreshAccessToken(refresh, acc, s.clientRegistry)
	} else {
		newToken, expiresAt, err = auth.GetDefaultOAuthManager().RefreshAccessToken(refresh, acc, s.clientRegistry)
	}
	if err != nil || strings.TrimSpace(newToken) == "" {
		if !forceRefresh && !isPlaceholder && access != "" {
			return access
		}
		return ""
	}
	acc.Tokens.AccessToken = newToken
	acc.Tokens.ExpiryTimestamp = expiresAt
	if s.accountStore != nil {
		_ = s.accountStore.UpdateTokens(acc.Profile.Email, acc.Tokens, "", "")
	}
	return newToken
}

// resolveUpstreamBearerToken 解析发往官方上游的最终 Bearer Token。
// 控制面请求（如 loadCodeAssist）在未强制刷新时优先保留宿主自带的合法 Token，防止被池内过期账号覆盖。
func (s *Server) resolveUpstreamBearerToken(
	finalAccount *model.AccountInfo,
	hostAccount *model.AccountInfo,
	incomingToken string,
	isAiChat bool,
	isRelayed bool,
	tokenRefreshed bool,
) string {
	if !isAiChat && !tokenRefreshed && incomingToken != "" {
		// 控制面请求：宿主自带的 Token 若确属本地已知账号且已过期，先原地刷新；否则原样放行。
		// （宿主 Token 未知时的兜底由 controlPlaneAuthTokens 的候选重试承担）
		if hostAccount != nil && strings.TrimSpace(hostAccount.Tokens.AccessToken) == incomingToken &&
			store.IsOAuthTokenExpired(hostAccount.Tokens) {
			if refreshed := s.ensureAccountAccessToken(hostAccount, true); refreshed != "" {
				return refreshed
			}
		}
		return incomingToken
	}
	if finalAccount == nil {
		return incomingToken
	}
	if tokenRefreshed || isAiChat || isRelayed || incomingToken == "" {
		if tok := s.ensureAccountAccessToken(finalAccount, false); tok != "" {
			return tok
		}
	}
	return incomingToken
}

// controlPlaneAuthTokens 返回控制面请求的鉴权候选（宿主 Token 优先，账号 Token 兜底）。
func (s *Server) controlPlaneAuthTokens(incomingToken string, account *model.AccountInfo) []string {
	tokens := make([]string, 0, 2)
	if t := strings.TrimSpace(incomingToken); t != "" {
		tokens = append(tokens, t)
	}
	if account != nil {
		if t := s.ensureAccountAccessToken(account, false); t != "" && !containsString(tokens, t) {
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

// recoverFromUnauthorized 刷新 401 凭据；allowAlternate=false 时绝不遍历其它账号。
// AI 池请求和单号直通由调用方分别执行选择器准入或保持同号。
func (s *Server) recoverFromUnauthorized(current *model.AccountInfo, allowAlternate ...bool) (*model.AccountInfo, bool) {
	if current != nil && strings.TrimSpace(current.Tokens.RefreshToken) != "" {
		cp := *current
		if tok := s.ensureAccountAccessToken(&cp, true); tok != "" {
			return &cp, true
		}
	}
	if (len(allowAlternate) > 0 && !allowAlternate[0]) || s.accountStore == nil {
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
		if tok := s.ensureAccountAccessToken(&cp, true); tok != "" {
			return &cp, true
		}
	}
	return nil, false
}

// resolveQuotaBadgeText 从账号配额快照中提取目标模型族的 5h 剩余百分比徽章。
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
	family := pool.ResolveModelFamily(modelID)
	_, fiveHour := pool.ExtractFamilyQuotaInfo(&snap, family)
	if fiveHour != nil {
		return fmt.Sprintf("5h %d%%", fiveHour.Percentage)
	}
	return ""
}

// handleOfficialCatalogRequest 处理 fetchAvailableModels 请求：透传拉取官方目录并注入 BYOK 自定义模型与压缩策略。
func (s *Server) handleOfficialCatalogRequest(w http.ResponseWriter, r *http.Request, cleanPath string) {
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		http.Error(w, "无法读取请求体: "+err.Error(), http.StatusRequestEntityTooLarge)
		return
	}

	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}

	upstreamBase := os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")
	if upstreamBase == "" {
		upstreamBase = "https://daily-cloudcode-pa.googleapis.com"
	}
	fullURL := strings.TrimRight(upstreamBase, "/") + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	hostAccount := s.findHostOrActiveAccount(incomingToken, DetectClientSource(r))
	tokenRefreshed := false

	// 目录拉取以 App 活跃账号为准：IDE 与 App 同时登录时，双方账号权限视角可能不同
	// （如 Argon 仅部分账号可见），目录内容必须与 App「模型管理」页的 syncOfficialModels 口径一致。
	// 找不到 App 活跃账号时才回落宿主匹配账号。
	catalogAccount := s.findActiveAppAccount()
	if catalogAccount == nil {
		catalogAccount = hostAccount
	}

	var respBody []byte
	var respStatus int
	for attempt := 0; attempt < 2; attempt++ {
		upstreamReq, buildErr := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(bodyBytes))
		if buildErr != nil {
			break
		}
		for k, vv := range r.Header {
			for _, v := range vv {
				upstreamReq.Header.Add(k, v)
			}
		}
		upstreamReq.Host = upstreamHostOf(fullURL)
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		upstreamReq.Header.Set("Accept-Encoding", "identity")
		upstreamReq.Header.Del("Content-Length")

		token := s.resolveUpstreamBearerToken(catalogAccount, catalogAccount, "", false, false, tokenRefreshed)
		if token == "" && incomingToken != "" {
			token = incomingToken
		}
		if token != "" {
			upstreamReq.Header.Set("Authorization", "Bearer "+token)
		}

		client := s.httpClient
		if s.clientRegistry != nil && catalogAccount != nil {
			client = s.clientRegistry.GetGatewayClient(catalogAccount)
		}
		if client == nil {
			client = s.buildHttpClient()
		}
		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			break
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		respStatus = resp.StatusCode
		respBody = data

		if respStatus == http.StatusUnauthorized && attempt == 0 {
			if refreshedAcc, ok := s.recoverFromUnauthorized(catalogAccount); ok {
				catalogAccount = refreshedAcc
				tokenRefreshed = true
				continue
			}
		}
		break
	}

	w.Header().Set("Content-Type", "application/json")
	if respStatus >= 200 && respStatus < 300 && len(respBody) > 0 {
		rawStr := string(respBody)
		s.mu.RLock()
		probe := s.catalogProbe
		s.mu.RUnlock()
		if probe != nil {
			// 1:1 对齐 CMP `OfficialPassthroughCatalogHandler`：代理只负责对下游客户端的目录过滤与
			// 自定义模型注入，不用禁用名单冲刷 Studio 业务层探针缓存，避免已禁用模型从模型管理页消失。
			// 仅在探针尚无数据时播种（冷启动）；已有数据时不覆盖——宿主（IDE）登录账号与 App 活跃账号的
			// 权限视角可能不同（如 Argon 仅部分账号可见），模型管理页目录一律以 App 账号的
			// syncOfficialModels 同步结果为准，避免被宿主账号的拉取结果冲掉。
			if !probe.HasData() {
				_ = probe.SetRawCatalog(rawStr, nil)
			}
		}
		if modified, modErr := catalog.BuildModifiedCatalog(rawStr, &cfg, s.actualPort); modErr == nil && modified != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(modified))
			return
		}
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}

	// 降级兜底：当上游非 2xx 时，若存在缓存的官方目录或已配置 BYOK 自定义模型，以 200 返回可用目录（1:1 对齐 CMP respondCatalogFallback）
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	cachedRaw := ""
	if probe != nil {
		cachedRaw = strings.TrimSpace(probe.RawBody())
	}
	if cachedRaw != "" {
		if modified, modErr := catalog.BuildModifiedCatalog(cachedRaw, &cfg, s.actualPort); modErr == nil && modified != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(modified))
			return
		}
	}
	if catalog.HasCustomModels(&cfg) {
		if fallback, fbErr := catalog.BuildFallbackCatalog(&cfg, true); fbErr == nil && fallback != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fallback))
			return
		}
	}
	if respStatus > 0 {
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}
	http.Error(w, "官方模型目录不可达", http.StatusBadGateway)
}

// selectRelayAccount 在账号遭遇限流/故障后挑选接力账号。
// 传入当前失败账号时，池会将其排除并返回下一个可用候选。
func (s *Server) selectRelayAccount(failed *model.AccountInfo, sessionID string, modelID string, clientSource string, hostAccount *model.AccountInfo, onDecision ...func(*model.AccountSelectionDecision)) (*model.AccountInfo, bool) {
	if s.accountPool == nil {
		return nil, false
	}
	dCtx := model.AccountDecisionContext{
		ModelID:      modelID,
		SessionID:    sessionID,
		ClientSource: clientSource,
	}
	if hostAccount != nil {
		dCtx.HostAccountEmail = hostAccount.Profile.Email
		dCtx.HostAccountID = hostAccount.ID
	}
	dCtx.ActiveHostIDs = s.resolveActiveHostIDs()
	if sessionID != "" {
		if parentID := host.GetDefaultParentSessionResolver().ResolveParentSessionID(sessionID); parentID != "" {
			dCtx.ParentSessionID = parentID
			dCtx.IsSubagent = true
		}
	}

	publishDecision := func(decision *model.AccountSelectionDecision) {
		for _, callback := range onDecision {
			if callback != nil {
				callback(decision)
			}
		}
	}
	if failed != nil {
		if decision, err := s.accountPool.SelectNextAfterFailure(context.Background(), failed.ID, dCtx); err == nil && decision != nil && decision.SelectedAccount != nil {
			publishDecision(decision)
			return decision.SelectedAccount, decision.IsRelayed
		}
		return nil, false
	}

	if decision, err := s.accountPool.SelectAccountWithContext(context.Background(), dCtx); err == nil && decision != nil && decision.SelectedAccount != nil {
		publishDecision(decision)
		return decision.SelectedAccount, decision.IsRelayed
	}
	return nil, false
}

func accountEmailOf(acc *model.AccountInfo) string {
	if acc == nil {
		return "官方直连"
	}
	return acc.Profile.Email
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

	targetURL, _ := url.Parse("https://daily-cloudcode-pa.googleapis.com")
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = cleanPath
		req.Host = targetURL.Host
		req.Header.Set("Host", targetURL.Host)
	}
	proxy.ServeHTTP(w, r)
}

// outgoingModelID 检查真正发出的请求，不将默认模型或配置别名当作 wire selector。
// 多个已知 selector 不一致时保留未知，避免在 URL 与 body 之间擅自选择。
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
	var root map[string]any
	if json.Unmarshal(body, &root) == nil {
		request, _ := root["request"].(map[string]any)
		for _, object := range []map[string]any{root, request} {
			for _, key := range []string{"model", "model_id", "requestedModel", "requested_model", "planModel", "plan_model"} {
				if value, ok := object[key].(string); ok {
					add(value)
				}
			}
		}
	}
	if index := strings.Index(path, "/models/"); index >= 0 {
		value := path[index+len("/models/"):]
		if colon := strings.IndexByte(value, ':'); colon >= 0 {
			value = value[:colon]
		}
		if !strings.Contains(value, "/") {
			add(value)
		}
	}
	if conflict {
		return ""
	}
	return selected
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
	var m struct {
		Model               string `json:"model"`
		ModelID             string `json:"model_id"`
		RequestedModel      string `json:"requestedModel"`
		RequestedModelUnder string `json:"requested_model"`
		PlanModel           string `json:"planModel"`
		PlanModelUnder      string `json:"plan_model"`
		Request             *struct {
			Model               string `json:"model"`
			ModelID             string `json:"model_id"`
			RequestedModel      string `json:"requestedModel"`
			RequestedModelUnder string `json:"requested_model"`
			PlanModel           string `json:"planModel"`
			PlanModelUnder      string `json:"plan_model"`
		} `json:"request"`
	}
	if len(bodyBytes) > 0 {
		_ = json.Unmarshal(bodyBytes, &m)
	}
	candidates := []string{
		m.Model,
		m.RequestedModel,
		m.RequestedModelUnder,
		m.PlanModel,
		m.PlanModelUnder,
		m.ModelID,
	}
	for _, candidate := range candidates {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	if m.Request != nil {
		reqCandidates := []string{
			m.Request.Model,
			m.Request.RequestedModel,
			m.Request.RequestedModelUnder,
			m.Request.PlanModel,
			m.Request.PlanModelUnder,
			m.Request.ModelID,
		}
		for _, candidate := range reqCandidates {
			if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
				return trimmed
			}
		}
	}
	if idx := strings.Index(path, "/models/"); idx != -1 {
		sub := path[idx+len("/models/"):]
		if colon := strings.Index(sub, ":"); colon != -1 {
			sub = sub[:colon]
		}
		if trimmed := strings.TrimPrefix(strings.TrimSpace(sub), "models/"); trimmed != "" {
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
