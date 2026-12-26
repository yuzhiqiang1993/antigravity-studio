package nativeui

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 对话框独立于当前业务页面。关闭时保留下层列表滚动、筛选、表单草稿与焦点。
func (w *window) dialogs(frame ui.Element) {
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
	fade := ui.AnimateTo(func() float32 {
		if show.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond, Ease: decelerate})
	frame.Blur(func() float64 { return 16 * float64(fade.Get()) })
	ui.DialogBase(show, func(back, panel ui.Element) {
		back.Style(s.Background(s.LightDark(s.RGBA(15, 23, 42, .42), s.RGBA(8, 12, 22, .72))), ui.LiveOpacity(fade))
		ui.DynamicOn(w.modal.Get, func(r *route) {
			if r == nil {
				return
			}
			ui.DynamicOn(w.identity, func(id identity) {
				p := kit.NewPage(w.svc, w.bus, id.lang, id.private, w.open)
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
	width, title := 560, r.label
	switch r.id {
	case "relay":
		width = 1040
	case "browsers":
		width = 840
	case "updates":
		if w.required.Peek() {
			title = "updateDialogRequiredTitle"
		} else if w.upgrade.Peek() {
			title = "updateDialogTitle"
		}
	case "guide":
		width = 580
		title = "welcomeGuideTitle"
	}
	size, bar := ui.Current().Size(), ui.Current().TitleBar()
	panel.Label(p.T(title)).Style(s.Width(width), s.MaxWidth(s.Percent(92)), s.MaxHeight(func() s.Length {
		h := size.Get().Height
		cap := float32(.86)
		if r.id == "guide" {
			cap = .88
		}
		return s.Px(min(h*cap, h-2*bar.Get().Height))
	}), s.Gap(12), s.When(r.id == "relay" || r.id == "browsers", s.Height(s.Percent(86))), s.Padding(20, 24, 24), s.When(r.id == "guide", s.Padding(20, 0, 0), s.Gap(0)), s.Radius(24), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(func() s.Color {
			if r.id == "guide" {
				return kit.Colors().Surface
			}
			return kit.Colors().High
		}),
		s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .28)}), s.Enter(s.Scale(.96), s.Opacity(0)),
		ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)}}))
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.NoShrink(true), s.When(r.id == "guide", s.Padding(0, 28))).Children(func() {
		if r.id == "guide" {
			mark := ui.Box().Style(s.Size(36), s.NoShrink(true))
			mark.Children(func() { brandMark(mark) })
		} else if r.id != "updates" {
			ui.Box().Style(s.Size(36), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.20)), s.TextColor(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() { kit.Icon(r.icon, 18) })
		}
		ui.Text(p.T(title)).Style(s.FontWeight(s.Bold), s.FontSize(16), s.When(r.id == "guide", s.FontSize(19)))
		kit.Spacer()
		kit.IconButton("x", p.T("commonClose"), w.requestClose).Hidden(w.required)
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
	previous := selected.Peek()
	ui.DynamicOn(selected.Get, func(i int) {
		r := w.lookup(names[i])
		if r == nil {
			return
		}
		box := ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))
		if i != previous {
			box.Style(kit.TabEnter(i > previous))
		}
		previous = i
		box.Children(func() {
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
