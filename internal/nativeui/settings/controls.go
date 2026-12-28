package settings

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func primary() s.Color     { return kit.Colors().Primary }
func surface() s.Color     { return kit.Colors().Surface }
func variantText() s.Color { return kit.Colors().VariantText }
func motionEnabled() bool  { return !ui.Current().Preferences().ReduceMotion }

func cardBg() s.Color {
	c := kit.Colors()
	if ui.Current().Theme().Dark {
		return c.Card.Alpha(.88)
	}
	return c.Lowest
}

func softTint() s.Color {
	c := kit.Colors()
	if ui.Current().Theme().Dark {
		return c.Card.Mix(c.High, .28)
	}
	return c.Low.Mix(c.Variant, .45)
}

func transition(ms int, curve ui.Easing) s.Attr {
	return s.When(motionEnabled, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: time.Duration(ms) * time.Millisecond, Ease: curve}, Colors: true, Pose: true, Opacity: true}))
}

var (
	heroWhite  = s.Hex("#ffffff")
	heroInk    = s.Hex("#020617")
	cardShadow = s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, .06)})
	feedback   = transition(150, ui.CubicBezier(.4, 0, .2, 1))
	tileMotion = transition(200, ui.CubicBezier(.22, 1, .36, 1))
	line       = s.Of(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.52)))
	softCard   = s.Of(s.Width(s.Fill), s.MinWidth(0), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(cardBg), cardShadow, tileMotion)
	hoverSoft  = s.Dynamic(func() s.Attr { return s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.52))) })
	hoverSurf  = s.Dynamic(func() s.Attr { return s.Hover(s.Background(softTint())) })
	hoverSoftT = s.Dynamic(func() s.Attr { return s.Hover(s.Background(softTint()), s.TextColor(s.Palette.Text)) })
	caption    = s.Of(s.FontSize(12), s.LineHeight(1.4), s.TextColor(variantText))
	fieldStyle = s.Of(s.Height(32), s.MaxWidth(s.Fill), s.FontSize(12), s.Padding(0, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(surface), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
	outline    = s.Of(s.Height(32), s.Gap(6), s.Radius(8), s.Padding(0, 12), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.82)), s.Background(surface),
		s.Dynamic(func() s.Attr { return s.Hover(s.BorderColor(s.Palette.Accent), s.TextColor(kit.TitleColor())) }), s.Pressed(s.Scale(.98)), feedback)
	softAccent = s.Of(s.Height(32), s.Gap(6), s.Radius(8), s.Padding(0, 12), s.FontSize(12), s.FontWeight(s.Semibold), s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			return s.Of(s.Background(c.Container), s.BorderColor(c.Primary.Alpha(.34)), s.TextColor(c.OnContainer),
				s.Hover(s.BorderColor(c.Primary), s.Background(c.Container.Mix(c.Primary, .12)), s.TextColor(c.OnContainer)))
		}), s.Pressed(s.Scale(.98)), feedback)
	filled         = s.Of(s.Height(32), s.Gap(5), s.Padding(0, 14), s.Radius(8), s.FontWeight(s.Semibold), s.FontSize(12), kit.PrimaryFillStyle(), s.Pressed(s.Scale(.98)), feedback)
	heroChip       = s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.Radius(10), s.BorderWidth(1), s.BorderColor(heroWhite.Alpha(.26)), s.Padding(2, 9), s.Background(heroWhite.Alpha(.14)), s.TextColor(heroWhite))
	heroLink       = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Gap(4), s.TextColor(heroWhite.Alpha(.92)), s.Hover(s.TextColor(heroWhite)), s.Pressed(s.Opacity(.8)), feedback)
	heroPrimaryBtn = s.Of(s.Height(36), s.Gap(6), s.Radius(10), s.Padding(0, 16), s.FontSize(13), s.FontWeight(s.Bold), s.BorderWidth(1), s.BorderColor(heroWhite.Alpha(.85)), s.Background(heroWhite),
		s.Dynamic(func() s.Attr {
			ink := kit.Colors().OnContainer
			if ui.Current().Theme().Dark {
				ink = kit.Colors().Container.Mix(heroInk, .35)
			}
			return s.Of(s.TextColor(ink), s.Hover(s.Background(heroWhite.Alpha(.92)), s.TextColor(ink)))
		}), cardShadow, s.Pressed(s.Scale(.97)), tileMotion)
	heroGhostBtn = s.Of(s.Height(36), s.Gap(6), s.Radius(10), s.Padding(0, 14), s.FontSize(12.5), s.FontWeight(s.Semibold),
		s.TextColor(heroWhite), s.BorderWidth(1), s.BorderColor(heroWhite.Alpha(.28)), s.Background(heroWhite.Alpha(.14)),
		s.Hover(s.Background(heroWhite.Alpha(.24)), s.BorderColor(heroWhite.Alpha(.45)), s.TextColor(heroWhite)), s.Pressed(s.Scale(.97)), tileMotion)
)

