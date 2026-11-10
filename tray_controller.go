package main

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	trayFlyoutWidth                  = 368
	trayFlyoutHeight                 = 600
	trayFlyoutLightweightIdleTimeout = 20 * time.Second
)

// trayControllerDeps 定义系统托盘控制器的依赖集合。
type trayControllerDeps struct {
	ConfigStore               *store.ConfigStore
	AccountStore              *store.AccountStore
	ActivityStore             *store.ActivityStore
	ProxyServer               *proxy.Server
	AccountPool               *pool.AccountPool
	EventBus                  *service.EventBus
	IsWindowVisible           func() bool
	IsQuitting                func() bool
	IsLightweightMode         func() bool
	OnShowWindow              func()
	OnHideWindow              func()
	OnSetLightweightMode      func(enabled bool)
	OnFlyoutVisibilityChanged func(visible bool)
	OnIdleFlyoutReleased      func()
	OnQuitApp                 func()
}

// trayController 系统托盘悬浮面板与状态栏控制器。
// 采用零死锁单协程防抖模型：主线程回调与外部调用方仅派发无锁非阻塞的 RequestRefresh()，
// 所有 last* 缓存字段均由后台唯一 runLoop 协程串行读写。
type trayController struct {
	deps      trayControllerDeps
	tray      *mygo.Tray
	iconCache *trayIconCache
	refreshCh chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	closeOnce sync.Once

	// flyoutMu 仅保护 flyout、flyoutCreating、flyoutIdleTimer 与 flyoutSeq 字段本身，
	// 严禁在持锁状态下调用任何阻塞的 mygo GUI 方法，避免与主线程回调死锁。
	flyoutMu        sync.Mutex
	flyout          *mygo.Window
	flyoutCreating  bool
	flyoutIdleTimer *time.Timer
	flyoutSeq       uint64

	unsubEventBus func()
	offClick      func()
	offRightClick func()
	offAppearance func()

	// 缓存字段（由 runLoop 串行访问，无需跨线程持锁）
	iconInitialized bool
	lastVisualState trayVisualState
	lastDark        bool

	titleInitialized bool
	lastDarwinTitle  string

	lastToolTip string

	linuxHideWinItem       *mygo.MenuItem
	lastHideWinEnabled     bool
	linuxLightweightItem   *mygo.MenuItem
	lastLightweightChecked bool
}

// newTrayController 创建并初始化系统托盘与 Flyout 悬浮卡片控制器（须在 WhenReady 主线程调用）。
func newTrayController(deps trayControllerDeps) (*trayController, error) {
	trayOpts := mygo.TrayOptions{
		ID:      "com.yuzhiqiang.antigravity.studio.tray",
		ToolTip: "Antigravity Studio",
	}
	if len(trayIconSolidMac) > 0 {
		trayOpts.Icon = trayIconSolidMac
		trayOpts.IconIsTemplate = true
	}
	tray, err := mygo.NewTray(trayOpts)
	if err != nil || tray == nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	ctrl := &trayController{
		deps:      deps,
		tray:      tray,
		iconCache: newTrayIconCache(trayIconSolidMac),
		refreshCh: make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
	}

	lightweight := deps.IsLightweightMode != nil && deps.IsLightweightMode()
	if !lightweight {
		// 非轻量模式下预创建隐藏的 Flyout，保证首次点击 0ms 瞬开；
		// 轻量模式启动时不预创建 Flyout，实现启动即 0 个 WebView 子进程。
		ctrl.ensureFlyout()
	}

	if runtime.GOOS == "linux" {
		winVisible := deps.IsWindowVisible != nil && deps.IsWindowVisible()
		ctrl.linuxHideWinItem = &mygo.MenuItem{
			Label:    "隐藏主窗口",
			Disabled: !winVisible,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if deps.OnHideWindow != nil {
					deps.OnHideWindow()
				}
			},
		}
		ctrl.lastHideWinEnabled = winVisible
		ctrl.linuxLightweightItem = &mygo.MenuItem{
			Label:   "轻量模式",
			Type:    mygo.MenuItemCheckbox,
			Checked: lightweight,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if deps.OnSetLightweightMode != nil {
					deps.OnSetLightweightMode(item.Checked)
				}
			},
		}
		ctrl.lastLightweightChecked = lightweight
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{
				Label: "打开托盘面板",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					ctrl.ToggleFlyout()
				},
			},
			{
				Label: "打开主窗口",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					if deps.OnShowWindow != nil {
						deps.OnShowWindow()
					}
				},
			},
			ctrl.linuxHideWinItem,
			ctrl.linuxLightweightItem,
			mygo.Separator(),
			{
				Label: "退出 Antigravity Studio",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					if deps.OnQuitApp != nil {
						deps.OnQuitApp()
					}
				},
			},
		})
		tray.SetMenu(menu)
	} else {
		ctrl.offClick = tray.OnClick(func() {
			ctrl.ToggleFlyout()
		})
		ctrl.offRightClick = tray.OnRightClick(func() {
			ctrl.popUpContextMenu()
		})
	}

	ctrl.offAppearance = tray.OnAppearanceChange(func() {
		ctrl.RequestRefresh()
	})

	// 构造阶段同步挂载初始图标、标题与 Tooltip
	ctrl.refresh()

	if deps.EventBus != nil {
		ctrl.unsubEventBus = deps.EventBus.SubscribeTrayState(ctrl.RequestRefresh)
	}

	ctrl.wg.Add(1)
	go ctrl.runLoop()

	return ctrl, nil
}

