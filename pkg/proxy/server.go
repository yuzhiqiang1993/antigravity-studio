package proxy

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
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
	lifecycleMu         sync.Mutex // 串行化端口切换与启停，不阻塞处理请求时读取运行状态。
	catalogSyncMu       sync.Mutex
	syncOfficialCatalog func(context.Context) error

	mu                            sync.RWMutex
	configStore                   *store.ConfigStore
	accountStore                  *store.AccountStore
	activityStore                 *store.ActivityStore
	accountPool                   *pool.AccountPool
	inFlightRegistry              *inflight.Registry
	pricingCatalog                *store.PricingCatalog
	catalogProbe                  *catalog.Probe
	clientRegistry                *network.Registry
	hostActiveEmailProvider       func(clientSource string) string
	activeHostEmailsProvider      func() []string
	onObservedHostAccount         func(hostType model.HostType, email string)
	onObservedHostTraffic         func(hostType model.HostType)
	hostDirectPassthroughChecker  func(hostType model.HostType) bool
	tokenEmailResolver            func(ctx context.Context, accessToken string) (string, error)
	observedTokenEmails           hostTokenEmailCache
	observeCtx                    context.Context
	observeCancel                 context.CancelFunc
	clientSourceResolver          requestctx.ClientSourceResolver
	parentSessionResolver         func(sessionID string) string
	subagentIdentityResolver      func(sessionID string) model.SubagentIdentity
	quotaRefreshTrigger           func(accountID string, since time.Time)
	onOfficialCatalogUpdated      func(rawBody string, accountID string)
	customRuntimeModelReconciler  func(map[string]bool) error
	onOfficialHostBuildUpdated    func(version string, buildCL string)
	onUpstreamHealthSignal        func(signal UpstreamHealthSignal)
	officialCatalogHostProvider   func() model.HostType
	officialCatalogSourceProvider func() catalog.Source
	httpServer                    *http.Server
	httpClient                    *http.Client
	refreshAccessToken            func(context.Context, string, *model.AccountInfo, *network.Registry) (string, int64, error)
	actualPort                    int
	isRunning                     atomic.Bool
	lastTrafficNano               atomic.Int64
	onTrafficResumed              func()
	onEvent                       func(event model.TopologyEvent) // 拓扑图事件回调
	activeReqs                    atomic.Int64
	historyReplay                 codec.HistoryReplayCache
	responsesReasoning            codec.ResponsesReasoningCache
	promptStability               codec.PromptStabilityCache
	mainSessionModels             mainSessionModelTracker
	thoughtSignatures             geminiThoughtSignatureCache
	sessionCompressions           sessionCompressionTracker
	experimentsState              hostExperimentsTracker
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
	inFlight := inflight.NewRegistry()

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
	srv.lastTrafficNano.Store(time.Now().UnixNano())
	inFlight.SetQuotaResolver(func(accID, accEmail, modelName string) string {
		return srv.resolveQuotaBadgeText(accID, accEmail, modelName)
	})
	inFlight.SetContextLimitResolver(func(modelCandidates ...string) int64 {
		return srv.ResolveModelContextLimit(modelCandidates...)
	})
	inFlight.SetContextProfileResolver(func(modelCandidates ...string) requestctx.ModelContextProfile {
		return srv.ResolveModelContextProfile(modelCandidates...)
	})
	inFlight.SetClientSourceDetector(func(r *http.Request, sessionID string) string {
		return srv.detectClientSource(r, sessionID)
	})
	return srv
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

// Start 启动本地代理服务，目标端口不可用时最多顺延 20 个端口。
func (s *Server) Start(desiredPort int) (int, error) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.IsRunning() {
		return s.GetActualPort(), nil
	}
	if !model.ValidGoProxyPort(desiredPort) {
		desiredPort = model.DefaultGoProxyPort
	}
	return s.bindPort(desiredPort, nil)
}

