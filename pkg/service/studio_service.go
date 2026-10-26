package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
	_ "modernc.org/sqlite"
)

// hostReconcileInterval 接管对账间隔。
//
// 每次对账都要枚举进程，代价不低；只用于抢住 Language Server 自行重启后的漏网场景。
const hostReconcileInterval = 30 * time.Second

// StudioService 面向前端暴露的统一应用服务（MyGo 自动生成前端 TypeScript 绑定）
type StudioService struct {
	mu                  sync.RWMutex
	pricingMu           sync.Mutex // 串行配置提交、价格加载与 proxy 快照发布。
	lifecycleMu         sync.Mutex
	lifecycleCtx        context.Context
	lifecycleCancel     context.CancelFunc
	started             bool
	closed              bool
	closeDone           chan struct{}
	backgroundWG        sync.WaitGroup
	updateWG            sync.WaitGroup
	configStore         *store.ConfigStore
	accountStore        *store.AccountStore
	activityStore       *store.ActivityStore
	accountPool         *pool.AccountPool
	proxyServer         *proxy.Server
	hostManager         *host.HostManager
	eventBus            *EventBus
	catalogProbe        *catalog.Probe
	quotaService        *QuotaService
	clientRegistry      *network.Registry
	paths               *store.AppDataPaths
	mainWindow          *mygo.Window
	hostAccountSync     *host.HostAccountSyncService
	claudeScreening     *auth.ClaudeScreeningService
	accountWake         *accountWakeRunner
	quotaPoller         *quota.QuotaPoller
	pricingCatalog      *store.PricingCatalog
	updateChecker       *update.Checker
	updateDownloader    *update.Downloader
	updateRelease       *model.ReleaseInfo
	updateAsset         *model.ReleaseAsset
	updateCancel        context.CancelFunc
	updateArtifact      *model.DownloadedUpdateArtifact
	updateDownloadState model.UpdateDownloadState
	hostWatcher         *host.HostWatcher
	hostWatcherCancel   context.CancelFunc
	hostReapplyDone     chan struct{}
	hostReconcilerStop  chan struct{}
	hostReconcilerDone  chan struct{}
	usageRepo           *store.UsageRepository
	prunerStopCh        chan struct{}

	// sessionRootsOverride 仅供测试注入沙箱会话根目录。
	sessionRootsOverride []sessionRoot
}

// StudioServiceDependencies 注入需与应用其他组件共享的进程级依赖。
type StudioServiceDependencies struct {
	Paths          *store.AppDataPaths
	EventBus       *EventBus
	PricingCatalog *store.PricingCatalog
}

// activeQuotaAccounts 只使用网关实际观测到的官方在途会话，不把选号偏好当作活跃证据。
func activeQuotaAccounts(accounts []model.AccountInfo, sessions []model.ActiveSessionNodeState) []model.AccountInfo {
	ids := make(map[string]bool)
	emails := make(map[string]bool)
	for _, session := range sessions {
		if !session.IsOfficial || session.IsRetiring {
			continue
		}
		if session.AccountID != "" {
			ids[session.AccountID] = true
		}
		if email := strings.ToLower(strings.TrimSpace(session.AccountEmail)); email != "" {
			emails[email] = true
		}
	}
	seen := make(map[string]bool)
	var active []model.AccountInfo
	for _, account := range accounts {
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

	if proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		reg := proxyServer.GetInFlightRegistry()
		reg.SetBroadcaster(func(sessions []model.ActiveSessionNodeState) {
			eventBus.Emit(EventTopology, sessions)
		})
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
	var hostManager *host.HostManager
	hostManager = host.NewHostManager(func(hostKey string, info model.HostVersionInfo) {
		if eventBus == nil || hostManager == nil {
			return
		}
		// 后台版本检查完成后推送的仍是“宿主状态变更”：必须带真实接管状态，
		// 否则前端会把缺少状态的载荷当成已切回直连，导致已开启的代理显示为关闭。
		port := 0
		if proxyServer != nil {
			port = proxyServer.GetActualPort()
		}
		status := hostManager.DetectHost(model.HostType(hostKey), port)
		eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:         status.Type,
			Name:             status.Name,
			IsInstalled:      status.IsInstalled,
			InstallPath:      status.InstallPath,
			Version:          status.Version,
			IsRunning:        status.IsRunning,
			IntegrationState: status.IntegrationState,
			Port:             port,
		})
	})

	var hostAccountSync *host.HostAccountSyncService
	var claudeScreening *auth.ClaudeScreeningService
	if accountStore != nil {
		hostAccountSync = host.NewHostAccountSyncService(
			accountStore,
			hostManager,
			nil,
			func(ideEmail, appCliEmail string) {
				if eventBus != nil {
					eventBus.Emit(EventHostActiveEmailsChanged, map[string]string{
						"ide":     ideEmail,
						"app_cli": appCliEmail,
					})
				}
			},
		)

		claudeScreening = auth.NewClaudeScreeningService(auth.ClaudeScreeningDeps{
			UpdateClaudeStatus:   accountStore.UpdateClaudeStatus,
			UpdateClaudeStatuses: accountStore.UpdateClaudeStatuses,
			UpdateTokens: func(email string, tokens model.OAuthTokens) error {
				return accountStore.UpdateTokens(email, tokens, "", "")
			},
			RefreshAccessToken: func(refreshToken string) (string, int64, error) {
				return auth.GetDefaultOAuthManager().RefreshAccessToken(refreshToken)
			},
			ClientRegistry: clientRegistry,
			OnProgress: func(progress auth.ClaudeScreeningProgress) {
				if eventBus != nil {
					eventBus.Emit(EventClaudeScreeningProgress, progress)
				}
			},
		})
	}

	var usageRepo *store.UsageRepository
	if deps.PricingCatalog != nil {
		usageRepo = store.NewUsageRepository(p, deps.PricingCatalog)
		if activityStore != nil && activityStore.DB() != nil {
			usageRepo.SetDB(activityStore.DB())
		}
	}

	if accountPool != nil && configStore != nil {
		accountPool.SetConfigStore(configStore)
		if strategy := configStore.Get().AccountPoolRelayConfig.Strategy; strategy != "" {
			accountPool.SetStrategy(strategy)
		}
	}

	userAgentProvider := cloudCodeUserAgentProvider(hostManager, configStore)
	var svc *StudioService
	quotaFetcher := quota.NewFetcher(func(refreshToken string) (string, error) {
		if svc != nil {
			return svc.refreshAccountToken(refreshToken)
		}
		accessToken, _, err := auth.GetDefaultOAuthManager().RefreshAccessToken(refreshToken)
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
				return activeQuotaAccounts(accountStore.GetAccounts(), proxyServer.GetInFlightRegistry().GetActiveSessions())
			},
		)
	}

	if proxyServer != nil && clientRegistry != nil {
		proxyServer.SetClientRegistry(clientRegistry)
	}

	catalogProbe := catalog.NewProbe(userAgentProvider)
	if proxyServer != nil {
		proxyServer.SetCatalogProbe(catalogProbe)
	}

	svc = &StudioService{
		configStore:      configStore,
		accountStore:     accountStore,
		activityStore:    activityStore,
		accountPool:      accountPool,
		proxyServer:      proxyServer,
		hostManager:      hostManager,
		eventBus:         eventBus,
		catalogProbe:     catalogProbe,
		quotaService:     quotaService,
		paths:            p,
		clientRegistry:   clientRegistry,
		hostAccountSync:  hostAccountSync,
		claudeScreening:  claudeScreening,
		quotaPoller:      quotaPoller,
		pricingCatalog:   deps.PricingCatalog,
		usageRepo:        usageRepo,
		updateDownloader: update.NewDownloader(""),
		prunerStopCh:     make(chan struct{}),
		closeDone:        make(chan struct{}),
	}
	if accountStore != nil {
		svc.accountWake = newAccountWakeRunner(
			accountStore,
			clientRegistry,
			func(refreshToken string) (string, int64, error) {
				accessToken, err := svc.refreshAccountToken(refreshToken)
				return accessToken, 0, err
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

	if proxyServer != nil && hostAccountSync != nil {
		proxyServer.SetHostActiveEmailProvider(func(clientSource string) string {
			ide, appCli := hostAccountSync.ActiveEmails()
			switch clientSource {
			case "Antigravity IDE":
				return ide
			case "Antigravity App", "Antigravity 2.0", "Antigravity CLI", "VS Code":
				return appCli
			default:
				return ""
			}
		})
		proxyServer.SetActiveHostEmailsProvider(func() []string {
			ide, appCli := hostAccountSync.ActiveEmails()
			return []string{ide, appCli}
		})
	}

	// 组合根可能先启动 proxy，再启动 service 的后台任务。
	if proxyServer != nil {
		if _, err := svc.pricingSnapshot(); err != nil {
			log.Printf("[Pricing] 初始化计价失败: %v", err)
		}
	}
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
			s.usageRepo.SetDB(s.activityStore.DB())
		}
	}
	s.pricingMu.Unlock()
	s.loadOfficialCatalogCache()
	if s.hostAccountSync != nil {
		s.hostAccountSync.Start(5 * time.Second)
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Start()
	}
	s.startActivityLogPruner(ctx)
	s.startHostWatcherLocked(ctx)
	if flag.Lookup("test.v") == nil {
		s.startAutomaticTasks(ctx)
	}
}

func (s *StudioService) loadOfficialCatalogCache() {
	if s.paths == nil || s.catalogProbe == nil {
		return
	}
	if data, err := os.ReadFile(s.paths.OfficialCatalogCacheFile()); err == nil && len(data) > 0 {
		// 禁用名单不参与目录过滤：接口返回的官方模型（含用户已禁用的）都要保留在目录里。
		_ = s.catalogProbe.SetRawCatalog(string(data), nil)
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
			if _, err := s.GetUsageStats("today", nil, nil); err != nil {
				log.Printf("[UsageScanner] 后台预热失败: %v", err)
			}
		}()
	}
}

// startActivityLogPruner 启动活动日志保留清理循环：启动即清理一轮，随后每小时一次。
func (s *StudioService) startActivityLogPruner(ctx context.Context) {
	if s.activityStore == nil {
		return
	}
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		s.pruneActivityLogsNowContext(ctx)
		if flag.Lookup("test.v") != nil {
			return
		}
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.prunerStopCh:
				return
			case <-ticker.C:
				s.pruneActivityLogsNowContext(ctx)
			}
		}
	}()
}

func (s *StudioService) activityRetentionDays() int {
	if s.configStore != nil {
		if days := s.configStore.Get().ActivityRetentionDays; days > 0 {
			return days
		}
	}
	return 30
}

// pruneActivityLogsNow 使用当前配置立即清理一次，保证保留周期修改无需重启即可生效。
func (s *StudioService) pruneActivityLogsNow() {
	s.pruneActivityLogsNowContext(context.Background())
}

func (s *StudioService) pruneActivityLogsNowContext(ctx context.Context) {
	if s.activityStore == nil {
		return
	}
	retentionDays := s.activityRetentionDays()
	removed, err := s.activityStore.PruneLogs(ctx, retentionDays)
	if err != nil {
		log.Printf("[ActivityStore] 日志清理失败: %v", err)
		return
	}
	if removed > 0 {
		log.Printf("[ActivityStore] 已清理 %d 条过期日志（保留 %d 天）", removed, retentionDays)
	}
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
	if s.usageRepo != nil {
		_ = s.usageRepo.Close()
	}
}

// SetMainWindow 设置关联的主窗口引用
func (s *StudioService) SetMainWindow(win *mygo.Window) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainWindow = win
}

// SetWindowBackgroundColor 让窗口及 WebView 的底色跟随前端主题，避免缩放时露出默认底色。
func (s *StudioService) SetWindowBackgroundColor(color string) error {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win == nil {
		return errors.New("main window is not initialized")
	}
	return win.SetBackgroundColor(color)
}

// SetApp 兼容桌面生命周期测试注入
func (s *StudioService) SetApp(app any) {}

// GetEventBus 获取关联的 IPC 事件广播总线
func (s *StudioService) GetEventBus() *EventBus {
	return s.eventBus
}

// =========================================================================
// 1. 系统与生命周期管理 (System & App Lifecycle)
// =========================================================================

// GetAppInfo 返回应用运行时元数据信息
func (s *StudioService) GetAppInfo() model.AppInfo {
	actualPort := 0
	isRunning := false
	if s.proxyServer != nil {
		actualPort = s.proxyServer.GetActualPort()
		isRunning = s.proxyServer.IsRunning()
	}

	return model.AppInfo{
		Name:           "Antigravity Studio",
		Version:        model.AppVersion,
		BuildTime:      model.BuildTime,
		GoVersion:      runtime.Version(),
		Platform:       runtime.GOOS,
		Architecture:   runtime.GOARCH,
		DataDir:        s.paths.RootDir(),
		RuntimeDir:     s.paths.SharedRuntimeDir(),
		AppID:          "com.yuzhiqiang.antigravity.studio",
		ProxyPort:      actualPort,
		IsProxyRunning: isRunning,
		RepoURL:        model.UpdateRepositoryURL,
		ReleasesURL:    model.UpdateReleasesPageURL,
		IssuesURL:      model.UpdateIssuesURL,
	}
}

// TestProviderModelInline 用「尚未保存」的供应商配置测试单个模型。
//
// 供「添加供应商」向导使用：此时 Provider 还没落库，无法按 ID 查找，
// 因此直接接受内联配置并复用 network.TestProviderModel 的真实探测。
func (s *StudioService) TestProviderModelInline(provider model.Provider, modelID string) *model.ModelTestResult {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return network.TestProviderModel(ctx, provider, modelID)
}

// FetchProviderModels 探测供应商真实模型列表（只读探测，不写入配置）。
//
// 对齐 CMP `ProviderAdapter.fetchModelCatalog`：按协议选择端点与鉴权头，
// 返回上游真实返回的模型及其元数据；失败时在结果里带回原因与原始报文。
func (s *StudioService) FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return network.FetchProviderModels(ctx, provider)
}

// CheckForUpdate 检查是否有可用新版本。
//
// 拉取静态 release 元数据比对 SemVer；结果写回 last_check_update_timestamp 并广播事件。
func (s *StudioService) CheckForUpdate() (*model.UpdateCheckResult, error) {
	if s.updateChecker == nil {
		s.updateChecker = update.NewChecker()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	release, err := s.updateChecker.Check(ctx, model.AppVersion, "")
	if err != nil {
		return nil, err
	}
	cfg := s.configStore.Get()
	if release != nil && cfg.IgnoredVersion != nil &&
		strings.TrimSpace(*cfg.IgnoredVersion) == release.CleanVersion() {
		release = nil
	}
	result := update.BuildResult(release, model.AppVersion)

	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.LastCheckUpdateTimestamp = time.Now().UnixMilli()
		return nil
	}); err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.updateRelease = release
	s.updateAsset = update.ResolvePlatformAsset(release, runtime.GOOS, runtime.GOARCH)
	if !result.HasUpdate {
		s.updateArtifact = nil
		s.updateDownloadState = model.UpdateDownloadState{Status: "idle"}
	}
	s.mu.Unlock()

	if result.HasUpdate && s.eventBus != nil {
		s.eventBus.EmitUpdateAvailable(model.UpdateInfo{
			CurrentVersion: result.CurrentVersion,
			LatestVersion:  result.LatestVersion,
			ReleaseNotes:   result.ReleaseNotes,
			DownloadURL:    result.DownloadURL,
			HasUpdate:      true,
		})
	}
	return result, nil
}

// GetUpdateDownloadState 返回当前下载状态快照。
func (s *StudioService) GetUpdateDownloadState() model.UpdateDownloadState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.updateDownloadState
}