func (c *trayController) currentFlyout() *mygo.Window {
	c.flyoutMu.Lock()
	f := c.flyout
	c.flyoutMu.Unlock()
	return f
}

func (c *trayController) cancelFlyoutIdleTimer() {
	c.flyoutMu.Lock()
	t := c.flyoutIdleTimer
	c.flyoutIdleTimer = nil
	c.flyoutMu.Unlock()
	if t != nil {
		t.Stop()
	}
}

// ensureFlyout 按需懒创建托盘悬浮窗；已存在且未销毁时直接复用。
func (c *trayController) ensureFlyout() *mygo.Window {
	c.cancelFlyoutIdleTimer()

	c.flyoutMu.Lock()
	c.flyoutSeq++
	if c.flyout != nil && !c.flyout.IsDestroyed() {
		f := c.flyout
		c.flyoutMu.Unlock()
		return f
	}
	c.flyoutCreating = true
	c.flyoutMu.Unlock()

	if c.tray == nil {
		c.flyoutMu.Lock()
		c.flyoutCreating = false
		c.flyoutMu.Unlock()
		return nil
	}

	flyout := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         c.tray,
		Placement:    mygo.PlacementBottom,
		Gap:          6,
		Width:        trayFlyoutWidth,
		Height:       trayFlyoutHeight,
		Focusable:    true,
		Shadow:       true,
		CornerRadius: 18,
		Hidden:       true,
		URL:          "/?tray=1",
	})
	flyout.OnClose(func(e *mygo.CloseEvent) {
		if c.deps.IsQuitting != nil && c.deps.IsQuitting() {
			return
		}
		e.PreventDefault()
		c.hideFlyoutAndScheduleIdle(flyout)
	})

	var redundant *mygo.Window
	c.flyoutMu.Lock()
	c.flyoutCreating = false
	c.flyoutSeq++
	if c.flyout != nil && !c.flyout.IsDestroyed() {
		redundant = flyout
		flyout = c.flyout
	} else {
		c.flyout = flyout
	}
	c.flyoutMu.Unlock()

	if redundant != nil && redundant != flyout {
		redundant.Destroy()
	}
	return flyout
}

// HideFlyout 收起托盘悬浮卡片窗口，并在轻量模式下挂起静置回收定时器。
func (c *trayController) HideFlyout() {
	c.hideFlyoutAndScheduleIdle(c.currentFlyout())
}

func (c *trayController) hideFlyoutAndScheduleIdle(f *mygo.Window) {
	if f != nil && !f.IsDestroyed() && f.IsVisible() {
		f.Hide()
		if c.deps.OnFlyoutVisibilityChanged != nil {
			c.deps.OnFlyoutVisibilityChanged(false)
		}
	}
	c.SyncLightweightIdleTimer()
}

