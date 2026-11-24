package proxy

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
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

// UpstreamHealthSignal 描述代理转发过程中观测到的上游节点与官方目录健康信号。
type UpstreamHealthSignal struct {
	Healthy       bool
	Kind          model.UpstreamHealthKind
	Source        string
	Message       string
	ExpectedCount int
	ObservedCount int
	GlobalRoute   bool
}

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
	onObservedHostAccount         func(hostType model.HostType, email string)
	tokenEmailResolver            func(ctx context.Context, accessToken string) (string, error)
	observedTokenEmails           hostTokenEmailCache
	observeCtx                    context.Context
	observeCancel                 context.CancelFunc
	parentSessionResolver         func(sessionID string) string
	subagentIdentityResolver      func(sessionID string) model.SubagentIdentity
	quotaRefreshTrigger           func(accountID string, since time.Time)
	onOfficialCatalogUpdated      func(rawBody string, accountID string)
	onOfficialHostBuildUpdated    func(version string, buildCL string)
	onUpstreamHealthSignal        func(signal UpstreamHealthSignal)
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
		cfg = s.configStore.ReadOnlySnapshot()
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

// SetSubagentIdentityResolver 注入宿主层子代理身份解析器（同时解析根父会话、TypeName 与 Role）。
func (s *Server) SetSubagentIdentityResolver(resolver func(string) model.SubagentIdentity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subagentIdentityResolver = resolver
}

func (s *Server) resolveSubagentIdentity(sessionID string) model.SubagentIdentity {
	s.mu.RLock()
	idResolver := s.subagentIdentityResolver
	s.mu.RUnlock()
	if idResolver != nil {
		if ident := idResolver(sessionID); ident.IsSubagent || ident.ParentSessionID != "" {
			if ident.ParentSessionID == "" {
				ident.ParentSessionID = resolveGlobalParentSession(sessionID)
			}
			if ident.RoleBucket == "" {
				ident.RoleBucket = model.ClassifySubagentRoleBucket(ident.TypeName, ident.Role)
			}
			return ident
		}
	}
	parentID := s.resolveParentSessionID(sessionID)
	if parentID == "" {
		return model.SubagentIdentity{}
	}
	return model.SubagentIdentity{
		IsSubagent:      true,
		ParentSessionID: parentID,
	}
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

// SetOnUpstreamHealthSignal 注入上游节点健康信号观测回调（只读通知，不阻塞请求）。
func (s *Server) SetOnUpstreamHealthSignal(callback func(signal UpstreamHealthSignal)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onUpstreamHealthSignal = callback
}

func (s *Server) emitUpstreamHealthSignal(signal UpstreamHealthSignal) {
	if s == nil {
		return
	}
	s.mu.RLock()
	cb := s.onUpstreamHealthSignal
	s.mu.RUnlock()
	if cb != nil {
		cb(signal)
	}
}

func (s *Server) usesGlobalOutboundRoute(account *model.AccountInfo) bool {
	if account == nil || account.ProxyConfig == nil {
		return true
	}
	return !network.IsValidProxyConfig(*account.ProxyConfig)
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

func (s *Server) observeIncomingCloudCodeUserAgent(r *http.Request, knownClientSource ...string) {
	if r == nil {
		return
	}
	ua := r.UserAgent()
	subclient, canAdvance := network.CanAdvanceOfficialHostUserAgent(ua)
	if !canAdvance {
		return
	}
	var detectedHost model.HostType
	if subclient == "cli" {
		detectedHost = model.HostTypeCLI
	} else {
		clientSource := ""
		if len(knownClientSource) > 0 {
			clientSource = strings.TrimSpace(knownClientSource[0])
		}
		if clientSource == "" {
			clientSource = DetectClientSource(r)
		}
		detectedHost = model.NormalizeOfficialCatalogHostType(clientSource)
	}
	hostKey, profile, changed := network.ObserveCloudCodeUserAgentForHost(detectedHost, ua)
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
	s.observeCtx, s.observeCancel = context.WithCancel(context.Background())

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
		IdleTimeout:  120 * time.Second,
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
	if s.observeCancel != nil {
		s.observeCancel()
		s.observeCancel = nil
		s.observeCtx = nil
	}
	s.observedTokenEmails.clear()
	if s.inFlightRegistry != nil {
		s.inFlightRegistry.Close()
	}
	if s.httpServer != nil {
		_ = s.httpServer.Shutdown(ctx)
	}
	s.historyReplay.Clear()
	s.mainSessionModels.Clear()
	s.thoughtSignatures.Clear()
	sessionSourceCache.Clear()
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
