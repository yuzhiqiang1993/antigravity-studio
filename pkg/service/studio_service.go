package service

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/hostroute"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/sessionstate"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/updatemgr"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/syncvault"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/usage"
)

// StudioService 面向前端暴露的统一应用服务（MyGo 自动生成前端 TypeScript 绑定）。
// 仅保留门面级别的依赖句柄与子协调器组合，内部状态锁与生命周期全部下沉至各领域子协调器。
type StudioService struct {
	mu          sync.RWMutex // 仅保护桌面主窗口与宿主桥接句柄。
	mainWindow  *mygo.Window
	desktopHost DesktopHostBridge

	// 外部注入的核心存储与基础组件（装配后只读）。
	paths                    *store.AppDataPaths
	configStore              *store.ConfigStore
	accountStore             *store.AccountStore
	activityStore            *store.ActivityStore
	accountPool              *pool.AccountPool
	proxyServer              *proxy.Server
	hostManager              *host.HostManager
	cdpManager               *cdp.CDPManager
	processManager           *host.ProcessManager
	ownershipStore           *ownership.HostOwnershipStore
	vsCodeSessionHelper      *host.VsCodeSessionStorageHelper
	portHostTracker          *host.PortHostTracker
	oauthManager             *auth.OAuthFlowManager
	userAgentProvider        func() string
	eventBus                 *EventBus
	catalogProbe             *catalog.Probe
	quotaService             *QuotaService
	clientRegistry           *network.Registry
	antigravityRegions       network.AntigravityRegionCache
	hostAccountSync          *account.HostAccountSyncService
	claudeScreening          *auth.ClaudeScreeningService
	accountWake              *auth.AccountWakeRunner
	quotaPoller              *quota.QuotaPoller
	usageRepo                *usage.UsageRepository
	parentSessionResolver    func(string) string
	subagentIdentityResolver func(string) model.SubagentIdentity

	// 领域子协调器（值嵌入保证零值安全，各持独立细粒度锁）。
	lifecycle      serviceLifecycle
	nodeChecks     nodeCheckCoordinator
	pricing        pricingCoordinator
	catalogState   officialCatalogCoordinator
	upstreamHealth upstreamHealthMonitor
	hostSup        hostroute.HostSupervisor
	hostRoutes     hostroute.RuntimeRouteTracker
	hud            hud.Coordinator
	optimizeGuard  officialOptimizeGuard
	sessionMgr     sessionstate.SessionCoordinator
	overviewStats  overviewStatsCache
	updater        *updatemgr.Manager
	syncCoord      syncCoordinator
	controlOAuth   controlOAuthCoordinator

	// sessionRootsOverride 仅供测试注入沙箱会话根目录。
	sessionRootsOverride []sessionRoot
}

// StudioServiceDependencies 注入需与应用其他组件共享的进程级依赖。
type StudioServiceDependencies struct {
	Paths                    *store.AppDataPaths
	EventBus                 *EventBus
	PricingCatalog           *store.PricingCatalog
	ParentSessionResolver    func(string) string
	SubagentIdentityResolver func(string) model.SubagentIdentity
	CDPManager               *cdp.CDPManager
	OAuthManager             *auth.OAuthFlowManager
	ProcessManager           *host.ProcessManager
	OwnershipStore           *ownership.HostOwnershipStore
	VsCodeSessionHelper      *host.VsCodeSessionStorageHelper
	PortHostTracker          *host.PortHostTracker
	DesktopHost              DesktopHostBridge
}

func (s *StudioService) oauthFlowManager() *auth.OAuthFlowManager {
	if s != nil && s.oauthManager != nil {
		return s.oauthManager
	}
	return auth.GetDefaultOAuthManager()
}

func (s *StudioService) processMgr() *host.ProcessManager {
	if s != nil && s.processManager != nil {
		return s.processManager
	}
	return host.DefaultProcessManager
}

func (s *StudioService) ownership() *ownership.HostOwnershipStore {
	if s != nil && s.ownershipStore != nil {
		return s.ownershipStore
	}
	return ownership.GetDefaultOwnershipStore()
}

func (s *StudioService) vsCodeHelper() *host.VsCodeSessionStorageHelper {
	if s != nil && s.vsCodeSessionHelper != nil {
		return s.vsCodeSessionHelper
	}
	return host.GetDefaultVsCodeSessionHelper()
}

func (s *StudioService) portTracker() *host.PortHostTracker {
	if s != nil && s.portHostTracker != nil {
		return s.portHostTracker
	}
	return host.GetDefaultPortHostTracker()
}

func (s *StudioService) officialUserAgentProvider() string {
	if s != nil && s.userAgentProvider != nil {
		return s.userAgentProvider()
	}
	return resolveOfficialCloudCodeUserAgent(s)
}

