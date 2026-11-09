package main

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	trayFlyoutWidth  = 368
	trayFlyoutHeight = 576
)

// trayControllerDeps 定义系统托盘控制器的依赖集合。
type trayControllerDeps struct {
	ConfigStore     *store.ConfigStore
	AccountStore    *store.AccountStore
	ProxyServer     *proxy.Server
	AccountPool     *pool.AccountPool
	EventBus        *service.EventBus
	IsWindowVisible func() bool
	IsQuitting      func() bool
	OnShowWindow    func()
	OnHideWindow    func()
	OnQuitApp       func()
}

// trayController 系统托盘悬浮面板与状态栏控制器。
// 采用零死锁单协程防抖模型：主线程回调与外部调用方仅派发无锁非阻塞的 RequestRefresh()，
// 所有 last* 缓存字段均由后台唯一 runLoop 协程串行读写。
type trayController struct {
	deps      trayControllerDeps
	tray      *mygo.Tray
	flyout    *mygo.Window
	iconCache *trayIconCache
	refreshCh chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	closeOnce sync.Once

	forceIconRefresh atomic.Bool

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

	linuxHideWinItem   *mygo.MenuItem
	lastHideWinEnabled bool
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

	flyout := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         tray,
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
		if deps.IsQuitting != nil && deps.IsQuitting() {
			return
		}
		e.PreventDefault()
		flyout.Hide()
	})

	ctx, cancel := context.WithCancel(context.Background())
	ctrl := &trayController{
		deps:      deps,
		tray:      tray,
		flyout:    flyout,
		iconCache: newTrayIconCache(trayIconSolidMac),
		refreshCh: make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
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
		ctrl.forceIconRefresh.Store(true)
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

// HideFlyout 收起托盘悬浮卡片窗口。
func (c *trayController) HideFlyout() {
	if c.flyout != nil && !c.flyout.IsDestroyed() && c.flyout.IsVisible() {
		c.flyout.Hide()
	}
}

// ToggleFlyout 切换托盘悬浮卡片显隐；展开前重设尺寸以按当前屏幕托盘图标坐标精准居中定位。
func (c *trayController) ToggleFlyout() {
	if c.flyout == nil || c.flyout.IsDestroyed() {
		return
	}
	if c.flyout.IsVisible() {
		c.flyout.Hide()
		return
	}
	c.flyout.SetSize(trayFlyoutWidth, trayFlyoutHeight)
	c.flyout.Show()
	c.flyout.Focus()
}

// popUpContextMenu 在右键点击托盘图标时临时弹出极简兜底原生菜单，返回后立即清空菜单以保持左键直达 Flyout。
func (c *trayController) popUpContextMenu() {
	c.HideFlyout()
	winVisible := c.deps.IsWindowVisible != nil && c.deps.IsWindowVisible()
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

	snap := collectTraySnapshot(c.deps.ConfigStore, c.deps.AccountStore, c.deps.ProxyServer, c.deps.AccountPool)

	// 1. 四态动态图标更新
	dark := c.tray.Dark()
	forceIcon := c.forceIconRefresh.Swap(false)
	if !c.iconInitialized || snap.VisualState != c.lastVisualState || dark != c.lastDark || forceIcon {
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

	// Linux 原生菜单下增量同步“隐藏主窗口”可用态
	if c.linuxHideWinItem != nil {
		winVisible := c.deps.IsWindowVisible != nil && c.deps.IsWindowVisible()
		if winVisible != c.lastHideWinEnabled {
			c.linuxHideWinItem.SetEnabled(winVisible)
			c.lastHideWinEnabled = winVisible
		}
	}
}
