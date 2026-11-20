package service

import (
	"context"
	"flag"
	"log"
	"maps"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

// StudioService 面向前端暴露的统一应用服务（MyGo 自动生成前端 TypeScript 绑定）
type StudioService struct {
	officialCatalogGeneration atomic.Uint64
	catalogEnsureMu           sync.Mutex
	providerModelListings     sync.Map // provider ID -> *providerModelListing；仅本次进程的探测结果。

	mu                    sync.RWMutex
	pricingMu             sync.Mutex // 串行配置提交、价格加载与 proxy 快照发布。
	pricingSyncMu         sync.Mutex // 串行化远端费率目录下载与原子落盘。
	pricingSyncLastFail   time.Time
	exchangeSyncMu        sync.Mutex // 串行化远端 USD/CNY 汇率拉取与原子落盘。
	exchangeSyncLastFail  time.Time
	pricingCatalogURL     string   // 可选覆盖费率目录 URL（仅供测试注入，空时使用 models.dev 默认源）。
	exchangeRateURLs      []string // 可选覆盖汇率源列表（仅供测试注入）。
	lifecycleMu           sync.Mutex
	lifecycleCtx          context.Context
	lifecycleCancel       context.CancelFunc
	started               bool
	closed                bool
	closeDone             chan struct{}
	backgroundWG          sync.WaitGroup
	updateWG              sync.WaitGroup
	configStore           *store.ConfigStore
	accountStore          *store.AccountStore
	activityStore         *store.ActivityStore
	accountPool           *pool.AccountPool
	proxyServer           *proxy.Server
	hostManager           *host.HostManager
	eventBus              *EventBus
	catalogProbe          *catalog.Probe
	quotaService          *QuotaService
	clientRegistry        *network.Registry
	paths                 *store.AppDataPaths
	mainWindow            *mygo.Window
	hostAccountSync       *host.HostAccountSyncService
	claudeScreening       *auth.ClaudeScreeningService
	accountWake           *accountWakeRunner
	quotaPoller           *quota.QuotaPoller
	pricingCatalog        *store.PricingCatalog
	updateChecker         *update.Checker
	updateDownloader      *update.Downloader
	updateRelease         *model.ReleaseInfo
	updateAsset           *model.ReleaseAsset
	updateCancel          context.CancelFunc
	updateArtifact          *model.DownloadedUpdateArtifact
	updateDownloadState     model.UpdateDownloadState
	pendingOpenUpdateDialog bool
	hostWatcher           *host.HostWatcher
	hostWatcherCancel     context.CancelFunc
	hostReapplyDone       chan struct{}
	hostReconcilerStop    chan struct{}
	hostReconcilerDone    chan struct{}
	cdpManager            *host.CDPManager
	cdpAutoWakeCh         chan struct{}
	cdpStatusMu           sync.Mutex
	lastCDPStatuses       []model.HostCDPStatus
	hasCDPStatuses        bool
	hudPushCh             chan string
	inFlightHUDMu         sync.Mutex
	inFlightHUDCache      map[string]hudInFlightPushState
	usageRepo             *store.UsageRepository
	prunerStopCh          chan struct{}
	parentSessionResolver func(string) string
	titleCacheMu          sync.Mutex
	titleCache            map[string]cachedSessionTitle
	titleNowFunc          func() time.Time
	localStepMu           sync.Mutex
	localStepCache        localStepCandidateCache
	observedHostStates    map[model.HostType]model.ClientIntegrationState
	hostRestoredAtMs      map[model.HostType]int64
	observedHostsMu       sync.RWMutex
	observedHosts         []model.HostDetailedStatus

	// sessionRootsOverride 仅供测试注入沙箱会话根目录。
	sessionRootsOverride []sessionRoot
}

// StudioServiceDependencies 注入需与应用其他组件共享的进程级依赖。
type StudioServiceDependencies struct {
	Paths                 *store.AppDataPaths
	EventBus              *EventBus
	PricingCatalog        *store.PricingCatalog
	ParentSessionResolver func(string) string
	CDPManager            *host.CDPManager
}

// activeQuotaAccounts 只使用网关实际观测到的官方在途会话，不把选号偏好当作活跃证据。
func activeQuotaAccounts(accountStore *store.AccountStore, sessions []model.ActiveSessionNodeState) []model.AccountInfo {
	ids := make(map[string]bool)
	emails := make(map[string]bool)
	for _, session := range sessions {
		if !session.IsOfficial || session.IsRetiring || session.ActionKind == "local_tool" {
			continue
		}
		if session.AccountID != "" {
			ids[session.AccountID] = true
		}
		if email := strings.ToLower(strings.TrimSpace(session.AccountEmail)); email != "" {
			emails[email] = true
		}
	}
	if len(ids) == 0 && len(emails) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var active []model.AccountInfo
	for _, account := range accountStore.GetAccounts() {
		if !seen[account.ID] && (ids[account.ID] || emails[strings.ToLower(strings.TrimSpace(account.Profile.Email))]) {
			seen[account.ID] = true
			active = append(active, account)
		}
	}
	return active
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

	clientRegistry := network.NewRegistry()
	if configStore != nil {
		// 全局出站代理按请求动态选路：设置页保存后无需重启或重建连接池即可生效。
		clientRegistry.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
			return configStore.Get().OutboundProxy
		})
	}
	if proxyServer != nil {
		clientRegistry.SetGatewayPortProvider(proxyServer.GetActualPort)
	}
	auth.GetDefaultOAuthManager().SetClientRegistry(clientRegistry)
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
	hostManager.GetVersionChecker().SetVersionResolvedCallback(func(hostKey string, info model.HostVersionInfo) {
		updateCloudCodeHostVersion(hostKey, info.LatestVersion)
	})
	hostManager.GetVersionChecker().SetHTTPTransport(clientRegistry.GlobalTransport())

	var svc *StudioService
	var svcPtr atomic.Pointer[StudioService]
	var hostAccountSync *host.HostAccountSyncService
	var claudeScreening *auth.ClaudeScreeningService
	if accountStore != nil {
		hostAccountSync = host.NewHostAccountSyncService(
			accountStore,
			hostManager,
			nil,
			func(_, _ string) {
				cur := svcPtr.Load()
				if cur != nil {
					cur.enforceRelayAccountCountGuard()
				}
				if eventBus != nil && hostAccountSync != nil {
					eventBus.Emit(EventHostActiveEmailsChanged, hostAccountSync.ActiveHostEmails())
				}
				if cur != nil {
					cur.handleHostActiveAccountChanged()
				}
			},
		)

		claudeScreening = auth.NewClaudeScreeningService(auth.ClaudeScreeningDeps{
			UpdateClaudeStatus:      accountStore.UpdateClaudeStatus,
			UpdateClaudeStatuses:    accountStore.UpdateClaudeStatuses,
			UpdateTokensIfUnchanged: accountStore.UpdateTokensIfUnchanged,
			RefreshAccessToken: func(ctx context.Context, refreshToken string) (string, int64, error) {
				return auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, refreshToken)
			},
			ClientRegistry: clientRegistry,
			OnProgress: func(progress auth.ClaudeScreeningProgress) {
				if eventBus != nil {
					eventBus.Emit(EventClaudeScreeningProgress, progress)
				}
			},
		})
	}

	pricingCatalog := deps.PricingCatalog
	if pricingCatalog == nil && proxyServer != nil {
		pricingCatalog = proxyServer.GetPricingCatalog()
	}

	var usageRepo *store.UsageRepository
	if pricingCatalog != nil {
		usageRepo = store.NewUsageRepository(p, pricingCatalog)
		if activityStore != nil && activityStore.DB() != nil {
			usageRepo.SetActivityStore(activityStore)
		}
	}

	if accountPool != nil && configStore != nil {
		accountPool.SetConfigStore(configStore)
		if strategy := configStore.Get().AccountPoolRelayConfig.Strategy; strategy != "" {
			accountPool.SetStrategy(strategy)
		}
	}

	userAgentProvider := func() string {
		if cur := svcPtr.Load(); cur != nil {
			return cur.resolveOfficialCloudCodeUserAgent()
		}
		return network.DefaultCloudCodeHostUserAgent()
	}
	quotaFetcher := quota.NewFetcher(func(ctx context.Context, refreshToken string) (string, error) {
		if svc != nil {
			return svc.refreshAccountTokenContext(ctx, refreshToken)
		}
		accessToken, _, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, refreshToken)
		return accessToken, err
	}, clientRegistry, userAgentProvider)

	quotaService := NewQuotaService(quotaFetcher, accountStore, proxyServer, accountPool, eventBus)
	var quotaPoller *quota.QuotaPoller
	if accountStore != nil {
		quotaPoller = quota.NewQuotaPollerWithRefresher(
			quotaService.refresher,
			accountStore,
			configStore,
			func() []model.AccountInfo {
				if proxyServer == nil || proxyServer.GetInFlightRegistry() == nil {
					return nil
				}
				return activeQuotaAccounts(accountStore, proxyServer.GetInFlightRegistry().GetActiveSessions())
			},
		)
		quotaService.refreshStateProvider = quotaPoller.RefreshState
	}

	if proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		var previousActiveIDs map[string]bool
		proxyServer.GetInFlightRegistry().SetExternalSessionsProvider(func(now time.Time, inFlight []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			if cur := svcPtr.Load(); cur != nil {
				return cur.collectLocalRunningTopologySessions(now, inFlight)
			}
			return nil
		})
		proxyServer.GetInFlightRegistry().SetBroadcaster(func(sessions []model.ActiveSessionNodeState) {
			if quotaPoller != nil {
				activeIDs := make(map[string]bool)
				for _, account := range activeQuotaAccounts(accountStore, sessions) {
					activeIDs[account.ID] = true
				}
				// 只在账号集合变化时唤醒，不跟随流式指标或退场动画刷新调度器。
				if !maps.Equal(previousActiveIDs, activeIDs) {
					for id := range previousActiveIDs {
						if !activeIDs[id] {
							quotaService.EmitQuotaRefreshState(id)
						}
					}
					for id := range activeIDs {
						if !previousActiveIDs[id] {
							quotaService.EmitQuotaRefreshState(id)
						}
					}
					previousActiveIDs = activeIDs
					quotaPoller.Wake()
				}
			}
			if cur := svcPtr.Load(); cur != nil {
				cur.enrichActiveSessionsTitles(sessions)
				cur.notifyInFlightHUD(sessions)
			}
			eventBus.Emit(EventTopology, sessions)
		})
	}

	if proxyServer != nil && clientRegistry != nil {
		proxyServer.SetClientRegistry(clientRegistry)
	}

	catalogProbe := catalog.NewProbe(userAgentProvider)

	resolver := deps.ParentSessionResolver
	if resolver == nil {
		resolver = host.GetDefaultParentSessionResolver().ResolveParentSessionID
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
	cdpManager.SetBridgeHandler(func(ctx context.Context, hostType model.HostType, targetID string, payloadJSON string) (string, error) {
		return svc.handleCDPBridgeRequest(ctx, hostType, targetID, payloadJSON)
	})
	svc = &StudioService{
		configStore:           configStore,
		accountStore:          accountStore,
		activityStore:         activityStore,
		accountPool:           accountPool,
		proxyServer:           proxyServer,
		hostManager:           hostManager,
		cdpManager:            cdpManager,
		cdpAutoWakeCh:         make(chan struct{}, 1),
		hudPushCh:             make(chan string, 16),
		eventBus:              eventBus,
		catalogProbe:          catalogProbe,
		quotaService:          quotaService,
		paths:                 p,
		clientRegistry:        clientRegistry,
		hostAccountSync:       hostAccountSync,
		claudeScreening:       claudeScreening,
		quotaPoller:           quotaPoller,
		pricingCatalog:        pricingCatalog,
		usageRepo:             usageRepo,
		updateDownloader:      update.NewDownloaderWithTransport("", update.SignatureRequired, clientRegistry.GlobalTransport()),
		prunerStopCh:          make(chan struct{}),
		closeDone:             make(chan struct{}),
		parentSessionResolver: resolver,
	}
	svcPtr.Store(svc)
	quotaService.onRelayEligibilityChanged = svc.enforceRelayAccountCountGuard
	if accountStore != nil {
		svc.accountWake = newAccountWakeRunner(
			accountStore,
			clientRegistry,
			func(refreshToken string) (string, int64, error) {
				accessToken, err := svc.refreshAccountToken(refreshToken)
				return accessToken, 0, err
			},
			func() []model.OfficialCatalogModel {
				if svc.catalogProbe != nil {
					return svc.catalogProbe.Models()
				}
				return nil
			},
			func(progress model.AccountWakeProgress) {
				if eventBus != nil {
					eventBus.EmitAccountWakeProgress(progress)
				}
			},
			func() {
				if eventBus != nil {
					eventBus.EmitAccountListChanged(accountStore.GetAccounts())
				}
			},
		)
	}

	catalogProbe.SetSourceProvider(svc.officialCatalogSource)
	if proxyServer != nil {
		proxyServer.SetOfficialCatalogSourceProvider(svc.officialCatalogSource)
		proxyServer.SetOfficialCatalogSync(svc.ensureOfficialCatalog)
		proxyServer.SetCatalogProbe(catalogProbe)
	}

	if proxyServer != nil && hostAccountSync != nil {
		proxyServer.SetHostActiveEmailProvider(func(clientSource string) string {
			emails := hostAccountSync.ActiveHostEmails()
			switch clientSource {
			case "Antigravity IDE":
				return strings.TrimSpace(emails[model.HostTypeIDE])
			case "Antigravity App", "Antigravity 2.0":
				return firstNonEmpty(emails[model.HostTypeApp], emails["app_cli"])
			case "Antigravity CLI":
				return firstNonEmpty(emails[model.HostTypeCLI], emails["app_cli"])
			case "VS Code":
				return firstNonEmpty(emails[model.HostTypeVSCode], emails["app_cli"], emails[model.HostTypeApp])
			default:
				return ""
			}
		})
		proxyServer.SetActiveHostEmailsProvider(func() []string {
			emails := hostAccountSync.ActiveHostEmails()
			return []string{emails[model.HostTypeIDE], emails[model.HostTypeApp], emails[model.HostTypeCLI], emails[model.HostTypeVSCode]}
		})
	}

	// 备用候选预览与真实选号共用同一份「其它宿主登录账号」证据，避免界面显示
	// 一个实际不会被选中的候选。账号池在此处才拿到宿主同步服务，故用 Option 后置注入。
	if accountPool != nil && hostAccountSync != nil && accountStore != nil {
		accountPool.SetActiveHostIDsProvider(func() []string {
			emails := hostAccountSync.ActiveHostEmails()
			var ids []string
			seen := make(map[string]bool, 4)
			for _, email := range []string{emails[model.HostTypeIDE], emails[model.HostTypeApp], emails[model.HostTypeCLI], emails[model.HostTypeVSCode]} {
				email = strings.TrimSpace(email)
				if email == "" {
					continue
				}
				for _, acc := range accountStore.GetAccounts() {
					if acc.ID == "" || seen[acc.ID] {
						continue
					}
					if strings.EqualFold(acc.Profile.Email, email) {
						seen[acc.ID] = true
						ids = append(ids, acc.ID)
					}
				}
			}
			return ids
		})
	}

	// 组合根可能先启动 proxy，再启动 service 的后台任务。
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		if ver, cl := reg.CloudCodeHostBuild(); ver != "" || cl != "" {
			network.AdvanceCloudCodeHostBuild(ver, cl)
		}
		for hostKey, entry := range reg.CloudCodeHostBuilds() {
			network.AdvanceHostBuildProfile(hostKey, entry.Subclient, entry.Version, entry.BuildCL)
		}
	}
	if proxyServer != nil {
		proxyServer.SetParentSessionResolver(resolver)
		proxyServer.SetQuotaRefreshTrigger(func(accountID string, since time.Time) {
			svc.refreshAccountQuotaAsync(accountID, since)
		})
		proxyServer.SetOnOfficialCatalogUpdated(func(rawBody, accountID string) {
			svc.handleProxyOfficialCatalogUpdated(rawBody, accountID)
		})
		proxyServer.SetOnOfficialHostBuildUpdated(func(version, buildCL string) {
			svc.handleOfficialHostBuildUpdated(version, buildCL)
		})
		proxyServer.SetOfficialCatalogHostProvider(svc.effectiveOfficialCatalogHost)
		if _, err := svc.pricingSnapshot(); err != nil {
			log.Printf("[Pricing] 初始化计价失败: %v", err)
		}
	}
	svc.enforceRelayAccountCountGuard()
	return svc
}

