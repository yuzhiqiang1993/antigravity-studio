package accounts

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var cardMove = ui.Animate(&ui.Transition{
	Position:  true,
	Animation: ui.Animation{Duration: 380 * time.Millisecond, Ease: iconEase},
})

// 模型切换、密度、套餐筛选同时变化时按此顺序决定动画，搜索和额度刷新不触发入场。
func (v *page) results() {
	type mode struct {
		tab     int
		compact bool
		tier    string
	}
	animation := ui.Animation{Duration: 260 * time.Millisecond, Ease: powerOut}
	x, y, scale, opacity := ui.NewAnimated(0, animation), ui.NewAnimated(0, animation), ui.NewAnimated(1, animation), ui.NewAnimated(1, animation)
	ui.Watch(func() mode { return mode{v.tab.Get(), v.prefs.Get().compact, v.group.Get()} }, func(next, old mode) {
		if old.tier == "" || !ui.Untrack(kit.MotionEnabled) {
			return
		}
		if next.tab != old.tab {
			kit.SlideTab(x, opacity, next.tab > old.tab)
			return
		}
		if !ui.Untrack(opacity.Settled) {
			return
		}
		dy, zoom := float32(6), float32(1)
		a := animation
		if next.compact != old.compact {
			zoom = .985
			if next.compact {
				dy = -8
			}
			a.Duration = 320 * time.Millisecond
		}
		y.Jump(dy)
		scale.Jump(zoom)
		opacity.Jump(.68)
		y.Animate(0, a)
		scale.Animate(1, a)
		opacity.Animate(1, ui.Animation{Duration: 180 * time.Millisecond, Ease: iconEase})
	})
	frame := ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), ui.LivePose(ui.AnimatedPose{X: x, Y: y, Scale: scale}), ui.LiveOpacity(opacity))
	size := v.BodySize(frame)
	frame.Children(func() {
		ui.Show(func() bool { return len(v.visible.Get()) > 0 }, func() { v.grid(size) }, v.empty)
	})
}

// 首次读取账号期间沿用实际卡片列数，不保留上一页的账号数据。
func (v *page) loadingCards() {
	frame := ui.Column().AccessHidden(true).Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.PaddingTop(8), s.Gap(16), s.Overflow(s.Clip))
	size := v.BodySize(frame)
	frame.Children(func() {
		ui.Dynamic(func() {
			compact := v.prefs.Get().compact
			n := cardColumns(size.Get().Width, compact)
			for range 2 {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(16), s.When(compact, s.Gap(12))).Children(func() {
					for range n {
						ui.Column().Style(kit.PanelStyle, stretch, s.Height(256), s.Radius(16), s.Gap(20), s.When(compact, s.Height(160))).Children(func() {
							for _, w := range []float32{66, 36, 85, 74} {
								ui.Box().Style(s.Width(s.Percent(w)), s.Height(12), s.Radius(4), s.Background(s.Palette.Border.Alpha(.45)))
							}
						})
					}
				})
			}
		})
	})
}

func cardColumns(width float32, compact bool) int {
	limits := []float32{560, 860, 1220}
	if compact {
		limits = []float32{480, 740, 1000, 1320}
	}
	for i, minWidth := range limits {
		if width < minWidth {
			return i + 1
		}
	}
	return len(limits) + 1
}

// 使用原生 CSS Grid + ForStore 承载卡片，行内等高自适应；重排时复用节点并执行 380ms 平滑位移。
func (v *page) grid(size ui.Reader[ui.Size]) {
	columns := ui.NewMemo(func() int { return cardColumns(size.Get().Width, v.prefs.Get().compact) })
	ui.ScrollView().Scrollbars(false).TrackScroll(v.MainScroll).Label(v.T("navAccounts")).
		Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 0, 48, 0)).
		OnHover(func(in bool) { v.gridHovered.Set(in) }).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Align(s.Stretch), s.JustifyItems(s.Stretch),
			s.Dynamic(func() s.Attr {
				gap := float32(16)
				if v.prefs.Get().compact {
					gap = 12
				}
				return s.Of(s.Columns(s.Repeat(columns.Get(), s.Fr(1))), s.Gap(gap))
			}),
		).Children(func() {
			ui.ForStore(v.ordered, func(e *entry) string { return e.ID }, func(item *ui.Store[*entry]) {
				v.gridCard(item)
			})
		})
	})
}