// SyncLightweightIdleTimer 根据当前轻量模式开关与浮窗可见性启停 20s 静置销毁定时器。
func (c *trayController) SyncLightweightIdleTimer() {
	if c.deps.IsLightweightMode == nil || !c.deps.IsLightweightMode() {
		c.cancelFlyoutIdleTimer()
		return
	}
	f := c.currentFlyout()
	if f == nil || f.IsDestroyed() || f.IsVisible() {
		c.cancelFlyoutIdleTimer()
		return
	}

	c.flyoutMu.Lock()
	if c.flyoutIdleTimer != nil {
		c.flyoutIdleTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(trayFlyoutLightweightIdleTimeout, func() {
		c.releaseIdleFlyout(timer)
	})
	c.flyoutIdleTimer = timer
	c.flyoutMu.Unlock()
}

func (c *trayController) releaseIdleFlyout(firedTimer *time.Timer) {
	if c.ctx != nil && c.ctx.Err() != nil {
		return
	}
	if c.deps.IsQuitting != nil && c.deps.IsQuitting() {
		return
	}
	if c.deps.IsLightweightMode == nil || !c.deps.IsLightweightMode() {
		return
	}

	c.flyoutMu.Lock()
	if firedTimer != nil && c.flyoutIdleTimer == firedTimer {
		c.flyoutIdleTimer = nil
	}
	f := c.flyout
	seq := c.flyoutSeq
	c.flyoutMu.Unlock()

	if f == nil || f.IsDestroyed() || f.IsVisible() {
		return
	}

	var target *mygo.Window
	c.flyoutMu.Lock()
	if c.flyout == f && c.flyoutSeq == seq && !f.IsDestroyed() {
		target = c.flyout
		c.flyout = nil
	}
	c.flyoutMu.Unlock()

	if target == nil {
		return
	}
	target.Destroy()
	if c.deps.OnIdleFlyoutReleased != nil {
		c.deps.OnIdleFlyoutReleased()
	}
}

// OnLightweightModeChanged 供主入口在切换轻量模式时同步静置回收计时并刷新菜单勾选状态。
func (c *trayController) OnLightweightModeChanged(_ bool) {
	c.SyncLightweightIdleTimer()
	c.RequestRefresh()
}

// ToggleFlyout 切换托盘悬浮卡片显隐；展开前重设尺寸以按当前屏幕托盘图标坐标精准居中定位。
func (c *trayController) ToggleFlyout() {
	c.cancelFlyoutIdleTimer()
	f := c.currentFlyout()
	if f != nil && !f.IsDestroyed() && f.IsVisible() {
		c.hideFlyoutAndScheduleIdle(f)
		return
	}
	f = c.ensureFlyout()
	if f == nil || f.IsDestroyed() {
		return
	}
	f.SetSize(trayFlyoutWidth, trayFlyoutHeight)
	f.Show()
	f.Focus()
	if c.deps.OnFlyoutVisibilityChanged != nil {
		c.deps.OnFlyoutVisibilityChanged(true)
	}
}

// popUpContextMenu 在右键点击托盘图标时临时弹出极简兜底原生菜单，返回后立即清空菜单以保持左键直达 Flyout。
func (c *trayController) popUpContextMenu() {
	c.HideFlyout()
	winVisible := c.deps.IsWindowVisible != nil && c.deps.IsWindowVisible()
	lightweight := c.deps.IsLightweightMode != nil && c.deps.IsLightweightMode()
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "打开主窗口",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if c.deps.OnShowWindow != nil {
					c.deps.OnShowWindow()
				}
			},
		},
		{
			Label:    "隐藏主窗口",
			Disabled: !winVisible,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if c.deps.OnHideWindow != nil {
					c.deps.OnHideWindow()
				}
			},
		},
		{
			Label:   "轻量模式",
			Type:    mygo.MenuItemCheckbox,
			Checked: lightweight,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if c.deps.OnSetLightweightMode != nil {
					c.deps.OnSetLightweightMode(item.Checked)
				}
			},
		},
		mygo.Separator(),
		{
			Label: "退出 Antigravity Studio",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				if c.deps.OnQuitApp != nil {
					c.deps.OnQuitApp()
				}
			},
		},
	})
	c.tray.SetMenu(menu)
	c.tray.PopUpMenu()
	c.tray.SetMenu(nil)
}

// RequestRefresh 外部及主线程非阻塞请求托盘刷新，具有尾随合并防抖能力。
func (c *trayController) RequestRefresh() {
	select {
	case c.refreshCh <- struct{}{}:
	default:
	}
}

// runLoop 后台防抖合并事件循环，150ms 窗口期内合并多次刷新请求。
func (c *trayController) runLoop() {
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
			c.refresh()
		}
	}
}

// Close 幂等注销监听并停止后台防抖协程（注意不要在此处调用 tray.Destroy）。
func (c *trayController) Close() {
	c.closeOnce.Do(func() {
		c.cancelFlyoutIdleTimer()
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
		c.cancel()
		c.wg.Wait()
	})
}

// refresh 收集最新状态快照并执行增量刷新。
func (c *trayController) refresh() {
	if c.ctx.Err() != nil {
		return
	}

	snap := collectTraySnapshot(c.deps.ConfigStore, c.deps.AccountStore, c.deps.ProxyServer, c.deps.AccountPool, c.deps.ActivityStore)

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

	// 2. macOS 状态栏微指标
	if runtime.GOOS == "darwin" {
		title := formatDarwinTrayTitle(snap)
		if !c.titleInitialized || title != c.lastDarwinTitle {
			c.tray.SetTitle(title)
			c.titleInitialized = true
			c.lastDarwinTitle = title
		}
	}

	// 3. 悬停提示
	if snap.ToolTip != c.lastToolTip {
		c.tray.SetToolTip(snap.ToolTip)
		c.lastToolTip = snap.ToolTip
	}

	// Linux 原生菜单下增量同步“隐藏主窗口”与“轻量模式”可用/勾选态
	if c.linuxHideWinItem != nil {
		winVisible := c.deps.IsWindowVisible != nil && c.deps.IsWindowVisible()
		if winVisible != c.lastHideWinEnabled {
			c.linuxHideWinItem.SetEnabled(winVisible)
			c.lastHideWinEnabled = winVisible
		}
	}
	if c.linuxLightweightItem != nil {
		lightweight := c.deps.IsLightweightMode != nil && c.deps.IsLightweightMode()
		if lightweight != c.lastLightweightChecked {
			c.linuxLightweightItem.SetChecked(lightweight)
			c.lastLightweightChecked = lightweight
		}
	}
}