// StartUpdateDownload 下载当前 release 的当前平台安装包。
//
// 后端只信任 CheckForUpdate 缓存的 release/asset；前端仅提供版本号用于复核，
// 不允许直接传 URL，避免把安装器变成任意文件下载入口。
func (s *StudioService) StartUpdateDownload(version string) error {
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return errors.New("服务已关闭")
	}
	s.mu.Lock()
	if s.updateDownloader == nil {
		s.updateDownloader = update.NewDownloader("")
	}
	release := s.updateRelease
	asset := s.updateAsset
	if s.updateCancel != nil {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return errors.New("更新包正在下载")
	}
	if release == nil || asset == nil {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return errors.New("未找到可下载的更新包，请先检查更新")
	}
	if strings.TrimSpace(version) != "" && release.CleanVersion() != strings.TrimSpace(strings.TrimPrefix(version, "v")) {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return errors.New("更新版本已变化，请重新检查更新")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.updateCancel = cancel
	s.updateDownloadState = model.UpdateDownloadState{Status: "downloading"}
	s.updateWG.Add(1)
	s.mu.Unlock()
	s.lifecycleMu.Unlock()

	go func() {
		defer s.updateWG.Done()
		defer cancel()
		artifact, err := s.updateDownloader.Download(ctx, *asset, release.CleanVersion(), func(progress model.UpdateDownloadProgress) {
			state := model.UpdateDownloadState{
				Status: "downloading", BytesDownloaded: progress.BytesDownloaded,
				TotalBytes: progress.TotalBytes, ProgressRatio: progress.ProgressRatio,
				SpeedBytesPerSec: progress.SpeedBytesPerSec,
			}
			if progress.Done {
				state.Status = "completed"
				state.FilePath = progress.FilePath
				state.FromCache = progress.FromCache
				state.ProgressRatio = 1
			}
			s.setUpdateDownloadState(state)
		})
		if err != nil {
			state := model.UpdateDownloadState{Status: "failed", Error: err.Error()}
			if errors.Is(err, context.Canceled) {
				state = model.UpdateDownloadState{Status: "idle"}
			}
			s.setUpdateDownloadState(state)
		} else {
			s.mu.Lock()
			s.updateArtifact = artifact
			s.updateDownloadState = model.UpdateDownloadState{
				Status: "completed", BytesDownloaded: artifactSize(artifact.FilePath),
				TotalBytes: artifactSize(artifact.FilePath), ProgressRatio: 1,
				FilePath: artifact.FilePath,
			}
			s.mu.Unlock()
			if s.eventBus != nil {
				s.eventBus.EmitUpdateDownloadProgress(s.GetUpdateDownloadState())
			}
		}
		s.mu.Lock()
		s.updateCancel = nil
		s.mu.Unlock()
	}()
	return nil
}

func artifactSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// CancelUpdateDownload 取消进行中的下载并回到 idle。
func (s *StudioService) CancelUpdateDownload() {
	s.mu.Lock()
	cancel := s.updateCancel
	s.updateCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.setUpdateDownloadState(model.UpdateDownloadState{Status: "idle"})
}

// InstallUpdate 启动已下载并校验过的安装包。
func (s *StudioService) InstallUpdate() error {
	s.mu.RLock()
	artifact := s.updateArtifact
	s.mu.RUnlock()
	if artifact == nil || artifact.FilePath == "" {
		return errors.New("更新包尚未下载完成")
	}
	if err := update.VerifyDownloadedArtifact(*artifact); err != nil {
		return err
	}
	return update.LaunchInstaller(artifact.FilePath)
}

// QuitAfterUpdate 退出应用；安装器已在 InstallUpdate 中启动。
func (s *StudioService) QuitAfterUpdate() {
	s.QuitApp()
}

// ShowUpdateInFolder 在文件管理器中定位已下载的安装包。
func (s *StudioService) ShowUpdateInFolder() error {
	s.mu.RLock()
	artifact := s.updateArtifact
	s.mu.RUnlock()
	if artifact == nil || artifact.FilePath == "" {
		return errors.New("更新包尚未下载完成")
	}
	return s.RevealInFileManager(artifact.FilePath)
}

// IgnoreUpdateVersion 持久化用户忽略的版本。
func (s *StudioService) IgnoreUpdateVersion(version string) error {
	version = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V"))
	if version == "" {
		return errors.New("版本号不能为空")
	}
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.IgnoredVersion = &version
		return nil
	})
	return err
}

func (s *StudioService) setUpdateDownloadState(state model.UpdateDownloadState) {
	s.mu.Lock()
	s.updateDownloadState = state
	s.mu.Unlock()
	if s.eventBus != nil {
		s.eventBus.EmitUpdateDownloadProgress(state)
	}
}

// OpenExternalURL 用系统默认浏览器打开外部链接。
//
// 仅放行 http/https，避免被当作任意命令执行入口。
func (s *StudioService) OpenExternalURL(target string) error {
	trimmed := strings.TrimSpace(target)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return fmt.Errorf("仅允许打开 http/https 链接: %s", trimmed)
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", trimmed).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", trimmed).Start()
	default:
		return exec.Command("xdg-open", trimmed).Start()
	}
}

// ShowWindow 呼出并聚焦主窗口
func (s *StudioService) ShowWindow() {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win != nil {
		win.Show()
		win.Focus()
	}
	// 恢复前台 GC 口径（隐藏时被压到后台档位）
	ApplyGCProfile(false)
}

// HideWindow 最小化/隐藏主窗口至系统托盘，并执行内存修剪
func (s *StudioService) HideWindow() {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win != nil {
		win.Hide()
		ApplyGCProfile(true)
		go func() {
			runtime.GC()
			debug.FreeOSMemory()
		}()
	}
}

var quitBeforeApplication func()

// SetQuitHookForMain 由桌面主入口注入退出前置钩子。
func SetQuitHookForMain(hook func()) {
	quitBeforeApplication = hook
}

// QuitApp 退出应用（通过 MyGo App 退出循环）
func (s *StudioService) QuitApp() {
	if quitBeforeApplication != nil {
		quitBeforeApplication()
	}
	mygo.App.Quit()
}

// TriggerGC 手动触发垃圾回收与 OS 内存释放，返回详细前后释放数据
func (s *StudioService) TriggerGC() model.MemoryTrimStats {
	var mBefore, mAfter runtime.MemStats
	runtime.ReadMemStats(&mBefore)

	runtime.GC()
	debug.FreeOSMemory()

	runtime.ReadMemStats(&mAfter)

	freed := uint64(0)
	if mBefore.Alloc > mAfter.Alloc {
		freed = mBefore.Alloc - mAfter.Alloc
	}

	return model.MemoryTrimStats{
		BeforeAllocBytes:  mBefore.Alloc,
		AfterAllocBytes:   mAfter.Alloc,
		FreedAllocBytes:   freed,
		SysBytes:          mAfter.Sys,
		HeapAllocBytes:    mAfter.HeapAlloc,
		HeapSysBytes:      mAfter.HeapSys,
		HeapReleasedBytes: mAfter.HeapReleased,
		NumGC:             mAfter.NumGC,
	}
}

// gatewayPort 返回当前网关端口的唯一权威口径。
//
// 优先级：真实监听端口 > 配置端口（go_proxy_port）> 内置默认端口。
// Go 与 CMP 共用 8321 默认端口，方便沿用现有客户端端点完成版本切换。
func (s *StudioService) gatewayPort() int {
	if s.proxyServer != nil {
		if port := s.proxyServer.GetActualPort(); port > 0 {
			return port
		}
	}
	if s.configStore != nil {
		if port := s.configStore.Get().EffectiveGoProxyPort(); port > 0 {
			return port
		}
	}
	return model.DefaultGoProxyPort
}

// GetRuntimePerformanceSnapshot 返回前端性能页所需的真实 CPU/RSS/Go 运行时指标。
func (s *StudioService) GetRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	return currentRuntimePerformanceSnapshot()
}

// =========================================================================
// 2. 配置与偏好设置 (Configuration & Preferences)
// =========================================================================

// GetConfig 获取当前系统配置
func (s *StudioService) GetConfig() model.AppConfig {
	cfg := s.configStore.Get()
	if s.accountStore != nil {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = model.NormalizeRelayExcludedAccountIDs(
			cfg.AccountPoolRelayConfig.ExcludedAccountIDs, s.accountStore.GetAccounts(),
		)
	}
	return cfg
}

// GetAppConfig 规范别名
func (s *StudioService) GetAppConfig() model.AppConfig {
	return s.GetConfig()
}

func (s *StudioService) updateConfig(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
	var accounts []model.AccountInfo
	if s.accountStore != nil {
		accounts = s.accountStore.GetAccounts()
	}
	s.pricingMu.Lock()
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		if err := mutator(cfg); err != nil {
			return err
		}
		relay, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
		if err != nil {
			return err
		}
		relay.ExcludedAccountIDs = model.NormalizeRelayExcludedAccountIDs(relay.ExcludedAccountIDs, accounts)
		cfg.AccountPoolRelayConfig = relay
		return nil
	}); err != nil {
		s.pricingMu.Unlock()
		return model.AppConfig{}, err
	}
	committed := s.configStore.Get()
	s.pricingMu.Unlock()
	if s.eventBus != nil {
		s.eventBus.EmitConfigChanged(committed)
	}
	return committed, nil
}

var ErrConfigConflict = errors.New("configuration changed; reload before saving")

// SaveConfig 保存整份快照，拒绝覆盖快照读取后已经提交的字段级更新。
func (s *StudioService) SaveConfig(cfg model.AppConfig) error {
	relayChanged := false
	previousOutbound := s.configStore.Get().OutboundProxy
	if _, err := s.updateConfig(func(current *model.AppConfig) error {
		if cfg.ConfigRevision != current.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", ErrConfigConflict)
		}
		if cfg.QuotaActiveIntervalSeconds != current.QuotaActiveIntervalSeconds || cfg.QuotaBackgroundIntervalSeconds != current.QuotaBackgroundIntervalSeconds {
			if err := validateQuotaRefreshIntervals(cfg.QuotaActiveIntervalSeconds, cfg.QuotaBackgroundIntervalSeconds); err != nil {
				return err
			}
		}
		relayChanged = !reflect.DeepEqual(current.AccountPoolRelayConfig, cfg.AccountPoolRelayConfig)
		*current = cfg
		return nil
	}); err != nil {
		return err
	}
	var pricingErr error
	if s.proxyServer != nil {
		_, pricingErr = s.pricingSnapshot()
	}
	if relayChanged {
		s.applyRelayConfig()
	}
	if previousOutbound != s.configStore.Get().OutboundProxy && s.clientRegistry != nil {
		// 出站代理目标切换后旧 Transport 仍持有指向旧代理的空闲连接，必须整体替换。
		s.clientRegistry.InvalidateGlobalPool()
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	s.pruneActivityLogsNow()
	if pricingErr != nil {
		return fmt.Errorf("configuration saved, but pricing is unavailable: %w", pricingErr)
	}
	return nil
}

// UpdateAppConfig 规范别名
func (s *StudioService) UpdateAppConfig(cfg model.AppConfig) error {
	return s.SaveConfig(cfg)
}

// SetActivityAutoScroll 持久化日志页自动滚动开关
// （1:1 对齐 CMP DefaultActivityService.configureAutoScroll）。
func (s *StudioService) SetActivityAutoScroll(enabled bool) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.ActivityAutoScroll = enabled
		return nil
	})
	return err
}

// UpdateSessionAutoRefresh 持久化会话页自动刷新周期（秒，0 表示关闭）。
func (s *StudioService) UpdateSessionAutoRefresh(seconds int) error {
	if seconds < 0 {
		return fmt.Errorf("session auto refresh interval must be non-negative")
	}
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.SessionAutoRefreshSeconds = seconds
		return nil
	})
	return err
}

// GetAiTitleModelOptions 返回 AI 标题可选的模型。
//
// 数据来自模型目录（与模型页同源）：只取用户当前启用、且能走官方 CloudCode 端点的
// Gemini 模型。不在本地维护静态清单，模型页新增或禁用模型会直接反映到下拉里。
func (s *StudioService) GetAiTitleModelOptions() []model.TitleModelOption {
	if s.catalogProbe == nil {
		return model.OfficialGeminiTitleFallbackOptions
	}
	// 与模型页同源：官方目录 → 主 Agent 筛选 → 分组 → 仅保留 Gemini
	return model.DeriveTitleModelOptions(s.catalogProbe.Models())
}

// UpdateAiTitleModel 更新会话 AI 标题使用的模型（对齐 CMP updateAiTitleModel）。
func (s *StudioService) UpdateAiTitleModel(modelID string) error {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" {
		return fmt.Errorf("标题模型不能为空")
	}
	// 只允许选择当前目录里可用的标题模型，避免写入失效或不可用的模型
	available := false
	for _, option := range s.GetAiTitleModelOptions() {
		if option.ID == trimmed {
			available = true
			break
		}
	}
	if !available {
		return fmt.Errorf("模型 %s 当前不可用于标题生成", trimmed)
	}
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.AITitleModel = trimmed
		return nil
	})
	return err
}

// UpdateProxyPort 动态更新反向代理目标端口，热重启代理服务并广播事件
func (s *StudioService) UpdateProxyPort(desiredPort int) (int, error) {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		// 只改 Go 版端口，避免踩踏 CMP 版的 proxy_port
		cfg.GoProxyPort = desiredPort
		return nil
	}); err != nil {
		return 0, fmt.Errorf("failed to save config: %w", err)
	}

	newPort, err := s.RestartProxy(desiredPort)
	if s.eventBus != nil {
		s.eventBus.EmitProxyStatusChanged(model.ProxyStatusEvent{
			IsRunning: err == nil,
			Port:      newPort,
			Error: func() string {
				if err != nil {
					return err.Error()
				}
				return ""
			}(),
		})
	}
	return newPort, err
}

// UpdateLanguage 更新界面语言偏好
func (s *StudioService) UpdateLanguage(lang string) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.Language = lang
		return nil
	})
	return err
}

// 两档均允许 1 秒到 24 小时，拒绝无效输入而不改写用户配置。
func validateQuotaRefreshIntervals(activeSec, bgSec int) error {
	const maxSeconds = 24 * 60 * 60
	if activeSec < 1 || activeSec > maxSeconds {
		return fmt.Errorf("quota active interval must be between 1 and %d seconds", maxSeconds)
	}
	if bgSec < 1 || bgSec > maxSeconds {
		return fmt.Errorf("quota background interval must be between 1 and %d seconds", maxSeconds)
	}
	return nil
}

// UpdateQuotaRefreshConfig 更新配额自动刷新配置并持久化至 config.v2.json
func (s *StudioService) UpdateQuotaRefreshConfig(enabled bool, activeSec int, bgSec int) error {
	if err := validateQuotaRefreshIntervals(activeSec, bgSec); err != nil {
		return err
	}
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.QuotaAutoRefreshEnabled = enabled
		cfg.QuotaActiveIntervalSeconds = activeSec
		cfg.QuotaBackgroundIntervalSeconds = bgSec
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// UpdateTheme 更新外观模式与 M3 配色方案
func (s *StudioService) UpdateTheme(theme string, palette string) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		if theme != "" {
			cfg.ThemeMode = theme
		}
		if palette != "" {
			cfg.ThemePalette = palette
		}
		return nil
	})
	return err
}

// SetRelayConfig 更新调度池中继策略配置
func (s *StudioService) SetRelayConfig(config model.AccountPoolRelayConfig) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = config
		return nil
	}); err != nil {
		return err
	}
	s.applyRelayConfig()
	return nil
}

