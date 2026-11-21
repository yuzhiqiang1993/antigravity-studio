package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var reqCounter atomic.Int64

type Server struct {
	catalogSyncMu       sync.Mutex
	syncOfficialCatalog func(context.Context) error

	mu                            sync.RWMutex
	configStore                   *store.ConfigStore
	accountStore                  *store.AccountStore
	activityStore                 *store.ActivityStore
	accountPool                   *pool.AccountPool
	inFlightRegistry              *InFlightRegistry
	pricingCatalog                *store.PricingCatalog
	catalogProbe                  *catalog.Probe
	clientRegistry                *network.Registry
	hostActiveEmailProvider       func(clientSource string) string
	activeHostEmailsProvider      func() []string
	parentSessionResolver         func(sessionID string) string
	quotaRefreshTrigger           func(accountID string, since time.Time)
	onOfficialCatalogUpdated      func(rawBody string, accountID string)
	onOfficialHostBuildUpdated    func(version string, buildCL string)
	officialCatalogHostProvider   func() model.HostType
	officialCatalogSourceProvider func() catalog.Source
	listener                      net.Listener
	httpServer                    *http.Server
	httpClient                    *http.Client
	refreshAccessToken            func(context.Context, string, *model.AccountInfo, *network.Registry) (string, int64, error)
	actualPort                    int
	isRunning                     atomic.Bool
	onEvent                       func(event model.TopologyEvent) // 拓扑图事件回调
	activeReqs                    atomic.Int64
	historyReplay                 historyReplayCache
	mainSessionModels             mainSessionModelTracker
	thoughtSignatures             geminiThoughtSignatureCache
	sessionCompressions           sessionCompressionTracker
	unsupportedBYOKParams         sync.Map
	largeBodySem                  chan struct{}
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
		largeBodySem:     make(chan struct{}, maxConcurrentLargeBodies),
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

// TokenRefresherFunc 定义上游 OAuth Access Token 续签回调，由组合根注入（解耦 pkg/proxy 与 pkg/auth）。
type TokenRefresherFunc func(ctx context.Context, refreshToken string, account *model.AccountInfo, clientRegistry *network.Registry) (string, int64, error)

// SetTokenRefresher 注入上游 OAuth 令牌续签器。
func (s *Server) SetTokenRefresher(fn TokenRefresherFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshAccessToken = fn
}

// SetClientSourceResolver 注入宿主来源探测器（VS Code 会话判定与本地端口反查）。
func (s *Server) SetClientSourceResolver(resolver ClientSourceResolver) {
	SetDefaultClientSourceResolver(resolver)
}

// SetParentSessionResolver 注入宿主层父会话解析器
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

// SetOfficialCatalogSync 注入所选账号目录的冷启动同步；宿主请求不得自行另取其他账号目录。
func (s *Server) SetOfficialCatalogSync(syncCatalog func(context.Context) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncOfficialCatalog = syncCatalog
}

// SetOfficialCatalogSourceProvider enables the Studio-owned catalog for relayed host requests.
func (s *Server) SetOfficialCatalogSourceProvider(provider func() catalog.Source) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.officialCatalogSourceProvider = provider
}

func (s *Server) officialCatalogSource() (catalog.Source, bool) {
	s.mu.RLock()
	provider := s.officialCatalogSourceProvider
	s.mu.RUnlock()
	if provider == nil {
		return catalog.Source{}, false
	}
	return provider(), true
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

// buildHttpClientWithRegistry 构造无账号上下文时的上游客户端（官方目录拉取等控制面链路）。
//
// 出站代理选路统一由 network.Registry 的动态 Proxy 函数负责：优先复用注册表
// 注入的全局客户端，保证用户在设置页保存的出站代理对控制面同样生效；
// 注册表缺失时（测试或极简装配）回退到仅遵循环境代理的独立连接池。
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

	maxPort := min(desiredPort+20, 65535)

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
const (
	maxRequestBodyBytes      = 256 << 20
	largeBodyThresholdBytes  = 32 << 20
	maxConcurrentLargeBodies = 2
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
