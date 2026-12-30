package service

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/accountmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/assistance"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/browsermgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/controlplane"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/desktop"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostops"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/netops"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/nodechecks"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/providers"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/reports"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessions"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessionstate"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/settings"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/syncmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/thememgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/updatemgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// StudioService 为原生界面和本地控制面提供统一的应用服务。
// 仅保留门面级别的依赖句柄与子协调器组合，内部状态锁与生命周期全部下沉至各领域子协调器。
type StudioService struct {
	automaticTasks bool
	mu             sync.RWMutex // 仅保护桌面主窗口与宿主桥接句柄。
	mainWindow     *mygo.Window
	desktopHost    DesktopHostBridge

	// 外部注入的核心存储与基础组件（装配后只读）。
	identities          *store.OfficialIdentityRegistry
	systemCredentials   *account.SystemCredentials
	paths               *store.AppDataPaths
	configStore         *store.ConfigStore
	accountStore        *store.AccountStore
	activityStore       *store.ActivityStore
	accountPool         *pool.AccountPool
	proxyServer         *proxy.Server
	hostManager         *host.HostManager
	cdpManager          *cdp.CDPManager
	processManager      *host.ProcessManager
	ownershipStore      *ownership.HostOwnershipStore
	vsCodeSessionHelper *host.VsCodeSessionStorageHelper
	portHostTracker     *host.PortHostTracker
	oauthManager        *auth.OAuthFlowManager
	userAgentProvider   func() string
	eventBus            *EventBus
	catalogProbe        *catalog.Probe
	quotaService        *quotas.Service
	clientRegistry      *network.Registry
	antigravityRegions  network.AntigravityRegionCache
	hostAccountSync     *account.HostAccountSyncService
	claudeScreening     *auth.ClaudeScreeningService
	accountWake         *auth.AccountWakeRunner
	quotaPoller         *quota.QuotaPoller

	parentSessionResolver    func(string) string
	subagentIdentityResolver func(string) model.SubagentIdentity

	// 领域子协调器（值嵌入保证零值安全，各持独立细粒度锁）。
	lifecycle       lifecycle.Group
	nodeChecks      nodechecks.Coordinator
	pricing         pricebook.Coordinator
	listings        providers.Listings
	officialCatalog catalogmgr.State
	hostSup         hostroute.HostSupervisor
	hostRoutes      hostroute.RuntimeRouteTracker
	hud             hud.Coordinator
	octopusTheme    thememgr.OctopusTheme
	optimizeGuard   assistance.OptimizeGuard
	sessionMgr      sessionstate.SessionCoordinator
	reports         reports.State
	updater         *updatemgr.Manager
	syncCoord       syncmgr.Coordinator
	controlOAuth    controlplane.OAuthState
	browserCoord    browsermgr.Coordinator

	// 构造期一次性预装配的无状态子服务句柄（兼容单测零值结构体惰性回退）。
	desktopSvc   *desktop.Service
	browserSvc   *browsermgr.Service
	themeSvc     *thememgr.Service
	hostEnvSvc   *hostroute.Environment
	relaySvc     *relay.Coordinator
	upstreamSvc  *catalogmgr.Service
	accountsSvc  *accountmgr.Service
	providersSvc *providers.Service
	netOpsSvc    *netops.Service
	hostsSvc     *hostops.Service
	settingsSvc  *settings.Service
	controlSvc   *controlplane.Service
	assistSvc    *assistance.Service
	composerSvc  *hud.Bridge
	usageSvc     *reports.Usage
	overviewSvc  *reports.Overview

	// sessionRootsOverride 仅供测试注入沙箱会话根目录。
	sessionRootsOverride []session.Root
}