func (s *StudioService) applyRelayConfig() {
	if s.accountPool != nil {
		s.accountPool.SetStrategy(s.configStore.Get().AccountPoolRelayConfig.Strategy)
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountPoolServingChanged()
	}
}

// =========================================================================
// 3. 多账号管理与配额大盘 (Multi-Account & Quota Pool)
// =========================================================================

// GetAccounts 获取所有账号列表
func (s *StudioService) GetAccounts() []model.AccountInfo {
	return s.accountStore.GetAccounts()
}

// DebugAccountAPI 调试指定账号的白名单上游接口，仅开发者模式可用。
func (s *StudioService) DebugAccountAPI(accountID string, endpoint string) (*model.AccountAPIDebugResult, error) {
	return s.debugAccountAPI(accountID, endpoint)
}

// GetTopRelayBackupAccounts 返回模型或调度组的接力候选预览，不修改配置或服务绑定。
// 支持 gemini-argon；未指定具体档位时保守要求所有 Argon 档位权限明确可用。
func (s *StudioService) GetTopRelayBackupAccounts(hostAccountID string, modelID string) []model.AccountInfo {
	if s.accountPool == nil {
		return []model.AccountInfo{}
	}
	return s.accountPool.GetTopRelayBackupAccounts(hostAccountID, modelID)
}

