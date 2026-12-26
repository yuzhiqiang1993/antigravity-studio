package tray

import (
	"time"

	"github.com/egoist/mygo"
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

// 两个浮窗仅在主线程创建。内容和菜单尺寸由当前构建目标配置。
func (c *Controller) ensureFlyout(menu bool) *mygo.Window {
	c.cancelFlyoutIdleTimer()
	c.flyoutMu.Lock()
	f := c.flyout
	if menu {
		c.menuFlyoutSeq++
		f = c.menuFlyout
	} else {
		c.flyoutSeq++
	}
	c.flyoutMu.Unlock()
	if f != nil && !f.IsDestroyed() {
		return f
	}
	scale := c.currentTextScale()
	w, h := defaultMainFlyoutSize(scale)
	opts := mygo.FlyoutOptions{
		Tray: c.tray, Placement: mygo.PlacementBottom, Gap: 6,
		Width: w, Height: h, Focusable: true, Shadow: true, CornerRadius: 18, Hidden: true,
	}
	if menu {
		opts.Width, opts.Height = defaultMenuFlyoutSize(scale)
		opts.CornerRadius = 16
	}
	c.configureFlyout(&opts, menu)
	f = mygo.NewFlyout(opts)
	c.flyoutMu.Lock()
	if menu {
		c.menuFlyout, c.menuFlyoutWidth, c.menuFlyoutHeight = f, opts.Width, opts.Height
	} else {
		c.flyout, c.mainFlyoutWidth, c.mainFlyoutHeight = f, opts.Width, opts.Height
	}
	c.flyoutMu.Unlock()
	c.bindFlyout(f, menu)
	c.bindSurface(f, menu)
	return f
}

func (c *Controller) bindFlyout(f *mygo.Window, menu bool) {
	visible := &c.flyoutVisible
	if menu {
		visible = &c.menuFlyoutVisible
	}
	setVisible := func(show bool) {
		if visible.Swap(show) != show && !menu && c.deps.OnFlyoutVisibilityChanged != nil {
			c.deps.OnFlyoutVisibilityChanged(show)
		}
	}
	f.OnShow(func() { setVisible(true) })
	f.OnHide(func() { setVisible(false) })
	f.OnClosed(func() {
		if (!menu && c.currentFlyout() == f) || (menu && c.currentMenuFlyout() == f) {
			setVisible(false)
		}
	})
	f.OnClose(func(e *mygo.CloseEvent) {
		if c.stopping() {
			return
		}
		e.PreventDefault()
		if menu {
			c.HideMenuFlyout()
		} else {
			c.HideFlyout()
		}
	})
}

func (c *Controller) stopping() bool {
	return (c.ctx != nil && c.ctx.Err() != nil) || (c.deps.IsQuitting != nil && c.deps.IsQuitting())
}

// HideFlyout 收起面板，状态广播由 OnHide 统一触发。
func (c *Controller) HideFlyout() {
	if f := c.currentFlyout(); f != nil && !f.IsDestroyed() {
		f.Hide()
	}
	c.SyncLightweightIdleTimer()
}

// HideMenuFlyout 同时取消正在创建或等待主线程显示的菜单。
func (c *Controller) HideMenuFlyout() {
	c.flyoutMu.Lock()
	c.pendingMenuShow = false
	mf := c.menuFlyout
	c.flyoutMu.Unlock()
	if mf != nil && !mf.IsDestroyed() {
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
// 当至少存在一个未销毁浮窗且所有浮窗均已隐藏时挂起定时回收，释放窗口及其关联资源。
func (c *Controller) SyncLightweightIdleTimer() {
	f := c.currentFlyout()
	mf := c.currentMenuFlyout()
	fAlive := f != nil && !f.IsDestroyed()
	mfAlive := mf != nil && !mf.IsDestroyed()
	if c.stopping() || (!fAlive && !mfAlive) {
		c.cancelFlyoutIdleTimer()
		return
	}
	if (fAlive && f.IsVisible()) || (mfAlive && mf.IsVisible()) {
		c.cancelFlyoutIdleTimer()
		return
	}

	timeout := c.currentFlyoutIdleTimeout()
	c.flyoutMu.Lock()
	if c.ctx != nil && c.ctx.Err() != nil {
		c.flyoutMu.Unlock()
		return
	}
	if c.flyoutIdleTimer != nil {
		c.flyoutIdleTimer.Stop()
	}
	c.flyoutIdleSeq++
	seq := c.flyoutIdleSeq
	c.flyoutIdleTimer = time.AfterFunc(timeout, func() {
		mygo.RunOnMain(func() { c.releaseIdleFlyout(seq) })
	})
	c.flyoutMu.Unlock()
}

func (c *Controller) releaseIdleFlyout(seq uint64) {
	if c.stopping() {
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
	c.flyoutMu.Lock()
	if seq != c.flyoutIdleSeq || c.pendingMenuShow {
		c.flyoutMu.Unlock()
		return
	}
	if c.flyout == f && c.flyoutSeq == fSeq && f != nil && !f.IsDestroyed() {
		targetMain = c.flyout
		c.flyout = nil
		c.mainFlyoutWidth = 0
		c.mainFlyoutHeight = 0
	}
	if c.menuFlyout == mf && c.menuFlyoutSeq == mfSeq && mf != nil && !mf.IsDestroyed() {
		targetMenu = c.menuFlyout
		c.menuFlyout = nil
		c.pendingMenuShow = false
		c.menuFlyoutWidth = 0
		c.menuFlyoutHeight = 0
	}
	c.flyoutMu.Unlock()

	if targetMain == nil && targetMenu == nil {
		return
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

// OpenFlyout 确定打开并聚焦主面板，重复调用保持可见。
func (c *Controller) OpenFlyout() { c.showPanel(false) }

func (c *Controller) ToggleFlyout() { c.showPanel(true) }

func (c *Controller) showPanel(toggle bool) {
	if c.tray == nil {
		return
	}
	mygo.RunOnMain(func() {
		if c.stopping() {
			return
		}
		c.HideMenuFlyout()
		f := c.ensureFlyout(false)
		if toggle && f.IsVisible() {
			c.HideFlyout()
			return
		}
		c.preparePanel()
		f.SetSize(c.desiredMainFlyoutSize())
		f.Show()
		f.Focus()
	})
}

// ToggleMenuFlyout 将互斥切换放在主线程。再次右击可取消尚未显示的菜单。
func (c *Controller) ToggleMenuFlyout() {
	if c.tray == nil {
		return
	}
	mygo.RunOnMain(func() {
		if c.stopping() {
			return
		}
		c.HideFlyout()
		c.flyoutMu.Lock()
		pending := c.pendingMenuShow
		c.pendingMenuShow = !pending
		c.flyoutMu.Unlock()
		if pending {
			c.SyncLightweightIdleTimer()
			return
		}
		mf := c.ensureFlyout(true)
		if mf.IsVisible() {
			c.HideMenuFlyout()
			return
		}
		c.prepareMenu(mf)
	})
}

// 左击、关闭或回收后到达的加载回调不得重开菜单。
func (c *Controller) showPendingMenu(mf *mygo.Window) {
	c.flyoutMu.Lock()
	show := c.pendingMenuShow && c.menuFlyout == mf
	if show {
		c.pendingMenuShow = false
	}
	c.flyoutMu.Unlock()
	if !show || c.stopping() || mf.IsDestroyed() {
		return
	}
	c.sizeMenu(mf)
	mf.Show()
	mf.Focus()
}
