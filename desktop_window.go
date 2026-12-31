package main

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (a *desktopApp) runOnMain(fn func()) {
	if fn == nil {
		return
	}
	if mygo.App.IsReady() {
		mygo.RunOnMain(fn)
		return
	}
	fn()
}

func (a *desktopApp) hasVisibleSurface() bool {
	if a.isWindowVisible.Load() {
		return true
	}
	if tc := a.trayCtrlPtr.Load(); tc != nil {
		return tc.HasVisibleFlyout()
	}
	return false
}

func (a *desktopApp) saveWindowBounds(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	b := win.Bounds()
	if b.Width <= 0 || b.Height <= 0 {
		return
	}
	cur := a.configStore.Get().WindowState
	if cur.Width == b.Width && cur.Height == b.Height {
		return
	}
	_ = a.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.WindowState.Width = b.Width
		cfg.WindowState.Height = b.Height
		cfg.WindowState.X = &b.X
		cfg.WindowState.Y = &b.Y
		return nil
	})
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

	mainWindow := a.createWindow(mygo.WindowOptions{
		Title:           model.AppName,
		Width:           winWidth,
		Height:          winHeight,
		MinWidth:        MinWindowWidth,
		MinHeight:       MinWindowHeight,
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		BackgroundColor: "light-dark(#ffffff, #0f1115)",
		StateKey:        "main",
	})

	a.mainWindowPtr.Store(mainWindow)
	service.SetMainWindow(a.studioService, mainWindow)
	if runtime.GOOS == "darwin" {
		// 选中文本后通过快捷键或编辑菜单复制由 MyGo 处理，离开窗口时交给系统。
		mainWindow.OnBlur(func() { _ = mygo.Clipboard.Flush() })
	}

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
	a.mainWinCreateMu.Lock()
	win := a.mainWindowPtr.Swap(nil)
	a.mainWinCreateMu.Unlock()
	if win == nil || win.IsDestroyed() {
		a.isWindowVisible.Store(false)
		return
	}
	service.SetMainWindow(a.studioService, nil)
	a.saveWindowBounds(win)
	a.isWindowVisible.Store(false)
	win.Destroy()
}

func (a *desktopApp) showMainWindow() {
	a.runOnMain(a.showMainWindowOnMain)
}

func (a *desktopApp) showMainWindowOnMain() {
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
	a.isWindowVisible.Store(true)
	win.Show()
	win.Focus()
	service.ApplyGCProfile(false)
	service.NotifySurfaceVisibilityChanged(a.studioService)
	a.syncSessionBroadcaster()
	a.requestTrayRefresh()
}

func (a *desktopApp) hideMainWindow() {
	a.runOnMain(a.hideMainWindowOnMain)
}

func (a *desktopApp) hideMainWindowOnMain() {
	win := a.mainWindowPtr.Load()
	if win == nil || win.IsDestroyed() {
		return
	}
	a.saveWindowBounds(win)
	a.isWindowVisible.Store(false)
	win.Hide()
	service.ApplyGCProfile(true)
	service.NotifySurfaceVisibilityChanged(a.studioService)
	a.syncSessionBroadcaster()
	go a.trimmer.Trim(true)
	a.requestTrayRefresh()
}

func (a *desktopApp) applyLightweightMode(enabled bool) {
	a.runOnMain(func() { a.applyLightweightModeOnMain(enabled) })
}

func (a *desktopApp) applyLightweightModeOnMain(enabled bool) {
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
	a.showMainWindowOnMain()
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