// RebindPort 先预留端口，再持久化实际地址。任一步失败都保留旧监听。
func (s *Server) RebindPort(desiredPort int, persist func(int) error) (int, error) {
	if !model.ValidGoProxyPort(desiredPort) {
		return 0, fmt.Errorf("无效的代理端口: %d", desiredPort)
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	return s.bindPort(desiredPort, persist)
}

// 调用方持有 lifecycleMu。当前监听也可能是顺延区间内第一个可用端口。
func (s *Server) bindPort(desiredPort int, persist func(int) error) (int, error) {
	current := s.GetActualPort()
	var listener net.Listener
	var err error
	var boundPort int

	maxPort := min(desiredPort+20, 65535)

	for port := desiredPort; port <= maxPort; port++ {
		if port == current && s.IsRunning() {
			boundPort = port
			break
		}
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

	if boundPort == 0 {
		return 0, fmt.Errorf("无法绑定代理端口 (%d..%d): %w", desiredPort, maxPort, err)
	}
	if persist != nil {
		if err := persist(boundPort); err != nil {
			if listener != nil {
				_ = listener.Close()
			}
			return 0, err
		}
	}
	if listener == nil {
		return boundPort, nil
	}

	s.stopLocked()
	s.serve(listener, boundPort)
	if boundPort != desiredPort {
		log.Printf("⚠️ [ProxyServer] 默认代理端口 %d 已被外部占用，本地代理已自动顺延绑定至端口 %d", desiredPort, boundPort)
	} else {
		log.Printf("[ProxyServer] 本地代理启动成功，监听: 127.0.0.1:%d", boundPort)
	}
	return boundPort, nil
}

func (s *Server) serve(listener net.Listener, boundPort int) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
		Handler: s.securityMiddleware(mux),
		ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
			return requestctx.WithConnClientSourceCache(ctx)
		},
		ReadTimeout:  120 * time.Second,
		WriteTimeout: 600 * time.Second, // 适应长上下文思考模型的输出耗时
		IdleTimeout:  120 * time.Second,
	}

	if s.inFlightRegistry != nil {
		s.inFlightRegistry.Reopen()
	}
	s.isRunning.Store(true)

	go func(server *http.Server) {
		if serveErr := server.Serve(listener); serveErr != nil && serveErr != http.ErrServerClosed {
			log.Printf("[ProxyServer] 服务异常退出: %v", serveErr)
			s.mu.Lock()
			if s.httpServer == server {
				s.isRunning.Store(false)
				s.actualPort = 0
			}
			s.mu.Unlock()
		}
	}(s.httpServer)
}

// Stop 优雅关闭代理服务
func (s *Server) Stop() error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.stopLocked()
	return nil
}

func (s *Server) stopLocked() {
	s.mu.Lock()
	server := s.httpServer
	if server == nil {
		s.mu.Unlock()
		return
	}
	s.isRunning.Store(false)
	s.httpServer = nil
	if s.observeCancel != nil {
		s.observeCancel()
		s.observeCancel = nil
		s.observeCtx = nil
	}
	s.mu.Unlock()
	s.observedTokenEmails.clear()
	if s.inFlightRegistry != nil {
		s.inFlightRegistry.Close()
	}
	// Shutdown 会等待处理中的请求，不能占用它们读取依赖所需的 mu。
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
	s.mu.Lock()
	s.actualPort = 0
	s.mu.Unlock()
	s.historyReplay.Clear()
	s.responsesReasoning.Clear()
	s.promptStability.Clear()
	s.mainSessionModels.Clear()
	s.thoughtSignatures.Clear()
	requestctx.ClearSessionSourceCache()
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

// LastTrafficTime 返回网关最近一次收到非健康检查业务请求的时间。
func (s *Server) LastTrafficTime() time.Time {
	if s == nil {
		return time.Time{}
	}
	ns := s.lastTrafficNano.Load()
	if ns <= 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// SetOnTrafficResumed 注册代理从静默期恢复业务流量时的唤醒回调。
func (s *Server) SetOnTrafficResumed(cb func()) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onTrafficResumed = cb
	s.mu.Unlock()
}

func (s *Server) markBusinessTraffic(path string) {
	if s == nil || path == "/health" || path == "/healthz" {
		return
	}
	now := time.Now().UnixNano()
	prev := s.lastTrafficNano.Swap(now)
	if prev > 0 && time.Duration(now-prev) >= 5*time.Minute {
		s.mu.RLock()
		cb := s.onTrafficResumed
		s.mu.RUnlock()
		if cb != nil {
			cb()
		}
	}
}
