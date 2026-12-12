package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/internal/webview"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
)

func (a *desktopApp) hasVisibleSurface() bool {
	if a.isWindowVisible.Load() {
		return true
	}
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		return tc.HasVisibleFlyout()
	}
	return false
}

func (a *desktopApp) isMainWindowVisibleOnScreen() bool {
	return a.isWindowVisible.Load() && !a.isWindowMinimized.Load()
}

func (a *desktopApp) mainEventWindow() *mygo.Window {
	win := a.mainWindowPtr.Load()
	if win == nil || win.IsDestroyed() {
		return nil
	}
	return win
}

func (a *desktopApp) visibleEventWindows() []*mygo.Window {
	var targets []*mygo.Window
	if a.isMainWindowVisibleOnScreen() {
		if win := a.mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
			targets = append(targets, win)
		}
	}
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		targets = append(targets, tc.VisibleFlyouts()...)
	}
	return targets
}

func (a *desktopApp) saveWindowBounds(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	b := win.Bounds()
	if err := a.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.WindowState.Width = b.Width
		cfg.WindowState.Height = b.Height
		cfg.WindowState.X = &b.X
		cfg.WindowState.Y = &b.Y
		return nil
	}); err == nil {
		a.eventBus.EmitConfigChanged(a.configStore.Get())
	}
}

func (a *desktopApp) ensureMainWindow() *mygo.Window {
	if win := a.mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
		return win
	}
	a.mainWinCreateMu.Lock()
	defer a.mainWinCreateMu.Unlock()
	if win := a.mainWindowPtr.Load(); win != nil && !win.IsDestroyed() {
		return win
	}

	cfg := a.configStore.Get()
	winWidth := cfg.WindowState.Width
	if winWidth < MinWindowWidth {
		winWidth = DefaultWindowWidth
	}
	winHeight := cfg.WindowState.Height
	if winHeight < MinWindowHeight {
		winHeight = DefaultWindowHeight
	}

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

	a.mainWindowPtr.Store(mainWindow)
	a.isWindowMinimized.Store(false)
	service.SetMainWindow(a.studioService, mainWindow)

	guard := webview.BindWindowRecovery(
		mainWindow,
		"main",
		"/",
		a.isMainWindowVisibleOnScreen,
		a.isQuitting.Load,
		nil,
		nil,
	)
	if prev := a.mainWinRecoveryPtr.Swap(guard); prev != nil {
		prev.Stop()
	}
	mainWindow.OnMinimize(func() {
		a.isWindowMinimized.Store(true)
	})
	mainWindow.OnRestore(func() {
		a.isWindowMinimized.Store(false)
		guard.EnsureRecovered()
	})
	mainWindow.OnShow(func() {
		a.isWindowMinimized.Store(false)
		guard.EnsureRecovered()
	})
	mainWindow.OnFocus(func() {
		a.isWindowMinimized.Store(false)
		guard.EnsureRecovered()
	})

	mainWindow.OnClose(func(e *mygo.CloseEvent) {
		if a.isQuitting.Load() {
			return
		}
		e.PreventDefault()

		if !a.trayCreated.Load() {
			// 没有可恢复入口时不允许把唯一窗口隐藏到后台。
			a.saveWindowBounds(mainWindow)
			log.Print("[Tray] unavailable; closing the window quits the application")
			a.armQuitWatchdog()
			mygo.App.Quit()
			return
		}
		if a.configStore.Get().LightweightMode {
			a.applyLightweightMode(true)
			return
		}
		a.hideMainWindow()
	})

	return mainWindow
}

func (a *desktopApp) destroyMainWindow() {
	if prev := a.mainWinRecoveryPtr.Swap(nil); prev != nil {
		prev.Stop()
	}
	win := a.mainWindowPtr.Swap(nil)
	if win == nil || win.IsDestroyed() {
		a.isWindowVisible.Store(false)
		a.isWindowMinimized.Store(false)
		return
	}
	service.SetMainWindow(a.studioService, nil)
	a.saveWindowBounds(win)
	a.isWindowVisible.Store(false)
	a.isWindowMinimized.Store(false)
	win.Destroy()
}

func (a *desktopApp) showMainWindow() {
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.HideFlyout()
		tc.HideMenuFlyout()
	}
	if a.isLightweight.Load() {
		// 仅临时恢复主窗口运行态，保留配置中的 lightweight_mode 长期偏好；再次关窗时按偏好自动释放。
		a.isLightweight.Store(false)
		mygo.App.Dock.Show()
		service.TrimStudioServiceMemory(a.studioService, false)
		if tc := a.trayCtrlPtr.Load(); tc != nil {
			tc.OnLightweightModeChanged(false)
		}
	}
	win := a.ensureMainWindow()
	if win == nil || win.IsDestroyed() {
		return
	}
	if win.IsMinimized() {
		win.Restore()
	}
	a.isWindowMinimized.Store(false)
	a.isWindowVisible.Store(true)
	if guard := a.mainWinRecoveryPtr.Load(); guard != nil {
		guard.EnsureRecovered()
	}
	win.Show()
	win.Focus()
	service.ApplyGCProfile(false)
	service.NotifySurfaceVisibilityChanged(a.studioService)
	a.syncSessionBroadcaster()
	a.requestTrayRefresh()
}

func (a *desktopApp) hideMainWindow() {
	win := a.mainWindowPtr.Load()
	if win == nil || win.IsDestroyed() {
		return
	}
	a.saveWindowBounds(win)
	a.isWindowVisible.Store(false)
	a.isWindowMinimized.Store(false)
	win.Hide()
	service.ApplyGCProfile(true)
	service.NotifySurfaceVisibilityChanged(a.studioService)
	a.syncSessionBroadcaster()
	go a.trimmer.Trim(true)
	a.requestTrayRefresh()
}

func (a *desktopApp) applyLightweightMode(enabled bool) {
	if enabled && !a.trayCreated.Load() {
		return
	}
	a.isLightweight.Store(enabled)
	if enabled {
		a.destroyMainWindow()
		mygo.App.Dock.Hide()
		service.ApplyLightweightGCProfile()
		service.NotifySurfaceVisibilityChanged(a.studioService)
		a.syncSessionBroadcaster()
		if tc := a.trayCtrlPtr.Load(); tc != nil {
			tc.OnLightweightModeChanged(true)
		}
		go a.trimServiceAndOSMemory()
		return
	}

	mygo.App.Dock.Show()
	service.TrimStudioServiceMemory(a.studioService, false)
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		tc.OnLightweightModeChanged(false)
	}
	a.showMainWindow()
}

func applyNativeThemeMode(mode string) {
	switch model.NormalizeThemeMode(mode) {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "system":
		mygo.Theme.SetSource(mygo.ThemeSystem)
	default:
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
}
