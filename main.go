package main

import (
	"context"
	_ "embed"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	QuitWatchdogTimeoutMs = 2000
	MinWindowWidth        = 1360
	MinWindowHeight       = 760
	DefaultWindowWidth    = 1400
	DefaultWindowHeight   = 860
)

// 桌面架构与托盘生命周期契约：
// • 标题栏规范: mygo.TitleBarHiddenInset (支持 macOS 无缝一体化毛玻璃)
// • 系统托盘: mygo.NewTray() (支持状态栏常驻、唤起/隐藏主窗口与安全退出)

// 内嵌系统托盘 Template 图标
//
//go:embed assets/tray-icon-solid.png
var trayIconSolidMac []byte

// trimMemory 主动触发一次全量 GC 并把空闲内存归还操作系统。
// 仅用于窗口隐藏到托盘、用户手动修剪等场景；窗口可见时不得调用。
func trimMemory() {
	debug.FreeOSMemory()
}

func init() {
	// 运行时内存控制与 GC 协同调优：
	// 1. 设置 80MB 堆内存软上限（GOMEMLIMIT），防止大请求或突发长上下文导致内存无界膨胀；
	// 2. 将 GCPercent 设为前台档位，减少频繁打字机流式分配下的过度 GC 损耗。
	// 可见性切换时的 GOGC 口径统一由 service.ApplyGCProfile 维护。
	debug.SetMemoryLimit(service.MemoryLimitNormal)
	debug.SetGCPercent(service.GCPercentForeground)
}

// initFileLogging 把日志同时写入数据目录，便于 GUI 启动（open）时排查问题。
//
// 路径：<数据目录>/logs/app.log；超过 5MB 时滚动为 app.log.1。
func initFileLogging(rootDir string) {
	logDir := filepath.Join(rootDir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return
	}
	logPath := filepath.Join(logDir, "app.log")
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 5<<20 {
		_ = os.Rename(logPath, logPath+".1")
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, file))
}

