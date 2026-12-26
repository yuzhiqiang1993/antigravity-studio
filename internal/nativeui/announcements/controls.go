package announcements

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 文字层级与未读标记沿用 Studio 的亮暗色对。容器色跟随窗口色板。
var (
	secondary = s.LightDark(s.Hex("#334155"), s.Hex("#CBD5E1"))
	tertiary  = s.LightDark(s.Hex("#475569"), s.Hex("#94A3B8"))
	rose      = s.LightDark(s.Oklch(.586, .253, 17.585), s.Oklch(.712, .194, 13.428))
	shadowXS  = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)})

	// 对应 transition-colors / transition-opacity 与 duration-200 ease-out。
	standard      = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}
	easeOut       = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}
	colors150     = transition(&ui.Transition{Animation: standard, Colors: true})
	fade150       = transition(&ui.Transition{Animation: standard, Opacity: true})
	toolbarButton = s.Of(s.Height(32), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer), s.TextColor(secondary), colors150,
		s.Hover(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text)))
	primaryButton = s.Of(s.MinHeight(32), s.Radius(8), s.Gap(6), s.Padding(0, 12), s.Cursor(s.CursorPointer),
		s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Hex("#fff")), s.Background(primary),
		s.Hover(s.Opacity(.9)), s.Disabled(s.Opacity(.6), s.Cursor(s.CursorNotAllowed)), fade150)
)

// MyGo 默认仍会过渡颜色和透明度，Studio 减少动态时也关闭这两类过渡。
func transition(t *ui.Transition) s.Attr {
	return s.When(func() bool { return !ui.Current().Preferences().ReduceMotion }, ui.Animate(t))
}

func primary() s.Color    { return kit.Colors().Primary }
func lowSurface() s.Color { return kit.Colors().Low }

func tooltipTheme(compact func() bool) ui.Element {
	c := ui.Current()
	return ui.Themed(func() *ui.Theme {
		t := *c.Theme()
		t.TooltipDelay, t.TooltipWarm = 240*time.Millisecond, -1
		t.Inverse, t.InverseText = s.Hex("#0f172a"), s.Hex("#f8fafc")
		switch kit.Colors().Primary {
		case s.Hex("#be123c"):
			t.Inverse = s.Hex("#1c1917")
		case s.Hex("#047857"):
			if !t.Dark {
				t.Inverse = s.Hex("#064e3b")
			}
		}
		if t.Dark {
			t.Inverse, t.InverseText = t.InverseText, t.Inverse
		}
		if compact != nil && !compact() {
			t.TooltipDelay = 420 * time.Millisecond
		}
		return &t
	}).Style(s.Background(s.Transparent))
}

// 侧栏向右展开提示，标题栏向下展开，翻转放置时由 MyGo 镜像位移。
func tooltip(anchor ui.Element, text string, side ui.Side) {
	anchor.TooltipPlacement(ui.Placement{Side: side, Align: s.Center, Offset: 8})
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		x, y, origin := float32(0), float32(-5), s.Origin(.5, 0)
		if side == ui.SideRight {
			x, y, origin = -5, 0, s.Origin(0, .5)
		}
		tip.Style(s.MaxWidth(380), s.Padding(6, 10), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.625),
			s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText), s.BorderWidth(1), s.BorderColor(s.RGBA(248, 250, 252, .14)),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Spread: -2, Color: s.RGBA(0, 0, 0, .1)}, s.BoxShadow{Y: 4, Blur: 6, Spread: -1, Color: s.RGBA(0, 0, 0, .1)}),
			origin, s.Enter(s.Scale(.92), s.Opacity(0), s.Translate(x, y)), s.Exit(s.Scale(.94), s.Opacity(0), s.Translate(x/2, y/2)),
			transition(&ui.Transition{Flip: true, Pose: true, Opacity: true,
				Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
				ExitDuration: 120 * time.Millisecond, ExitEase: ui.CubicBezier(.32, 0, .67, 0)}))
		ui.Text(text)
	})
}

func unreadDot(p *kit.Page, size int) ui.Element {
	return ui.Box().Label(p.T("announcementUnread")).IgnoreInput(true).Style(s.Width(size), s.Height(size),
		s.NoShrink(true), s.Background(rose), s.Radius(4))
}

func refreshIcon(size int, loading func() bool) {
	ui.DynamicOn(loading, func(spinning bool) {
		icon := kit.Icon("refresh-cw", size)
		if spinning {
			spin := ui.Loop(time.Second, ui.Linear)
			icon.Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * spin.Get()} }))
		}
	})
}

func (b *inbox) quietSetting() {
	label := b.p.T("announcementQuietSidebarLabel")
	quiet := ui.NewSignal(b.prefs.Peek().Quiet)
	ui.Watch(func() bool { return b.prefs.Get().Quiet }, func(v, _ bool) { quiet.Set(v) })
	ui.Column().Style(s.Padding(12, 16), s.Gap(8), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.45))).Children(func() {
		ui.SwitchBase(quiet).Group().Label(label).Style(s.Width(s.Fill), s.MinHeight(20), s.Gap(12), s.Cursor(s.CursorPointer)).
			OnChange(func() {
				h := b.prefs.Peek()
				h.Quiet = quiet.Peek()
				b.update(h)
			}).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.TextColor(secondary), s.Grow(1), s.MinWidth(0))
			ui.Box().Style(s.Width(32), s.Height(18), s.NoShrink(true), s.Radius(9), s.Justify(s.Center), s.Align(s.Start),
				transition(&ui.Transition{Animation: easeOut, Colors: true}), s.Dynamic(func() s.Attr {
					c := kit.Colors()
					if quiet.Get() {
						return s.Background(c.Primary)
					}
					return s.Of(s.Background(c.Highest), s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: outline(c).Alpha(.42)}))
				})).Children(func() {
				ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), shadowXS, s.X(2),
					s.Background(func() s.Color { return outline(kit.Colors()) }),
					s.When(quiet, s.X(16), s.Background(s.Hex("#fff"))),
					s.GroupPressed(s.ScaleX(1.25)), transition(&ui.Transition{Animation: easeOut}))
			})
		})
		ui.Text(b.p.T("announcementSyncIntervalHint")).Style(s.FontSize(11.5), s.LineHeight(1.5), s.TextColor(tertiary))
	})
}

// StudioSwitch 关闭时用各内置色板的 outline。自定义主题使用其声明的边框色。
func outline(c kit.Scheme) s.Color {
	switch c.Highest {
	case s.Hex("#E5D5DA"):
		return s.Hex("#A8A29E")
	case s.Hex("#3B1A22"):
		return s.Hex("#883849")
	case s.Hex("#CDDFD7"):
		return s.Hex("#5F947A")
	case s.Hex("#1B3D2B"):
		return s.Hex("#3D7D5C")
	case s.Hex("#2A3B66"):
		return s.Hex("#4C6DAB")
	case s.Hex("#334155"):
		return s.Hex("#64748B")
	case s.Hex("#E2E8F0"), s.Hex("#CBD5E1"):
		return s.Hex("#94A3B8")
	default:
		return s.Palette.BorderStrong
	}
}