// ResetToHostActive 清空全部接力代跑映射、断路器与冷却状态，恢复由主账号原生服务（1:1 对齐 CMP AccountPoolManager.resetToHostActive）
func (s *StudioService) ResetToHostActive() error {
	if s.accountPool == nil {
		return nil
	}
	s.accountPool.ResetToHostActive()
	if s.eventBus != nil {
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// GetActiveRelayAssignments 获取当前活跃的代跑接力绑定清单（1:1 对齐 CMP activeRelayAssignments）
// 结果附带宿主让位原因，供账号卡片区分“官方限流 / 额度告急 / 待命中”。
func (s *StudioService) GetActiveRelayAssignments() []model.RelayServingAssignment {
	if s.accountPool == nil {
		return []model.RelayServingAssignment{}
	}
	return s.accountPool.AnnotateSuspendedReasons(s.accountPool.GetActiveRelayAssignments())
}

// GetHostServingAccounts 获取当前宿主代跑服务账号映射表 (1:1 对齐 CMP AccountPoolManager.hostServingAccounts)
func (s *StudioService) GetHostServingAccounts() map[string]string {
	if s.accountPool == nil {
		return map[string]string{}
	}
	return s.accountPool.GetHostServingAccounts()
}

// GetAllServingAccountIDs 获取当前所有正在提供服务的账号 ID 集合 (宿主代跑 + 在途会话代跑)
func (s *StudioService) GetAllServingAccountIDs() []string {
	if s.accountPool == nil {
		return []string{}
	}
	return s.accountPool.GetAllServingAccountIDs()
}

// SaveAccount 新增或更新账号
func (s *StudioService) SaveAccount(acc model.AccountInfo) error {
	return s.accountStore.SaveAccount(acc)
}

// UpdateAccount 契约别名
func (s *StudioService) UpdateAccount(acc model.AccountInfo) error {
	return s.SaveAccount(acc)
}

// DeleteAccount 删除指定账号
func (s *StudioService) DeleteAccount(id string) error {
	return s.accountStore.DeleteAccount(id)
}

// SetPrimaryAccount 设为主账号
func (s *StudioService) SetPrimaryAccount(id string) error {
	if err := s.accountStore.SetPrimaryAccount(id); err != nil {
		return err
	}
	if s.accountPool != nil {
		s.accountPool.ClearCooldown(id)
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// TogglePinAccount 切换账号的置顶状态
func (s *StudioService) TogglePinAccount(id string) error {
	if err := s.accountStore.TogglePinAccount(id); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// CleanInvalidAccounts 清理所有错误或过期的失效账号
func (s *StudioService) CleanInvalidAccounts() (int, error) {
	count, err := s.accountStore.CleanInvalidAccounts()
	if err != nil {
		return 0, err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return count, nil
}

// CreateCustomTag 创建全局自定义分类标签
func (s *StudioService) CreateCustomTag(tag string) error {
	if err := s.accountStore.CreateCustomTag(tag); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *StudioService) RenameCustomTag(oldTag, newTag string) error {
	if err := s.accountStore.RenameCustomTag(oldTag, newTag); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// DeleteCustomTag 删除全局自定义分类标签并级联移除
func (s *StudioService) DeleteCustomTag(tag string) error {
	if err := s.accountStore.DeleteCustomTag(tag); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountTags 更新账号标签与备注
func (s *StudioService) UpdateAccountTags(id string, tags []string, note string) error {
	if err := s.accountStore.UpdateAccountTags(id, tags, note); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountNote 更新指定账号自定义备注
func (s *StudioService) UpdateAccountNote(id string, note string) error {
	if err := s.accountStore.UpdateAccountNote(id, note); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountTier 更新账号订阅等级
func (s *StudioService) UpdateAccountTier(id string, tier string) error {
	if err := s.accountStore.UpdateAccountTier(id, model.AccountTier(tier)); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountProxyConfig 更新单个账号的专属出站代理配置
func (s *StudioService) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	if err := s.accountStore.UpdateAccountProxyConfig(id, proxyConfig); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// StartGoogleOAuth 启动本地回调监听并生成 Google 授权 URL
func (s *StudioService) StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error) {
	return auth.GetDefaultOAuthManager().StartOAuthFlow(openBrowser)
}

// CancelOAuthFlow 取消当前正在进行的 Google OAuth 流程
func (s *StudioService) CancelOAuthFlow() {
	auth.GetDefaultOAuthManager().CancelAuthorization()
}

// WaitForOAuthResult 供前端显式挂起等待 OAuth 结果
func (s *StudioService) WaitForOAuthResult(timeoutSeconds int) (*model.AccountInfo, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 120
	}
	acc, err := auth.GetDefaultOAuthManager().WaitForOAuthResult(time.Duration(timeoutSeconds) * time.Second)
	if err != nil {
		return nil, err
	}
	if acc != nil {
		if err := s.accountStore.SaveAccount(*acc); err != nil {
			return nil, err
		}
		if s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
			s.eventBus.EmitAccountPoolServingChanged()
		}
		s.refreshQuotaAfterSignIn(acc)
	}
	return acc, nil
}

// refreshQuotaAfterSignIn 新账号入池后主动拉取一次额度，
// 避免账号卡片停留在“配额未知”直到下一次定时轮询。
// 异步执行：不拖慢登录返回；失败只记日志，不影响账号入池。
func (s *StudioService) refreshQuotaAfterSignIn(acc *model.AccountInfo) {
	if acc == nil || s.quotaService == nil {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()

	accountID := acc.ID
	go func() {
		defer s.backgroundWG.Done()
		if _, err := s.quotaService.RefreshAccount(ctx, accountID); err != nil {
			log.Printf("[Quota] 账号 %s 登录后首次额度刷新失败: %v", accountID, err)
		}
	}()
}

// SubmitOAuthCode 提交授权码换取 Token 并保存新账号
//
// 入参既可能是纯 code，也可能是浏览器地址栏里的完整回调 URL，
// 必须统一提取后再向 Google 换票。
func (s *StudioService) SubmitOAuthCode(rawInput string) (*model.AccountInfo, error) {
	code, err := auth.ExtractAuthCode(rawInput)
	if err != nil {
		return nil, err
	}
	manager := auth.GetDefaultOAuthManager()
	acc, err := manager.ExchangeTokenAndFetchProfile(code)
	if err != nil {
		return nil, err
	}
	// 手动换票已成功，关闭本次授权启动的本地回调监听
	manager.CancelAuthorization()
	if err := s.accountStore.SaveAccount(*acc); err != nil {
		return nil, fmt.Errorf("保存新账号失败: %w", err)
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	s.refreshQuotaAfterSignIn(acc)
	return acc, nil
}

// ImportBatchInput 批量解析并并发导入输入内容（支持多行 Token、email:token、JSON 及备份数据）
func (s *StudioService) ImportBatchInput(rawText string) (*auth.BatchImportResult, error) {
	res, err := auth.GetDefaultOAuthManager().ImportBatchRawText(rawText)
	if err != nil {
		return nil, err
	}
	if res != nil {
		for _, acc := range res.ImportedAccounts {
			_ = s.accountStore.ImportAuthenticatedAccount(acc)
		}
		if len(res.ImportedAccounts) > 0 && s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
	}
	return res, nil
}

// ImportManualToken 通过给定的 refresh_token 换取凭据与用户资料并入库
func (s *StudioService) ImportManualToken(token string) (*model.AccountInfo, error) {
	acc, err := auth.GetDefaultOAuthManager().ImportRefreshToken(token)
	if err != nil {
		return nil, err
	}
	if acc != nil {
		if err := s.accountStore.SaveAccount(*acc); err != nil {
			return nil, err
		}
		if s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
	}
	return acc, nil
}

// ImportBatchTokens 批量导入多条 refresh_token (兼容旧接口)
func (s *StudioService) ImportBatchTokens(tokens []string) ([]model.AccountInfo, error) {
	accounts, err := auth.GetDefaultOAuthManager().ImportBatchRefreshTokens(tokens)
	if err != nil {
		return nil, err
	}
	for _, acc := range accounts {
		_ = s.accountStore.ImportAuthenticatedAccount(acc)
	}
	if len(accounts) > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return accounts, nil
}

// ExportAccounts 将当前全部账号安全导出为紧凑 JSON 格式（对齐 KMP 标准 JSON 数组格式）
func (s *StudioService) ExportAccounts() (string, error) {
	accounts := s.accountStore.GetAccounts()
	var exportList []map[string]any
	for _, acc := range accounts {
		if strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			continue
		}
		item := map[string]any{
			"email":         acc.Profile.Email,
			"refresh_token": acc.Tokens.RefreshToken,
			"refreshToken":  acc.Tokens.RefreshToken,
		}
		if name := strings.TrimSpace(acc.Profile.Name); name != "" {
			item["name"] = name
		}
		if acc.CustomNote != nil && strings.TrimSpace(*acc.CustomNote) != "" {
			item["custom_note"] = strings.TrimSpace(*acc.CustomNote)
		}
		exportList = append(exportList, item)
	}
	if exportList == nil {
		exportList = []map[string]any{}
	}
	bytes, err := json.MarshalIndent(exportList, "", "  ")
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// ImportAccounts 批量导入外部账号 JSON
func (s *StudioService) ImportAccounts(jsonContent string) (int, error) {
	trimmed := strings.TrimSpace(jsonContent)
	if trimmed == "" {
		return 0, nil
	}

	// 1. 尝试作为完整的 model.AccountInfo 备份数组反序列化
	var fullAccounts []model.AccountInfo
	if err := json.Unmarshal([]byte(trimmed), &fullAccounts); err == nil && len(fullAccounts) > 0 && fullAccounts[0].Profile.Email != "" {
		count := 0
		for _, acc := range fullAccounts {
			if acc.Profile.Email != "" {
				if acc.ID == "" {
					acc.ID = auth.NewAccountID(acc.Profile.Email)
				}
				if err := s.accountStore.SaveAccount(acc); err == nil {
					count++
				}
			}
		}
		if count > 0 && s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
		return count, nil
	}

	// 2. 尝试作为紧凑凭据格式/文本解析（auth.Parse 支持紧凑 JSON 数组、map、行文本等）
	entries := auth.Parse(trimmed)
	if len(entries) == 0 {
		return 0, fmt.Errorf("未能从输入中识别出有效的账号凭据")
	}

	count := 0
	for _, entry := range entries {
		email := strings.TrimSpace(entry.Email)
		token := strings.TrimSpace(entry.Token)
		if token == "" {
			continue
		}
		if email == "" {
			continue
		}

		acc := model.AccountInfo{
			ID: auth.NewAccountID(email),
			Profile: model.AccountProfile{
				Email: email,
				Name:  entry.Name,
				Tier:  model.TierPro,
			},
			Tokens: model.OAuthTokens{
				RefreshToken: token,
			},
			Status:   model.AccountStatusActive,
			IsActive: false,
		}
		if entry.CustomNote != "" {
			note := entry.CustomNote
			acc.CustomNote = &note
		}
		if err := s.accountStore.SaveAccount(acc); err == nil {
			count++
		}
	}

	if count > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return count, nil
}

// WakeAccount 真实向上游发送 streamGenerateContent 请求唤醒并探测指定账号会话
func (s *StudioService) WakeAccount(accountID string, targetModel string, prompt string) (*auth.AccountWakeResult, error) {
	accounts := s.accountStore.GetAccounts()
	var target *model.AccountInfo
	for i := range accounts {
		if accounts[i].ID == accountID {
			target = &accounts[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}

	token := target.Tokens.AccessToken
	if token == "" || (target.Tokens.ExpiryTimestamp > 0 && target.Tokens.ExpiryTimestamp <= time.Now().Unix()+60) {
		if target.Tokens.RefreshToken != "" {
			refreshed, err := s.refreshAccountToken(target.Tokens.RefreshToken)
			if err == nil && refreshed != "" {
				token = refreshed
			}
		}
	}

	return auth.WakeAccount(target, token, targetModel, prompt, s.clientRegistry)
}

// PrepareAccountWake 初始化账号唤醒选择态与进度快照。
func (s *StudioService) PrepareAccountWake(accounts []model.AccountWakeSelectionAccount) model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	all := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return s.accountWake.Prepare(all)
	}
	wanted := make(map[string]bool, len(accounts))
	for _, account := range accounts {
		wanted[account.AccountID] = true
	}
	filtered := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range all {
		if wanted[account.ID] {
			filtered = append(filtered, account)
		}
	}
	return s.accountWake.Prepare(filtered)
}

// SetAccountWakeSelection 设置唤醒账号的选中态；传空 accountIDs 表示全选或全不选。
func (s *StudioService) SetAccountWakeSelection(accountIDs []string, selected bool) model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.SetSelected(accountIDs, selected)
}

// StartAccountWake 启动后端托管的批量账号唤醒任务。
func (s *StudioService) StartAccountWake(req model.AccountWakeRequest) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.accountWake == nil {
		return fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.accountWake.Start(req)
}

// StopAccountWake 中止当前批量唤醒任务。
func (s *StudioService) StopAccountWake() model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.Stop()
}

// GetAccountWakeProgress 返回当前批量唤醒进度。
func (s *StudioService) GetAccountWakeProgress() model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.GetProgress()
}

// GetAvailableClaudeModels 获取候选 Claude 官方模型（1:1 对齐 CMP getAvailableClaudeModels）
func (s *StudioService) GetAvailableClaudeModels() []auth.ClaudeModelOption {
	if s.claudeScreening == nil {
		return nil
	}
	officialModels := s.catalogProbe.Models()
	models := auth.ExtractClaudeModels(officialModels)
	s.claudeScreening.SetAvailableModels(models)
	return models
}

// PrepareClaudeScreening 初始化 Claude 批量筛查进度状态（1:1 对齐 CMP prepareScreening）
func (s *StudioService) PrepareClaudeScreening(defaultRounds, modelCount int) auth.ClaudeScreeningProgress {
	if s.claudeScreening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	models := s.GetAvailableClaudeModels()
	if modelCount <= 0 {
		modelCount = len(models)
	}
	s.claudeScreening.PrepareScreening(s.accountStore.GetAccounts(), defaultRounds, modelCount)
	return s.claudeScreening.GetProgress()
}

// ToggleClaudeScreeningAccount 切换筛查单个账号的选中态
func (s *StudioService) ToggleClaudeScreeningAccount(accountID string, isSelected bool) {
	if s.claudeScreening != nil {
		s.claudeScreening.ToggleAccountSelection(accountID, isSelected)
	}
}

// SetAllClaudeScreeningSelected 批量切换筛查账号全选/全不选
func (s *StudioService) SetAllClaudeScreeningSelected(selected bool) {
	if s.claudeScreening != nil {
		s.claudeScreening.SetAllSelected(selected)
	}
}

// StartClaudeScreening 启动 Claude 批量发信筛查
func (s *StudioService) StartClaudeScreening(modelIDs []string, rounds, concurrency int) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.claudeScreening == nil {
		return fmt.Errorf("筛查服务未初始化")
	}
	allOptions := s.GetAvailableClaudeModels()
	var selectedOptions []auth.ClaudeModelOption
	if len(modelIDs) > 0 {
		lookup := make(map[string]bool, len(modelIDs))
		for _, id := range modelIDs {
			lookup[id] = true
		}
		for _, opt := range allOptions {
			if lookup[opt.ID] {
				selectedOptions = append(selectedOptions, opt)
			}
		}
	} else {
		selectedOptions = allOptions
	}

	opts := auth.ScreeningOptions{
		Models:      selectedOptions,
		Rounds:      rounds,
		Concurrency: concurrency,
	}

	ctx := s.lifecycleCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return s.claudeScreening.StartScreening(ctx, s.accountStore.GetAccounts(), opts)
}

// StopClaudeScreening 中止正在进行的 Claude 筛查
func (s *StudioService) StopClaudeScreening() {
	if s.claudeScreening != nil {
		s.claudeScreening.StopScreening()
	}
}

// ApplyClaudeScreeningResults 将筛查出的状态结果批量持久化回写账号库
func (s *StudioService) ApplyClaudeScreeningResults() (int, error) {
	if s.claudeScreening == nil {
		return 0, fmt.Errorf("筛查服务未初始化")
	}
	count, err := s.claudeScreening.ApplyScreeningResults()
	if count > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return count, err
}

// GetClaudeScreeningProgress 查询当前 Claude 筛查的实时进度
func (s *StudioService) GetClaudeScreeningProgress() auth.ClaudeScreeningProgress {
	if s.claudeScreening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	return s.claudeScreening.GetProgress()
}

// GetHostActiveEmails 返回宿主当前（含 60s 宽限期）的活跃登录邮箱。
func (s *StudioService) GetHostActiveEmails() map[string]string {
	ide, appCli := "", ""
	if s.hostAccountSync != nil {
		ide, appCli = s.hostAccountSync.ActiveEmails()
	}
	return map[string]string{
		"ide":     ide,
		"app_cli": appCli,
	}
}

// SyncHostAccounts 立即触发一次宿主账号同步（对齐 KMP syncHostAccounts）。
func (s *StudioService) SyncHostAccounts() []model.AccountInfo {
	if s.hostAccountSync != nil {
		if err := s.hostAccountSync.SyncContext(s.operationContext()); err != nil {
			log.Printf("[Host] sync accounts: %v", err)
		}
	}
	accounts := s.accountStore.GetAccounts()
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(accounts)
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return accounts
}

// SwitchAccount 执行宿主一键切号事务（带 4 阶段进度与回滚）
func (s *StudioService) SwitchAccount(req model.AccountSwitchRequest) (*model.AccountSwitchReport, error) {
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return nil, context.Canceled
	}
	if s.lifecycleCtx == nil {
		s.lifecycleCtx, s.lifecycleCancel = context.WithCancel(context.Background())
	}
	ctx := s.lifecycleCtx
	// Close must wait for credential rollback before releasing the application's lock.
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()
	defer s.backgroundWG.Done()

	if s.configStore != nil {
		host.DefaultProcessManager.SetCustomPaths(s.configStore.Get().CustomHostPaths)
	}
	report, err := func() (report *model.AccountSwitchReport, switchErr error) {
		if s.hostAccountSync != nil {
			if err := s.hostAccountSync.BeginSwitch(ctx, req.ApplyToAppCli, req.ApplyToIDE); err != nil {
				return nil, err
			}
			defer func() { s.hostAccountSync.EndSwitch(switchErr) }()
		}
		coordinator := host.NewAccountSwitchCoordinator(s.accountStore, s.clientRegistry)
		return coordinator.ExecuteSwitchContext(ctx, req, func(phase string) {
			if s.eventBus != nil && ctx.Err() == nil {
				s.eventBus.Emit("account_switch_progress", map[string]any{"phase": phase})
			}
		})
	}()
	if err == nil && s.hostAccountSync != nil {
		if syncErr := s.hostAccountSync.SyncContext(ctx); syncErr != nil {
			log.Printf("[Host] sync after switch: %v", syncErr)
		}
	}
	if ctx.Err() != nil {
		return report, err
	}
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.Emit(EventHostActiveEmailsChanged, s.GetHostActiveEmails())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	s.notifySwitchResult(report, err)
	return report, err
}

// notifySwitchResult 在开启桌面通知时汇报切号结果。
//
// 对齐 CMP `AccountDelegate` 的通知语义：仅成功/失败两个终态各推一条系统通知，
// 明细交给事件流与前端 toast，避免重复打扰。
func (s *StudioService) notifySwitchResult(report *model.AccountSwitchReport, err error) {
	if err != nil {
		s.notifyDesktop("账号切换失败: " + err.Error())
		return
	}
	if report == nil {
		return
	}
	target := strings.TrimSpace(report.TargetEmail)
	if target == "" {
		target = report.AppliedAccount.Profile.Email
	}
	switch report.OverallStatus {
	case model.SwitchOverallSuccess:
		s.notifyDesktop("已切换到 " + target)
	case model.SwitchOverallError:
		message := "账号切换失败"
		if report.ErrorMessage != nil && strings.TrimSpace(*report.ErrorMessage) != "" {
			message += ": " + *report.ErrorMessage
		}
		s.notifyDesktop(message)
	case model.SwitchOverallWarning:
		if target == "" {
			target = "目标账号"
		}
		s.notifyDesktop("账号切换部分完成: " + target)
	}
}

// GetQuotas 获取所有账号配额快照
func (s *StudioService) GetQuotas() map[string]model.AccountQuotaSnapshot {
	return s.accountStore.GetQuotas()
}

func (s *StudioService) operationContext() context.Context {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.lifecycleCtx != nil {
		return s.lifecycleCtx
	}
	return context.Background()
}

// RefreshQuotas 向 Google 官方上游真实拉取所有账号的最新配额。
func (s *StudioService) RefreshQuotas() (map[string]model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAll(s.operationContext())
}

// RefreshAccountQuota 单独向 Google 官方上游真实拉取指定账号的最新配额。
func (s *StudioService) RefreshAccountQuota(accountID string) (*model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAccount(s.operationContext(), accountID)
}

// =========================================================================
// 4. 模型矩阵与 BYOK (Models & BYOK Matrix)
// =========================================================================

// GetModels 汇总官方目录（真实上游拉取）与用户 BYOK 自定义模型矩阵
//
// 官方模型来源：`catalog.Probe` 基于当前有效账号凭据实时拉取的官方 fetchAvailableModels 结果。
// 若尚未拉取过，返回空列表（由前端引导用户点击「同步官方模型」），**绝不返回写死的假卡片**。
func (s *StudioService) GetModels() ([]model.ModelConfig, error) {
	result := make([]model.ModelConfig, 0, 64)

	// 1. 真实官方目录模型
	if s.catalogProbe != nil {
		for _, m := range s.catalogProbe.Models() {
			ctxWindow := int64(0)
			if m.ContextWindow != nil {
				ctxWindow = *m.ContextWindow
			}
			reasoningLevel := "Adaptive"
			if m.ReasoningProfile != nil && m.ReasoningProfile.Level != nil {
				reasoningLevel = *m.ReasoningProfile.Level
			}
			vendor := m.ProviderVendor
			if vendor == "" {
				vendor = m.CatalogAPIProvider
			}
			result = append(result, model.ModelConfig{
				ID:                m.CatalogModelID,
				Name:              m.DisplayName,
				DisplayName:       m.DisplayName,
				Vendor:            vendor,
				Source:            "official",
				Enabled:           !m.IsDeprecated,
				ContextWindow:     ctxWindow,
				ReasoningLevel:    reasoningLevel,
				SupportsVision:    m.SupportsVision,
				SupportsTools:     m.SupportsTools,
				SupportsReasoning: m.SupportsReasoning,
			})
		}
	}

	// 2. 合并 config.v2.json 中用户自定义的 BYOK 绑定
	cfg := s.configStore.Get()
	for _, b := range cfg.ProviderModelBindings {
		ctxWindow := int64(128000)
		if b.TokenLimits.ContextWindow != nil {
			ctxWindow = *b.TokenLimits.ContextWindow
		}
		result = append(result, model.ModelConfig{
			ID:                b.ProviderModelID,
			Name:              b.DisplayName,
			DisplayName:       b.DisplayName,
			Vendor:            b.ProviderVendor,
			Source:            "byok",
			Enabled:           b.Enabled,
			ContextWindow:     ctxWindow,
			ReasoningLevel:    "Adaptive",
			SupportsVision:    true,
			SupportsTools:     b.Capabilities.Tools,
			SupportsReasoning: b.Capabilities.Reasoning.Supported != nil && *b.Capabilities.Reasoning.Supported,
			BindingID:         b.BindingID,
			ProviderID:        b.ProviderConfigID,
		})
	}

	return result, nil
}

// GetOfficialCatalog 返回解析后的官方模型目录完整快照
//
// 1:1 对齐 Kotlin `ModelViewModel.officialModels` 的数据来源。
func (s *StudioService) GetOfficialCatalog() model.OfficialCatalogSnapshot {
	if s.catalogProbe == nil {
		return model.OfficialCatalogSnapshot{}
	}
	return s.catalogProbe.Snapshot()
}

// GetOfficialCatalogRaw 返回最近一次拉取的官方目录原始 JSON 报文（格式化后）
//
// 1:1 对齐 Kotlin `OfficialCatalogProbe.getFormattedRawJson()`。
func (s *StudioService) GetOfficialCatalogRaw() string {
	if s.catalogProbe == nil {
		return ""
	}
	raw := s.catalogProbe.RawBody()
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return raw
	}
	return buf.String()
}

// GetOfficialCatalogModified 返回经本地注入处理后的官方目录 JSON 报文（格式化后）
//
// 1:1 对齐 Kotlin `OfficialCatalogProbe.getFormattedModifiedJson(config, proxyPort)`：
//   - 剔除用户已禁用的官方模型；
//   - 注入官方模型压缩策略；
//   - 注入自定义虚拟模型与上游；
//   - 把官方 URL 重写为本地代理端口。
func (s *StudioService) GetOfficialCatalogModified() string {
	if s.catalogProbe == nil {
		return ""
	}
	raw := s.catalogProbe.RawBody()
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	port := s.gatewayPort()
	cfg := s.configStore.Get()

	modified, err := catalog.BuildModifiedCatalog(raw, &cfg, port)
	if err != nil {
		return raw
	}
	return modified
}

// SeedOfficialCatalogForTest 注入一份真实结构的官方目录报文。
//
// 仅供测试使用：用于验证 GetModels 的并发读取与解析链路，
// 生产代码路径只能通过 SyncOfficialModels 从真实上游拉取。
func (s *StudioService) SeedOfficialCatalogForTest(rawBody string) error {
	if s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	return s.catalogProbe.SetRawCatalog(rawBody, nil)
}

// GetModelPresets 获取受支持的全部 35 个服务商模型预设模板（1:1 对齐 Kotlin ProviderPresets.kt）
func (s *StudioService) GetModelPresets() []model.ModelPreset {
	var list []model.ModelPreset
	for _, p := range model.AllProviderPresets {
		list = append(list, model.ModelPreset{
			ID:          p.ID,
			Name:        p.Name,
			Vendor:      p.NameEn,
			Description: p.Description,
			Enabled:     true,
		})
	}
	return list
}

// GetProviderPresets 获取详细的 35 个服务商全元数据模板（含协议、基地址与标签）
func (s *StudioService) GetProviderPresets() []model.ProviderPresetTemplate {
	return model.AllProviderPresets
}

// SaveProviderConfig 保存或更新用户自定义 Provider 配置至 config.v2.json
func (s *StudioService) SaveProviderConfig(provider model.ProviderConfig) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		for i, p := range cfg.Providers {
			if p.ID == provider.ID {
				cfg.Providers[i] = provider
				return nil
			}
		}
		cfg.Providers = append(cfg.Providers, provider)
		return nil
	})
	return err
}

// DeleteProviderConfig 从 config.v2.json 删除指定的 Provider 配置
func (s *StudioService) DeleteProviderConfig(providerID string) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		var newProviders []model.ProviderConfig
		for _, p := range cfg.Providers {
			if p.ID != providerID {
				newProviders = append(newProviders, p)
			}
		}
		cfg.Providers = newProviders

		// 级联清理绑定该 Provider 的模型与路由
		removedBindingIDs := make(map[string]bool)
		var newBindings []model.ProviderModelBinding
		for _, b := range cfg.ProviderModelBindings {
			if b.ProviderConfigID == providerID {
				removedBindingIDs[b.BindingID] = true
			} else {
				newBindings = append(newBindings, b)
			}
		}
		cfg.ProviderModelBindings = newBindings

		var newVariants []model.ModelRouteVariant
		for _, v := range cfg.ModelRouteVariants {
			if v.BindingID == nil || !removedBindingIDs[*v.BindingID] {
				newVariants = append(newVariants, v)
			}
		}
		cfg.ModelRouteVariants = newVariants

		var newAssignments []model.ModelCompressionPolicyAssignment
		for _, a := range cfg.CompressionPolicyAssignments {
			if !removedBindingIDs[a.TargetID] {
				newAssignments = append(newAssignments, a)
			}
		}
		cfg.CompressionPolicyAssignments = newAssignments
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// retainValidCompressionPolicyAssignments 剔除指向已删除绑定/变体的压缩策略指派
// （1:1 对齐 Kotlin retainValidCompressionPolicyAssignments）。
func retainValidCompressionPolicyAssignments(
	assignments []model.ModelCompressionPolicyAssignment,
	bindings []model.ProviderModelBinding,
	variants []model.ModelRouteVariant,
) []model.ModelCompressionPolicyAssignment {
	validBindings := make(map[string]bool, len(bindings))
	for _, b := range bindings {
		validBindings[b.BindingID] = true
	}
	validVariants := make(map[string]bool, len(variants))
	for _, v := range variants {
		validVariants[v.VariantID] = true
	}

	var out []model.ModelCompressionPolicyAssignment
	for _, a := range assignments {
		switch a.TargetType {
		case model.CompressionTargetProviderBinding:
			if validBindings[a.TargetID] {
				out = append(out, a)
			}
		case model.CompressionTargetModelRoute:
			if validVariants[a.TargetID] {
				out = append(out, a)
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

// defaultCompressionPolicyFor 根据绑定当前 Token 上限生成默认压缩策略
// （1:1 对齐 Kotlin ModelCompressionPolicy.defaultForCustomModel）。
func defaultCompressionPolicyFor(binding model.ProviderModelBinding) *model.ModelCompressionPolicy {
	// Kotlin 语义：
	//   limit    = (contextWindow * 50 / 100)，无窗口时 256_000，下限 4
	//   output   = min(outputTokenLimit ?: 16384, 16384)，且不超过 limit/2，下限 1
	//   threshold= limit * 54 / 100，且不超过 limit - output，下限 1
	limit := int64(256_000)
	hasWindow := binding.TokenLimits.ContextWindow != nil && *binding.TokenLimits.ContextWindow > 0
	if hasWindow {
		limit = (*binding.TokenLimits.ContextWindow * 50) / 100
	}
	if limit < 4 {
		limit = 4
	}

	output := int64(16384)
	if binding.TokenLimits.OutputTokenLimit != nil {
		output = *binding.TokenLimits.OutputTokenLimit
	}
	if output > 16384 {
		output = 16384
	}
	halfLimit := limit / 2
	if halfLimit < 1 {
		halfLimit = 1
	}
	if output > halfLimit {
		output = halfLimit
	}
	if output < 1 {
		output = 1
	}

	threshold := (limit * 54) / 100
	if threshold > limit-output {
		threshold = limit - output
	}
	if threshold < 1 {
		threshold = 1
	}

	policy := &model.ModelCompressionPolicy{
		Enabled:                     true,
		CheckpointModel:             "MODEL_PLACEHOLDER_M1",
		Strategy:                    "CHECKPOINT_STRATEGY_SAME_MODEL",
		MaxOverheadRatio:            "0.30",
		MovingWindowSize:            "1",
		UseLastPlannerModel:         true,
		IsSync:                      false,
		MaxUserRequests:             10,
		IncludeLastUserMessage:      false,
		IncludeConversationLog:      true,
		IncludeRunningTaskSnapshots: true,
		IncludeSubagentSnapshots:    true,
		IncludeArtifactSnapshots:    true,
		RetryConfig: model.CustomModelCheckpointRetryConfig{
			MaxRetries:             0,
			InitialSleepDurationMs: 1000,
			ExponentialMultiplier:  2,
			IncludeErrorFeedback:   false,
		},
		TokenThreshold:  threshold,
		MaxTokenLimit:   limit,
		MaxOutputTokens: output,
	}

	// 有窗口时按真实容量再收敛一次（1:1 对齐 resolveEffective）
	if hasWindow {
		if resolved := model.ResolveEffectiveCompressionPolicy(policy, binding.TokenLimits.ContextWindow, &output); resolved != nil {
			return resolved
		}
	}
	return policy
}

// SaveProviderWithBindings 保存服务商配置及其绑定的全部模型
func (s *StudioService) SaveProviderWithBindings(provider model.ProviderConfig, bindings []model.ProviderModelBinding) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		// 1. 更新或添加 Provider
		foundProvider := false
		for i, current := range cfg.Providers {
			if current.ID == provider.ID {
				cfg.Providers[i] = provider
				foundProvider = true
				break
			}
		}
		if !foundProvider {
			cfg.Providers = append(cfg.Providers, provider)
		}

		// 2. 同步 Provider 与其绑定：重建路由变体，使 BYOK 模型可被
		// 目录注入与代理路由解析真实消费。
		syncResult, err := model.SynchronizeProviderModels(cfg, provider, bindings)
		if err != nil {
			return err
		}

		// 3. 压缩策略指派：只重算能用旧绑定识别的自动默认，自定义策略原样保留。
		oldBindings := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
		for _, binding := range cfg.ProviderModelBindings {
			oldBindings[binding.BindingID] = binding
		}
		newBindings := make(map[string]model.ProviderModelBinding, len(syncResult.ProviderModelBindings))
		for _, binding := range syncResult.ProviderModelBindings {
			newBindings[binding.BindingID] = binding
		}
		checkCustomWindow := func(old, next model.ProviderModelBinding, policy model.ModelCompressionPolicy) error {
			oldWindow, newWindow := old.TokenLimits.ContextWindow, next.TokenLimits.ContextWindow
			if oldWindow != nil && newWindow != nil && *newWindow > 0 && *newWindow < *oldWindow &&
				policy.Enabled && policy.MaxOutputTokens > 0 && policy.MaxTokenLimit > *newWindow-policy.MaxOutputTokens {
				return fmt.Errorf("模型 %q 的自定义压缩策略超出新上下文窗口（%d）；请先调整压缩策略再保存", next.EffectiveDisplayName(), *newWindow)
			}
			return nil
		}
		retained := retainValidCompressionPolicyAssignments(cfg.CompressionPolicyAssignments, syncResult.ProviderModelBindings, syncResult.ModelRouteVariants)
		for i := range retained {
			assignment := &retained[i]
			if assignment.TargetType != model.CompressionTargetProviderBinding {
				continue
			}
			old, ok := oldBindings[assignment.TargetID]
			if !ok {
				continue
			}
			next := newBindings[assignment.TargetID]
			if old.CompressionPolicy == nil && next.CompressionPolicy == nil && assignment.Policy == *defaultCompressionPolicyFor(old) {
				assignment.Policy = *defaultCompressionPolicyFor(next)
				continue
			}
			if err := checkCustomWindow(old, next, assignment.Policy); err != nil {
				return err
			}
		}
		existingBindingTargets := make(map[string]bool, len(retained))
		for _, assignment := range retained {
			if assignment.TargetType == model.CompressionTargetProviderBinding {
				existingBindingTargets[assignment.TargetID] = true
			}
		}
		var newAssignments []model.ModelCompressionPolicyAssignment
		for _, binding := range syncResult.ProviderModelBindings {
			if existingBindingTargets[binding.BindingID] {
				continue
			}
			policy := binding.CompressionPolicy
			if policy == nil {
				policy = defaultCompressionPolicyFor(binding)
			} else if old, ok := oldBindings[binding.BindingID]; ok && old.CompressionPolicy != nil {
				if err := checkCustomWindow(old, binding, *policy); err != nil {
					return err
				}
			}
			newAssignments = append(newAssignments, model.ModelCompressionPolicyAssignment{
				TargetType: model.CompressionTargetProviderBinding,
				TargetID:   binding.BindingID,
				Policy:     *policy,
			})
		}

		cfg.ProviderModelBindings = syncResult.ProviderModelBindings
		cfg.ModelRouteVariants = syncResult.ModelRouteVariants
		cfg.CompressionPolicyAssignments = append(retained, newAssignments...)
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// ToggleOfficialModelGroup 批量切换官方模型分组的禁用状态
func (s *StudioService) ToggleOfficialModelGroup(modelIDs []string, enable bool) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		disabledMap := make(map[string]bool)
		for _, id := range cfg.DisabledOfficialCatalogModelIDs {
			disabledMap[id] = true
		}
		for _, id := range modelIDs {
			if enable {
				delete(disabledMap, id)
			} else {
				disabledMap[id] = true
			}
		}
		var newDisabled []string
		for id := range disabledMap {
			newDisabled = append(newDisabled, id)
		}
		cfg.DisabledOfficialCatalogModelIDs = newDisabled
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// ToggleCustomModel 切换单个自定义模型的启用状态
func (s *StudioService) ToggleCustomModel(bindingID string) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		var targetEnabled bool
		found := false
		for i := range cfg.ProviderModelBindings {
			if cfg.ProviderModelBindings[i].BindingID == bindingID {
				cfg.ProviderModelBindings[i].Enabled = !cfg.ProviderModelBindings[i].Enabled
				targetEnabled = cfg.ProviderModelBindings[i].Enabled
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("binding not found: %s", bindingID)
		}
		for i := range cfg.ModelRouteVariants {
			if cfg.ModelRouteVariants[i].BindingID != nil && *cfg.ModelRouteVariants[i].BindingID == bindingID {
				cfg.ModelRouteVariants[i].Enabled = targetEnabled
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// DeleteSingleModel 删除单个自定义模型及其关联路由与压缩策略
func (s *StudioService) DeleteSingleModel(bindingID string) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		var newBindings []model.ProviderModelBinding
		for _, binding := range cfg.ProviderModelBindings {
			if binding.BindingID != bindingID {
				newBindings = append(newBindings, binding)
			}
		}
		cfg.ProviderModelBindings = newBindings

		var newVariants []model.ModelRouteVariant
		for _, variant := range cfg.ModelRouteVariants {
			if variant.BindingID == nil || *variant.BindingID != bindingID {
				newVariants = append(newVariants, variant)
			}
		}
		cfg.ModelRouteVariants = newVariants

		var newAssignments []model.ModelCompressionPolicyAssignment
		for _, assignment := range cfg.CompressionPolicyAssignments {
			if assignment.TargetID != bindingID {
				newAssignments = append(newAssignments, assignment)
			}
		}
		cfg.CompressionPolicyAssignments = newAssignments
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// UpdateSingleModel 更新单个自定义模型的属性与配置
func (s *StudioService) UpdateSingleModel(binding model.ProviderModelBinding) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		for i, current := range cfg.ProviderModelBindings {
			if current.BindingID == binding.BindingID {
				cfg.ProviderModelBindings[i] = binding
				return nil
			}
		}
		cfg.ProviderModelBindings = append(cfg.ProviderModelBindings, binding)
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// SaveCompressionPolicy 保存策略；绑定级 nil 表示恢复默认，其它目标的 nil 表示移除指派。
func (s *StudioService) SaveCompressionPolicy(targetType string, targetID string, policy *model.ModelCompressionPolicy) error {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		var retained []model.ModelCompressionPolicyAssignment
		for _, assignment := range cfg.CompressionPolicyAssignments {
			if assignment.TargetType == targetType && assignment.TargetID == targetID {
				continue
			}
			retained = append(retained, assignment)
		}
		if policy == nil && targetType == model.CompressionTargetProviderBinding {
			for i := range cfg.ProviderModelBindings {
				if cfg.ProviderModelBindings[i].BindingID == targetID {
					// 旧配置可能在绑定上直接存有策略；恢复默认时一并清除，避免后续回落到旧值。
					cfg.ProviderModelBindings[i].CompressionPolicy = nil
					policy = defaultCompressionPolicyFor(cfg.ProviderModelBindings[i])
					break
				}
			}
		}
		if policy != nil {
			retained = append(retained, model.ModelCompressionPolicyAssignment{
				TargetType: targetType,
				TargetID:   targetID,
				Policy:     *policy,
			})
		}
		cfg.CompressionPolicyAssignments = retained
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// TestProviderModels 并发测试指定服务商下的所有已绑定模型，包含停用绑定。
// Enabled 仅约束正式路由；连通性探测不改变绑定或路由的启停状态。
func (s *StudioService) TestProviderModels(providerID string) ([]model.ModelTestResult, error) {
	cfg := s.configStore.Get()
	var targets []model.ProviderModelBinding
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == providerID {
			targets = append(targets, b)
		}
	}
	if len(targets) == 0 {
		return []model.ModelTestResult{}, nil
	}

	results := make([]model.ModelTestResult, len(targets))
	var wg sync.WaitGroup
	for i, b := range targets {
		wg.Add(1)
		go func(idx int, binding model.ProviderModelBinding) {
			defer wg.Done()
			res, _ := s.TestModelConnection(model.TestModelRequest{
				BindingID: binding.BindingID,
			})
			if res != nil {
				results[idx] = *res
			} else {
				results[idx] = model.ModelTestResult{
					BindingID: binding.BindingID,
					Status:    "error",
					Error:     "测试请求失败",
				}
			}
		}(i, b)
	}
	wg.Wait()
	return results, nil
}

// TestModelConnection 真实测试模型连通性与往返延迟
func (s *StudioService) TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	modelID := req.BindingID
	if modelID == "" {
		modelID = req.ModelID
	}

	// 1. 优先在自定义 ProviderModelBindings 中查找
	cfg := s.configStore.Get()
	for _, b := range cfg.ProviderModelBindings {
		if b.BindingID == modelID || b.ProviderModelID == modelID {
			for _, p := range cfg.Providers {
				if p.ID == b.ProviderConfigID {
					res := network.TestProviderModel(ctx, p, b.ProviderModelID)
					res.BindingID = b.BindingID
					return res, nil
				}
			}
		}
	}

	// 2. 若指定了 Provider 自身 ID（未选定具体模型），直接测试服务商端点健康
	for _, p := range cfg.Providers {
		if p.ID == modelID {
			res := network.TestProviderModel(ctx, p, "")
			res.BindingID = modelID
			return res, nil
		}
	}

	// 3. 作为官方模型测试
	accounts := s.accountStore.GetAccounts()
	activeAcc, missingAccount := resolveOfficialTestAccount(accounts, req.AccountID)
	if missingAccount {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			StatusCode: 404,
			Error:      "指定账号不存在: " + req.AccountID,
		}, nil
	}
	if activeAcc == nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			StatusCode: 401,
			Error:      "未配置或激活任何 Google 账号，无法测试官方模型",
		}, nil
	}

	var client *http.Client
	if s.clientRegistry != nil {
		client = s.clientRegistry.GetAPIClient(activeAcc)
	}
	res := network.TestOfficialModel(ctx, activeAcc, modelID, client)
	return res, nil
}

func resolveOfficialTestAccount(accounts []model.AccountInfo, requestedID string) (*model.AccountInfo, bool) {
	if requestedID != "" {
		for i := range accounts {
			if accounts[i].ID == requestedID {
				return &accounts[i], false
			}
		}
		return nil, true
	}
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].IsActive {
			return &accounts[i], false
		}
	}
	if len(accounts) > 0 {
		return &accounts[0], false
	}
	return nil, false
}

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *StudioService) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return network.TestOutboundProxy(ctx, cfg, s.outboundProbe(), s.gatewayPort()), nil
}