// StartStudioService 由应用组合根显式启动后台任务，不暴露为 MyGo RPC。
func StartStudioService(s *StudioService) {
	if s != nil {
		s.start()
	}
}

func (s *StudioService) start() {
	if s == nil {
		return
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.started || s.closed {
		return
	}

	if s.lifecycleCtx == nil {
		s.lifecycleCtx, s.lifecycleCancel = context.WithCancel(context.Background())
	}
	ctx := s.lifecycleCtx
	s.started = true

	s.pricingMu.Lock()
	if _, err := s.pricingSnapshotLocked(); err != nil {
		log.Printf("[Pricing] 启动计价失败: %v", err)
	}
	if s.usageRepo == nil {
		s.usageRepo = store.NewUsageRepository(s.paths, s.pricingCatalog)
		if s.activityStore != nil && s.activityStore.DB() != nil {
			s.usageRepo.SetActivityStore(s.activityStore)
		}
	}
	s.pricingMu.Unlock()
	s.loadOfficialCatalogCache()
	s.learnStoredAccountQuotas()
	if s.hostAccountSync != nil {
		s.hostAccountSync.Start(5 * time.Second)
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Start(ctx)
	}
	s.startActivityLogPruner(ctx)
	s.startHostWatcherLocked(ctx)
	s.startHUDPushWorkerLocked(ctx)
	if flag.Lookup("test.v") == nil {
		s.startAutomaticTasks(ctx)
		s.startCDPAutoInjectLocked(ctx)
	}
}

// startAutomaticTasks 延时执行启动扫描；取消发生在延时结束前时不会触发扫描。
func (s *StudioService) startAutomaticTasks(ctx context.Context) {
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_ = s.syncOfficialModels(ctx)
		}
	}()

	if s.usageRepo != nil {
		s.backgroundWG.Add(1)
		go func() {
			defer s.backgroundWG.Done()
			if s.configStore != nil && s.configStore.Get().LightweightMode {
				return
			}
			timer := time.NewTimer(300 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			if ctx.Err() != nil {
				return
			}
			if s.configStore != nil && s.configStore.Get().LightweightMode {
				return
			}
			if _, err := s.GetUsageStats("today", nil, nil); err != nil {
				log.Printf("[UsageScanner] 后台预热失败: %v", err)
			}
		}()
	}
	s.startUpdatePoller(ctx)
	s.startPricingAndExchangeSync(ctx)
}

