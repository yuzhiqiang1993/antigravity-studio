package kit

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 主页面的默认顺序也定义数字快捷键，可选入口不占用快捷键。
func DefaultSidebar() []string {
	return []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup"}
}

const AccountManager = "accountManager"

func SidebarOptions() []string { return append(DefaultSidebar(), AccountManager) }

// 新布局优先。旧版只记住密码本是否固定。
func SidebarLayout(p store.DesktopPreferences) []string {
	options := SidebarOptions()
	order := []string{"overview"}
	found := false
	for _, id := range p.SidebarOrder {
		// 旧版两个入口合并，保留最靠前的位置。
		if id == "passwords" || id == "browsers" {
			id = AccountManager
		}
		if slices.Contains(options, id) {
			found = true
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
		}
	}
	if found {
		return order
	}
	order = DefaultSidebar()
	if p.PasswordBookPinned {
		order = slices.Insert(order, 2, AccountManager)
	}
	return order
}

func (p *Page) SharePreferences(parent *Page) {
	p.Prefs, p.SavePreferences, p.Sidebar = parent.Prefs, parent.SavePreferences, parent.Sidebar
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
	order := p.Sidebar.Peek()
	pos := slices.Index(order, id)
	if id == "overview" || !slices.Contains(SidebarOptions(), id) || pinned == (pos >= 0) {
		return
	}
	if !pinned {
		p.SetSidebar(slices.Delete(slices.Clone(order), pos, pos+1))
		return
	}
	at := len(order)
	if i := slices.Index(order, "accounts"); i >= 0 && id == AccountManager {
		at = i + 1
	}
	p.SetSidebar(slices.Insert(slices.Clone(order), at, id))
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