func (v *page) gridCard(item *ui.Store[*entry]) {
	type cardView struct {
		entry *entry
		pref  preferences
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0),
		s.When(func() bool { return kit.MotionEnabled() && norm(v.query.Get()) == "" }, cardMove),
	).Children(func() {
		ui.DynamicOn(func() cardView {
			return cardView{entry: item.Get(), pref: v.prefs.Get()}
		}, func(cv cardView) {
			v.card(cv.entry, cv.pref)
		})
	})
}

// 同一账号快照未变化时跳过重建，保留卡片、流光相位、菜单和底部操作区。
func (v *page) card(e *entry, pref preferences) {
	serving := ui.NewMemo(func() int {
		tab := v.tab.Get()
		if v.sessionCount(e, []string{gemini, claude}[tab]) > 0 {
			return tab
		}
		return -1
	})
	frame := ui.Column().Group().Label(v.Mask(e.Profile.Email)).Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.FontSize(13), s.Padding(14, 16), s.Gap(8), s.Radius(16),
		s.When(pref.compact, s.Padding(10, 12), s.Gap(6), s.Radius(12), s.MinHeight(112)), cardFrame(e, serving),
		s.When(func() bool { return v.isBatchSelected(e.ID) }, s.BorderColor(s.Palette.Accent.Alpha(.82)),
			s.Background(s.Palette.Accent.Alpha(.075)), s.Hover(s.BorderColor(s.Palette.Accent))))
	v.cardMenu(ui.ContextMenuBase(frame, ui.NewSignal(false)), e)
	decorate(frame, serving, e, pref.compact)
	frame.Children(func() {
		v.identity(e, pref)
		if e.issue != "" {
			v.issueCard(e, pref.compact)
		} else {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.When(!pref.compact, s.Padding(2, 0))).Children(func() {
				ui.DynamicOn(v.tab.Get, func(tab int) {
					if pref.runtime {
						v.status(e, tab, pref.compact)
					}
					v.quotaMatrix(e, tab, pref)
					v.resetReminder(e, tab)
					if pref.showUsage() {
						v.cardUsage(e, tab, pref)
					}
					v.features(e, tab, pref)
				})
			})
			if !v.Private && pref.tags && len(e.Tags) > 0 {
				v.tagChips(e, pref.compact)
			}
			if d := v.data.Peek(); pref.diagnostics && d != nil && d.developer {
				ui.DynamicOn(v.tab.Get, func(tab int) { v.diagnostics(e.windows[tab], tab) })
			}
		}
		v.assets(e, pref)
		v.cardFooter(e, pref)
	})
}

func (v *page) issueCard(e *entry, compact bool) {
	keys := issueText(e.issue)
	tone := bad
	if e.issue == "accountsBadgeRestricted" || e.issue == "accountsBadgeRegionUnsupported" {
		tone = warn
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.Radius(10), s.BorderWidth(1), s.BorderColor(tone.Alpha(.25)), s.Background(tone.Alpha(.06)), s.Margin(s.AutoMargin, 0)).Children(func() {
		ui.Row().Style(line, s.TextColor(tone), s.FontWeight(s.Semibold)).Children(func() {
			switch e.issue {
			case "accountsBadgeExpired":
				kit.Icon("log-in", 15)
			case "accountsBadgeSuspendedAccount":
				kit.Icon("ban", 15)
			case "accountsBadgeRestricted":
				kit.Icon("shield-alert", 15)
			default:
				kit.Icon("circle-alert", 15)
			}
			ui.Text(v.T(e.issue)).Style(stretch, s.SingleLine(true))
		})
		ui.Text(v.T(keys[0])).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted), s.When(compact, s.MaxLines(2))).Tooltip(v.T(keys[1]))
		kit.Toolbar(func() {
			if e.issue == "accountsBadgeExpired" {
				kit.DialogPrimaryButton(v.T("accountsAnomalyReauthAction"), "log-in", func() { v.authorize(e, false) }).Style(s.Height(28), s.Padding(0, 10), s.FontSize(11.5))
			}
			kit.DialogOutlineButton(v.T("accountsAnomalyViewDetails"), "", func() { v.anomalyDialog(e) }).Style(s.Height(28), s.Padding(0, 10), s.FontSize(11.5))
		})
	})
}
