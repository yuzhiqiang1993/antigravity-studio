package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/tray"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// desktopApp 封装桌面端组合根的全部运行时组件、主窗口生命周期、轻量模式切换与优雅退出编排。
type desktopApp struct {
	paths         *store.AppDataPaths
	configStore   *store.ConfigStore
	accountStore  *store.AccountStore
	activityStore *store.ActivityStore
	pricing       *store.PricingCatalog
	accountPool   *pool.AccountPool
	eventBus      *service.EventBus
	proxyServer   *proxy.Server
	controlServer *control.Server
	studioService *service.StudioService

	sessionBroadcaster *service.SessionBroadcaster
	trimmer            *memoryTrimmer
	trimCancel         context.CancelFunc

	recordCh chan model.ActivityLog
	recordWg sync.WaitGroup
	bgWg     sync.WaitGroup

	startInBackground bool
	isLightweight     atomic.Bool
	isFlyoutVisible   atomic.Bool
	isWindowVisible   atomic.Bool
	isQuitting        atomic.Bool
	trayCreated       atomic.Bool

	mainWindowPtr atomic.Pointer[mygo.Window]
	preferences   store.DesktopPreferences
	privacyMode   atomic.Bool
	trayCtrlPtr   atomic.Pointer[tray.Controller]
	hotkeys       *globalShortcutManager

	mainWinCreateMu    sync.Mutex
	mainThreadStopOnce sync.Once
	quitWatchdogOnce   sync.Once
}

func newDesktopApp(paths *store.AppDataPaths) (*desktopApp, error) {
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		return nil, err
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		return nil, err
	}
	identities := store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	activityStore, err := store.NewActivityStore(paths, identities)
	if err != nil {
		return nil, err
	}
	pricingCatalog := store.NewPricingCatalog(paths, identities)

	parentResolver := host.NewParentSessionResolver("")
	parentSessionResolver := parentResolver.ResolveParentSessionID
	ownershipStore := ownership.NewHostOwnershipStore(paths.RootDir())
	clientRegistry, oauthManager := service.NewStudioClients()
	processManager := host.NewProcessManager(ownershipStore)
	vsCodeHelper := host.NewVsCodeSessionStorageHelper()
	portTracker := host.NewPortHostTracker()
	accountPool := pool.NewAccountPool(
		accountStore,
		pool.WithConfigStore(configStore),
		pool.WithModelIdentities(identities),
		pool.WithQuotaStore(store.NewAccountQuotaStore(accountStore)),
		pool.WithParentSessionResolver(parentSessionResolver),
		pool.WithRuntimeStatePath(paths.PoolRuntimeStateFile()),
	)

	app := &desktopApp{
		paths:         paths,
		configStore:   configStore,
		accountStore:  accountStore,
		activityStore: activityStore,
		pricing:       pricingCatalog,
		accountPool:   accountPool,
		eventBus:      service.NewEventBus(),
		recordCh:      make(chan model.ActivityLog, 256),
	}

	initialLightweight := configStore.Get().LightweightMode
	app.isLightweight.Store(initialLightweight)
	app.isWindowVisible.Store(!initialLightweight)
	if initialLightweight {
		service.ApplyLightweightGCProfile()
	}

	proxyServer := proxy.NewServer(
		configStore,
		accountStore,
		activityStore,
		accountPool,
		pricingCatalog,
		func(event model.TopologyEvent) {
			app.eventBus.EmitTopologyEvent(event)
		},
	)
	app.proxyServer = proxyServer

	app.studioService = service.NewStudioServiceWithDependencies(
		configStore,
		accountStore,
		activityStore,
		accountPool,
		proxyServer,
		service.StudioServiceDependencies{
			AutomaticTasks:           true,
			Identities:               identities,
			ClientRegistry:           clientRegistry,
			OAuthManager:             oauthManager,
			Paths:                    paths,
			EventBus:                 app.eventBus,
			PricingCatalog:           pricingCatalog,
			ParentSessionResolver:    parentSessionResolver,
			SubagentIdentityResolver: parentResolver.ResolveSubagentIdentity,
			ProcessManager:           processManager,
			OwnershipStore:           ownershipStore,
			VsCodeSessionHelper:      vsCodeHelper,
			PortHostTracker:          portTracker,
		},
	)
	app.controlServer = control.NewServer(app.studioService, paths.ControlStateFile(), paths.RootDir())
	app.startActivityEnricher()

	app.sessionBroadcaster = service.NewSessionBroadcaster(proxyServer.GetInFlightRegistry(), app.eventBus)
	app.trimmer = newMemoryTrimmer(app.isQuitting.Load, app.hasVisibleSurface)
	app.hotkeys = app.newHotkeyManager()
	return app, nil
}

