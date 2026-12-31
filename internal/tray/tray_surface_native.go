package tray

import (
	"log"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type traySurface struct {
	activeTab    atomic.Int32
	initialTab   int32
	tabPath      string
	unsubPrivacy func()
}

func (c *Controller) startSurface() {
	if c.deps.StudioService != nil {
		c.restoreTab(c.deps.StudioService.GetAppInfo().DataDir)
	}
	if c.deps.EventBus != nil {
		c.unsubPrivacy = c.deps.EventBus.SubscribeDesktop(service.DesktopEvents{Changed: func(event string) {
			if event == "privacy_changed" {
				c.RequestRefresh()
			}
		}})
	}
}

func (c *Controller) stopSurface() {
	if c.unsubPrivacy != nil {
		c.unsubPrivacy()
	}
	c.saveTab()
}

func (c *Controller) trayTooltip(text string) string {
	return (&kit.Page{Private: c.isPrivate()}).Mask(text)
}

func (c *Controller) configureFlyout(opts *mygo.FlyoutOptions, menu bool) {
	opts.Content = ui.View(func() { c.nativeView(menu) })
	if menu {
		opts.FitContent = true
		opts.MinWidth, opts.MinHeight = trayContextMenuWidth, trayContextMenuMinHeight
		opts.MaxWidth, opts.MaxHeight = trayMenuMaxDIPWidth, trayMenuMaxDIPHeight
	}
}

// FlyoutSize 返回托盘悬浮面板默认逻辑尺寸（DIP）。
func FlyoutSize() (int, int) {
	return trayFlyoutWidth, trayFlyoutHeight
}

// PreviewView 供无头截图工具在离屏画布中渲染系统托盘悬浮面板。
func PreviewView(deps Deps) {
	ctrl := &Controller{deps: deps}
	ctrl.nativeView(false)
}

func (c *Controller) isPrivate() bool {
	return c.deps.IsPrivate != nil && c.deps.IsPrivate()
}

// 页签是本机窗口偏好。只在正常退出且确实切换后写入，不推进全局配置版本。
func (c *Controller) restoreTab(dir string) {
	if dir == "" {
		return
	}
	c.tabPath = filepath.Join(dir, ".tray-tab")
	if info, err := os.Lstat(c.tabPath); err == nil && info.Mode().IsRegular() && info.Size() == 5 {
		if b, err := os.ReadFile(c.tabPath); err == nil && string(b) == "usage" {
			c.initialTab = 1
			c.activeTab.Store(1)
		}
	}
}

func (c *Controller) saveTab() {
	tab := c.activeTab.Load()
	if c.tabPath == "" || tab == c.initialTab {
		return
	}
	name := "dispatch"
	if tab == 1 {
		name = "usage"
	}
	if err := store.WriteFileAtomically(c.tabPath, []byte(name), true); err != nil {
		log.Printf("[Tray] 保存上次的托盘页签失败: %v", err)
	}
}
