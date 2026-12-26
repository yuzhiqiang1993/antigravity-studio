//go:build studio_webview && !mygo_nowebview

package tray

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/webview"
)

func TestWebTrayRoutesAndMenuRecovery(t *testing.T) {
	ctrl := &Controller{}
	for menu, want := range map[bool]string{false: "/?tray=1", true: "/?tray=menu"} {
		opts := mygo.FlyoutOptions{}
		ctrl.configureFlyout(&opts, menu)
		if opts.URL != want || opts.Content != nil || opts.FitContent {
			t.Fatalf("旧版托盘页面不一致 %+v", opts)
		}
	}
	menu := &mygo.Window{}
	ctrl.menuFlyout = menu
	ctrl.pendingMenuShow = true
	ctrl.setMenuReady(&mygo.Window{}, true)
	if !ctrl.pendingMenuShow || ctrl.menuFlyoutReady {
		t.Fatal("旧页面回调干扰了新菜单")
	}
	ctrl.pendingMenuShow = false
	ctrl.setMenuReady(menu, true)
	if !ctrl.menuFlyoutReady {
		t.Fatal("隐藏时丢失菜单加载状态")
	}
	reloads := 0
	guard := webview.NewPageRecoveryGuard(webview.PageRecoveryConfig{Reload: func() { reloads++ }})
	ctrl.menuGuard.Store(guard)
	guard.OnDidFailLoad(&mygo.LoadError{Code: 500, Description: "load failed"})
	ctrl.pendingMenuShow = true
	ctrl.prepareMenu(menu)
	if reloads != 1 || ctrl.menuFlyoutReady || !ctrl.pendingMenuShow {
		t.Fatal("重载期间没有保留菜单等待状态")
	}
	ctrl.stopSurface()
	if ctrl.menuGuard.Load() != nil || guard.NeedsReload() {
		t.Fatal("关闭后仍保留页面恢复守卫")
	}
}
