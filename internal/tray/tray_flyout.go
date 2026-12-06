package tray

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/internal/webview"
)

const (
	trayFlyoutWidth                  = 368
	trayFlyoutHeight                 = 600
	trayContextMenuWidth             = 264
	trayContextMenuHeight            = 336
	trayContextMenuMinHeight         = 140
	trayContextMenuMaxHeight         = 480
	trayFlyoutLightweightIdleTimeout = 20 * time.Second
	trayFlyoutNormalIdleTimeout      = 60 * time.Second
)

func (c *Controller) currentFlyout() *mygo.Window {
	c.flyoutMu.Lock()
	f := c.flyout
	c.flyoutMu.Unlock()
	return f
}

func (c *Controller) currentMenuFlyout() *mygo.Window {
	c.flyoutMu.Lock()
	mf := c.menuFlyout
	c.flyoutMu.Unlock()
	return mf
}

// HasVisibleFlyout 返回当前是否存在处于显示状态的托盘浮窗或右键菜单。
func (c *Controller) HasVisibleFlyout() bool {
	c.flyoutMu.Lock()
	f, mf := c.flyout, c.menuFlyout
	c.flyoutMu.Unlock()
	return (f != nil && !f.IsDestroyed() && f.IsVisible()) ||
		(mf != nil && !mf.IsDestroyed() && mf.IsVisible())
}

// VisibleFlyouts 无主线程阻塞地返回当前可见的托盘浮窗，供高频事件总线精确派发。
func (c *Controller) VisibleFlyouts() []*mygo.Window {
	fVis := c.flyoutVisible.Load()
	mfVis := c.menuFlyoutVisible.Load()
	if !fVis && !mfVis {
		return nil
	}
	c.flyoutMu.Lock()
	f, mf := c.flyout, c.menuFlyout
	c.flyoutMu.Unlock()
	var targets []*mygo.Window
	if fVis && f != nil && !f.IsDestroyed() {
		targets = append(targets, f)
	}
	if mfVis && mf != nil && !mf.IsDestroyed() {
		targets = append(targets, mf)
	}
	return targets
}

func (c *Controller) currentFlyoutRecovery() *webview.PageRecoveryGuard {
	c.flyoutMu.Lock()
	g := c.flyoutRecovery
	c.flyoutMu.Unlock()
	return g
}

func (c *Controller) currentMenuFlyoutRecovery() *webview.PageRecoveryGuard {
	c.flyoutMu.Lock()
	g := c.menuFlyoutRecovery
	c.flyoutMu.Unlock()
	return g
}

func (c *Controller) markMenuFlyoutReadyAndShow(mf *mygo.Window) {
	var showNow bool
	c.flyoutMu.Lock()
	if c.menuFlyout == mf {
		c.menuFlyoutReady = true
		if c.pendingMenuShow {
			c.pendingMenuShow = false
			showNow = true
		}
	}
	c.flyoutMu.Unlock()
	if showNow && !mf.IsDestroyed() {
		c.showMenuFlyoutWindow(mf)
	}
}

func (c *Controller) cancelFlyoutIdleTimer() {
	c.flyoutMu.Lock()
	c.flyoutIdleSeq++
	t := c.flyoutIdleTimer
	c.flyoutIdleTimer = nil
	c.flyoutMu.Unlock()
	if t != nil {
		t.Stop()
	}
}

