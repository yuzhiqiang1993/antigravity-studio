package kit

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const AccountManager = store.SidebarAccountManager

func (p *Page) SharePreferences(parent *Page) {
	p.Prefs, p.SavePreferences, p.Sidebar = parent.Prefs, parent.SavePreferences, parent.Sidebar
	p.preferencesRevision = parent.preferencesRevision
}

// ApplyPreferences 原地更新共享的窗口偏好，已打开页面无需重新挂载。
func (p *Page) ApplyPreferences(latest store.DesktopPreferences) {
	*p.Prefs = latest
	p.Sidebar.Set(latest.EffectiveSidebarOrder())
	p.preferencesRevision.Set(p.preferencesRevision.Peek() + 1)
}

func (p *Page) OnPreferencesChanged(fn func()) {
	ui.Watch(p.preferencesRevision.Get, func(_, _ int) { fn() })
}

func (p *Page) SidebarPinned(id string) bool {
	return slices.Contains(p.Sidebar.Get(), id)
}

// 已发布的切片也由异步保存任务和撤销记录持有，只替换，不原地修改。
func (p *Page) SetSidebar(order []string) {
	if slices.Equal(order, p.Sidebar.Peek()) {
		return
	}
	p.Prefs.SidebarOrder = order
	p.Prefs.PasswordBookPinned = slices.Contains(order, AccountManager)
	p.Sidebar.Set(order)
	p.SavePreferences()
}

func (p *Page) SetSidebarPinned(id string, pinned bool) {
	p.SetSidebar(store.WithSidebarPinned(p.Sidebar.Peek(), id, pinned))
}

// 切换标签走页面导航，离开时释放密码本会话或浏览器扫描任务。
func (p *Page) AccountManagerHeader(actions func()) {
	p.Header("navAccountManager", func() {
		index := 0
		if p.BrowserTab {
			index = 1
		}
		tab := ui.NewSignal(index)
		bar := Segmented(tab, p.T("vaultTitle"), p.T("browserEntryPillLabel"))
		bar.Label(p.T("navAccountManager")).OnChange(func() {
			next := tab.Peek()
			// 编辑中的浏览器配置可能需要先确认离开。
			tab.Set(index)
			p.Navigate([]string{"passwords", "browsers"}[next])
		})
		for i, icon := range []string{"key-round", "globe"} {
			bar.Choice(i).Style(s.Gap(6)).Children(func() { Icon(icon, 14).Style(s.Order(-1)) })
		}
	}, func() {
		ui.Show(func() bool { return !p.SidebarPinned(AccountManager) }, func() {
			DialogQuietButton(p.T("navAccounts"), "arrow-left", func() { p.Navigate("accounts") }).Style(s.FontSize(12))
		})
		p.accountPinButton()
		ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.52)))
		actions()
	})
}

func (p *Page) accountPinButton() {
	ui.DynamicOn(func() bool { return p.SidebarPinned(AccountManager) }, func(pinned bool) {
		key := "vaultPinSidebar"
		if pinned {
			key = "vaultUnpinSidebar"
		}
		btn := DialogQuietButton(p.T(key), "pin", func() { p.SetSidebarPinned(AccountManager, !pinned) }).
			Style(s.FontSize(12))
		if pinned {
			btn.Style(s.TextColor(TitleColor), s.Background(s.Palette.Accent.Alpha(.09)))
		}
	})
}