func (a *desktopApp) startActivityEnricher() {
	a.recordWg.Go(func() {
		for record := range a.recordCh {
			enriched := record
			if a.studioService != nil {
				// 先于标题补全唤醒 HUD，避免跨库标题解析拖慢终态指标广播
				service.NotifyActivityLogged(a.studioService, &enriched)
				buf := [1]model.ActivityLog{enriched}
				service.EnrichActivityLogsSessionTitles(a.studioService, buf[:])
				enriched = buf[0]
			}
			a.eventBus.EmitActivityLogRecord(enriched)
		}
	})

	a.activityStore.SetRecordListener(func(record *model.ActivityLog) {
		if record == nil {
			return
		}
		select {
		case a.recordCh <- *record:
		default:
			// 队列满时降级直接广播未补全标题的原始日志，确保绝不阻塞 batchWriter
			a.eventBus.EmitActivityLogRecord(*record)
		}
	})
}

func (a *desktopApp) startBackgroundServices() {
	desiredPort := a.configStore.Get().EffectiveGoProxyPort()
	actualPort, err := a.proxyServer.Start(desiredPort)
	if err != nil {
		log.Printf("⚠️ 代理启动警告: %v", err)
	} else {
		log.Printf("✅ Antigravity Studio 代理服务已就绪，端口: %d", actualPort)
	}
	service.StartStudioService(a.studioService)
	if a.controlServer != nil && a.configStore.Get().IsLocalControlEnabled() {
		if err := a.controlServer.Start(); err != nil {
			log.Printf("⚠️ 本地 AI 控制面启动失败: %v", err)
		} else if a.studioService != nil {
			svc := a.studioService
			a.bgWg.Go(func() {
				if _, err := svc.SyncOutdatedLocalControlAssets(); err != nil {
					log.Printf("⚠️ 自动更新本机 AI 资源失败: %v", err)
				}
			})
		}
	}
	a.syncSessionBroadcaster()

	trimCtx, cancel := context.WithCancel(context.Background())
	a.trimCancel = cancel
	a.trimmer.StartPeriodic(trimCtx, 45*time.Second)
}

func (a *desktopApp) bindDesktopHooks() {
	a.loadDesktopPreferences()
	service.SetDesktopHostBridge(a.studioService, service.DesktopHostBridge{
		DesktopNotifier:          service.NewDesktopNotifier(),
		ShowWindow:               a.showMainWindow,
		HideWindow:               a.hideMainWindow,
		IsWindowVisible:          a.isWindowVisible.Load,
		HasVisibleSurface:        a.hasVisibleSurface,
		IsTrayAvailable:          a.trayCreated.Load,
		SetLightweightMode:       a.applyLightweightMode,
		SetThemeMode:             applyNativeThemeMode,
		SyncSessionBroadcaster:   a.syncSessionBroadcaster,
		SyncGlobalShortcuts:      a.hotkeys.Apply,
		RetryGlobalShortcuts:     a.hotkeys.Retry,
		SetGlobalShortcutsPaused: a.hotkeys.SetPaused,
		GetGlobalShortcutsStatus: a.hotkeys.Status,
		BeforeQuit:               a.armQuitWatchdog,
		LocalControlStatus: func() (bool, int) {
			if a.controlServer == nil {
				return false, 0
			}
			return a.controlServer.Status()
		},
		SetLocalControlEnabled: func(enabled bool) error {
			if a.controlServer == nil {
				return nil
			}
			if enabled {
				return a.controlServer.Start()
			}
			a.controlServer.Stop()
			return nil
		},
		RotateLocalControlToken: func() error {
			if a.controlServer == nil {
				return nil
			}
			return a.controlServer.RotateToken()
		},
	})

	// 在 App.Run 前预设外观源，让窗口首帧和 Windows 标题栏按钮跟随应用主题。
	applyNativeThemeMode(a.configStore.Get().ThemeMode)

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		a.stopMainThreadServices()
		a.armQuitWatchdog()
	})
	mygo.App.OnWindowAllClosed(func() {
		// 轻量模式下销毁主窗口与闲置浮窗后保持后台网关与托盘常驻，不触发默认退出。
	})
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		a.showMainWindow()
	})
	mygo.App.OnActivate(func(_ bool) {
		// 轻量模式下无 Dock 图标，避免点击托盘浮窗或系统通知激活时误拉起主窗口退出轻量模式
		if !a.isLightweight.Load() && !a.isWindowVisible.Load() {
			a.showMainWindow()
		}
	})
	mygo.App.WhenReady(a.onAppReady)

	if a.isLightweight.Load() && runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}
}