// outboundProbe 构造真实会话探测上下文。
func (s *StudioService) outboundProbe() network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/"),
		UserAgent: cloudCodeUserAgentProvider(s.hostManager, s.configStore)(),
	}
	if s.accountStore == nil {
		return probe
	}
	for _, account := range s.accountStore.GetAccounts() {
		if account.Status == model.AccountStatusActive || account.IsActive {
			probe.AccessToken = account.Tokens.AccessToken
			break
		}
	}
	return probe
}

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 对齐 CMP PlatformNetworkConfig.inspectOutboundProxy：纯本地检查，不发起请求。
func (s *StudioService) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return network.InspectOutboundProxy(cfg, environmentMap(), s.gatewayPort())
}

func environmentMap() map[string]string {
	out := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}

// DiagnoseNetwork 执行一次网络体检：分层探测后只返回命中的规则 ID。
//
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 10 秒内完成。
func (s *StudioService) DiagnoseNetwork() model.NetworkDiagnosis {
	port := s.gatewayPort()
	proxiesConfigured := false
	if s.configStore != nil {
		inspection := network.InspectOutboundProxy(s.configStore.Get().OutboundProxy, environmentMap(), port)
		proxiesConfigured = len(inspection.EffectiveProxies) > 0
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()
	return network.Diagnose(ctx, network.DiagnosisOptions{GatewayPort: port, ProxiesConfigured: proxiesConfigured})
}

// ExplainNetworkDiagnosis 让 AI 标题模型把体检结论润色成一句建议。
//
// 失败（未登录、网络不通、模型不支持）一律返回空串，前端保留规则文案。
func (s *StudioService) ExplainNetworkDiagnosis(diag model.NetworkDiagnosis) string {
	if s.configStore == nil {
		return ""
	}
	baseURL := s.localProxyBaseURL()
	if baseURL == "" {
		return ""
	}
	cfg := s.configStore.Get()
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")
	ctx, cancel := context.WithTimeout(s.operationContext(), 6*time.Second)
	defer cancel()
	advice, err := network.AdviseNetwork(ctx, baseURL, cfg.AITitleModel, diag, isZh)
	if err != nil {
		log.Printf("[Network] AI 建议生成失败: %v", err)
		return ""
	}
	return advice
}

// SyncOfficialModels 从 Google 官方 CloudCode PA 端点真实拉取官方模型目录
//
// 1:1 对齐 Kotlin `ProviderModelDelegate.syncOfficialModels()`：
//   - 取当前池中首个 ACTIVE 账号的凭据（含 token 自动续期）；
//   - 调用 `/v1internal:loadCodeAssist` 取 projectId；
//   - 调用 `/v1internal:fetchAvailableModels` 拉取并解析官方模型；
//   - 成功后广播事件，让前端刷新模型矩阵并持久化到本地磁盘快照缓存。
func (s *StudioService) SyncOfficialModels() error {
	return s.syncOfficialModels(context.Background())
}

func (s *StudioService) syncOfficialModels(ctx context.Context) error {
	if s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}

	accounts := s.accountStore.GetAccounts()
	var active *model.AccountInfo
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive {
			active = &accounts[i]
			break
		}
	}
	if active == nil && len(accounts) > 0 {
		active = &accounts[0]
	}
	if active == nil {
		return fmt.Errorf("请先在「账号配额」页添加或激活有效账号")
	}

	cfg := s.configStore.Get()

	// 1:1 对齐 CMP `DefaultModelService.fetchOfficialModels`：
	// 仅排除自定义模型（BYOK 注入的 catalog key），**不排除**用户手动禁用的官方模型。
	// 禁用状态只在下发 IDE 的报文里由 `removeDisabledOfficialModels` 生效，
	// 这样模型卡片仍会展示已禁用模型（仅样式不同），用户可随时重新启用。
	excludedModelIDs := make([]string, 0, len(cfg.ModelRouteVariants))
	for _, variant := range cfg.ModelRouteVariants {
		if variant.VariantID != "" {
			excludedModelIDs = append(excludedModelIDs, variant.VariantID)
		}
	}

	result, err := s.catalogProbe.Fetch(ctx, catalog.FetchOptions{
		AccessToken:      active.Tokens.AccessToken,
		RefreshToken:     active.Tokens.RefreshToken,
		ExpiryTimestamp:  active.Tokens.ExpiryTimestamp,
		TokenRefresh:     s.refreshAccountToken,
		ExcludedModelIDs: excludedModelIDs,
	})
	if err != nil {
		return fmt.Errorf("同步官方模型失败: %w", err)
	}

	// 持久化到本地磁盘缓存，保障下次启动时直接呈现真实快照
	if s.paths != nil && s.catalogProbe.RawBody() != "" {
		cachePath := s.paths.OfficialCatalogCacheFile()
		_ = os.MkdirAll(filepath.Dir(cachePath), 0755)
		_ = os.WriteFile(cachePath, []byte(s.catalogProbe.RawBody()), 0644)
	}

	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":      len(result.Models),
			"project_id": result.ProjectID,
			"host":       result.UsedHost,
		})
	}
	return nil
}

