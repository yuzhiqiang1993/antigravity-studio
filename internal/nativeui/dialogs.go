package nativeui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 对话框独立于当前业务页面。关闭时保留下层列表滚动、筛选、表单草稿与焦点。
func (w *window) dialogs() {
	show := ui.NewSignal(w.modal.Peek() != nil)
	ui.Watch(w.modal.Get, func(r, _ *route) { show.Set(r != nil) })
	ui.Watch(show.Get, func(on, _ bool) {
		if on || w.modal.Peek() == nil {
			return
		}
		// 先保留弹层，再由当前页面处理 Esc 和遮罩，避免丢失未保存的草稿。
		show.Set(true)
		w.requestClose()
	})
	ui.Dialog(show, func(panel ui.Element) {
		ui.DynamicOn(w.modal.Get, func(r *route) {
			if r == nil {
				return
			}
			ui.DynamicOn(w.identity, func(id identity) {
				p := kit.NewPage(w.svc, w.bus, id.lang, id.private, w.open)
				p.SharePreferences(w.root)
				w.dialogPage = p
				ui.OnCleanup(func() {
					if w.dialogPage == p {
						w.dialogPage = nil
					}
				})
				w.dialogPanel(p, r, panel)
			})
		})
	})
}

func (w *window) requestClose() {
	if w.required.Peek() {
		return
	}
	if p := w.dialogPage; p != nil && p.RequestClose != nil {
		p.RequestClose()
		return
	}
	w.open("dismiss")
}

func (w *window) dialogPanel(p *kit.Page, r *route, panel ui.Element) {
	width, title := float32(560), r.label
	switch r.id {
	case "relay":
		width = 1040
	case "updates":
		if w.required.Peek() {
			title = "updateDialogRequiredTitle"
		} else if w.upgrade.Peek() {
			title = "updateDialogTitle"
		}
	case "guide":
		width = 600
		title = "welcomeGuideTitle"
	}
	kit.StyleDialogPanel(panel, p.T(title), width, .88)
	if r.id != "guide" {
		panel.Style(kit.DialogInset, s.When(r.id == "relay", s.Height(s.Percent(86))))
	}
	ui.DynamicOn(w.required.Get, func(required bool) {
		spec := kit.DialogSpec{Title: p.T(title), Icon: r.icon, CloseLabel: p.T("commonClose"), HideClose: required, OnClose: w.requestClose}
		if r.id == "guide" {
			spec.Subtitle = p.T("welcomeGuideTag")
			spec.IconView = func() {
				mark := ui.Box().Style(s.Size(28))
				mark.Children(func() { brandMark(mark) })
			}
			kit.DialogHeader(spec)
			return
		}
		kit.DialogHeading(spec)
	})
	r.view(p)
}

func (w *window) enhance(p *kit.Page, initial string) {
	names := []string{"customize", "composer", "experiments"}
	selected := ui.NewSignal(max(0, slices.Index(names, initial)))
	ui.Column().Hidden(p.Fullscreen).Style(s.NoShrink(true), s.Gap(12)).Children(func() {
		p.Header("hostEnhancePageTitle", func() {
			bar := kit.Segmented(selected, p.T("hostEnhanceTabThemes"), p.T("hostEnhanceTabConfig"), p.T("settingsExperimentsTab"))
			for i, symbol := range []string{"palette", "monitor", "flask-conical"} {
				bar.Choice(i).Style(s.Gap(8)).Children(func() { kit.Icon(symbol, 14).Style(s.Order(-1)) })
			}
		}, func() {
			ui.Button("").Label(p.T("hostThemeRepoStarAction")).Tooltip(p.T("hostThemeRepoStarTooltip")).Hidden(func() bool { return selected.Get() != 0 }).Style(s.Height(32), s.Radius(12), s.Gap(6), s.FontSize(12), s.Pressed(s.Scale(.98)), colors).OnClick(func() {
				p.Do("theme.repository", func() error { return p.Svc.OpenExternalURL(model.ThemesRepositoryURL) }, nil)
			}).Children(func() {
				kit.Icon("star", 13).Style(s.TextColor(s.Hex("#f59e0b")))
				ui.Text(p.T("hostThemeCommunityRepoLink")).Style(s.Font("monospace"), s.FontSize(11.5))
				ui.Text(p.T("hostThemeRepoStarAction")).Style(s.FontWeight(s.Semibold), s.TextColor(s.LightDark(s.Hex("#b45309"), s.Hex("#fcd34d"))))
				kit.Icon("arrow-up-right", 12)
			})
		})
		ui.Divider()
	})
	motion := kit.TabMotion(selected.Get)
	ui.DynamicOn(selected.Get, func(i int) {
		r := w.lookup(names[i])
		if r == nil {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), motion).Children(func() {
			child := p.Child()
			p.BeforeLeave = func(next func()) {
				if child.BeforeLeave != nil {
					child.BeforeLeave(next)
				} else {
					next()
				}
			}
			r.view(child)
		})
	})
}
