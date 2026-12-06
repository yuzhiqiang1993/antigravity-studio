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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/internal/tray"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/internal/webview"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
	studioService *service.StudioService

	sessionBroadcaster *service.SessionBroadcaster
	trimmer            *memoryTrimmer
	trimCancel         context.CancelFunc

	recordCh chan model.ActivityLog
	recordWg sync.WaitGroup

	isLightweight     atomic.Bool
	isFlyoutVisible   atomic.Bool
	isWindowVisible   atomic.Bool
	isWindowMinimized atomic.Bool
	isQuitting        atomic.Bool
	trayCreated       atomic.Bool

	mainWindowPtr      atomic.Pointer[mygo.Window]
	mainWinRecoveryPtr atomic.Pointer[webview.PageRecoveryGuard]
	trayCtrlPtr        atomic.Pointer[tray.Controller]

	mainWinCreateMu  sync.Mutex
	quitWatchdogOnce sync.Once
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
	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		return nil, err
	}
	pricingCatalog := store.NewPricingCatalog(paths)

	parentResolver := host.NewParentSessionResolver("")
	parentSessionResolver := parentResolver.ResolveParentSessionID
	ownershipStore := ownership.GetDefaultOwnershipStore()
	processManager := host.NewProcessManager(ownershipStore)
	vsCodeHelper := host.NewVsCodeSessionStorageHelper()
	portTracker := host.NewPortHostTracker()
	accountPool := pool.NewAccountPool(
		accountStore,
		pool.WithConfigStore(configStore),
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
	app.eventBus.SetWindowTargetResolver(app.visibleEventWindows, app.mainEventWindow)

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
	service.RegisterProcessDefaultUserAgentProvider(app.studioService)
	app.startActivityEnricher()

	app.sessionBroadcaster = service.NewSessionBroadcaster(proxyServer.GetInFlightRegistry(), app.eventBus)
	app.trimmer = newMemoryTrimmer(app.isQuitting.Load, app.hasVisibleSurface)
	return app, nil
}

func (a *desktopApp) startActivityEnricher() {
	a.recordWg.Add(1)
	go func() {
		defer a.recordWg.Done()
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
	}()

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
	a.syncSessionBroadcaster()

	trimCtx, cancel := context.WithCancel(context.Background())
	a.trimCancel = cancel
	a.trimmer.StartPeriodic(trimCtx, 45*time.Second)
}

func (a *desktopApp) bindDesktopHooks() {
	mygo.Bind(a.studioService)
	service.SetDesktopHostBridge(a.studioService, service.DesktopHostBridge{
		ShowWindow:        a.showMainWindow,
		HideWindow:        a.hideMainWindow,
		IsWindowVisible:   a.isWindowVisible.Load,
		HasVisibleSurface: a.hasVisibleSurface,
		OpenTrayPanel: func() {
			if tc := a.trayCtrlPtr.Load(); tc != nil {
				tc.OpenFlyout()
			}
		},
		SyncTrayFlyoutSize: func(kind string, contentWidth, contentHeight, viewportWidth float64) {
			if tc := a.trayCtrlPtr.Load(); tc != nil {
				tc.SyncFlyoutSize(kind, contentWidth, contentHeight, viewportWidth)
			}
		},
		IsTrayAvailable:        a.trayCreated.Load,
		SetLightweightMode:     a.applyLightweightMode,
		SetThemeMode:           applyNativeThemeMode,
		SyncSessionBroadcaster: a.syncSessionBroadcaster,
		BeforeQuit:             a.armQuitWatchdog,
	})

	// 在 App.Run 初始化原生后端前预设外观源，确保首帧窗口、Windows 标题栏按钮与 WebView 与应用主题一致。
	applyNativeThemeMode(a.configStore.Get().ThemeMode)

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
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
		TrayIconSolidMac:     trayIconSolidMac,
		ConfigStore:          a.configStore,
		AccountStore:         a.accountStore,
		ActivityStore:        a.activityStore,
		ProxyServer:          a.proxyServer,
		AccountPool:          a.accountPool,
		EventBus:             a.eventBus,
		IsWindowVisible:        a.isWindowVisible.Load,
		IsQuitting:             a.isQuitting.Load,
		IsLightweightMode:      a.isLightweight.Load,
		IsLightweightPreferred: func() bool { return a.configStore.Get().LightweightMode },
		OnShowWindow:           a.showMainWindow,
		OnHideWindow:         a.hideMainWindow,
		OnSetLightweightMode: func(enabled bool) { _ = a.studioService.SetLightweightMode(enabled) },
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
		if !a.isLightweight.Load() {
			if win := a.ensureMainWindow(); win != nil {
				win.Show()
			}
			a.isWindowVisible.Store(true)
		} else {
			go a.trimServiceAndOSMemory()
		}
		return
	}

	log.Printf("[Tray] creation failed; close-to-hide disabled: %v", err)
	a.isLightweight.Store(false)
	service.ApplyGCProfile(false)
	mygo.App.Dock.Show()
	if win := a.ensureMainWindow(); win != nil {
		win.Show()
	}
	a.isWindowVisible.Store(true)
}

