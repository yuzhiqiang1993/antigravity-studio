package main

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
)

func (c *trayController) currentFlyout() *mygo.Window {
	c.flyoutMu.Lock()
	f := c.flyout
	c.flyoutMu.Unlock()
	return f
}

func (c *trayController) currentMenuFlyout() *mygo.Window {
	c.flyoutMu.Lock()
	mf := c.menuFlyout
	c.flyoutMu.Unlock()
	return mf
}

func (c *trayController) hasVisibleFlyout() bool {
	c.flyoutMu.Lock()
	f, mf := c.flyout, c.menuFlyout
	c.flyoutMu.Unlock()
	return (f != nil && !f.IsDestroyed() && f.IsVisible()) ||
		(mf != nil && !mf.IsDestroyed() && mf.IsVisible())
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
		Page:         studioWindowPageOptions(),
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

// ensureMenuFlyout 按需懒创建托盘自定义右键悬浮菜单（FitContent 自适应高度，风格与左键主面板完全统一）。
func (c *trayController) ensureMenuFlyout() *mygo.Window {
	c.cancelFlyoutIdleTimer()

	c.flyoutMu.Lock()
	c.menuFlyoutSeq++
	if c.menuFlyout != nil && !c.menuFlyout.IsDestroyed() {
		mf := c.menuFlyout
		c.flyoutMu.Unlock()
		return mf
	}
	c.menuFlyoutCreating = true
	c.menuFlyoutReady = false
	c.flyoutMu.Unlock()

	if c.tray == nil {
		c.flyoutMu.Lock()
		c.menuFlyoutCreating = false
		c.flyoutMu.Unlock()
		return nil
	}

	mf := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         c.tray,
		Placement:    mygo.PlacementBottom,
		Gap:          6,
		Width:        trayContextMenuWidth,
		Height:       trayContextMenuHeight,
		FitContent:   true,
		MinWidth:     trayContextMenuWidth,
		MaxWidth:     trayContextMenuWidth,
		MinHeight:    trayContextMenuMinHeight,
		MaxHeight:    trayContextMenuMaxHeight,
		Focusable:    true,
		Shadow:       true,
		CornerRadius: 16,
		Hidden:       true,
		URL:          "/?tray=menu",
		Page:         studioWindowPageOptions(),
	})

	var redundant *mygo.Window
	c.flyoutMu.Lock()
	c.menuFlyoutCreating = false
	c.menuFlyoutSeq++
	if c.menuFlyout != nil && !c.menuFlyout.IsDestroyed() {
		redundant = mf
		mf = c.menuFlyout
	} else {
		c.menuFlyout = mf
		c.menuFlyoutReady = false
	}
	c.flyoutMu.Unlock()

	if redundant != nil && redundant != mf {
		redundant.Destroy()
		return mf
	}

	mf.OnReadyToShow(func() {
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
func (c *trayController) HideFlyout() {
	c.hideFlyoutAndScheduleIdle(c.currentFlyout())
}

// HideMenuFlyout 收起托盘自定义右键悬浮菜单，并清除尚未完成的等待展示标记。
func (c *trayController) HideMenuFlyout() {
	c.flyoutMu.Lock()
	c.pendingMenuShow = false
	mf := c.menuFlyout
	c.flyoutMu.Unlock()
	c.hideMenuFlyoutAndScheduleIdle(mf)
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

func (c *trayController) hideMenuFlyoutAndScheduleIdle(mf *mygo.Window) {
	c.flyoutMu.Lock()
	c.pendingMenuShow = false
	c.flyoutMu.Unlock()
	if mf != nil && !mf.IsDestroyed() && mf.IsVisible() {
		mf.Hide()
	}
	c.SyncLightweightIdleTimer()
}

// SyncLightweightIdleTimer 根据当前轻量模式开关与双浮窗可见性启停 20s 静置销毁定时器。
// 仅当轻量模式开启、至少存在一个未销毁浮窗且所有浮窗均已隐藏时挂起定时回收。
func (c *trayController) SyncLightweightIdleTimer() {
	if c.deps.IsLightweightMode == nil || !c.deps.IsLightweightMode() {
		c.cancelFlyoutIdleTimer()
		return
	}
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
	if c.flyout == f && c.flyoutSeq == fSeq && f != nil && !f.IsDestroyed() {
		targetMain = c.flyout
		c.flyout = nil
	}
	if c.menuFlyout == mf && c.menuFlyoutSeq == mfSeq && mf != nil && !mf.IsDestroyed() {
		targetMenu = c.menuFlyout
		c.menuFlyout = nil
		c.menuFlyoutReady = false
		c.pendingMenuShow = false
	}
	c.flyoutMu.Unlock()

	if targetMain == nil && targetMenu == nil {
		return
	}
	if targetMain != nil {
		targetMain.Destroy()
	}
	if targetMenu != nil {
		targetMenu.Destroy()
	}
	if c.deps.OnIdleFlyoutReleased != nil {
		c.deps.OnIdleFlyoutReleased()
	}
}

// OnLightweightModeChanged 供主入口在切换轻量模式时同步静置回收计时并刷新菜单勾选状态。
func (c *trayController) OnLightweightModeChanged(_ bool) {
	c.SyncLightweightIdleTimer()
	c.RequestRefresh()
}

func (c *trayController) showMainFlyoutWindow(f *mygo.Window) {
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

func (c *trayController) showMenuFlyoutWindow(mf *mygo.Window) {
	if mf == nil || mf.IsDestroyed() {
		return
	}
	w, h := mf.ContentSize()
	if w < trayContextMenuWidth {
		w = trayContextMenuWidth
	}
	if h < trayContextMenuMinHeight {
		h = trayContextMenuHeight
	}
	mf.SetSize(w, h)
	mf.Show()
	mf.Focus()
}

// OpenFlyout 收起右键菜单并确定打开聚焦左键主托盘悬浮面板。
func (c *trayController) OpenFlyout() {
	c.cancelFlyoutIdleTimer()
	c.HideMenuFlyout()
	f := c.ensureFlyout()
	c.showMainFlyoutWindow(f)
}

// ToggleFlyout 切换托盘悬浮卡片显隐；展开前重设尺寸以按当前屏幕托盘图标坐标精准居中定位。
func (c *trayController) ToggleFlyout() {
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
func (c *trayController) ToggleMenuFlyout() {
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
