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

func SidebarOptions() []string {
	return append(DefaultSidebar(), "passwords", "browsers")
}

// 新布局优先。旧版只记住密码本是否固定。
func SidebarLayout(p store.DesktopPreferences) []string {
	options := SidebarOptions()
	order := []string{"overview"}
	found := false
	for _, id := range p.SidebarOrder {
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
		order = slices.Insert(order, 2, "passwords")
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
	p.Prefs.PasswordBookPinned = slices.Contains(order, "passwords")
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
	if i := slices.Index(order, "accounts"); i >= 0 && (id == "passwords" || id == "browsers") {
		at = i + 1
		if id == "browsers" && at < len(order) && order[at] == "passwords" {
			at++
		}
	}
	p.SetSidebar(slices.Insert(slices.Clone(order), at, id))
}

func (p *Page) SidebarPinButton(id string) {
	ui.DynamicOn(func() bool { return p.SidebarPinned(id) }, func(pinned bool) {
		key := "vaultPinSidebar"
		if pinned {
			key = "vaultUnpinSidebar"
		}
		DialogOutlineButton(p.T(key), "pin", func() { p.SetSidebarPinned(id, !pinned) }).
			Style(s.Height(30), s.When(pinned, StatusTone(s.Palette.Accent)))
	})
}
