package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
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
// • 标题栏规范: MacTitleBarHiddenInset (支持 macOS 无缝一体化毛玻璃)
// • 系统托盘: app.SystemTray.New() (支持 Menubar 快速切号与后台驻留)

// 内嵌系统托盘 Template 图标
//
//go:embed assets/tray-icon-solid.png
var trayIconSolidMac []byte

// trimMemory 主动触发一次全量 GC 并把空闲内存归还操作系统。
// 仅用于窗口隐藏到托盘、用户手动修剪等场景；窗口可见时不得调用。
func trimMemory() {
	runtime.GC()
	debug.FreeOSMemory()
}

func init() {
	// 运行时内存控制与 GC 协同调优：
	// 1. 设置 80MB 堆内存软上限（GOMEMLIMIT），防止大请求或突发长上下文导致内存无界膨胀；
	// 2. 将 GCPercent 设为前台档位，减少频繁打字机流式分配下的过度 GC 损耗。
	// 可见性切换时的 GOGC 口径统一由 service.ApplyGCProfile 维护。
	debug.SetMemoryLimit(80 * 1024 * 1024)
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

	// 0. 应用单实例排他文件锁（1:1 对齐 CMP AppInstanceLock）
	paths := store.NewAppDataPaths()
	initFileLogging(paths.RootDir())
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
	)

	var isWindowVisible atomic.Bool
	isWindowVisible.Store(true)

	var isQuitting atomic.Bool
	isQuitting.Store(false)

	// 2. 拓扑与系统事件广播
	eventBus := service.NewEventBus()
	onTopologyEvent := func(event model.TopologyEvent) {
		eventBus.EmitTopologyEvent(event)
	}

	// 实时日志链路：落库成功后向桌面前端广播 activity_log_recorded
	// （对齐 CMP ActivityRecorder 的发布流，pending 与终态均按日志 id upsert）
	activityStore.SetRecordListener(func(log *model.ActivityLog) {
		eventBus.EmitActivityLogRecord(*log)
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

	// Go 版默认端口与 CMP 版本兼容，升级时继续使用 8321
	desiredPort := configStore.Get().EffectiveGoProxyPort()
	actualPort, err := proxyServer.Start(desiredPort)
	if err != nil {
		log.Printf("⚠️ 代理启动警告: %v", err)
	} else {
		log.Printf("✅ Antigravity Studio 代理服务已就绪，端口: %d", actualPort)
	}
	service.StartStudioService(studioService)

	// 4. 绑定服务供前端 Typed RPC 访问
	mygo.Bind(studioService)
	service.SetQuitHookForMain(func() {
		isQuitting.Store(true)
	})
	// 在途会话实时广播：驱动中枢拓扑的请求/响应光球与阶段动画
	sessionBroadcaster := service.NewSessionBroadcaster(proxyServer.GetInFlightRegistry(), eventBus)
	sessionBroadcaster.Start()
	defer func() {
		sessionBroadcaster.Stop()
		studioService.Close()
		_ = proxyServer.Stop()
		_ = activityStore.Close()
	}()

	// 5. 配置桌面应用生命周期
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		isQuitting.Store(true)
	})

	mygo.App.WhenReady(func() {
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

		studioService.SetMainWindow(mainWindow)
		var trayCreated atomic.Bool

		// 拦截窗口关闭事件 -> 转为隐藏至系统托盘，实现常驻保活；退出应用时则放行正常关闭
		mainWindow.OnClose(func(e *mygo.CloseEvent) {
			if isQuitting.Load() {
				return
			}
			e.PreventDefault()

			// 持久化保存窗口尺寸与位置
			b := mainWindow.Bounds()
			if err := configStore.Update(func(cfg *model.AppConfig) error {
				cfg.WindowState.Width = b.Width
				cfg.WindowState.Height = b.Height
				cfg.WindowState.X = &b.X
				cfg.WindowState.Y = &b.Y
				return nil
			}); err == nil {
				eventBus.EmitConfigChanged(configStore.Get())
			}

			if !trayCreated.Load() {
				// 没有可恢复入口时不允许把唯一窗口隐藏到后台。
				log.Print("[Tray] unavailable; closing the window quits the application")
				isQuitting.Store(true)
				mygo.App.Quit()
				return
			}
			mainWindow.Hide()
			isWindowVisible.Store(false)

			// 窗口收起后切到后台 GC 口径并深度释放内存
			service.ApplyGCProfile(true)
			go trimMemory()
		})

		// 6. 配置系统托盘 (Tray / Menubar)
		trayOpts := mygo.TrayOptions{
			ToolTip: "Antigravity Studio",
		}
		if len(trayIconSolidMac) > 0 {
			trayOpts.Icon = trayIconSolidMac
			trayOpts.IconIsTemplate = true
		}
		tray, err := mygo.NewTray(trayOpts)
		if err == nil && tray != nil {
			// SDK 成功不等于系统托盘已可见；原生桌面验收仍是发布门槛。
			trayCreated.Store(true)
			var rebuildTrayMenu func()
			rebuildTrayMenu = func() {
				currentCfg := configStore.Get()
				accs := accountStore.GetAccounts()
				var activeAcc *model.AccountInfo
				for i := range accs {
					if accs[i].IsActive {
						activeAcc = &accs[i]
						break
					}
				}
				if activeAcc == nil && len(accs) > 0 {
					activeAcc = &accs[0]
				}

				email := "--"
				if activeAcc != nil {
					email = activeAcc.Profile.Email
				}

				tooltip := fmt.Sprintf("Antigravity Studio - %s", email)
				strat := currentCfg.AccountPoolRelayConfig.Strategy
				if currentCfg.AccountPoolRelayConfig.Enabled {
					switch strat {
					case model.StrategyResetFirst:
						tooltip = fmt.Sprintf("重置优先: %s (主号: %s)", email, email)
					case model.StrategyRoundRobin:
						tooltip = fmt.Sprintf("轮询模式: %s (共 %d 个账号)", email, len(accs))
					case model.StrategyStickySession:
						tooltip = fmt.Sprintf("粘性会话: %s", email)
					case model.StrategyFailoverRelay:
						tooltip = fmt.Sprintf("故障转移: %s", email)
					}
				}
				tray.SetToolTip(tooltip)

				statusLabel := fmt.Sprintf("● 代理运行中 (:%d)", actualPort)
				if actualPort <= 0 {
					statusLabel = "● 代理未就绪"
				}

				menuItems := []*mygo.MenuItem{
					{Label: statusLabel, Disabled: true},
					{Label: fmt.Sprintf("当前账号: %s", email), Disabled: true},
					mygo.Separator(),
				}

				menuItems = append(menuItems,
					&mygo.MenuItem{
						Label: "打开主面板",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							mainWindow.Show()
							mainWindow.Focus()
							isWindowVisible.Store(true)
							service.ApplyGCProfile(false)
						},
					},
					&mygo.MenuItem{
						Label: "隐藏主面板",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							mainWindow.Hide()
							isWindowVisible.Store(false)
							service.ApplyGCProfile(true)
							go trimMemory()
						},
					},
					mygo.Separator(),
					&mygo.MenuItem{
						Label: "退出 Antigravity Studio",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							isQuitting.Store(true)
							go func() {
								time.Sleep(QuitWatchdogTimeoutMs * time.Millisecond)
								os.Exit(0)
							}()
							mygo.App.Quit()
						},
					},
				)

				tray.SetMenu(mygo.NewMenu(menuItems))
			}
			rebuildTrayMenu()

			// 托盘左键单击呼出
			tray.OnClick(func() {
				mainWindow.Show()
				mainWindow.Focus()
				isWindowVisible.Store(true)
				service.ApplyGCProfile(false)
				rebuildTrayMenu()
			})
		} else {
			log.Printf("[Tray] creation failed; close-to-hide disabled: %v", err)
		}
	})

	// 7. 后台周期性内存修剪协程（仅在窗口隐藏时生效）
	// 可见时不做任何主动修剪：GOMEMLIMIT 已兜住上限，周期性 FreeOSMemory
	// 只会在用户操作过程中制造无意义的 GC 停顿。
	ctx, cancelMemoryTrim := context.WithCancel(context.Background())
	defer cancelMemoryTrim()

	go func() {
		trimTicker := time.NewTicker(45 * time.Second)
		defer trimTicker.Stop()

		// lastTrimHeap 记录上一次修剪后的堆占用，托盘驻留期间堆没有明显增长就跳过，
		// 避免“定时唤醒 → 全量 GC → 无内存可回收”的空转。
		var lastTrimHeap uint64
		for {
			select {
			case <-ctx.Done():
				return
			case <-trimTicker.C:
				if isWindowVisible.Load() {
					lastTrimHeap = 0
					continue
				}
				var stats runtime.MemStats
				runtime.ReadMemStats(&stats)
				if lastTrimHeap > 0 && stats.HeapAlloc+8*1024*1024 >= lastTrimHeap {
					continue
				}
				trimMemory()
				runtime.ReadMemStats(&stats)
				lastTrimHeap = stats.HeapAlloc
			}
		}
	}()

	// 8. 启动 MyGo 桌面事件循环
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
