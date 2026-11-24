package service

import (
	"context"
	"sync"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/usage"
)

// StudioService 面向前端暴露的统一应用服务（MyGo 自动生成前端 TypeScript 绑定）。
// 仅保留门面级别的依赖句柄与子协调器组合，内部状态锁与生命周期全部下沉至各领域子协调器。
type StudioService struct {
	mu          sync.RWMutex // 仅保护桌面主窗口与宿主桥接句柄。
	mainWindow  *mygo.Window
	desktopHost DesktopHostBridge

	// 外部注入的核心存储与基础组件（装配后只读）。
	paths                 *store.AppDataPaths
	configStore           *store.ConfigStore
	accountStore          *store.AccountStore
	activityStore         *store.ActivityStore
	accountPool           *pool.AccountPool
	proxyServer           *proxy.Server
	hostManager           *host.HostManager
	cdpManager            *host.CDPManager
	eventBus              *EventBus
	catalogProbe          *catalog.Probe
	quotaService          *QuotaService
	clientRegistry        *network.Registry
	hostAccountSync       *host.HostAccountSyncService
	claudeScreening       *auth.ClaudeScreeningService
	accountWake           *auth.AccountWakeRunner
	quotaPoller           *quota.QuotaPoller
	usageRepo                *usage.UsageRepository
	parentSessionResolver    func(string) string
	subagentIdentityResolver func(string) model.SubagentIdentity

	// 领域子协调器（值嵌入保证零值安全，各持独立细粒度锁）。
	lifecycle      serviceLifecycle
	pricing        pricingCoordinator
	catalogState   officialCatalogCoordinator
	upstreamHealth upstreamHealthMonitor
	hostSup        hostSupervisor
	hud           composerHUDCoordinator
	sessionMgr    sessionCoordinator
	overviewStats overviewStatsCache
	updater       *updateManager

	// sessionRootsOverride 仅供测试注入沙箱会话根目录。
	sessionRootsOverride []sessionRoot
}

// StudioServiceDependencies 注入需与应用其他组件共享的进程级依赖。
type StudioServiceDependencies struct {
	Paths                 *store.AppDataPaths
	EventBus              *EventBus
	PricingCatalog        *store.PricingCatalog
	ParentSessionResolver    func(string) string
	SubagentIdentityResolver func(string) model.SubagentIdentity
	CDPManager               *host.CDPManager
	DesktopHost           DesktopHostBridge
}

// NewStudioService 创建 StudioService 统一外观实例。
// paths 保留用于兼容已有调用；新代码应使用 NewStudioServiceWithDependencies 注入共享依赖。
func NewStudioService(
	configStore *store.ConfigStore,
	accountStore *store.AccountStore,
	activityStore *store.ActivityStore,
	accountPool *pool.AccountPool,
	proxyServer *proxy.Server,
	paths ...*store.AppDataPaths,
) *StudioService {
	deps := StudioServiceDependencies{}
	if len(paths) > 0 {
		deps.Paths = paths[0]
	}
	return NewStudioServiceWithDependencies(configStore, accountStore, activityStore, accountPool, proxyServer, deps)
}

func initStudioHostAndUsage(
	p *store.AppDataPaths,
	eventBus *EventBus,
	configStore *store.ConfigStore,
	activityStore *store.ActivityStore,
	accountPool *pool.AccountPool,
	proxyServer *proxy.Server,
	deps StudioServiceDependencies,
) (*network.Registry, *host.HostManager, *host.CDPManager, *store.PricingCatalog, *usage.UsageRepository, func(string) string, func(string) model.SubagentIdentity) {
	clientRegistry := network.NewRegistry()
	if configStore != nil {
		// 全局出站代理按请求动态选路：设置页保存后无需重启或重建连接池即可生效。
		clientRegistry.SetOutboundProxyProvider(configStore.GetOutboundProxy)
	}
	if proxyServer != nil {
		clientRegistry.SetGatewayPortProvider(proxyServer.GetActualPort)
	}
	auth.GetDefaultOAuthManager().SetClientRegistry(clientRegistry)
	hostManager := newStudioHostManager(eventBus, clientRegistry)

	pricingCatalog := deps.PricingCatalog
	if pricingCatalog == nil && proxyServer != nil {
		pricingCatalog = proxyServer.GetPricingCatalog()
	}

	var usageRepo *usage.UsageRepository
	if pricingCatalog != nil {
		usageRepo = usage.NewUsageRepository(p, pricingCatalog)
		if activityStore != nil && activityStore.DB() != nil {
			usageRepo.SetActivityStore(activityStore)
		}
	}

	if accountPool != nil && configStore != nil {
		if strategy := configStore.Get().AccountPoolRelayConfig.Strategy; strategy != "" {
			accountPool.SetStrategy(strategy)
		}
	}

	resolver := deps.ParentSessionResolver
	identityResolver := deps.SubagentIdentityResolver
	if resolver == nil {
		defaultRes := host.GetDefaultParentSessionResolver()
		resolver = defaultRes.ResolveParentSessionID
		if identityResolver == nil {
			identityResolver = defaultRes.ResolveSubagentIdentity
		}
	}

	cdpManager := deps.CDPManager
	if cdpManager == nil {
		cdpManager = host.NewCDPManager()
	}
	cdpManager.SetHostManager(hostManager)
	if configStore != nil {
		cfg := configStore.Get()
		cdpManager.SetCustomPaths(cfg.CustomHostPaths)
		cdpManager.SetAutoInjectionEnabled(model.NormalizeComposerHUDConfig(cfg.ComposerHUD).AutoInject)
		cdpManager.SetHUDLanguage(cfg.Language)
	}
	return clientRegistry, hostManager, cdpManager, pricingCatalog, usageRepo, resolver, identityResolver
}

