//go:build studio_webview && !mygo_nowebview

package main

import (
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/webview"
)

// 旧版窗口只供独立对照构建使用，不进入原生目标。
type mainSurface struct {
	guard       atomic.Pointer[webview.PageRecoveryGuard]
	preferences atomic.Pointer[desktopPreferenceBridge]
}

func (a *desktopApp) bindUI() { mygo.Bind(a.studioService) }

func (a *desktopApp) createWindow(opts mygo.WindowOptions) *mygo.Window {
	opts.URL = "/"
	win := mygo.NewWindow(opts)
	bridge := a.bindDesktopPreferences(win, opts)
	if prev := a.preferences.Swap(bridge); prev != nil {
		prev.stop()
	}
	guard := webview.BindWindowRecovery(win, "main", opts.URL, a.isMainWindowVisibleOnScreen, a.isQuitting.Load, nil, bridge.request)
	if prev := a.guard.Swap(guard); prev != nil {
		prev.Stop()
	}
	return win
}

func (a *desktopApp) recoverWindow() {
	if guard := a.guard.Load(); guard != nil {
		guard.EnsureRecovered()
	}
}

func (a *desktopApp) stopRecovery() {
	if bridge := a.preferences.Swap(nil); bridge != nil {
		bridge.stop()
	}
	if guard := a.guard.Swap(nil); guard != nil {
		guard.Stop()
	}
}