// refreshAccountToken 用 refreshToken 换取新的 accessToken，并回写到账号存储。
//
// 供 `SyncOfficialModels` 与代理链路的 401 自动续期复用。
func (s *StudioService) refreshAccountToken(refreshToken string) (string, error) {
	var acc *model.AccountInfo
	if s.accountStore != nil {
		for _, a := range s.accountStore.GetAccounts() {
			if a.Tokens.RefreshToken == refreshToken {
				copyA := a
				acc = &copyA
				break
			}
		}
	}
	accessToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessToken(refreshToken, acc, s.clientRegistry)
	if err != nil {
		return "", err
	}

	// 回写新 token 到对应账号
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].Tokens.RefreshToken == refreshToken {
			accounts[i].Tokens.AccessToken = accessToken
			accounts[i].Tokens.ExpiryTimestamp = expiresAt
			if saveErr := s.accountStore.SaveAccount(accounts[i]); saveErr == nil && s.eventBus != nil {
				s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
			}
			break
		}
	}
	return accessToken, nil
}

// =========================================================================
// 5. 会话管理大盘 (Sessions Roaming)
// =========================================================================

// sessionCustomMeta 会话 brain 目录下 custom-meta.json 的增强元数据。
type sessionCustomMeta struct {
	Title      string
	Workspace  string
	IsPinned   bool
	HostClient string
	HostDetail string
	IsSubagent bool
}

// readSessionCustomMeta 读取会话 brain 目录下的 custom-meta.json 增强元数据（置顶、自定义标题、工作区、宿主客户端及子代理标记）
func (s *StudioService) readSessionCustomMeta(sessionID string) sessionCustomMeta {
	brainRoots := []string{
		filepath.Join(s.paths.SharedRuntimeDir(), "brain", sessionID),
		filepath.Join(filepath.Dir(s.paths.SharedRuntimeDir()), "antigravity-ide", "brain", sessionID),
		filepath.Join(filepath.Dir(s.paths.SharedRuntimeDir()), "antigravity-cli", "brain", sessionID),
	}
	for _, bDir := range brainRoots {
		if custom, ok := readSessionCustomMetaFromBrainDir(bDir); ok {
			return custom
		}
	}
	return sessionCustomMeta{}
}

// readSessionCustomMetaFromBrainDir 读取指定 brain 目录下的 custom-meta.json。
func readSessionCustomMetaFromBrainDir(bDir string) (sessionCustomMeta, bool) {
	customMetaFile := filepath.Join(bDir, "custom-meta.json")
	data, err := os.ReadFile(customMetaFile)
	if err != nil || len(data) == 0 {
		return sessionCustomMeta{}, false
	}
	var meta struct {
		CustomTitle string `json:"customTitle"`
		Title       string `json:"title"`
		Workspace   string `json:"workspacePath"`
		IsPinned    bool   `json:"isPinned"`
		HostClient  string `json:"hostClient"`
		HostDetail  string `json:"hostDetail"`
		IsSubagent  bool   `json:"isSubagent"`
	}
	if json.Unmarshal(data, &meta) != nil {
		return sessionCustomMeta{}, false
	}
	custom := sessionCustomMeta{
		Workspace:  meta.Workspace,
		IsPinned:   meta.IsPinned,
		HostClient: meta.HostClient,
		HostDetail: meta.HostDetail,
		IsSubagent: meta.IsSubagent,
	}
	if meta.CustomTitle != "" {
		custom.Title = meta.CustomTitle
	} else if meta.Title != "" {
		custom.Title = meta.Title
	}
	return custom, true
}

// updateSessionCustomMeta 原子更新会话 brain 目录下的 custom-meta.json
func (s *StudioService) updateSessionCustomMeta(sessionID string, transform func(map[string]any)) {
	brainDir := filepath.Join(s.paths.SharedRuntimeDir(), "brain", sessionID)
	_ = os.MkdirAll(brainDir, 0755)
	customMetaPath := filepath.Join(brainDir, "custom-meta.json")
	dataMap := make(map[string]any)
	if raw, err := os.ReadFile(customMetaPath); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &dataMap)
	}
	transform(dataMap)
	dataMap["updatedAt"] = time.Now().UnixMilli()
	if bytes, err := json.MarshalIndent(dataMap, "", "  "); err == nil {
		_ = os.WriteFile(customMetaPath, bytes, 0644)
	}
}

// TogglePinSession 切换会话置顶状态
func (s *StudioService) TogglePinSession(sessionID string) error {
	s.updateSessionCustomMeta(sessionID, func(meta map[string]any) {
		current, _ := meta["isPinned"].(bool)
		meta["isPinned"] = !current
	})
	return nil
}

// GetSessions 条件筛选并返回跨端会话列表
//
// 数据底座对齐 CMP：三端物理根目录独立扫描后合并，已剔除子代理、删除墓碑与幽灵行。
func (s *StudioService) GetSessions(filter model.SessionFilter) ([]model.SessionItem, error) {
	items := s.buildSessionCatalog()

	var filtered []model.SessionItem
	qLower := strings.ToLower(strings.TrimSpace(filter.Query))
	for _, it := range items {
		if filter.SourceType != nil && *filter.SourceType != "" && *filter.SourceType != "all" {
			if it.SourceType != *filter.SourceType {
				continue
			}
		}
		if filter.SelectedWorkspace != nil && *filter.SelectedWorkspace != "" {
			if it.WorkspaceName != *filter.SelectedWorkspace && it.WorkspacePath != *filter.SelectedWorkspace {
				continue
			}
		}
		if qLower != "" {
			match := strings.Contains(strings.ToLower(it.Title), qLower) ||
				strings.Contains(strings.ToLower(it.ID), qLower) ||
				strings.Contains(strings.ToLower(it.WorkspaceName), qLower)
			if !match {
				continue
			}
		}
		filtered = append(filtered, it)
	}

	// 排序：置顶会话一律排在最前
	switch filter.SortOrder {
	case model.SessionSortOrderInteractions:
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].StepCount > filtered[j].StepCount
		})
	case model.SessionSortOrderTitle:
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].Title < filtered[j].Title
		})
	default: // Recent
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].UpdatedAtEpochMillis > filtered[j].UpdatedAtEpochMillis
		})
	}

	return filtered, nil
}

// GenerateSessionTitles 根据会话内容自动生成候选标题。
//
// 上下文不再只取第一条 prompt：按时间收集用户诉求（近期预算更大），
// 再把工程名、涉及文件、提交信息、文档标题作为辅助参考交给模型，
// 这样标题才跟会话真正相关，而不是复述某个局部动作。
func (s *StudioService) GenerateSessionTitles(sessionID string, rejectedTitles []string) ([]string, error) {
	root, hasRoot := s.sessionRootFor(sessionID)
	if !hasRoot {
		return nil, fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
	}

	cfg := s.configStore.Get()
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")

	brainDir := filepath.Join(root.rootDir, "brain", sessionID)
	cliHistory := filepath.Join(filepath.Dir(root.rootDir), "antigravity-cli", "history.jsonl")

	contextText := session.ExtractTitleContext(session.TitleContextOptions{
		TranscriptPath:     resolveTranscriptPath(brainDir),
		TranscriptFullPath: filepath.Join(brainDir, ".system_generated", "logs", "transcript_full.jsonl"),
		TaskPath:           filepath.Join(brainDir, "task.md"),
		PlanPath:           filepath.Join(brainDir, "implementation_plan.md"),
		WalkthroughPath:    filepath.Join(brainDir, "walkthrough.md"),
		CLIHistoryPath:     cliHistory,
		SessionID:          sessionID,
		WorkspaceName:      s.sessionWorkspaceName(sessionID, root),
		CurrentTitle:       s.sessionCurrentTitle(sessionID, root),
		IsZh:               isZh,
	})

	// 转录不可用时退回旧口径：steps 里的 user_prompt / 汇总库预览
	if strings.TrimSpace(contextText) == "" {
		contextText = s.fallbackSessionPrompt(sessionID)
	}
	if strings.TrimSpace(contextText) == "" {
		if local := session.LocalSemanticRefine(""); len(local) > 0 {
			return local, nil
		}
		return nil, fmt.Errorf("没有可用于生成标题的会话内容")
	}

	currentTitle := s.sessionCurrentTitle(sessionID, root)
	if active := s.firstUsableAccount(); active != nil {
		var client *http.Client
		if s.clientRegistry != nil {
			client = s.clientRegistry.GetAPIClient(active)
		}

		request := session.TitleRequest{
			Conversation:   contextText,
			CurrentTitle:   currentTitle,
			RejectedTitles: rejectedTitles,
			RequestedCount: 4,
		}
		if len(rejectedTitles) > 0 {
			request.RetryInstruction = "上一批候选已被拒绝，请补充 4 个新候选。已拒绝项已加入 rejectedTitles，请严格遵守长度、语言与排除规则。"
		}

		// 选中的模型决定走哪条链路：
		// Gemini 走官方 CloudCode 原生端点；其它供应商（BYOK 等）只能由本地代理按配置路由。
		if isGeminiModel(cfg.AITitleModel) {
			for _, modelID := range titleModelCandidates(cfg.AITitleModel) {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				titles, err := session.GenerateTitlesWithGemini(ctx, active, modelID, request, isZh, client)
				cancel()
				if err == nil && len(titles) > 0 {
					return titles, nil
				}
				if err != nil {
					log.Printf("[Title] 模型 %s 生成失败: %v", modelID, err)
				}
			}
		} else if baseURL := s.localProxyBaseURL(); baseURL != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			titles, err := session.GenerateTitlesViaChatCompletions(
				ctx, baseURL, cfg.AITitleModel, session.BuildTitlePrompt(isZh, request.RequestedCount), request, isZh, client,
			)
			cancel()
			if err == nil && len(titles) > 0 {
				return titles, nil
			}
			log.Printf("[Title] 模型 %s 经本地代理生成失败: %v", cfg.AITitleModel, err)
		} else {
			log.Printf("[Title] 模型 %s 需要本地代理路由，但代理端口不可用", cfg.AITitleModel)
		}
	}

	// 云端不可用时仍给真实内容派生的候选，绝不返回固定假数据
	return session.LocalSemanticRefine(contextText), nil
}

// sessionRootFor 定位会话所在的物理根目录（App / IDE / CLI）。
func (s *StudioService) sessionRootFor(sessionID string) (sessionRoot, bool) {
	for _, root := range s.sessionRoots() {
		if dirExists(filepath.Join(root.rootDir, "brain", sessionID)) ||
			fileExists(filepath.Join(root.rootDir, "conversations", sessionID+".db")) ||
			fileExists(filepath.Join(root.rootDir, "conversations", sessionID+".pb")) {
			return root, true
		}
	}
	return sessionRoot{}, false
}

// sessionCurrentTitle 读取会话当前标题（自定义标题优先）。
func (s *StudioService) sessionCurrentTitle(sessionID string, root sessionRoot) string {
	if custom := s.readSessionCustomMeta(sessionID); strings.TrimSpace(custom.Title) != "" {
		return strings.TrimSpace(custom.Title)
	}
	dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
	if !fileExists(dbPath) {
		return ""
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode(ro)", dbPath))
	if err != nil {
		return ""
	}
	defer db.Close()

	var title string
	if err := db.QueryRow("SELECT title FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&title); err != nil {
		return ""
	}
	return strings.TrimSpace(title)
}

// sessionWorkspaceName 读取会话所属工程名（用于标题上下文里的辅助定位）。
func (s *StudioService) sessionWorkspaceName(sessionID string, root sessionRoot) string {
	if workspace := session.ReadSessionDBWorkspace(filepath.Join(root.rootDir, "conversations", sessionID+".db")); workspace != "" {
		return filepath.Base(workspace)
	}
	if custom := s.readSessionCustomMeta(sessionID); strings.TrimSpace(custom.Workspace) != "" {
		return filepath.Base(custom.Workspace)
	}
	return ""
}

// fallbackSessionPrompt 旧口径兜底：steps 里的 user_prompt 或汇总库预览。
func (s *StudioService) fallbackSessionPrompt(sessionID string) string {
	stepsDir := filepath.Join(s.paths.SharedRuntimeDir(), "brain", sessionID, ".system_generated", "steps")
	if entries, err := os.ReadDir(stepsDir); err == nil {
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			raw, readErr := os.ReadFile(filepath.Join(stepsDir, entry.Name()))
			if readErr != nil {
				continue
			}
			var step map[string]any
			if json.Unmarshal(raw, &step) == nil {
				if prompt, ok := step["user_prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
					return prompt
				}
			}
		}
	}

	dbPath := filepath.Join(s.paths.SharedRuntimeDir(), "conversation_summaries.db")
	if !fileExists(dbPath) {
		return ""
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode(ro)", dbPath))
	if err != nil {
		return ""
	}
	defer db.Close()

	var preview, title string
	if err := db.QueryRow("SELECT preview, title FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&preview, &title); err != nil {
		return ""
	}
	if strings.TrimSpace(preview) != "" {
		return preview
	}
	return title
}

// isGeminiModel 判断模型是否可走官方 CloudCode 的 Gemini 原生端点。
func isGeminiModel(modelID string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelID)), "gemini")
}