// NewStudioServiceWithDependencies 创建仅完成依赖装配、不启动后台任务的服务。
func NewStudioServiceWithDependencies(
	configStore *store.ConfigStore,
	accountStore *store.AccountStore,
	activityStore *store.ActivityStore,
	accountPool *pool.AccountPool,
	proxyServer *proxy.Server,
	deps StudioServiceDependencies,
) *StudioService {
	p := deps.Paths
	if p == nil {
		p = store.NewAppDataPaths()
	}
	eventBus := deps.EventBus
	if eventBus == nil {
		eventBus = NewEventBus()
	}

	clientRegistry, hostManager, cdpManager, pricingCatalog, usageRepo, resolver, identityResolver := initStudioHostAndUsage(
		p, eventBus, configStore, activityStore, accountPool, proxyServer, deps,
	)

	// 先实例化门面对象，再完成跨组件回调连线，避免 var svc + atomic.Pointer 循环回指。
	svc := &StudioService{
		configStore:           configStore,
		accountStore:          accountStore,
		activityStore:         activityStore,
		accountPool:           accountPool,
		proxyServer:           proxyServer,
		hostManager:           hostManager,
		cdpManager:            cdpManager,
		eventBus:              eventBus,
		paths:                 p,
		clientRegistry:        clientRegistry,
		usageRepo:             usageRepo,
		desktopHost:           deps.DesktopHost,
		updater:               newUpdateManager(clientRegistry.GlobalTransport()),
		parentSessionResolver:    resolver,
		subagentIdentityResolver: identityResolver,
		pricing:               pricingCoordinator{catalog: pricingCatalog},
		lifecycle:             serviceLifecycle{prunerStopCh: make(chan struct{}), closeDone: make(chan struct{})},
		hud: composerHUDCoordinator{
			autoWakeCh: make(chan struct{}, 1),
			pushCh:     make(chan string, 16),
		},
	}

	wireAccountServices(svc)
	cdpManager.SetBridgeHandler(func(ctx context.Context, hostType model.HostType, targetID, payloadJSON string) (string, error) {
		return handleCDPBridgeRequest(svc, ctx, hostType, targetID, payloadJSON)
	})
	wireTopologyEvents(svc)
	wireProxyRouting(svc)
	wireHostAccountProviders(svc)
	initializeProxyCatalog(svc)
	network.SetDefaultCloudCodeUserAgentProvider(func() string {
		return resolveOfficialCloudCodeUserAgent(svc)
	})
	svc.enforceRelayAccountCountGuard()
	return svc
}

func newStudioHostManager(eventBus *EventBus, clientRegistry *network.Registry) *host.HostManager {
	var hostManager *host.HostManager
	hostManager = host.NewHostManager(func(hostKey string, info model.HostVersionInfo) {
		if eventBus == nil || hostManager == nil {
			return
		}
		hostManager.InvalidateDetectCache()
		// 后台版本检查完成仅作为轻量通知（不携带 IntegrationState），
		// 由前端 resolveHostIntegrationState 识别并回源 fetchHosts 同步完整版本与更新状态。
		eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType: model.HostType(hostKey),
			Name:     hostKey,
		})
	})
	hostManager.GetVersionChecker().SetHTTPTransport(clientRegistry.GlobalTransport())
	return hostManager
}
