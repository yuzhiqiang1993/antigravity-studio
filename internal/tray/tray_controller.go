package tray

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Deps 定义系统托盘控制器的依赖集合。
type Deps struct {
	StudioService             *service.StudioService
	IsPrivate                 func() bool
	TrayIconSolidMac          []byte
	ConfigStore               *store.ConfigStore
	AccountStore              *store.AccountStore
	ActivityStore             *store.ActivityStore
	ProxyServer               *proxy.Server
	AccountPool               *pool.AccountPool
	EventBus                  *service.EventBus
	IsWindowVisible           func() bool
	IsQuitting                func() bool
	IsLightweightMode         func() bool
	IsLightweightPreferred    func() bool
	OnShowWindow              func()
	OnHideWindow              func()
	OnSetLightweightMode      func(enabled bool)
	OnFlyoutVisibilityChanged func(visible bool)
	OnIdleFlyoutReleased      func()
	OnQuitApp                 func()
}

// Controller 在后台合并刷新请求并读取快照，在主线程更新托盘。
type Controller struct {
	deps      Deps
	tray      *mygo.Tray
	iconCache *trayIconCache
	refreshCh chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	closeOnce sync.Once

	// flyoutMu 仅保护 flyout / menuFlyout 状态标志、flyoutIdleTimer 与递增序列号本身，
	// 严禁在持锁状态下调用任何阻塞的 mygo GUI 方法，避免与主线程回调死锁。
	flyoutMu        sync.Mutex
	flyout          *mygo.Window
	flyoutIdleTimer *time.Timer
	flyoutIdleSeq   uint64
	flyoutSeq       uint64
	menuFlyout      *mygo.Window
	menuFlyoutSeq   uint64
	pendingMenuShow bool

	flyoutVisible     atomic.Bool
	menuFlyoutVisible atomic.Bool

	traySurface
	unsubEventBus   func()
	offClick        func()
	offRightClick   func()
	offAppearance   func()
	offThemeUpdated func()
	lastTextScale   float64

	// 图标、标题和菜单状态只在主线程更新。
	iconInitialized bool
	lastVisualState trayVisualState
	lastDark        bool

	titleInitialized bool
	lastDarwinTitle  string

	lastToolTip string

	// 首次加载后，统计缓存只由 runLoop 读取和更新。
	metricsInitialized bool
	lastMetricsVer     uint64
	lastMetricsDay     int64
	lastMetrics        model.TodayTrayMetrics

	linuxMenuLanguage      string
	linuxMenuWindowAcc     string
	linuxMenuTrayAcc       string
	linuxHideWinItem       *mygo.MenuItem
	lastHideWinEnabled     bool
	linuxLightweightItem   *mygo.MenuItem
	lastLightweightChecked bool
}

// NewController 创建并初始化系统托盘与 Flyout 悬浮卡片控制器（须在 WhenReady 主线程调用）。
func NewController(deps Deps) (*Controller, error) {
	trayOpts := mygo.TrayOptions{
		ID:      model.ApplicationID + ".tray",
		ToolTip: model.AppName,
	}
	if len(deps.TrayIconSolidMac) > 0 {
		trayOpts.Icon = deps.TrayIconSolidMac
		trayOpts.IconIsTemplate = true
	}
	tray, err := mygo.NewTray(trayOpts)
	if err != nil || tray == nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	ctrl := &Controller{
		deps:      deps,
		tray:      tray,
		iconCache: newTrayIconCache(deps.TrayIconSolidMac),
		refreshCh: make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
	}

	ctrl.startSurface()

	if runtime.GOOS != "linux" {
		ctrl.offClick = tray.OnClick(func() {
			ctrl.ToggleFlyout()
		})
		ctrl.offRightClick = tray.OnRightClick(func() {
			ctrl.ToggleMenuFlyout()
		})
	}

	ctrl.offAppearance = tray.OnAppearanceChange(func() {
		ctrl.RequestRefresh()
	})
	ctrl.lastTextScale = ctrl.currentTextScale()
	ctrl.offThemeUpdated = mygo.Theme.OnUpdated(func() {
		ctrl.onThemePreferencesUpdated()
	})

	// 构造阶段同步挂载初始图标、标题与 Tooltip
	ctrl.applySnapshot(ctrl.snapshot())

	if deps.EventBus != nil {
		ctrl.unsubEventBus = deps.EventBus.SubscribeTrayState(ctrl.RequestRefresh)
	}

	ctrl.wg.Add(1)
	go ctrl.runLoop()

	return ctrl, nil
}