func (a *desktopApp) Close() {
	if prev := a.mainWinRecoveryPtr.Swap(nil); prev != nil {
		prev.Stop()
	}
	if a.trimCancel != nil {
		a.trimCancel()
	}
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.Close()
	}
	if a.sessionBroadcaster != nil {
		a.sessionBroadcaster.Stop()
	}
	if a.proxyServer != nil {
		_ = a.proxyServer.Stop()
	}
	if a.activityStore != nil {
		a.activityStore.SetRecordListener(nil)
	}
	close(a.recordCh)
	a.recordWg.Wait()
	service.RegisterProcessDefaultUserAgentProvider(nil)
	if a.studioService != nil {
		service.CloseStudioService(a.studioService)
	}
	if a.activityStore != nil {
		_ = a.activityStore.Close()
	}
}

func (a *desktopApp) hasVisibleSurface() bool {
	if a.isWindowVisible.Load() {
		return true
	}
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		return tc.HasVisibleFlyout()
	}
	return false
}

func (a *desktopApp) isMainWindowVisibleOnScreen() bool {
	return a.isWindowVisible.Load() && !a.isWindowMinimized.Load()
}

func (a *desktopApp) mainEventWindow() *mygo.Window {
	win := a.mainWindowPtr.Load()
	if win == nil || win.IsDestroyed() {
		return nil
	}
	return win
}

func (a *desktopApp) visibleEventWindows() []*mygo.Window {
	var targets []*mygo.Window
	if a.isMainWindowVisibleOnScreen() {
		if win := a.mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
			targets = append(targets, win)
		}
	}
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		targets = append(targets, tc.VisibleFlyouts()...)
	}
	return targets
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

func (a *desktopApp) saveWindowBounds(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	b := win.Bounds()
	if err := a.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.WindowState.Width = b.Width
		cfg.WindowState.Height = b.Height
		cfg.WindowState.X = &b.X
		cfg.WindowState.Y = &b.Y
		return nil
	}); err == nil {
		a.eventBus.EmitConfigChanged(a.configStore.Get())
	}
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

func (a *desktopApp) ensureMainWindow() *mygo.Window {
	if win := a.mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
		return win
	}
	a.mainWinCreateMu.Lock()
	defer a.mainWinCreateMu.Unlock()
	if win := a.mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
		return win
	}

	cfg := a.configStore.Get()
	winWidth := cfg.WindowState.Width
	if winWidth < MinWindowWidth {
		winWidth = DefaultWindowWidth
	}
	winHeight := cfg.WindowState.Height
	if winHeight < MinWindowHeight {
		winHeight = DefaultWindowHeight
	}

	mainWindow := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Antigravity Studio",
		URL:             "/",
		Width:           winWidth,
		Height:          winHeight,
		MinWidth:        MinWindowWidth,
		MinHeight:       MinWindowHeight,
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		BackgroundColor: "light-dark(#ffffff, #0f1115)",
		StateKey:        "main",
	})

	a.mainWindowPtr.Store(mainWindow)
	a.isWindowMinimized.Store(false)
	service.SetMainWindow(a.studioService, mainWindow)

	guard := webview.BindWindowRecovery(
		mainWindow,
		"main",
		"/",
		a.isMainWindowVisibleOnScreen,
		a.isQuitting.Load,
		nil,
		nil,
	)
	if prev := a.mainWinRecoveryPtr.Swap(guard); prev != nil {
		prev.Stop()
	}
	mainWindow.OnMinimize(func() {
		a.isWindowMinimized.Store(true)
	})
	mainWindow.OnRestore(func() {
		a.isWindowMinimized.Store(false)
		guard.EnsureRecovered()
	})
	mainWindow.OnShow(func() {
		a.isWindowMinimized.Store(false)
		guard.EnsureRecovered()
	})
	mainWindow.OnFocus(func() {
		a.isWindowMinimized.Store(false)
		guard.EnsureRecovered()
	})

	mainWindow.OnClose(func(e *mygo.CloseEvent) {
		if a.isQuitting.Load() {
			return
		}
		e.PreventDefault()

		if !a.trayCreated.Load() {
			// 没有可恢复入口时不允许把唯一窗口隐藏到后台。
			a.saveWindowBounds(mainWindow)
			log.Print("[Tray] unavailable; closing the window quits the application")
			a.armQuitWatchdog()
			mygo.App.Quit()
			return
		}
		if a.configStore.Get().LightweightMode {
			a.applyLightweightMode(true)
			return
		}
		a.hideMainWindow()
	})

	return mainWindow
}