// ensureFlyout 按需懒创建托盘悬浮窗；已存在且未销毁时直接复用。
func (c *Controller) ensureFlyout() *mygo.Window {
	c.cancelFlyoutIdleTimer()

	c.flyoutMu.Lock()
	c.flyoutSeq++
	if c.flyout != nil && !c.flyout.IsDestroyed() {
		f := c.flyout
		c.flyoutMu.Unlock()
		return f
	}
	c.flyoutMu.Unlock()

	if c.tray == nil {
		return nil
	}

	initW, initH := defaultMainFlyoutSize(c.currentTextScale())
	flyout := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         c.tray,
		Placement:    mygo.PlacementBottom,
		Gap:          6,
		Width:        initW,
		Height:       initH,
		Focusable:    true,
		Shadow:       true,
		CornerRadius: 18,
		Hidden:       true,
		URL:          "/?tray=1",
	})
	guard := webview.BindWindowRecovery(
		flyout,
		"tray-flyout",
		"/?tray=1",
		c.flyoutVisible.Load,
		c.deps.IsQuitting,
		nil,
		nil,
	)
	flyout.OnShow(func() { c.flyoutVisible.Store(true) })
	flyout.OnHide(func() { c.flyoutVisible.Store(false) })
	flyout.OnClosed(func() { c.flyoutVisible.Store(false) })
	flyout.OnClose(func(e *mygo.CloseEvent) {
		if c.deps.IsQuitting != nil && c.deps.IsQuitting() {
			return
		}
		e.PreventDefault()
		c.hideFlyoutAndScheduleIdle(flyout)
	})

	var redundant *mygo.Window
	var prevGuard *webview.PageRecoveryGuard
	c.flyoutMu.Lock()
	c.flyoutSeq++
	if c.flyout != nil && !c.flyout.IsDestroyed() {
		redundant = flyout
		flyout = c.flyout
	} else {
		prevGuard = c.flyoutRecovery
		c.flyout = flyout
		c.flyoutRecovery = guard
		c.mainFlyoutWidth = initW
		c.mainFlyoutHeight = initH
	}
	c.flyoutMu.Unlock()

	if prevGuard != nil && prevGuard != guard {
		prevGuard.Stop()
	}
	if redundant != nil && redundant != flyout {
		guard.Stop()
		redundant.Destroy()
	}
	return flyout
}

// ensureMenuFlyout 按需懒创建托盘自定义右键悬浮菜单（由前端实测尺寸+缩放同步校准，兼容 Windows 文本缩放）。
func (c *Controller) ensureMenuFlyout() *mygo.Window {
	c.cancelFlyoutIdleTimer()

	c.flyoutMu.Lock()
	c.menuFlyoutSeq++
	if c.menuFlyout != nil && !c.menuFlyout.IsDestroyed() {
		mf := c.menuFlyout
		c.flyoutMu.Unlock()
		return mf
	}
	c.menuFlyoutReady = false
	c.flyoutMu.Unlock()

	if c.tray == nil {
		return nil
	}

	initW, initH := defaultMenuFlyoutSize(c.currentTextScale())
	mf := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         c.tray,
		Placement:    mygo.PlacementBottom,
		Gap:          6,
		Width:        initW,
		Height:       initH,
		Focusable:    true,
		Shadow:       true,
		CornerRadius: 16,
		Hidden:       true,
		URL:          "/?tray=menu",
	})

	guard := webview.BindWindowRecovery(
		mf,
		"tray-menu",
		"/?tray=menu",
		c.menuFlyoutVisible.Load,
		c.deps.IsQuitting,
		func() {
			c.flyoutMu.Lock()
			if c.menuFlyout == mf {
				c.menuFlyoutReady = false
			}
			c.flyoutMu.Unlock()
		},
		func() {
			c.markMenuFlyoutReadyAndShow(mf)
		},
	)

	var redundant *mygo.Window
	var prevGuard *webview.PageRecoveryGuard
	c.flyoutMu.Lock()
	c.menuFlyoutSeq++
	if c.menuFlyout != nil && !c.menuFlyout.IsDestroyed() {
		redundant = mf
		mf = c.menuFlyout
	} else {
		prevGuard = c.menuFlyoutRecovery
		c.menuFlyout = mf
		c.menuFlyoutRecovery = guard
		c.menuFlyoutReady = false
		c.menuFlyoutWidth = initW
		c.menuFlyoutHeight = initH
	}
	c.flyoutMu.Unlock()

	if prevGuard != nil && prevGuard != guard {
		prevGuard.Stop()
	}
	if redundant != nil && redundant != mf {
		guard.Stop()
		redundant.Destroy()
		return mf
	}

	mf.OnShow(func() { c.menuFlyoutVisible.Store(true) })
	mf.OnHide(func() { c.menuFlyoutVisible.Store(false) })
	mf.OnClosed(func() { c.menuFlyoutVisible.Store(false) })
	mf.OnReadyToShow(func() {
		c.markMenuFlyoutReadyAndShow(mf)
	})
	mf.OnClose(func(e *mygo.CloseEvent) {
		if c.deps.IsQuitting != nil && c.deps.IsQuitting() {
			return
		}
		e.PreventDefault()
		c.hideMenuFlyoutAndScheduleIdle(mf)
	})
	return mf
}

// HideFlyout 收起托盘悬浮卡片窗口，并在轻量模式下挂起静置回收定时器。
func (c *Controller) HideFlyout() {
	c.hideFlyoutAndScheduleIdle(c.currentFlyout())
}