// 与用量统计主卡片一致的深色主题渐变 Hero 卡片，适配全部四套主题色与深浅色模式。
func heroCard(center float32, body func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill), s.MinWidth(0), s.Radius(16), s.BorderWidth(1), s.TextColor(heroWhite), s.Overflow(s.Clip), cardShadow,
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			a, b := c.OnContainer.Mix(c.Primary, .16), c.OnContainer.Mix(heroInk, .06)
			rim := c.Primary.Alpha(.30)
			if ui.Current().Theme().Dark {
				a, b = c.Container.Mix(heroInk, .16), c.Container.Mix(c.Low, .48)
				rim = ui.Current().Theme().Accent.Alpha(.34)
			}
			return s.Of(s.BorderColor(rim), ui.GradientFill(ui.LinearGradient{Angle: 135, From: a, To: b}))
		}),
	).Children(func() {
		ui.Box().IgnoreInput(true).AccessHidden(true).Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
			s.Dynamic(func() s.Attr {
				glow, stop := ui.Current().Theme().Accent.Alpha(.28), float32(.58)
				if ui.Current().Theme().Dark {
					glow, stop = ui.Current().Theme().Accent.Alpha(.24), .56
				}
				return ui.GradientFill(ui.RadialGradient{
					Center: ui.Point{X: center, Y: .1},
					Stops:  []ui.GradientStop{{At: 0, Color: glow}, {At: stop, Color: glow.Alpha(0)}},
				})
			}),
		)
		body()
	})
}

// 只同步控件值。配置事件和保存回读都不销毁控件，OnChange 只提交用户操作。
func follow[T comparable](read func() T) *ui.Signal[T] {
	var zero T
	v := ui.NewSignal(zero)
	ui.Watch(read, func(next, _ T) { v.Set(next) })
	return v
}

func button(icon, label string, style s.Attr, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(style, s.Cursor(s.CursorPointer), s.MaxWidth(s.Fill)).OnClick(click).Children(func() {
		if icon != "" {
			kit.Icon(icon, 13)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func iconBox(name string, box, size int) {
	ui.Box().Style(s.Size(box), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(func() s.Color { return primary().Alpha(.10) }), s.TextColor(s.Palette.Accent)).Children(func() { kit.Icon(name, size) })
}

func divider() { ui.Box().Style(line, s.MarginY(4)) }

// 左侧 2.5px 短竖标，标示偏离出厂默认的配置项。
func accentStripe(active func() bool) {
	ui.Box().IgnoreInput(true).AccessHidden(true).Hidden(func() bool { return !active() }).Style(
		s.Position(s.Absolute), s.Left(0), s.Top(10), s.Bottom(10),
		s.Width(2.5), s.Radius(2), s.Background(primary),
	)
}

func (e *editor) sectionHeader(title, subtitle string, trailing func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Wrap(true), s.GapX(12), s.GapY(4)).Children(func() {
		ui.Row().Style(s.Align(s.Baseline), s.Wrap(true), s.GapX(10), s.GapY(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.LetterSpacing(-.25))
			if subtitle != "" {
				ui.Text(subtitle).Style(caption)
			}
		})
		if trailing != nil {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(trailing)
		}
	})
}

func (e *editor) domainHeader(titleKey, descKey string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.PaddingBottom(4)).Children(func() {
		ui.Text(e.T(titleKey)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.LetterSpacing(-.35), s.TextColor(kit.TitleColor))
		if descKey != "" {
			ui.Text(e.T(descKey)).Style(caption, s.FontSize(12.5))
		}
	})
}

// 实底描边轻投影核心面块（与用量统计卡片视觉重量统一）。
func (e *editor) coreTile(modified func() bool, body func()) ui.Element {
	return ui.Column().Style(softCard, s.Padding(16, 18), s.Gap(12), s.Overflow(s.Visible)).Children(func() {
		if modified != nil {
			accentStripe(modified)
		}
		body()
	})
}

// 断点使用内容区实际宽度，自适应大窗口与侧栏折叠。
func (e *editor) grid(gap, two, four int, children func()) ui.Element {
	return e.gridCols(gap, two, 0, four, children)
}

func (e *editor) gridCols(gap, two, three, four int, children func()) ui.Element {
	size := e.size
	return ui.Box().Style(s.Width(s.Fill), s.Gap(gap), s.Columns(func() s.TrackList {
		width := size.Get().Width
		n := 1
		if four > 0 && width >= float32(four) {
			n = 4
		} else if three > 0 && width >= float32(three) {
			n = 3
		} else if two > 0 && width >= float32(two) {
			n = 2
		}
		return s.Repeat(n, s.Fr(1))
	})).Children(children)
}

func (e *editor) advRow(modified func() bool, icon, title, detail string, controls func()) ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.GapX(16), s.GapY(10), s.Wrap(true), s.Padding(13, 16),
		s.MarginBottom(-1), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.50))).Children(func() {
		if modified != nil {
			accentStripe(modified)
		}
		ui.Row().Style(s.Basis(220), s.Grow(1), s.Align(s.Center), s.Gap(10)).Children(func() {
			if icon != "" {
				kit.Icon(icon, 15).Style(s.TextColor(variantText))
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.375))
				if detail != "" {
					ui.Text(detail).Style(caption)
				}
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.MaxWidth(s.Fill), s.MarginLeft(s.AutoMargin), s.Justify(s.End), s.Gap(8)).Children(controls)
	})
}

func (e *editor) segments(label string, current func() string, values, labels []string, choose func(string)) *ui.ChoiceElement {
	v := follow(func() int { return max(0, slices.Index(values, current())) })
	control := kit.Segmented(v, labels...)
	control.Label(label).Style(s.MaxWidth(s.Fill), s.Padding(3), s.Wrap(true), s.Gap(0)).Disabled(e.locked).DimDisabled(false).OnChange(func() { choose(values[v.Peek()]) })
	for i := range labels {
		control.Choice(i).Style(s.MinHeight(24), s.Height(24), s.Padding(0, 10), s.FontSize(12))
	}
	return control
}