func (a *desktopApp) destroyMainWindow() {
	if prev := a.mainWinRecoveryPtr.Swap(nil); prev != nil {
		prev.Stop()
	}
	win := a.mainWindowPtr.Swap(nil)
	if win == nil || win.IsDestroyed() {
		a.isWindowVisible.Store(false)
		a.isWindowMinimized.Store(false)
		return
	}
	service.SetMainWindow(a.studioService, nil)
	a.saveWindowBounds(win)
	a.isWindowVisible.Store(false)
	a.isWindowMinimized.Store(false)
	win.Destroy()
}

func (a *desktopApp) showMainWindow() {
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.HideFlyout()
		tc.HideMenuFlyout()
	}
	if a.isLightweight.Load() {
		// 仅临时恢复主窗口运行态，保留配置中的 lightweight_mode 长期偏好；再次关窗时按偏好自动释放。
		a.isLightweight.Store(false)
		mygo.App.Dock.Show()
		service.TrimStudioServiceMemory(a.studioService, false)
		if tc := a.trayCtrlPtr.Load(); tc != nil {
			tc.OnLightweightModeChanged(false)
		}
	}
	win := a.ensureMainWindow()
	if win == nil || win.IsDestroyed() {
		return
	}
	if win.IsMinimized() {
		win.Restore()
	}
	a.isWindowMinimized.Store(false)
	a.isWindowVisible.Store(true)
	if guard := a.mainWinRecoveryPtr.Load(); guard != nil {
		guard.EnsureRecovered()
	}
	win.Show()
	win.Focus()
	service.ApplyGCProfile(false)
	service.NotifySurfaceVisibilityChanged(a.studioService)
	a.syncSessionBroadcaster()
	a.requestTrayRefresh()
}

func (a *desktopApp) hideMainWindow() {
	win := a.mainWindowPtr.Load()
	if win == nil || win.IsDestroyed() {
		return
	}
	a.saveWindowBounds(win)
	a.isWindowVisible.Store(false)
	a.isWindowMinimized.Store(false)
	win.Hide()
	service.ApplyGCProfile(true)
	service.NotifySurfaceVisibilityChanged(a.studioService)
	a.syncSessionBroadcaster()
	go a.trimmer.Trim(true)
	a.requestTrayRefresh()
}

func (a *desktopApp) applyLightweightMode(enabled bool) {
	if enabled && !a.trayCreated.Load() {
		return
	}
	a.isLightweight.Store(enabled)
	if enabled {
		a.destroyMainWindow()
		mygo.App.Dock.Hide()
		service.ApplyLightweightGCProfile()
		service.NotifySurfaceVisibilityChanged(a.studioService)
		a.syncSessionBroadcaster()
		if tc := a.trayCtrlPtr.Load(); tc != nil {
			tc.OnLightweightModeChanged(true)
		}
		go a.trimServiceAndOSMemory()
		return
	}

	mygo.App.Dock.Show()
	service.TrimStudioServiceMemory(a.studioService, false)
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.OnLightweightModeChanged(false)
	}
	a.showMainWindow()
}

func applyNativeThemeMode(mode string) {
	switch model.NormalizeThemeMode(mode) {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "system":
		mygo.Theme.SetSource(mygo.ThemeSystem)
	default:
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
}