// HideMenuFlyout 收起托盘自定义右键悬浮菜单，并清除尚未完成的等待展示标记。
func (c *Controller) HideMenuFlyout() {
	c.flyoutMu.Lock()
	c.pendingMenuShow = false
	mf := c.menuFlyout
	c.flyoutMu.Unlock()
	c.hideMenuFlyoutAndScheduleIdle(mf)
}

func (c *Controller) hideFlyoutAndScheduleIdle(f *mygo.Window) {
	c.flyoutVisible.Store(false)
	if f != nil && !f.IsDestroyed() && f.IsVisible() {
		f.Hide()
		if c.deps.OnFlyoutVisibilityChanged != nil {
			c.deps.OnFlyoutVisibilityChanged(false)
		}
	}
	c.SyncLightweightIdleTimer()
}

func (c *Controller) hideMenuFlyoutAndScheduleIdle(mf *mygo.Window) {
	c.menuFlyoutVisible.Store(false)
	c.flyoutMu.Lock()
	c.pendingMenuShow = false
	c.flyoutMu.Unlock()
	if mf != nil && !mf.IsDestroyed() && mf.IsVisible() {
		mf.Hide()
	}
	c.SyncLightweightIdleTimer()
}

func (c *Controller) currentFlyoutIdleTimeout() time.Duration {
	if c.deps.IsLightweightMode != nil && c.deps.IsLightweightMode() {
		return trayFlyoutLightweightIdleTimeout
	}
	return trayFlyoutNormalIdleTimeout
}

// SyncLightweightIdleTimer 根据当前轻量运行态与双浮窗可见性启停静置销毁定时器（轻量 20s / 普通 60s）。
// 当至少存在一个未销毁浮窗且所有浮窗均已隐藏时挂起定时回收，释放隐藏 WebView2 渲染进程。
func (c *Controller) SyncLightweightIdleTimer() {
	f := c.currentFlyout()
	mf := c.currentMenuFlyout()
	fAlive := f != nil && !f.IsDestroyed()
	mfAlive := mf != nil && !mf.IsDestroyed()
	if !fAlive && !mfAlive {
		c.cancelFlyoutIdleTimer()
		return
	}
	if (fAlive && f.IsVisible()) || (mfAlive && mf.IsVisible()) {
		c.cancelFlyoutIdleTimer()
		return
	}

	timeout := c.currentFlyoutIdleTimeout()
	c.flyoutMu.Lock()
	if c.flyoutIdleTimer != nil {
		c.flyoutIdleTimer.Stop()
	}
	c.flyoutIdleSeq++
	seq := c.flyoutIdleSeq
	c.flyoutIdleTimer = time.AfterFunc(timeout, func() {
		c.releaseIdleFlyout(seq)
	})
	c.flyoutMu.Unlock()
}

func (c *Controller) releaseIdleFlyout(seq uint64) {
	if c.ctx != nil && c.ctx.Err() != nil {
		return
	}
	if c.deps.IsQuitting != nil && c.deps.IsQuitting() {
		return
	}

	c.flyoutMu.Lock()
	if seq != c.flyoutIdleSeq {
		c.flyoutMu.Unlock()
		return
	}
	c.flyoutIdleTimer = nil
	if c.pendingMenuShow {
		c.flyoutMu.Unlock()
		return
	}
	f := c.flyout
	fSeq := c.flyoutSeq
	mf := c.menuFlyout
	mfSeq := c.menuFlyoutSeq
	c.flyoutMu.Unlock()

	if (f != nil && !f.IsDestroyed() && f.IsVisible()) || (mf != nil && !mf.IsDestroyed() && mf.IsVisible()) {
		return
	}

	var targetMain, targetMenu *mygo.Window
	var mainGuard, menuGuard *webview.PageRecoveryGuard
	c.flyoutMu.Lock()
	if seq != c.flyoutIdleSeq || c.pendingMenuShow {
		c.flyoutMu.Unlock()
		return
	}
	if c.flyout == f && c.flyoutSeq == fSeq && f != nil && !f.IsDestroyed() {
		targetMain = c.flyout
		c.flyout = nil
		mainGuard = c.flyoutRecovery
		c.flyoutRecovery = nil
		c.mainFlyoutWidth = 0
		c.mainFlyoutHeight = 0
	}
	if c.menuFlyout == mf && c.menuFlyoutSeq == mfSeq && mf != nil && !mf.IsDestroyed() {
		targetMenu = c.menuFlyout
		c.menuFlyout = nil
		menuGuard = c.menuFlyoutRecovery
		c.menuFlyoutRecovery = nil
		c.menuFlyoutReady = false
		c.pendingMenuShow = false
		c.menuFlyoutWidth = 0
		c.menuFlyoutHeight = 0
	}
	c.flyoutMu.Unlock()

	if targetMain == nil && targetMenu == nil {
		return
	}
	if mainGuard != nil {
		mainGuard.Stop()
	}
	if menuGuard != nil {
		menuGuard.Stop()
	}
	if targetMain != nil {
		c.flyoutVisible.Store(false)
		targetMain.Destroy()
	}
	if targetMenu != nil {
		c.menuFlyoutVisible.Store(false)
		targetMenu.Destroy()
	}
	if c.deps.OnIdleFlyoutReleased != nil {
		c.deps.OnIdleFlyoutReleased()
	}
}

