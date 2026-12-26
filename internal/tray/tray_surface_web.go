//go:build studio_webview && !mygo_nowebview

package tray

import (
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/webview"
)

const (
	panelURL = "/?tray=1"
	menuURL  = "/?tray=menu"
)

// 对照构建沿用两张页面和各自的恢复守卫。菜单就绪与等待显示状态共用 flyoutMu。
type traySurface struct {
	panelGuard, menuGuard atomic.Pointer[webview.PageRecoveryGuard]
	menuFlyoutReady       bool
}

func (*Controller) startSurface()                  {}
func (*Controller) trayTooltip(text string) string { return text }

func (c *Controller) stopSurface() {
	c.panelGuard.Swap(nil).Stop()
	c.menuGuard.Swap(nil).Stop()
}

func (*Controller) configureFlyout(opts *mygo.FlyoutOptions, menu bool) {
	opts.URL = panelURL
	if menu {
		opts.URL = menuURL
	}
}

func (c *Controller) bindSurface(f *mygo.Window, menu bool) {
	if !menu {
		guard := webview.BindWindowRecovery(f, "tray-flyout", panelURL, c.flyoutVisible.Load, c.deps.IsQuitting, nil, nil)
		c.panelGuard.Swap(guard).Stop()
		f.OnClosed(func() { c.panelGuard.CompareAndSwap(guard, nil) })
		return
	}
	c.setMenuReady(f, false)
	ready := func() { c.setMenuReady(f, true) }
	guard := webview.BindWindowRecovery(f, "tray-menu", menuURL, c.menuFlyoutVisible.Load, c.deps.IsQuitting,
		func() { c.setMenuReady(f, false) }, ready)
	c.menuGuard.Swap(guard).Stop()
	f.OnReadyToShow(ready)
	f.OnClosed(func() { c.menuGuard.CompareAndSwap(guard, nil) })
}

func (c *Controller) setMenuReady(f *mygo.Window, ready bool) {
	c.flyoutMu.Lock()
	if c.menuFlyout == f {
		c.menuFlyoutReady = ready
	}
	c.flyoutMu.Unlock()
	if ready {
		c.showPendingMenu(f)
	}
}

func (c *Controller) preparePanel() { c.panelGuard.Load().EnsureRecovered() }

func (c *Controller) prepareMenu(f *mygo.Window) {
	if guard := c.menuGuard.Load(); guard.NeedsReload() {
		// 等待标记在调用前已置位，快速重载的回调也只显示一次。
		c.setMenuReady(f, false)
		if guard.EnsureRecovered() {
			return
		}
	}
	c.flyoutMu.Lock()
	ready := c.menuFlyoutReady && c.menuFlyout == f
	c.flyoutMu.Unlock()
	if ready {
		c.showPendingMenu(f)
	}
}

func (c *Controller) sizeMenu(f *mygo.Window) {
	c.flyoutMu.Lock()
	w, h := c.menuFlyoutWidth, c.menuFlyoutHeight
	c.flyoutMu.Unlock()
	if w <= 0 || h <= 0 {
		w, h = defaultMenuFlyoutSize(c.currentTextScale())
	}
	f.SetSize(w, h)
}