// Close 幂等停止后台任务并等待服务自有协程退出。
func (s *StudioService) Close() {
	if s == nil {
		return
	}
	s.lifecycleMu.Lock()
	if s.closeDone == nil {
		s.closeDone = make(chan struct{})
	}
	done := s.closeDone
	if s.closed {
		s.lifecycleMu.Unlock()
		<-done
		return
	}
	s.closed = true
	cancel := s.lifecycleCancel
	if s.prunerStopCh != nil {
		close(s.prunerStopCh)
	}
	s.lifecycleMu.Unlock()
	defer close(done)

	if cancel != nil {
		cancel()
	}
	s.StopHostWatcher()
	if s.hostAccountSync != nil {
		s.hostAccountSync.Stop()
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Stop()
	}
	if s.accountWake != nil {
		s.accountWake.Stop()
	}
	if s.claudeScreening != nil {
		s.claudeScreening.StopScreening()
	}
	s.CancelUpdateDownload()
	s.updateWG.Wait()
	s.backgroundWG.Wait()
	if s.cdpManager != nil {
		s.cdpManager.Close()
	}
	if s.usageRepo != nil {
		_ = s.usageRepo.Close()
	}
	if s.accountPool != nil {
		s.accountPool.Close()
	}
}

// GetEventBus 获取关联的 IPC 事件广播总线
func (s *StudioService) GetEventBus() *EventBus {
	return s.eventBus
}