func (a *desktopApp) onAppReady() {
	tc, err := tray.NewController(tray.Deps{
		TrayIconSolidMac:       trayIconSolidMac,
		StudioService:          a.studioService,
		IsPrivate:              a.privacyMode.Load,
		ConfigStore:            a.configStore,
		AccountStore:           a.accountStore,
		ActivityStore:          a.activityStore,
		ProxyServer:            a.proxyServer,
		AccountPool:            a.accountPool,
		EventBus:               a.eventBus,
		IsWindowVisible:        a.isWindowVisible.Load,
		IsQuitting:             a.isQuitting.Load,
		IsLightweightMode:      a.isLightweight.Load,
		IsLightweightPreferred: func() bool { return a.configStore.Get().LightweightMode },
		OnShowWindow:           a.showMainWindow,
		OnHideWindow:           a.hideMainWindow,
		OnSetLightweightMode:   func(enabled bool) { _ = a.studioService.SetLightweightMode(enabled) },
		OnFlyoutVisibilityChanged: func(v bool) {
			a.isFlyoutVisible.Store(v)
			a.syncSessionBroadcaster()
			service.NotifySurfaceVisibilityChanged(a.studioService)
		},
		OnIdleFlyoutReleased: func() { go a.trimServiceAndOSMemory() },
		OnQuitApp:            a.quitApplication,
	})
	if err == nil && tc != nil {
		a.trayCtrlPtr.Store(tc)
		a.trayCreated.Store(true)
		a.startGlobalShortcuts()
		if !a.isLightweight.Load() && !a.startInBackground {
			if win := a.ensureMainWindow(); win != nil {
				win.Show()
			}
			a.isWindowVisible.Store(true)
		} else {
			a.isWindowVisible.Store(false)
			if !a.isLightweight.Load() {
				service.ApplyGCProfile(true)
			}
			go a.trimServiceAndOSMemory()
		}
		return
	}

	log.Printf("[Tray] creation failed; close-to-hide disabled: %v", err)
	a.isLightweight.Store(false)
	service.ApplyGCProfile(false)
	a.startGlobalShortcuts()
	mygo.App.Dock.Show()
	if win := a.ensureMainWindow(); win != nil {
		win.Show()
	}
	a.isWindowVisible.Store(true)
}

func (a *desktopApp) startGlobalShortcuts() {
	if a.hotkeys == nil || a.configStore == nil {
		return
	}
	cfg := a.configStore.Get()
	a.hotkeys.Start(cfg.GlobalShowWindowShortcut, cfg.GlobalToggleTrayShortcut, model.NormalizeStudioLanguage(cfg.Language))
}

// stopMainThreadServices 在主事件循环仍存活时提前停止依赖主线程排空的快捷键与托盘控制器，
// 避免 mygo.App.Run 退出后在 Close 中等待 RunOnMain 死锁触发 Watchdog 强杀。
func (a *desktopApp) stopMainThreadServices() {
	a.mainThreadStopOnce.Do(func() {
		if a.hotkeys != nil {
			a.hotkeys.Close()
		}
		if tc := a.trayCtrlPtr.Load(); tc != nil {
			tc.Close()
		}
	})
}

func (a *desktopApp) Close() {
	a.stopMainThreadServices()
	if a.trimCancel != nil {
		a.trimCancel()
	}
	if a.sessionBroadcaster != nil {
		a.sessionBroadcaster.Stop()
	}
	if a.controlServer != nil {
		a.controlServer.Stop()
	}
	if a.proxyServer != nil {
		_ = a.proxyServer.Stop()
	}
	if a.activityStore != nil {
		a.activityStore.SetRecordListener(nil)
	}
	close(a.recordCh)
	a.recordWg.Wait()
	if a.studioService != nil {
		service.CloseStudioService(a.studioService)
	}
	a.bgWg.Wait()
	if a.activityStore != nil {
		_ = a.activityStore.Close()
	}
}

func (a *desktopApp) syncSessionBroadcaster() {
	if a.isWindowVisible.Load() || a.isFlyoutVisible.Load() || service.NeedsSessionBroadcaster(a.studioService) {
		a.sessionBroadcaster.Start()
	} else {
		a.sessionBroadcaster.Stop()
	}
}

func (a *desktopApp) requestTrayRefresh() {
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.RequestRefresh()
	}
}

func (a *desktopApp) trimServiceAndOSMemory() {
	if a.isQuitting.Load() || a.hasVisibleSurface() {
		return
	}
	if a.isLightweight.Load() {
		service.TrimStudioServiceMemory(a.studioService, true)
	}
	a.trimmer.Trim(true)
}

func (a *desktopApp) armQuitWatchdog() {
	a.isQuitting.Store(true)
	a.quitWatchdogOnce.Do(func() {
		go func() {
			time.Sleep(QuitWatchdogTimeoutMs * time.Millisecond)
			os.Exit(0)
		}()
	})
}

func (a *desktopApp) quitApplication() {
	a.armQuitWatchdog()
	mygo.App.Quit()
}