func (c *Controller) setupLinuxTrayMenu(lang, winAcc, trayAcc string) {
	deps, lightweight := c.deps, c.isLightweightPreferred()
	c.linuxMenuLanguage = lang
	c.linuxMenuWindowAcc = winAcc
	c.linuxMenuTrayAcc = trayAcc
	icons := newTrayMenuIcons()
	winVisible := deps.IsWindowVisible != nil && deps.IsWindowVisible()
	c.linuxHideWinItem = &mygo.MenuItem{
		Label:    msgHideWindow.Text(lang),
		Icon:     icons.WindowHide,
		Disabled: !winVisible,
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if deps.OnHideWindow != nil {
				deps.OnHideWindow()
			}
		},
	}
	c.lastHideWinEnabled = winVisible
	c.linuxLightweightItem = &mygo.MenuItem{
		Label:   msgLightweight.Text(lang),
		Icon:    icons.Lightweight,
		Type:    mygo.MenuItemCheckbox,
		Checked: lightweight,
		Click: func(item *mygo.MenuItem, _ *mygo.Window) {
			if deps.OnSetLightweightMode != nil {
				deps.OnSetLightweightMode(item.Checked)
			}
		},
	}
	c.lastLightweightChecked = lightweight
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label:       msgOpenTray.Text(lang),
			Icon:        icons.Flyout,
			Accelerator: trayAcc,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				c.ToggleFlyout()
			},
		},
		{
			Label:       msgOpenWindow.Text(lang),
			Icon:        icons.WindowShow,
			Accelerator: winAcc,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if deps.OnShowWindow != nil {
					deps.OnShowWindow()
				}
			},
		},
		c.linuxHideWinItem,
		mygo.Separator(),
		c.linuxLightweightItem,
		mygo.Separator(),
		{
			Label: msgQuit.Text(lang),
			Icon:  icons.Quit,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if deps.OnQuitApp != nil {
					deps.OnQuitApp()
				}
			},
		},
	})
	c.tray.SetMenu(menu)
}

// RequestRefresh 外部及主线程非阻塞请求托盘刷新，具有尾随合并防抖能力。
func (c *Controller) RequestRefresh() {
	select {
	case c.refreshCh <- struct{}{}:
	default:
	}
}

// runLoop 后台防抖合并事件循环，150ms 窗口期内合并多次刷新请求。
func (c *Controller) runLoop() {
	defer c.wg.Done()
	const debounceDuration = 150 * time.Millisecond
	var timer *time.Timer
	var timerCh <-chan time.Time

	for {
		select {
		case <-c.ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-c.refreshCh:
			if timer == nil {
				timer = time.NewTimer(debounceDuration)
				timerCh = timer.C
			}
		case <-timerCh:
			timer = nil
			timerCh = nil
			c.refreshFromBackground()
		}
	}
}

// Close 幂等注销监听并停止后台防抖协程（注意不要在此处调用 tray.Destroy）。
func (c *Controller) Close() {
	c.closeOnce.Do(func() {
		c.flyoutVisible.Store(false)
		c.menuFlyoutVisible.Store(false)
		c.cancel()
		c.cancelFlyoutIdleTimer()
		c.stopSurface()
		if c.unsubEventBus != nil {
			c.unsubEventBus()
		}
		if c.offClick != nil {
			c.offClick()
		}
		if c.offRightClick != nil {
			c.offRightClick()
		}
		if c.offAppearance != nil {
			c.offAppearance()
		}
		if c.offThemeUpdated != nil {
			c.offThemeUpdated()
		}
		c.wg.Wait()
	})
}

