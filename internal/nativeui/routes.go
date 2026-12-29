package nativeui

import (
	"runtime"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/accounts"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/activity"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/announcements"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/backup"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/browsers"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/composer"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/customize"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/experiments"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/guide"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/models"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/network"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/overview"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/sessions"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/settings"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/updates"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/usage"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/vault"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func View(svc *service.StudioService, bus *service.EventBus, privacy *atomic.Bool, prefs *store.DesktopPreferences) {
	if runtime.GOOS == "windows" {
		win := mygo.CurrentWindow()
		full := ui.NewSignal(win != nil && win.IsFullScreen())
		if win != nil {
			ui.OnCleanup(win.OnEnterFullScreen(func() { full.Set(true) }))
			ui.OnCleanup(win.OnLeaveFullScreen(func() { full.Set(false) }))
		}
		kit.BindWindowsCaption(full)
	}
	mount(svc, bus, privacy, routes(), prefs)
}

func routes() []route {
	pages := []route{
		{"overview", "navOverview", "layout-grid", "", func(p *kit.Page) { overview.View(p, composer.QuickSettings) }},
		{"accounts", "navAccounts", "users", "", func(p *kit.Page) { p.QuotaEntry = usage.QuotaEntry; accounts.View(p) }},
		{kit.AccountManager, "navAccountManager", "circle-user-round", "accounts", func(p *kit.Page) {
			if p.BrowserTab {
				browsers.View(p)
			} else {
				vault.View(p)
			}
		}},
		{"models", "navModels", "layers", "", models.View},
		{"sessions", "navSessions", "message-circle", "", sessions.View},
		{"usage", "navUsage", "chart-column", "", usage.View},
		{"activity", "navActivity", "file-text", "", activity.View},
		{"backup", "navBackup", "cloud-upload", "", backup.View},
		{"customize", "navCustomize", "sliders-horizontal", "", customize.View},
		{"announcements", "announcementEntryTitle", "megaphone", "", announcements.View},
		{"network", "settingsNetwork", "radio", "settings", settingsView(true)},
		{"guide", "sidebarGuideTrigger", "sparkles", "", guide.View},
		{"updates", "announcementBadgeRelease", "circle-arrow-down", "", updates.View},
		{"settings", "navSettings", "settings", "", settingsView(false)},
		{"relay", "accountsRelayConfigTitle", "waypoints", "accounts", relay.View},
		{"composer", "composerHudHeaderLabel", "monitor", "customize", composer.View},
		{"experiments", "settingsExperimentsTab", "panels-top-left", "customize", experiments.View},
	}
	return append(pages, route{"sidebar", "sidebarCustomize", "panel-left", "settings", func(p *kit.Page) {
		sidebarEditor(p, pages)
	}})
}

func settingsView(networkFirst bool) func(*kit.Page) {
	return func(p *kit.Page) {
		settings.ViewWithNetwork(p, networkFirst, func() {
			// 仅配置表单随页签卸载，探测和节点进度由当前窗口的侧栏继续持有。
			section := p.Child()
			if p.NetworkVisible != nil {
				p.Post(func() {
					if section.Ctx.Err() == nil {
						p.NetworkVisible.Set(true)
					}
				})
				ui.OnCleanup(func() { p.NetworkVisible.Set(false) })
			}
			if p.NetworkView != nil {
				p.NetworkView(section)
			} else {
				network.View(section)
			}
		})
	}
}