// StudioServiceDependencies 注入需与应用其他组件共享的进程级依赖。
type StudioServiceDependencies struct {
	AutomaticTasks           bool
	Identities               *store.OfficialIdentityRegistry
	SystemCredentialStore    account.SystemCredentialStore
	ClientRegistry           *network.Registry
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

// NewStudioClients 为一个桌面实例创建共享账号网络和 OAuth 会话。
func NewStudioClients() (*network.Registry, *auth.OAuthFlowManager) {
	clients := network.NewRegistry()
	return clients, auth.NewOAuthFlowManager(clients)
}

func (s *StudioService) officialUserAgentProvider() string {
	if s != nil && s.userAgentProvider != nil {
		return s.userAgentProvider()
	}
	return s.hostEnv().UserAgent()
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

func initStudioHost(
	eventBus *EventBus, configStore *store.ConfigStore, accountPool *pool.AccountPool,
	proxyServer *proxy.Server, deps StudioServiceDependencies,
) (*network.Registry, *host.HostManager, *cdp.CDPManager, *store.PricingCatalog, func(string) string, func(string) model.SubagentIdentity) {
	clientRegistry := deps.ClientRegistry
	if configStore != nil {
		// 全局出站代理按请求动态选路：设置页保存后无需重启或重建连接池即可生效。
		clientRegistry.SetOutboundProxyProvider(configStore.GetOutboundProxy)
	}
	if proxyServer != nil {
		clientRegistry.SetGatewayPortProvider(proxyServer.GetActualPort)
	}
	hostManager := newStudioHostManager(eventBus, clientRegistry, deps.OwnershipStore)
	if deps.AutomaticTasks {
		hostManager.EnableSystemProbes()
	}

	pricingCatalog := deps.PricingCatalog
	if pricingCatalog == nil && proxyServer != nil {
		pricingCatalog = proxyServer.GetPricingCatalog()
	}

	if accountPool != nil && configStore != nil {
		if strategy := configStore.ReadOnlySnapshot().AccountPoolRelayConfig.Strategy; strategy != "" {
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
		cfg := configStore.ReadOnlySnapshot()
		cdpManager.SetCustomPaths(cfg.CustomHostPaths)
		cdpManager.SetAutoInjectionEnabled(model.NormalizeComposerHUDConfig(cfg.ComposerHUD).AutoInject)
		cdpManager.SetHUDLanguage(cfg.Language)
		cdpManager.SyncHUDConfig(cfg)
	}
	return clientRegistry, hostManager, cdpManager, pricingCatalog, resolver, identityResolver
}

func (deps *StudioServiceDependencies) fillDefaults() {
	if deps.Paths == nil {
		deps.Paths = store.NewAppDataPaths()
	}
	if deps.EventBus == nil {
		deps.EventBus = NewEventBus()
	}

	if deps.Identities == nil {
		deps.Identities = deps.PricingCatalog.ModelIdentities()
		if deps.Identities == nil {
			deps.Identities = store.NewOfficialIdentityRegistry(deps.Paths.ModelIdentityCacheFile())
		}
	}
	if deps.SystemCredentialStore == nil {
		deps.SystemCredentialStore = account.NewSystemCredentialStore()
	}
	if deps.OwnershipStore == nil {
		deps.OwnershipStore = ownership.NewHostOwnershipStore(deps.Paths.RootDir())
	}
	if deps.ClientRegistry == nil {
		deps.ClientRegistry = network.NewRegistry()
	}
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
	deps.fillDefaults()
	p, eventBus := deps.Paths, deps.EventBus
	clientRegistry, hostManager, cdpManager, pricingCatalog, resolver, identityResolver := initStudioHost(
		eventBus, configStore, accountPool, proxyServer, deps,
	)

	ownershipStore := deps.OwnershipStore
	processManager := deps.ProcessManager
	if processManager == nil {
		processManager = host.NewProcessManager(ownershipStore)
	}
	hostroute.SyncLaunchConfig(processManager, configStore)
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
		automaticTasks:           deps.AutomaticTasks,
		identities:               deps.Identities,
		systemCredentials:        account.NewSystemCredentials(deps.SystemCredentialStore),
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
		desktopHost:              deps.DesktopHost,
		updater:                  updatemgr.NewManager(clientRegistry.GlobalTransport()),
		parentSessionResolver:    resolver,
		subagentIdentityResolver: identityResolver,
		hud:                      *hud.NewCoordinator(),
	}
	svc.pricing = newPriceBook(svc, pricingCatalog)
	svc.syncCoord = newSyncCoordinator(svc)
	svc.nodeChecks = newNodeChecks(svc)
	if pricingCatalog != nil {
		svc.reports.Repository = svc.usageReports().NewRepository(pricingCatalog)
	}
	svc.reports.QuotaValue = reports.NewQuotaValueService(reports.QuotaValueDeps{
		Accounts:      accountStore,
		Activity:      activityStore,
		Config:        configStore,
		Prices:        &svc.pricing,
		Proxy:         proxyServer,
		Identities:    svc.identities,
		Paths:         p,
		Tasks:         &svc.lifecycle,
		Automatic:     deps.AutomaticTasks,
		HTTPTransport: clientRegistry.GlobalTransport(),
		APIBaseURL:    network.StudioAPIBaseURL,
		AppVersion:    model.AppVersion,
	})
	svc.userAgentProvider = func() string { return svc.hostEnv().UserAgent() }
	svc.hostRoutes.Init(p.HostGatewayRoutesFile(), ownershipStore)
	if deps.OAuthManager != nil {
		svc.oauthManager = deps.OAuthManager
		svc.oauthManager.SetClientRegistry(clientRegistry)
		svc.oauthManager.SetUserAgentProvider(svc.officialUserAgentProvider)
	} else {
		svc.oauthManager = auth.NewOAuthFlowManager(clientRegistry, svc.userAgentProvider)
	}

	wireAccountServices(svc)
	cdpManager.SetBridgeHandler(func(ctx context.Context, hostType model.HostType, targetID, payloadJSON string) (string, error) {
		return svc.composer().Handle(ctx, hostType, targetID, payloadJSON)
	})
	wireTopologyEvents(svc)
	wireProxyRouting(svc)
	wireHostAccountProviders(svc)
	initializeProxyCatalog(svc)
	svc.initCachedSubServices()
	svc.enforceRelayAccountCountGuard()
	return svc
}

func (s *StudioService) initCachedSubServices() {
	s.browserSvc = s.buildBrowserService()
	s.themeSvc = s.buildThemeService()
	s.desktopSvc = s.buildDesktopService()
	s.hostEnvSvc = s.buildHostEnvironment()
	s.relaySvc = s.buildRelayCoordinator()
	s.upstreamSvc = s.buildUpstreamService()
	s.accountsSvc = s.buildAccountsService()
	s.providersSvc = s.buildProvidersService()
	s.netOpsSvc = s.buildNetOpsService()
	s.hostsSvc = s.buildHostsService()
	s.usageSvc = s.buildUsageReports()
	s.overviewSvc = s.buildOverviewReports()
	s.settingsSvc = s.buildSettingsService()
	s.controlSvc = s.buildControlService()
	s.assistSvc = s.buildAssistService()
	s.composerSvc = s.buildComposerBridge()
}

func newPriceBook(s *StudioService, catalog *store.PricingCatalog) pricebook.Coordinator {
	return pricebook.Coordinator{
		Catalog: catalog, Config: s.configStore, Paths: s.paths, Identities: s.identities, Clients: s.clientRegistry,
		Tasks: &s.lifecycle, AutomaticTasks: s.automaticTasks,
		UpdateConfig: s.updateConfig,
		Publish: func(snapshot *store.PricingCatalog) {
			if s.proxyServer != nil {
				s.proxyServer.SetPricingCatalog(snapshot)
			}
		},
	}
}

func newStudioHostManager(eventBus *EventBus, clientRegistry *network.Registry, receipts *ownership.HostOwnershipStore) *host.HostManager {
	var hostManager *host.HostManager
	hostManager = host.NewHostManager(receipts, func(hostKey string, info model.HostVersionInfo) {
		if eventBus == nil || hostManager == nil {
			return
		}
		hostManager.InvalidateDetectCache()
		// 版本检查完成后，通知原生视图重读完整的宿主状态。
		eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType: model.HostType(hostKey),
			Name:     hostKey,
		})
	})
	hostManager.GetVersionChecker().SetHTTPTransport(clientRegistry.Hosts(), clientRegistry.GlobalTransport())
	return hostManager
}