func (c *Controller) resolveCachedTodayMetrics() *model.TodayTrayMetrics {
	if c.deps.ActivityStore == nil {
		return nil
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	ver := c.deps.ActivityStore.Version()
	if c.metricsInitialized && c.lastMetricsVer == ver && c.lastMetricsDay == startOfDay {
		cached := c.lastMetrics
		return &cached
	}
	metrics, err := c.deps.ActivityStore.GetTodayTrayMetrics()
	if err == nil {
		c.metricsInitialized = true
		c.lastMetricsVer = ver
		c.lastMetricsDay = startOfDay
		c.lastMetrics = metrics
	}
	return &metrics
}

func (c *Controller) snapshot() traySnapshot {
	return collectTraySnapshotWithMetrics(
		c.deps.ConfigStore,
		c.deps.AccountStore,
		c.deps.ProxyServer,
		c.deps.AccountPool,
		c.deps.ActivityStore,
		c.resolveCachedTodayMetrics(),
	)
}

func (c *Controller) refreshFromBackground() {
	if c.ctx.Err() != nil {
		return
	}
	snap := c.snapshot()
	// 一次只排队一份快照。退出时主线程会等待 runLoop，后台必须能取消等待。
	done := make(chan struct{})
	mygo.App.WhenReady(func() {
		defer close(done)
		if c.ctx.Err() == nil {
			c.applySnapshot(snap)
		}
	})
	select {
	case <-done:
	case <-c.ctx.Done():
	}
}

func (c *Controller) applySnapshot(snap traySnapshot) {
	// 1. 四态动态图标更新
	// 注意：仅在真实 dark 状态或 VisualState 变化时调用 SetIcon。
	// macOS (Tahoe/Sequoia) 在 SetIcon 后生成 NSStatusItem Replicant 快照时会瞬时切换按钮 Appearance
	// 并触发 KVO effectiveAppearance，若无条件强制 SetIcon 会造成 150ms 无限重绘与点击打断死循环。
	dark := c.tray.Dark()
	if !c.iconInitialized || snap.VisualState != c.lastVisualState || dark != c.lastDark {
		pngBytes, isTemplate := c.iconCache.Icon(snap.VisualState, dark)
		_ = c.tray.SetIcon(pngBytes, isTemplate)
		c.iconInitialized = true
		c.lastVisualState = snap.VisualState
		c.lastDark = dark
	}

	// 2. macOS 状态栏微指标与悬停提示（只读取一次隐私态，避免单次刷新重复回调）
	private := c.isPrivate()
	maskText := func(text string) string {
		return (&kit.Page{Private: private}).Mask(text)
	}
	if runtime.GOOS == "darwin" {
		title := maskText(formatDarwinTrayTitle(snap))
		if !c.titleInitialized || title != c.lastDarwinTitle {
			c.tray.SetTitle(title)
			c.titleInitialized = true
			c.lastDarwinTitle = title
		}
	}

	// 3. 悬停提示
	snap.ToolTip = maskText(snap.ToolTip)
	if snap.ToolTip != c.lastToolTip {
		c.tray.SetToolTip(snap.ToolTip)
		c.lastToolTip = snap.ToolTip
	}

	// 初次显示、切换语言或变更全局快捷键时重建菜单，日常刷新只更新可用和勾选状态。
	if runtime.GOOS == "linux" {
		var winAcc, trayAcc string
		if c.deps.ConfigStore != nil {
			if cfg := c.deps.ConfigStore.ReadOnlySnapshot(); cfg != nil {
				winAcc, trayAcc = cfg.GlobalShowWindowShortcut, cfg.GlobalToggleTrayShortcut
			}
		}
		if c.linuxMenuLanguage != snap.Language || c.linuxMenuWindowAcc != winAcc || c.linuxMenuTrayAcc != trayAcc {
			c.setupLinuxTrayMenu(snap.Language, winAcc, trayAcc)
		}
	}
	if c.linuxHideWinItem != nil {
		winVisible := c.deps.IsWindowVisible != nil && c.deps.IsWindowVisible()
		if winVisible != c.lastHideWinEnabled {
			c.linuxHideWinItem.SetEnabled(winVisible)
			c.lastHideWinEnabled = winVisible
		}
	}
	if c.linuxLightweightItem != nil {
		lightweight := c.isLightweightPreferred()
		if lightweight != c.lastLightweightChecked {
			c.linuxLightweightItem.SetChecked(lightweight)
			c.lastLightweightChecked = lightweight
		}
	}
}

func (c *Controller) isLightweightPreferred() bool {
	if c.deps.IsLightweightPreferred != nil {
		return c.deps.IsLightweightPreferred()
	}
	return c.deps.IsLightweightMode != nil && c.deps.IsLightweightMode()
}