// RegisterProcessDefaultUserAgentProvider 由应用组合根在启动与退出时设置/清空进程级宿主 User-Agent 兜底。
func RegisterProcessDefaultUserAgentProvider(s *StudioService) {
	if s == nil {
		network.SetDefaultCloudCodeUserAgentProvider(nil)
		return
	}
	network.SetDefaultCloudCodeUserAgentProvider(s.officialUserAgentProvider)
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
) (*network.Registry, *host.HostManager, *cdp.CDPManager, *store.PricingCatalog, *usage.UsageRepository, func(string) string, func(string) model.SubagentIdentity) {
	clientRegistry := network.NewRegistry()
	if configStore != nil {
		// 全局出站代理按请求动态选路：设置页保存后无需重启或重建连接池即可生效。
		clientRegistry.SetOutboundProxyProvider(configStore.GetOutboundProxy)
	}
	if proxyServer != nil {
		clientRegistry.SetGatewayPortProvider(proxyServer.GetActualPort)
	}
	hostManager := newStudioHostManager(eventBus, clientRegistry)
	ownershipStore := deps.OwnershipStore
	if ownershipStore == nil {
		ownershipStore = ownership.GetDefaultOwnershipStore()
	}
	hostManager.SetOwnershipStore(ownershipStore)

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
		defaultRes := host.NewParentSessionResolver("")
		resolver = defaultRes.ResolveParentSessionID
		if identityResolver == nil {
			identityResolver = defaultRes.ResolveSubagentIdentity
		}
	}

	cdpManager := deps.CDPManager
	if cdpManager == nil {
		cdpManager = cdp.NewCDPManager(host.ComposerHUDJS)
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

	ownershipStore := deps.OwnershipStore
	if ownershipStore == nil {
		ownershipStore = ownership.GetDefaultOwnershipStore()
	}
	processManager := deps.ProcessManager
	if processManager == nil {
		processManager = host.NewProcessManager(ownershipStore)
	}
	syncHostLaunchConfig(processManager, configStore)
	vsCodeHelper := deps.VsCodeSessionHelper
	if vsCodeHelper == nil {
		vsCodeHelper = host.NewVsCodeSessionStorageHelper()
	}
	portTracker := deps.PortHostTracker
	if portTracker == nil {
		portTracker = host.NewPortHostTracker()
	}

	// 先实例化门面对象，再完成跨组件回调连线，避免 var svc + atomic.Pointer 循环回指。
	svc := &StudioService{
		configStore:              configStore,
		accountStore:             accountStore,
		activityStore:            activityStore,
		accountPool:              accountPool,
		proxyServer:              proxyServer,
		hostManager:              hostManager,
		cdpManager:               cdpManager,
		processManager:           processManager,
		ownershipStore:           ownershipStore,
		vsCodeSessionHelper:      vsCodeHelper,
		portHostTracker:          portTracker,
		eventBus:                 eventBus,
		paths:                    p,
		clientRegistry:           clientRegistry,
		usageRepo:                usageRepo,
		desktopHost:              deps.DesktopHost,
		updater:                  updatemgr.NewManager(clientRegistry.GlobalTransport()),
		parentSessionResolver:    resolver,
		subagentIdentityResolver: identityResolver,
		pricing:                  pricingCoordinator{catalog: pricingCatalog},
		lifecycle:                serviceLifecycle{closeDone: make(chan struct{})},
		hud:                      *hud.NewCoordinator(),
		syncCoord: syncCoordinator{
			store: syncvault.NewLocalStore(syncvault.LocalStorePaths{
				RootDir:     p.RootDir(),
				ConfigPath:  p.SyncVaultConfigFile(),
				SecretsPath: p.SyncVaultSecretsFile(),
				StatePath:   p.SyncStateFile(),
				BackupsDir:  p.SyncBackupsDir(),
			}, store.WriteFileAtomically),
		},
	}
	svc.userAgentProvider = func() string { return resolveOfficialCloudCodeUserAgent(svc) }
	svc.hostRoutes.Init(p.HostGatewayRoutesFile(), ownershipStore)
	if deps.OAuthManager != nil {
		svc.oauthManager = deps.OAuthManager
	} else {
		svc.oauthManager = auth.NewOAuthFlowManager(clientRegistry, svc.userAgentProvider)
	}

	wireAccountServices(svc)
	cdpManager.SetBridgeHandler(func(ctx context.Context, hostType model.HostType, targetID, payloadJSON string) (string, error) {
		return handleCDPBridgeRequest(svc, ctx, hostType, targetID, payloadJSON)
	})
	wireTopologyEvents(svc)
	wireProxyRouting(svc)
	wireHostAccountProviders(svc)
	initializeProxyCatalog(svc)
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

func (s *StudioService) hudDeps() *hud.Deps {
	if s == nil {
		return &hud.Deps{}
	}
	return &hud.Deps{
		HUD:                     &s.hud,
		ActivityStore:           s.activityStore,
		ProxyServer:             s.proxyServer,
		ConfigStore:             s.configStore,
		AccountStore:            s.accountStore,
		CDPManager:              s.cdpManager,
		CatalogProbe:            s.catalogProbe,
		Paths:                   s.paths,
		HostSup:                 &s.hostSup,
		HostManager:             s.hostManager,
		HostAccountSync:         s.hostAccountSync,
		Pricing:                 &s.pricing,
		ParentSessionResolver:   s.parentSessionResolver,
		HasSessionRootsOverride: len(s.sessionRootsOverride) > 0,
		SessionRootsList: func() []hud.SessionRoot {
			src := sessionRoots(s)
			out := make([]hud.SessionRoot, len(src))
			for i, r := range src {
				out[i] = hud.SessionRoot{SourceType: r.sourceType, RootDir: r.rootDir}
			}
			return out
		},
		OpContext:           s.operationContext,
		GoTracked:           s.lifecycle.goTracked,
		TriggerQuotaRefresh: func(id string, since time.Time) { refreshAccountQuotaAsync(s, id, since) },
		SkipAutoBackground:  shouldSkipAutoBackgroundTasks,
	}
}