func (s *StudioService) hudDeps() *hud.Deps {
	if s == nil {
		return &hud.Deps{}
	}
	return &hud.Deps{
		Sessions:                s.sessionMgr.Reader(),
		Identities:              s.identities,
		HUD:                     &s.hud,
		ActivityStore:           s.activityStore,
		ProxyServer:             s.proxyServer,
		ConfigStore:             s.configStore,
		AccountStore:            s.accountStore,
		CDPManager:              s.cdpManager,
		CatalogProbe:            s.catalogProbe,
		Paths:                   s.paths,
		ObservedHosts:           s.hostSup.ReadOnlyObserved,
		HostManager:             s.hostManager,
		ActiveHostEmails:        s.GetHostActiveEmails,
		ReadConfiguredHostEmail: s.systemCredentials.ReadConfiguredHostEmail,
		Pricing:                 &s.pricing,
		ParentSessionResolver:   s.parentSessionResolver,
		HasSessionRootsOverride: len(s.sessionRootsOverride) > 0,
		SessionRootsList:        s.sessionRoots,
		OpContext:               s.operationContext,
		GoTracked:               s.lifecycle.GoTracked,
		TriggerQuotaRefresh:     func(id string, since time.Time) { refreshAccountQuotaAsync(s, id, since) },
		SkipAutoBackground:      func() bool { return !s.automaticTasks },
	}
}

func (s *StudioService) sessionRoots() []session.Root {
	return sessions.ResolveRoots(s.paths, s.sessionRootsOverride)
}