// OnLightweightModeChanged 供主入口在切换轻量模式时同步静置回收计时并刷新菜单勾选状态。
func (c *Controller) OnLightweightModeChanged(_ bool) {
	c.SyncLightweightIdleTimer()
	c.RequestRefresh()
}

func (c *Controller) showMainFlyoutWindow(f *mygo.Window) {
	if f == nil || f.IsDestroyed() {
		return
	}
	c.flyoutVisible.Store(true)
	if guard := c.currentFlyoutRecovery(); guard != nil {
		guard.EnsureRecovered()
	}
	w, h := c.desiredMainFlyoutSize()
	f.SetSize(w, h)
	f.Show()
	f.Focus()
	if c.deps.OnFlyoutVisibilityChanged != nil {
		c.deps.OnFlyoutVisibilityChanged(true)
	}
}

func (c *Controller) showMenuFlyoutWindow(mf *mygo.Window) {
	if mf == nil || mf.IsDestroyed() {
		return
	}
	c.menuFlyoutVisible.Store(true)
	w, h := c.desiredMenuFlyoutSize()
	mf.SetSize(w, h)
	mf.Show()
	mf.Focus()
}

// OpenFlyout 收起右键菜单并确定打开聚焦左键主托盘悬浮面板。
func (c *Controller) OpenFlyout() {
	c.cancelFlyoutIdleTimer()
	c.HideMenuFlyout()
	f := c.ensureFlyout()
	c.showMainFlyoutWindow(f)
}

// ToggleFlyout 切换托盘悬浮卡片显隐；展开前重设尺寸以按当前屏幕托盘图标坐标精准居中定位。
func (c *Controller) ToggleFlyout() {
	c.cancelFlyoutIdleTimer()
	c.HideMenuFlyout()
	f := c.currentFlyout()
	if f != nil && !f.IsDestroyed() && f.IsVisible() {
		c.hideFlyoutAndScheduleIdle(f)
		return
	}
	f = c.ensureFlyout()
	c.showMainFlyoutWindow(f)
}

// ToggleMenuFlyout 切换托盘右键自定义悬浮菜单显隐（macOS / Windows）。
func (c *Controller) ToggleMenuFlyout() {
	c.cancelFlyoutIdleTimer()
	c.HideFlyout()

	mf := c.currentMenuFlyout()
	if mf != nil && !mf.IsDestroyed() && mf.IsVisible() {
		c.hideMenuFlyoutAndScheduleIdle(mf)
		return
	}

	c.flyoutMu.Lock()
	if c.pendingMenuShow && mf != nil && !mf.IsDestroyed() {
		c.pendingMenuShow = false
		c.flyoutMu.Unlock()
		c.SyncLightweightIdleTimer()
		return
	}
	c.flyoutMu.Unlock()

	mf = c.ensureMenuFlyout()
	if mf == nil || mf.IsDestroyed() {
		return
	}

	if guard := c.currentMenuFlyoutRecovery(); guard != nil && guard.NeedsReload() {
		// 先标记等待加载完成再触发重载，避免快速 LoadFinished 与置位之间产生竞态。
		c.flyoutMu.Lock()
		if c.menuFlyout == mf {
			c.menuFlyoutReady = false
			c.pendingMenuShow = true
		}
		c.flyoutMu.Unlock()
		if guard.EnsureRecovered() {
			return
		}
	}

	c.flyoutMu.Lock()
	ready := c.menuFlyoutReady && c.menuFlyout == mf
	if !ready {
		c.pendingMenuShow = true
	}
	c.flyoutMu.Unlock()

	if !ready {
		return
	}
	c.showMenuFlyoutWindow(mf)
}