func main() {
	// 生成绑定只反射服务签名；必须在单实例锁、用户存储和后台任务初始化之前返回。
	// 事件已由 service 包的 NewEvent 声明注册，无需构造业务服务。
	if os.Getenv("MYGO_GENERATE") != "" {
		mygo.Bind(&service.StudioService{})
		if err := mygo.App.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	// 0. 桌面级单实例锁（先于存储目录与文件锁探测，转发唤醒命令）
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("⚠️ 已有 Antigravity Studio 实例正在运行，已请求唤醒现有窗口")
		return
	}

	// 应用单实例排他文件锁（第二道防线，1:1 对齐 CMP AppInstanceLock）
	paths := store.NewAppDataPaths()
	initFileLogging(paths.RootDir())
	// 先装配磁盘持久化的官方模型身份注册表，再初始化 ActivityStore/AccountStore 等存储，
	// 确保历史用量自愈与目录缓存学习在启动期即落盘到应用数据目录。
	store.SetDefaultOfficialIdentityRegistry(store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile()))
	instanceLock := host.GetDefaultAppInstanceLock()
	if !instanceLock.TryAcquire(paths.GoAppLockFile(), 600) {
		log.Println("⚠️ 已有 Antigravity Studio (Go) 实例正在运行，拒绝重复启动以避免端口冲突与配置踩踏")
		os.Exit(0)
	}
	defer instanceLock.Release()

	// 1. 初始化持久存储与账号调度池
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		log.Fatalf("初始化配置存储失败: %v", err)
	}

	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		log.Fatalf("初始化账号存储失败: %v", err)
	}

	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		log.Fatalf("初始化活动存储失败: %v", err)
	}
	// 初始化真实计价字典
	pricingCatalog := store.NewPricingCatalog(paths)

	accountPool := pool.NewAccountPool(
		accountStore,
		pool.WithConfigStore(configStore),
		pool.WithQuotaStore(store.NewAccountQuotaStore(accountStore)),
		pool.WithParentSessionResolver(host.GetDefaultParentSessionResolver().ResolveParentSessionID),
		pool.WithRuntimeStatePath(paths.PoolRuntimeStateFile()),
	)

	initialLightweight := configStore.Get().LightweightMode
	var isLightweight atomic.Bool
	isLightweight.Store(initialLightweight)
	var isFlyoutVisible atomic.Bool

	var isWindowVisible atomic.Bool
	isWindowVisible.Store(!initialLightweight)
	if initialLightweight {
		service.ApplyLightweightGCProfile()
	}

	var isQuitting atomic.Bool
	isQuitting.Store(false)

	// 2. 拓扑与系统事件广播
	eventBus := service.NewEventBus()
	onTopologyEvent := func(event model.TopologyEvent) {
		eventBus.EmitTopologyEvent(event)
	}

	// 实时日志链路：落库成功后向桌面上层广播 activity_log_recorded
	// （对齐 CMP ActivityRecorder 的发布流，pending 与终态均按日志 id upsert；
	// 标题补全采用有界通道异步解耦，避免阻塞 activityStore.batchWriter 批量落库）
	var studioServicePtr atomic.Pointer[service.StudioService]
	recordCh := make(chan model.ActivityLog, 256)
	var recordWg sync.WaitGroup
	recordWg.Add(1)
	go func() {
		defer recordWg.Done()
		for record := range recordCh {
			enriched := record
			svc := studioServicePtr.Load()
			if svc != nil {
				// 先于标题补全唤醒 HUD，避免跨库标题解析拖慢终态指标广播
				service.NotifyActivityLogged(svc, &enriched)
				buf := [1]model.ActivityLog{enriched}
				service.EnrichActivityLogsSessionTitles(svc, buf[:])
				enriched = buf[0]
			}
			eventBus.EmitActivityLogRecord(enriched)
		}
	}()

	activityStore.SetRecordListener(func(record *model.ActivityLog) {
		if record == nil {
			return
		}
		select {
		case recordCh <- *record:
		default:
			// 队列满时降级直接广播未补全标题的原始日志，确保绝不阻塞 batchWriter
			eventBus.EmitActivityLogRecord(*record)
		}
	})

	// 3. 先完成代理与 RPC 服务的依赖装配，再启动网络和后台任务。
	parentSessionResolver := host.GetDefaultParentSessionResolver().ResolveParentSessionID
	proxyServer := proxy.NewServer(configStore, accountStore, activityStore, accountPool, pricingCatalog, onTopologyEvent)
	proxyServer.SetParentSessionResolver(parentSessionResolver)
	studioService := service.NewStudioServiceWithDependencies(
		configStore,
		accountStore,
		activityStore,
		accountPool,
		proxyServer,
		service.StudioServiceDependencies{
			Paths:                 paths,
			EventBus:              eventBus,
			PricingCatalog:        pricingCatalog,
			ParentSessionResolver: parentSessionResolver,
		},
	)
	studioServicePtr.Store(studioService)

	// Go 版默认端口与 CMP 版本兼容，升级时继续使用 8321
	desiredPort := configStore.Get().EffectiveGoProxyPort()
	actualPort, err := proxyServer.Start(desiredPort)
	if err != nil {
		log.Printf("⚠️ 代理启动警告: %v", err)
	} else {
		log.Printf("✅ Antigravity Studio 代理服务已就绪，端口: %d", actualPort)
	}
	service.StartStudioService(studioService)

	var mainWindowPtr atomic.Pointer[mygo.Window]
	var trayCtrlPtr atomic.Pointer[trayController]
	var trayCreated atomic.Bool

	var trimMu sync.Mutex
	var lastTrimHeap uint64
	autoTrimMemory := func(force bool) {
		trimMu.Lock()
		defer trimMu.Unlock()
		if isQuitting.Load() {
			return
		}
		visible := isWindowVisible.Load()
		if tc := trayCtrlPtr.Load(); !visible && tc != nil {
			visible = tc.hasVisibleFlyout()
		}
		if visible || isWindowVisible.Load() || isQuitting.Load() {
			if force {
				// 缓存清理后的 GC 被推迟时，让下次空闲检查重新尝试。
				lastTrimHeap = 0
			}
			return
		}
		if !force && lastTrimHeap > 0 {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			if stats.HeapAlloc <= lastTrimHeap+4*1024*1024 {
				return
			}
		}
		if isWindowVisible.Load() || isQuitting.Load() {
			if force {
				lastTrimHeap = 0
			}
			return
		}
		// 可见性检查之后窗口仍可能打开；不阻塞 UI 来消除这一竞态。
		trimMemory()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		lastTrimHeap = stats.HeapAlloc
	}

	// 在途会话实时广播：驱动中枢拓扑的请求/响应光球与阶段动画
	sessionBroadcaster := service.NewSessionBroadcaster(proxyServer.GetInFlightRegistry(), eventBus)
	if !initialLightweight {
		sessionBroadcaster.Start()
	}
	defer func() {
		if tc := trayCtrlPtr.Load(); tc != nil {
			tc.Close()
		}
		sessionBroadcaster.Stop()
		_ = proxyServer.Stop()
		activityStore.SetRecordListener(nil)
		close(recordCh)
		recordWg.Wait()
		studioService.Close()
		_ = activityStore.Close()
	}()

	syncSessionBroadcaster := func() {
		if isWindowVisible.Load() || isFlyoutVisible.Load() {
			sessionBroadcaster.Start()
		} else if isLightweight.Load() {
			sessionBroadcaster.Stop()
		}
	}

	requestTrayRefresh := func() {
		if tc := trayCtrlPtr.Load(); tc != nil {
			tc.RequestRefresh()
		}
	}

	saveWindowBounds := func(win *mygo.Window) {
		if win == nil || win.IsDestroyed() {
			return
		}
		b := win.Bounds()
		if err := configStore.Update(func(cfg *model.AppConfig) error {
			cfg.WindowState.Width = b.Width
			cfg.WindowState.Height = b.Height
			cfg.WindowState.X = &b.X
			cfg.WindowState.Y = &b.Y
			return nil
		}); err == nil {
			eventBus.EmitConfigChanged(configStore.Get())
		}
	}

	var quitWatchdogOnce sync.Once
	armQuitWatchdog := func() {
		isQuitting.Store(true)
		quitWatchdogOnce.Do(func() {
			go func() {
				time.Sleep(QuitWatchdogTimeoutMs * time.Millisecond)
				os.Exit(0)
			}()
		})
	}

	var mainWinCreateMu sync.Mutex
	var hideMainWindow func()

	ensureMainWindow := func() *mygo.Window {
		if win := mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
			return win
		}
		mainWinCreateMu.Lock()
		defer mainWinCreateMu.Unlock()
		if win := mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
			return win
		}

		cfg := configStore.Get()
		winWidth := cfg.WindowState.Width
		if winWidth < MinWindowWidth {
			winWidth = DefaultWindowWidth
		}
		winHeight := cfg.WindowState.Height
		if winHeight < MinWindowHeight {
			winHeight = DefaultWindowHeight
		}

		// 创建主窗口（使用 macOS 全透明标题栏样式，1:1 对齐 CMP apple.awt.transparentTitleBar）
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

		mainWindowPtr.Store(mainWindow)
		studioService.SetMainWindow(mainWindow)

		// 拦截窗口关闭事件 -> 转为隐藏至系统托盘，实现常驻保活；退出应用时则放行正常关闭
		mainWindow.OnClose(func(e *mygo.CloseEvent) {
			if isQuitting.Load() {
				return
			}
			e.PreventDefault()

			if !trayCreated.Load() {
				// 没有可恢复入口时不允许把唯一窗口隐藏到后台。
				saveWindowBounds(mainWindow)
				log.Print("[Tray] unavailable; closing the window quits the application")
				armQuitWatchdog()
				mygo.App.Quit()
				return
			}
			hideMainWindow()
		})

		return mainWindow
	}

	destroyMainWindow := func() {
		win := mainWindowPtr.Swap(nil)
		if win == nil || win.IsDestroyed() {
			return
		}
		studioService.SetMainWindow(nil)
		saveWindowBounds(win)
		isWindowVisible.Store(false)
		win.Destroy()
	}

	showMainWindow := func() {
		if tc := trayCtrlPtr.Load(); tc != nil {
			tc.HideFlyout()
			tc.HideMenuFlyout()
		}
		if isLightweight.Load() || configStore.Get().LightweightMode {
			if err := configStore.Update(func(cfg *model.AppConfig) error {
				cfg.LightweightMode = false
				return nil
			}); err == nil {
				eventBus.EmitConfigChanged(configStore.Get())
			}
			isLightweight.Store(false)
			mygo.App.Dock.Show()
			service.TrimStudioServiceMemory(studioService, false)
			if tc := trayCtrlPtr.Load(); tc != nil {
				tc.OnLightweightModeChanged(false)
			}
		}
		win := ensureMainWindow()
		if win == nil || win.IsDestroyed() {
			return
		}
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
		isWindowVisible.Store(true)
		service.ApplyGCProfile(false)
		syncSessionBroadcaster()
		requestTrayRefresh()
	}

	hideMainWindow = func() {
		win := mainWindowPtr.Load()
		if win == nil || win.IsDestroyed() {
			return
		}
		saveWindowBounds(win)
		win.Hide()
		isWindowVisible.Store(false)
		service.ApplyGCProfile(true)
		syncSessionBroadcaster()
		go autoTrimMemory(true)
		requestTrayRefresh()
	}

	applyLightweightMode := func(enabled bool) {
		isLightweight.Store(enabled)
		if enabled {
			destroyMainWindow()
			mygo.App.Dock.Hide()
			service.ApplyLightweightGCProfile()
			syncSessionBroadcaster()
			if tc := trayCtrlPtr.Load(); tc != nil {
				tc.OnLightweightModeChanged(true)
			}
			go func() {
				service.TrimStudioServiceMemory(studioService, true)
				autoTrimMemory(true)
			}()
		} else {
			mygo.App.Dock.Show()
			service.TrimStudioServiceMemory(studioService, false)
			if tc := trayCtrlPtr.Load(); tc != nil {
				tc.OnLightweightModeChanged(false)
			}
			showMainWindow()
		}
	}

	setLightweightFromTray := func(enabled bool) {
		_ = studioService.SetLightweightMode(enabled)
	}

	quitApplication := func() {
		armQuitWatchdog()
		mygo.App.Quit()
	}

	// 4. 绑定服务供前端 Typed RPC 访问
	mygo.Bind(studioService)
	service.SetWindowHooksForMain(showMainWindow, hideMainWindow)
	service.SetWindowVisibilityHookForMain(isWindowVisible.Load)
	service.SetTrayPanelHookForMain(func() {
		if tc := trayCtrlPtr.Load(); tc != nil {
			tc.OpenFlyout()
		}
	})
	service.SetLightweightModeHookForMain(applyLightweightMode)
	service.SetQuitHookForMain(armQuitWatchdog)

	// 5. 配置桌面应用生命周期
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		armQuitWatchdog()
	})
	mygo.App.OnWindowAllClosed(func() {
		// 轻量模式下销毁主窗口与闲置浮窗后保持后台网关与托盘常驻，不触发默认退出。
	})
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		showMainWindow()
	})
	mygo.App.OnActivate(func(_ bool) {
		// 轻量模式下无 Dock 图标，避免点击托盘浮窗或系统通知激活时误拉起主窗口退出轻量模式
		if !isLightweight.Load() && !isWindowVisible.Load() {
			showMainWindow()
		}
	})

	mygo.App.WhenReady(func() {
		// 6. 配置系统托盘 (Tray / Menubar)
		tc, err := newTrayController(trayControllerDeps{
			ConfigStore:               configStore,
			AccountStore:              accountStore,
			ActivityStore:             activityStore,
			ProxyServer:               proxyServer,
			AccountPool:               accountPool,
			EventBus:                  eventBus,
			IsWindowVisible:           isWindowVisible.Load,
			IsQuitting:                isQuitting.Load,
			IsLightweightMode:         isLightweight.Load,
			OnShowWindow:              showMainWindow,
			OnHideWindow:              hideMainWindow,
			OnSetLightweightMode:      setLightweightFromTray,
			OnFlyoutVisibilityChanged: func(v bool) { isFlyoutVisible.Store(v); syncSessionBroadcaster() },
			OnIdleFlyoutReleased: func() {
				go func() {
					service.TrimStudioServiceMemory(studioService, true)
					autoTrimMemory(true)
				}()
			},
			OnQuitApp: quitApplication,
		})
		if err == nil && tc != nil {
			trayCtrlPtr.Store(tc)
			trayCreated.Store(true)
			if !isLightweight.Load() {
				win := ensureMainWindow()
				if win != nil {
					win.Show()
				}
				isWindowVisible.Store(true)
			} else {
				go func() {
					service.TrimStudioServiceMemory(studioService, true)
					autoTrimMemory(true)
				}()
			}
		} else {
			log.Printf("[Tray] creation failed; close-to-hide disabled: %v", err)
			isLightweight.Store(false)
			mygo.App.Dock.Show()
			win := ensureMainWindow()
			if win != nil {
				win.Show()
			}
			isWindowVisible.Store(true)
		}
	})

	// 7. 后台周期性内存修剪协程。自动修剪共用可见性保护和上次修剪基线。
	ctx, cancelMemoryTrim := context.WithCancel(context.Background())
	defer cancelMemoryTrim()

	go func() {
		trimTicker := time.NewTicker(45 * time.Second)
		defer trimTicker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-trimTicker.C:
				autoTrimMemory(false)
			}
		}
	}()

	if initialLightweight && runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}

	// 8. 启动 MyGo 桌面事件循环
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