// localProxyBaseURL 返回本地代理的基址（未启动时返回空串）。
func (s *StudioService) localProxyBaseURL() string {
	if s.proxyServer == nil {
		return ""
	}
	port := s.proxyServer.GetActualPort()
	if port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// titleModelCandidates 标题生成的模型梯队：配置项优先，其余为官方 Gemini 兜底。
func titleModelCandidates(preferred string) []string {
	ladder := []string{"gemini-3.8-flash-high", "gemini-3.8-flash-medium", "gemini-2.5-flash"}
	cleaned := strings.TrimSpace(preferred)
	if cleaned == "" {
		return ladder
	}
	result := []string{cleaned}
	for _, model := range ladder {
		if model != cleaned {
			result = append(result, model)
		}
	}
	return result
}

// firstUsableAccount 取当前可用的账号（活跃优先，其次任意有凭据的账号）。
func (s *StudioService) firstUsableAccount() *model.AccountInfo {
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].IsActive {
			if accounts[i].Tokens.AccessToken != "" {
				return &accounts[i]
			}
		}
	}
	for i := range accounts {
		if accounts[i].Tokens.AccessToken != "" {
			return &accounts[i]
		}
	}
	return nil
}

// RenameSession 重命名会话标题并更新 SQLite 数据库，同时回写宿主物理索引。
func (s *StudioService) RenameSession(sessionID string, newTitle string) error {
	dbPath := filepath.Join(s.paths.SharedRuntimeDir(), "conversation_summaries.db")
	sourceType := model.SessionSourceCLI

	if fi, err := os.Stat(dbPath); err == nil && !fi.IsDir() {
		dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath)
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return err
		}
		defer db.Close()

		var source string
		if err := db.QueryRow("SELECT source FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&source); err == nil {
			sourceType = sessionSourceTypeFromDB(source)
		}

		if _, err := db.Exec("UPDATE conversation_summaries SET title = ? WHERE conversation_id = ?", newTitle, sessionID); err != nil {
			return err
		}
	}

	s.updateSessionCustomMeta(sessionID, func(meta map[string]any) {
		meta["customTitle"] = newTitle
	})

	s.syncHostSessionRename(sourceType, sessionID, newTitle)
	return nil
}

// DeleteSession 从数据库与物理磁盘彻底删除会话，并清理各宿主索引。
func (s *StudioService) DeleteSession(sessionID string) error {
	_, err := s.DeleteSessions([]string{sessionID})
	return err
}

// DeleteSessions 单次事务删除多个会话，并逐项清理物理目录与宿主索引。
//
// 会话可能落在三个物理根目录（App / IDE / CLI）中的任一一个，删除必须逐根落实：
// 会话库行 + conversations/<id>.db(+wal/shm)/.pb + brain/<id> + 删除墓碑，
// 否则 IDE/CLI 端的会话会“假删除”并在下次刷新时复活。
func (s *StudioService) DeleteSessions(sessionIDs []string) (int, error) {
	cleaned := validSessionIDs(sessionIDs)
	if len(cleaned) == 0 {
		return 0, nil
	}

	for _, root := range s.sessionRoots() {
		if !dirExists(root.rootDir) {
			continue
		}
		deleteSessionsFromRoot(root.rootDir, cleaned)
	}

	for _, sessionID := range cleaned {
		s.syncHostSessionDelete(sessionID)
	}
	return len(cleaned), nil
}

// deleteSessionsFromRoot 在指定根目录下彻底删除会话文件、库行并写入删除墓碑。
func deleteSessionsFromRoot(rootDir string, sessionIDs []string) {
	deleteSessionSummaryRows(rootDir, sessionIDs)

	for _, sessionID := range sessionIDs {
		for _, suffix := range []string{".db", ".db-wal", ".db-shm", ".pb"} {
			_ = os.Remove(filepath.Join(rootDir, "conversations", sessionID+suffix))
		}
		_ = os.RemoveAll(filepath.Join(rootDir, "brain", sessionID))
	}

	markSessionsDeleted(rootDir, sessionIDs)
}

// deleteSessionSummaryRows 从根目录的 conversation_summaries.db 中移除会话行。
func deleteSessionSummaryRows(rootDir string, sessionIDs []string) {
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	if !fileExists(dbPath) {
		return
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath))
	if err != nil {
		return
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return
	}
	for _, sessionID := range sessionIDs {
		if _, err := tx.Exec("DELETE FROM conversation_summaries WHERE conversation_id = ?", sessionID); err != nil {
			_ = tx.Rollback()
			return
		}
	}
	_ = tx.Commit()
}

// markSessionsDeleted 写入删除墓碑（对齐 CMP markSessionsAsDeleted），
// 防止宿主索引或 brain 目录残留导致会话在下次扫描时死灰复然。
func markSessionsDeleted(rootDir string, sessionIDs []string) {
	trashDir := filepath.Join(rootDir, ".trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return
	}
	markerPath := filepath.Join(trashDir, "deleted_sessions.txt")
	existing := loadDeletedSessionIDs(rootDir)

	var builder strings.Builder
	for id := range existing {
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	for _, id := range sessionIDs {
		if existing[id] {
			continue
		}
		existing[id] = true
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	_ = os.WriteFile(markerPath, []byte(builder.String()), 0o644)
}

func validSessionIDs(sessionIDs []string) []string {
	seen := make(map[string]struct{}, len(sessionIDs))
	out := make([]string, 0, len(sessionIDs))
	for _, raw := range sessionIDs {
		id := strings.TrimSpace(raw)
		if id == "" || filepath.Base(id) != id {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// MoveSessionWorkspace 变更会话归属的工作区，并回写宿主物理索引。
func (s *StudioService) MoveSessionWorkspace(sessionID string, newWorkspace string) error {
	dbPath := filepath.Join(s.paths.SharedRuntimeDir(), "conversation_summaries.db")
	sourceType := model.SessionSourceCLI

	if fi, err := os.Stat(dbPath); err == nil && !fi.IsDir() {
		dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath)
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return err
		}
		defer db.Close()

		var source string
		if err := db.QueryRow("SELECT source FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&source); err == nil {
			sourceType = sessionSourceTypeFromDB(source)
		}

		workspaceURIs, err := json.Marshal([]string{newWorkspace})
		if err != nil {
			return err
		}
		if _, err := db.Exec("UPDATE conversation_summaries SET workspace_uris = ? WHERE conversation_id = ?", string(workspaceURIs), sessionID); err != nil {
			return err
		}
	}

	s.updateSessionCustomMeta(sessionID, func(meta map[string]any) {
		meta["workspacePath"] = newWorkspace
	})

	s.syncHostSessionWorkspace(sourceType, sessionID, newWorkspace)
	return nil
}

func sessionSourceTypeFromDB(source string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(source))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "standalone_app", "standalone", "app", "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0", "antigravity_app", "antigravityapp", "agyhub", "agy_hub", "hub", "":
		return model.SessionSourceStandaloneApp
	case "cli", "antigravity_cli", "antigravitycli", "agy", "terminal", "cortex_trajectory_source_cli":
		return model.SessionSourceCLI
	case "vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio", "extension", "vscode_extension", "cursor", "windsurf", "vscodium", "codium", "code":
		return model.SessionSourceVSCode
	case "android_studio", "androidstudio", "as":
		return model.SessionSourceAndroidStudio
	case "intellij", "idea", "intellij_idea", "intellijidea":
		return model.SessionSourceIntelliJ
	case "xcode", "xcode_app", "xcodeapp":
		return model.SessionSourceXcode
	case "zed", "zed_editor", "zededitor":
		return model.SessionSourceZed
	case "jetbrains", "jet_brains", "webstorm", "pycharm", "clion", "goland", "rider", "rubymine", "appcode", "fleet", "rustrover", "rust_rover", "datagrip", "data_grip", "phpstorm", "php_storm", "aqua":
		return model.SessionSourceJetBrains
	case "ide", "antigravity_ide", "antigravityide", "cockpit", "cockpit_plugin", "plugin", "cortex_trajectory_source_ide":
		return model.SessionSourceIDE
	default:
		return model.SessionSourceIDE
	}
}

func (s *StudioService) syncHostSessionRename(sourceType model.SessionSourceType, sessionID string, newTitle string) {
	home, _ := os.UserHomeDir()
	stateDB, _ := host.ResolveStateDbPath(model.HostTypeIDE)
	host.SyncHostSessionRename(sourceType, sessionID, newTitle, home, stateDB)

	if s.hostManager == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.hostManager.GetConnectRPCHandler().BroadcastConversationAnnotations(ctx, sessionID, newTitle)
	}()
}

func (s *StudioService) syncHostSessionDelete(sessionID string) {
	home, _ := os.UserHomeDir()
	stateDB, _ := host.ResolveStateDbPath(model.HostTypeIDE)
	host.PurgeHostSession(sessionID, home, stateDB)

	if s.hostManager == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.hostManager.GetConnectRPCHandler().BroadcastDeleteCascade(ctx, sessionID)
	}()
}

func (s *StudioService) syncHostSessionWorkspace(sourceType model.SessionSourceType, sessionID string, newWorkspace string) {
	home, _ := os.UserHomeDir()
	stateDB, _ := host.ResolveStateDbPath(model.HostTypeIDE)
	host.SyncHostSessionWorkspace(sourceType, sessionID, newWorkspace, home, stateDB)
}

// RevealInFileManager 在操作系统文件管理器中高亮定位文件或目录
func (s *StudioService) RevealInFileManager(targetPath string) error {
	if targetPath == "" {
		targetPath = s.paths.SharedRuntimeDir()
	}
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat(targetPath); err == nil {
			return exec.Command("open", "-R", targetPath).Start()
		}
		return exec.Command("open", targetPath).Start()
	} else if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", fmt.Sprintf("/select,%s", targetPath)).Start()
	} else {
		info, err := os.Stat(targetPath)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			targetPath = filepath.Dir(targetPath)
		}
		cmd := exec.Command("xdg-open", targetPath)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}

// =========================================================================
// 6. 用量统计走势 (Usage Analytics & Trends)
// =========================================================================

// GetUsageStats 聚合指定时间跨度的用量统计实体。
//
// timeRange 为 "custom" 时必须提供 customRange，否则按无效区间返回零值统计。
// filters 为 nil 表示不做来源/模型筛选；1:1 对齐 Kotlin UsageRepository 的
// selectedSources / selectedModel 聚合输入。
// 1:1 对齐 Kotlin `UsageTimeUtils` 的 TimeBounds 解析语义。
func (s *StudioService) GetUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return s.queryUsageStats(timeRange, customRange, filters, false)
}

// RefreshUsageStats 绕过汇总缓存及扫描间隔，供用量页手动刷新。
func (s *StudioService) RefreshUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return s.queryUsageStats(timeRange, customRange, filters, true)
}

func (s *StudioService) queryUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter, force bool) (*model.UsageStats, error) {
	s.pricingMu.Lock()
	pricing, err := s.pricingSnapshotLocked()
	repo := s.usageRepo
	s.pricingMu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo == nil {
		repo = store.NewUsageRepository(s.paths, pricing)
		if s.activityStore != nil && s.activityStore.DB() != nil {
			repo.SetDB(s.activityStore.DB())
		}
		defer repo.Close()
	}
	return repo.QueryUsageStatsWithPricing(timeRange, customRange, filters, pricing, force)
}

func (s *StudioService) pricingSnapshot() (*store.PricingCatalog, error) {
	s.pricingMu.Lock()
	defer s.pricingMu.Unlock()
	return s.pricingSnapshotLocked()
}

// 调用方持有 pricingMu；配置必须在锁内读取，不能发布并发保存前的旧配置。
func (s *StudioService) pricingSnapshotLocked() (*store.PricingCatalog, error) {
	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	path := ""
	if cfg.CustomPricingPath != nil {
		path = *cfg.CustomPricingPath
	}
	aliases := make(map[string][]string)
	for _, canonical := range cfg.CanonicalModels {
		if len(canonical.PricingAliases) > 0 {
			aliases[canonical.CanonicalModelID] = canonical.PricingAliases
		}
	}
	if s.pricingCatalog == nil {
		s.pricingCatalog = store.NewPricingCatalog(s.paths)
	}
	catalog := s.pricingCatalog
	if err := catalog.Configure(path, aliases); err != nil {
		if path != "" || !errors.Is(err, os.ErrNotExist) {
			if s.proxyServer != nil {
				s.proxyServer.SetPricingCatalog(nil)
			}
			return nil, fmt.Errorf("configure usage pricing: %w", err)
		}
		// 默认文件缺失不复用上次的价格，也不替换目录，以便下次查询重试原路径。
		catalog = store.NewPricingCatalogFromJSON(nil)
	}
	snapshot := catalog.Snapshot()
	if s.proxyServer != nil {
		s.proxyServer.SetPricingCatalog(snapshot)
	}
	return snapshot, nil
}

// GetUsageMetrics 兼容旧版本用量报表查询
func (s *StudioService) GetUsageMetrics() (map[string]any, error) {
	return s.activityStore.GetUsageMetrics()
}

// =========================================================================
// 7. 调用日志与审计 (Activity Logs & Auditing)
// =========================================================================

// GetRecentLogs 获取概览最近已结束的调用日志；在途请求由会话事件提供。
func (s *StudioService) GetRecentLogs(limit int) ([]model.ActivityLog, error) {
	return s.activityStore.ListRecentCompleted(limit)
}

// QueryLogs 条件分页查询调用日志
func (s *StudioService) QueryLogs(page, pageSize int, search, modelID string, statusCode int) (model.ActivityLogPage, error) {
	return s.activityStore.QueryLogs(page, pageSize, search, modelID, statusCode)
}

// GetActivityLogs 结构化分页查询调用日志（支持六个维度过滤）。
func (s *StudioService) GetActivityLogs(query *model.ActivityQuery) (*model.ActivityPage, error) {
	if query == nil {
		query = &model.ActivityQuery{Page: 1, PageSize: 20}
	}
	res, err := s.activityStore.QueryLogsFilter(*query)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// GetModelLatencyStats 结构化查询当前筛选范围内的全量模型耗时与生成速率统计。
func (s *StudioService) GetModelLatencyStats(query *model.ActivityQuery) (*model.ModelLatencyOverview, error) {
	if s.activityStore == nil {
		return nil, fmt.Errorf("活动存储未初始化")
	}
	var filter model.ActivityLogFilter
	if query != nil {
		filter = *query
	}
	overview, err := s.activityStore.GetModelLatencyOverview(filter)
	if err != nil {
		return nil, err
	}
	return &overview, nil
}

// GetActivityDbDirectory 返回调用日志数据库所在目录，供前端"打开目录"使用。
func (s *StudioService) GetActivityDbDirectory() (string, error) {
	if s.paths == nil {
		return "", fmt.Errorf("存储路径未初始化")
	}
	dbPath := s.paths.ActivityDBPath()
	if strings.TrimSpace(dbPath) == "" {
		return "", fmt.Errorf("未配置数据库路径")
	}
	return filepath.Dir(dbPath), nil
}

// GetActivityFilterFacets 返回调用日志筛选面板的候选维度与真实计数。
func (s *StudioService) GetActivityFilterFacets(limit int) (*model.ActivityFilterFacets, error) {
	if s.activityStore == nil {
		return &model.ActivityFilterFacets{}, fmt.Errorf("活动存储未初始化")
	}
	facets, err := s.activityStore.ActivityFilterFacets(limit)
	if err != nil {
		return nil, err
	}
	return &facets, nil
}

// GetLogPayload 获取请求与响应详细数据
func (s *StudioService) GetLogPayload(logID string) (*model.ActivityPayload, error) {
	return s.activityStore.GetPayload(logID)
}

// ClearLogs 清空历史日志与报文
func (s *StudioService) ClearLogs() error {
	return s.activityStore.ClearLogs()
}

// GetActivityDbSizeBytes 返回活动日志库的物理占用（db + wal + shm），供设置页展示。
func (s *StudioService) GetActivityDbSizeBytes() int64 {
	if s.activityStore == nil {
		return 0
	}
	size, err := s.activityStore.DatabaseSizeBytes()
	if err != nil {
		log.Printf("[ActivityStore] 统计数据库体积失败: %v", err)
		return 0
	}
	return size
}

// =========================================================================
// 8. 宿主生态探测与控制 (Host Ecosystem Probing)
// =========================================================================

// GetHosts 扫描并返回宿主环境探测状态
func (s *StudioService) GetHosts() []model.HostDetailedStatus {
	return s.getHosts(false)
}

// RefreshHosts 强制重新扫描宿主环境探测状态（绕过缓存，保证实时一致性）
func (s *StudioService) RefreshHosts() []model.HostDetailedStatus {
	return s.getHosts(true)
}

// getHosts 探测宿主状态；fresh 为 true 时绕过探测缓存（强一致场景）。
func (s *StudioService) getHosts(fresh bool) []model.HostDetailedStatus {
	return s.getHostsContext(s.operationContext(), fresh)
}

func (s *StudioService) getHostsContext(ctx context.Context, fresh bool) []model.HostDetailedStatus {
	if s.hostManager == nil {
		return nil
	}
	if s.configStore != nil {
		cfg := s.configStore.Get()
		s.hostManager.SetCustomPaths(cfg.CustomHostPaths)
	}
	port := s.gatewayPort()
	var hosts []model.HostDetailedStatus
	var err error
	if fresh {
		hosts, err = s.hostManager.DetectAllFreshContext(ctx, port)
	} else {
		hosts, err = s.hostManager.DetectAllContext(ctx, port)
	}
	if err != nil && ctx.Err() == nil {
		log.Printf("[Host] detect: %v", err)
	}
	return hosts
}

// HostPathExists 判定自定义宿主路径是否真实存在（文件或目录）。
//
// 供设置页在用户手输路径时给三态提示，避免保存后才在探测阶段静默失效。
func (s *StudioService) HostPathExists(targetPath string) bool {
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return false
	}
	_, err := os.Stat(trimmed)
	return err == nil
}