func (s *StudioService) operationContext() context.Context {
	if s == nil {
		return context.Background()
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.lifecycleCtx != nil {
		return s.lifecycleCtx
	}
	return context.Background()
}

// refreshAccountQuotaAsync 后台按需刷新单个账号配额，不阻塞当前请求。
// 上游 429 与续签失败后的 401 都走这里：前者校正余量，后者落失效快照并标记账号。
func (s *StudioService) refreshAccountQuotaAsync(accountID string, since time.Time) {
	if s == nil || s.quotaService == nil || strings.TrimSpace(accountID) == "" {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed || !s.started || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()

	go func() {
		defer s.backgroundWG.Done()
		_, _ = s.quotaService.RefreshAccountSince(ctx, accountID, since)
	}()
}

// TrimStudioServiceMemory 供桌面宿主或测试调用的内存修剪包级函数，避免注册为 MyGo 前端 RPC。
func TrimStudioServiceMemory(s *StudioService, lightweight bool) {
	if s == nil {
		return
	}
	if lightweight {
		if s.usageRepo != nil {
			s.usageRepo.TrimMemory()
		}
		if s.activityStore != nil {
			s.activityStore.ShrinkMemory(true)
		}
		if s.clientRegistry != nil {
			s.clientRegistry.CloseIdleConnections()
		}
		return
	}
	if s.activityStore != nil {
		s.activityStore.ShrinkMemory(false)
	}
}