// CheckHostVersions 强制或非强制检测所有宿主组件最新版本
func (s *StudioService) CheckHostVersions(force bool) []model.HostDetailedStatus {
	// 强制刷新时绕过探测缓存，避免拿到上一次采样的版本号做比较。
	hosts := s.getHosts(force)
	if s.hostManager != nil && s.hostManager.GetVersionChecker() != nil {
		versions := make(map[string]string, len(hosts))
		for _, h := range hosts {
			key := string(h.Type)
			if h.Type == model.HostTypeExtension || h.Type == model.HostTypeVSCode {
				key = "extension"
			}
			versions[key] = h.Version
		}
		ctx, cancel := context.WithTimeout(s.operationContext(), 10*time.Second)
		defer cancel()
		results := s.hostManager.GetVersionChecker().CheckAll(ctx, versions, force)
		for i := range hosts {
			key := string(hosts[i].Type)
			if hosts[i].Type == model.HostTypeExtension || hosts[i].Type == model.HostTypeVSCode {
				key = "extension"
			}
			if verInfo, ok := results[key]; ok && verInfo.LatestVersion != "" {
				hosts[i].LatestVersion = verInfo.LatestVersion
				hosts[i].HasUpdate = verInfo.HasUpdate
				hosts[i].RolloutPercent = verInfo.RolloutPercent
				hosts[i].VersionUpdateURL = verInfo.ReleaseURL
			}
		}
	}
	return hosts
}

// StartHostWatcher 启动宿主状态监视：仅在安装/运行/接管状态变化时广播事件。
//
// 对齐 CMP HostEventHub 的实时推送语义；Go 版以轮询 + 指纹比对实现。
func (s *StudioService) StartHostWatcher() {
	if s == nil {
		return
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	parent := s.lifecycleCtx
	if parent == nil {
		parent = context.Background()
	}
	s.startHostWatcherLocked(parent)
}

func (s *StudioService) startHostWatcherLocked(parent context.Context) {
	if s.closed || s.hostWatcher != nil || s.proxyServer == nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.hostWatcherCancel = cancel
	s.hostWatcher = host.NewHostWatcherWithContext(
		func(ctx context.Context) []model.HostDetailedStatus { return s.getHostsContext(ctx, false) },
		3*time.Second,
		func(ctx context.Context, changed []model.HostDetailedStatus) {
			if s.eventBus == nil {
				return
			}
			port := s.proxyServer.GetActualPort()
			for _, item := range changed {
				log.Printf("[Host] watch host=%s state=%s config=%s running=%v", item.Type, item.IntegrationState, item.ConfigurationState, item.IsRunning)
				// 宿主（及其 Language Server）重新启动后，接管必须重新下发，
				// 否则界面显示已接管、请求实际仍直连官方。
				if item.IsRunning && item.IntegrationState == "MANAGED" && port > 0 {
					s.rebroadcastHostIntegrations(ctx, port)
				}
				if ctx.Err() != nil {
					return
				}
				s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
					HostType:         item.Type,
					Name:             item.Name,
					IsInstalled:      item.IsInstalled,
					InstallPath:      item.InstallPath,
					Version:          item.Version,
					IsRunning:        item.IsRunning,
					IntegrationState: string(item.IntegrationState),
					Port:             port,
				})
			}
		},
	)
	s.hostWatcher.StartContext(ctx)

	// 启动后按已有接管收据重新下发端点，并开启周期性对账：
	// 接管是运行时状态，重启后只剩收据，必须主动补齐，否则界面显示已接管、实际直连。
	reapplyDone := make(chan struct{})
	s.hostReapplyDone = reapplyDone
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		defer close(reapplyDone)
		s.reapplyHostIntegrations(ctx)
	}()
	s.startHostReconcilerLocked(ctx)
}

// startHostReconcilerLocked 启动接管的周期性对账；调用方持有 lifecycleMu。
func (s *StudioService) startHostReconcilerLocked(ctx context.Context) {
	if s.hostWatcher == nil || s.hostReconcilerStop != nil {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.hostReconcilerStop = stop
	s.hostReconcilerDone = done
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		defer close(done)
		ticker := time.NewTicker(hostReconcileInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				port := s.gatewayPort()
				if port <= 0 {
					continue
				}
				managed := false
				for _, h := range s.getHostsContext(ctx, false) {
					if h.IsRunning && h.IntegrationState == "MANAGED" {
						managed = true
						break
					}
				}
				if managed {
					s.rebroadcastHostIntegrations(ctx, port)
				}
			}
		}
	}()
}

// reapplyHostIntegrations 在启动后按已有接管收据重新下发端点。
func (s *StudioService) reapplyHostIntegrations(ctx context.Context) {
	if s.hostManager == nil || s.proxyServer == nil {
		return
	}
	port := s.gatewayPort()
	if err := s.hostManager.ReapplyActiveIntegrationsContext(ctx, port); err != nil && ctx.Err() == nil {
		log.Printf("[Host] reapply integrations: %v", err)
	}

	for i := 0; i < 20; i++ {
		if ctx.Err() != nil || s.rebroadcastHostIntegrations(ctx, port) > 0 {
			return
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *StudioService) rebroadcastHostIntegrations(ctx context.Context, port int) int {
	count, err := s.hostManager.RebroadcastActiveIntegrationsContext(ctx, port)
	if err != nil && ctx.Err() == nil {
		log.Printf("[Host] rebroadcast integrations: %v", err)
	}
	return count
}

// StopHostWatcher 停止宿主状态监视与接管对账，并等待二者退出。
func (s *StudioService) StopHostWatcher() {
	if s == nil {
		return
	}
	s.lifecycleMu.Lock()
	cancel := s.hostWatcherCancel
	watcher := s.hostWatcher
	reapplyDone := s.hostReapplyDone
	reconcilerStop := s.hostReconcilerStop
	reconcilerDone := s.hostReconcilerDone
	s.hostWatcherCancel = nil
	s.hostWatcher = nil
	s.hostReapplyDone = nil
	s.hostReconcilerStop = nil
	s.hostReconcilerDone = nil
	if reconcilerStop != nil {
		close(reconcilerStop)
	}
	s.lifecycleMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if watcher != nil {
		watcher.Stop()
	}
	if reapplyDone != nil {
		<-reapplyDone
	}
	if reconcilerDone != nil {
		<-reconcilerDone
	}
}

// InjectHostProxy 注入宿主代理配置；完整状态由 HostWatcher 广播，RPC 不等待账号探测。
func (s *StudioService) InjectHostProxy(hostType string) error {
	start := time.Now()
	port := s.proxyServer.GetActualPort()
	log.Printf("[Host] inject started host=%s port=%d", hostType, port)
	err := s.hostManager.InjectProxyContext(s.operationContext(), model.HostType(hostType), port)
	log.Printf("[Host] inject host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
	return err
}

// RestoreHostProxy 恢复宿主为直连；完整状态由 HostWatcher 广播，RPC 不等待账号探测。
func (s *StudioService) RestoreHostProxy(hostType string) error {
	start := time.Now()
	port := s.proxyServer.GetActualPort()
	log.Printf("[Host] restore started host=%s port=%d", hostType, port)
	err := s.hostManager.RestoreProxyContext(s.operationContext(), model.HostType(hostType))
	log.Printf("[Host] restore host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
	return err
}

// ControlHostProcess 真实启动、终止或重启宿主进程
func (s *StudioService) ControlHostProcess(hostType string, action string) (*model.HostControlResult, error) {
	if s.configStore != nil {
		host.DefaultProcessManager.SetCustomPaths(s.configStore.Get().CustomHostPaths)
	}
	res, err := host.DefaultProcessManager.ControlHostProcessContext(s.operationContext(), model.HostType(hostType), action)
	if err == nil && s.eventBus != nil {
		port := s.proxyServer.GetActualPort()
		status := s.hostManager.DetectHost(model.HostType(hostType), port)
		s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:         status.Type,
			Name:             status.Name,
			IsInstalled:      status.IsInstalled,
			InstallPath:      status.InstallPath,
			Version:          status.Version,
			IsRunning:        status.IsRunning,
			IntegrationState: string(status.IntegrationState),
			Port:             port,
		})
	}
	return res, err
}

// MigrateSharedHostEnvironment 仅按已有 ownership 收据安全恢复本应用托管的环境变量。
func (s *StudioService) MigrateSharedHostEnvironment() error {
	store := host.GetDefaultOwnershipStore()
	err := store.MigrateLegacyEnvironment()
	if err == nil && s.eventBus != nil {
		s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:         "env",
			IntegrationState: "MIGRATED",
			Port:             s.proxyServer.GetActualPort(),
		})
	}
	return err
}

// IsCockpitPluginInstalled 探测 Antigravity Cockpit 插件是否已安装（1:1 对齐 CMP DefaultHostService.isCockpitPluginInstalled）
func (s *StudioService) IsCockpitPluginInstalled() bool {
	return host.IsCockpitPluginInstalled()
}

// =========================================================================
// 9. 全景驾驶舱与代理控制 (Overview Cockpit & Gateway Control)
// =========================================================================

// GetOverviewData 聚合全景调度驾驶舱综合状态数据
func (s *StudioService) GetOverviewData() (*model.OverviewData, error) {
	port := s.gatewayPort()
	isRunning := false
	activeReqs := 0
	if s.proxyServer != nil {
		isRunning = s.proxyServer.IsRunning()
		activeReqs = s.proxyServer.GetActiveRequestsCount()
	}

	todayReqs, avgLatencySec, _ := s.activityStore.GetTodayStats()
	avgLatencyText := "--"
	if avgLatencySec > 0 {
		avgLatencyText = fmt.Sprintf("%.1f s", avgLatencySec)
	}

	hosts := s.hostManager.DetectAll(port)

	strategy := s.accountPool.GetStrategy()
	strategyName := "故障转移"
	switch strategy {
	case model.StrategyResetFirst:
		strategyName = "重置优先"
	case model.StrategyFailoverRelay:
		strategyName = "故障转移"
	case model.StrategyStickySession:
		strategyName = "粘性会话"
	case model.StrategyRoundRobin:
		strategyName = "负载均衡"
	}

	// 仅返回实际在途请求。空列表时前端 1:1 展示原版「静息待命」待机卡片
	var activeSessions []model.SessionItem
	var topologySessions []model.ActiveSessionNodeState
	if s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		topologySessions = s.proxyServer.GetInFlightRegistry().GetActiveSessions()
		activeSessions = make([]model.SessionItem, 0, len(topologySessions))
		for _, session := range topologySessions {
			activeSessions = append(activeSessions, session.ToSessionItem())
		}
	}

	return &model.OverviewData{
		GatewayPort:         port,
		IsGatewayRunning:    isRunning,
		TotalRequestsToday:  todayReqs,
		AvgLatencyText:      avgLatencyText,
		ActiveChannelsCount: activeReqs,
		RoutingStrategyName: strategyName,
		Hosts:               hosts,
		ActiveSessions:      activeSessions,
		TopologySessions:    topologySessions,
	}, nil
}

// GetSummary 获取系统汇总指标字典
func (s *StudioService) GetSummary() map[string]any {
	reqCount, tokenCount, _ := s.activityStore.GetSummary()
	todayReqs, avgLatencySec, _ := s.activityStore.GetTodayStats()
	avgLatencyText := "--"
	if avgLatencySec > 0 {
		avgLatencyText = fmt.Sprintf("%.1f s", avgLatencySec)
	}

	port := s.gatewayPort()
	isRunning := false
	activeReqs := 0
	if s.proxyServer != nil {
		isRunning = s.proxyServer.IsRunning()
		activeReqs = s.proxyServer.GetActiveRequestsCount()
	}

	strategy := s.accountPool.GetStrategy()
	strategyName := "故障转移"
	switch strategy {
	case model.StrategyResetFirst:
		strategyName = "重置优先"
	case model.StrategyFailoverRelay:
		strategyName = "故障转移"
	case model.StrategyStickySession:
		strategyName = "粘性会话"
	case model.StrategyRoundRobin:
		strategyName = "负载均衡"
	}

	return map[string]any{
		"total_requests": reqCount,
		"today_requests": todayReqs,
		"total_tokens":   tokenCount,
		"proxy_port":     port,
		"is_running":     isRunning,
		"account_count":  len(s.accountStore.GetAccounts()),
		"active_reqs":    activeReqs,
		"avg_latency":    avgLatencyText,
		"strategy":       strategyName,
	}
}

// RestartProxy 重启代理服务
func (s *StudioService) RestartProxy(desiredPort int) (int, error) {
	_ = s.proxyServer.Stop()
	return s.proxyServer.Start(desiredPort)
}

// sessionPhysicalSize 统计会话物理占用，口径对齐 CMP SessionDataSource：
// conversation db + wal + pb + 当前 transcript 文件，不递归 brain 目录。
func sessionPhysicalSize(runtimeDir, sessionID string) int64 {
	if strings.TrimSpace(sessionID) == "" || filepath.Base(sessionID) != sessionID {
		return 0
	}
	conversationsDir := filepath.Join(runtimeDir, "conversations")
	var total int64
	paths := []string{
		filepath.Join(conversationsDir, sessionID+".db"),
		filepath.Join(conversationsDir, sessionID+".db-wal"),
		filepath.Join(conversationsDir, sessionID+".pb"),
		filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl"),
	}
	// CMP 优先读 transcript.jsonl，仅在其缺失或为空时回退 transcript_full.jsonl。
	transcript := paths[len(paths)-1]
	if info, err := os.Stat(transcript); err != nil || info.Size() == 0 {
		paths[len(paths)-1] = filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript_full.jsonl")
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
