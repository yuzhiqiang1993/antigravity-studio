package tray

import (
	"image/color"
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	trayPositive   = s.Palette.Success
	traySuccessDot = s.Palette.Success
	trayTrack      = s.Palette.SurfacePressed
	trayText       = s.Palette.Text
	traySecondary  = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	trayMuted      = s.Palette.TextMuted
	trayBorder     = s.Palette.Border
	trayCard       = s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(6), s.Radius(12), s.BorderWidth(1), s.BorderColor(trayBorder.Alpha(.48)), s.Background(trayCardColor))
	trayTitle      = s.Of(s.FontWeight(s.Semibold), s.FontSize(12), s.MinWidth(0))
	trayCaption    = s.Of(s.TextColor(traySecondary), s.FontSize(11), s.FontWeight(s.Regular))
	trayMono       = s.Of(s.Font("monospace"), s.FontSize(11.5))
	trayLine       = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	trayAction     = s.Of(s.Radius(8), s.Padding(4, 8), s.Gap(4), s.FontSize(11.5), s.FontWeight(s.Regular), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.08))), s.Pressed(s.Background(s.Palette.Accent.Alpha(.16))), trayHover)
	trayLedger  = s.Of(s.Width(s.Fill), s.BorderColor(trayBorder.Alpha(.55)), s.BorderWidth(1), s.Radius(12), s.Overflow(s.Clip), s.Background(trayLedgerColor))
	trayEase    = ui.CubicBezier(.4, 0, .2, 1)
	trayEaseOut = ui.CubicBezier(0, 0, .2, 1)
	trayPulse   = ui.CubicBezier(.42, 0, .58, 1)
	trayHover   = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: trayEase}})
	traySlide   = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: trayEaseOut}})
	trayFill    = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: trayEase}, Width: true})
)

func traySegment(value *ui.Signal[int], label string, options ...string) *ui.ChoiceElement {
	seg := ui.Segmented(value, options...)
	seg.Label(label).Style(s.Background(trayTrack.Alpha(.55)), s.BorderColor(trayBorder.Alpha(.42)), s.Gap(2), s.Padding(2), s.FontSize(11), s.Radius(8))
	for i := range options {
		seg.Choice(i).Style(s.Padding(2, 6), s.MinHeight(20.5), s.Radius(5), s.TextColor(traySecondary), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				return s.Checked(s.Background(traySurfaceColor()), s.TextColor(kit.TitleColor()), s.FontWeight(s.Semibold), s.Shadow(s.BoxShadow{Y: 1, Blur: 1, Color: s.RGBA(0, 0, 0, .055)}))
			}), trayHover)
	}
	return seg
}

// 主标签使用 Studio 同款滑块，内联范围和指标只做选中色过渡。
func (v *trayView) mainTabs() {
	bar := kit.Segmented(v.tab, v.T("trayTabDispatch"), v.T("trayTabUsage"))
	bar.Role(ui.RoleTabList).Label(v.T("trayHeaderMainViewSwitchAria")).OnChange(func() { v.ctrl.activeTab.Store(int32(v.tab.Peek())) }).Style(
		s.Height(28), s.Gap(0), s.Padding(2), s.Radius(8), s.FontSize(11), s.Align(s.Stretch),
		s.Shadow(s.BoxShadow{Inset: true, Y: 1, Blur: 2, Color: s.RGBA(15, 23, 42, .06)}))
	for i := range 2 {
		bar.Choice(i).Role(ui.RoleTab).Style(s.Padding(0, 6), s.MinHeight(0), s.TextColor(traySecondary),
			s.Dynamic(func() s.Attr { return s.Checked(s.TextColor(kit.TitleColor()), s.FontWeight(s.Semibold)) }))
	}
}

// 只给真实在途状态点做呼吸。以当前帧时钟为准，高频数据更新不重启同一段动画。
func stateDot(color s.Color, running bool) {
	if !running {
		dot(color)
		return
	}
	ctx := ui.Current()
	hidden := ctx.WindowHidden()
	point := ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true))
	ui.Watch(func() bool { return !hidden.Get() && !ctx.Preferences().ReduceMotion }, func(bool, bool) { point.Repaint() })
	point.Draw(func(p *ui.Painter, r ui.Rect) {
		alpha := float32(1)
		if !p.ReduceMotion() && !hidden.Peek() {
			phase := float32(p.Now().UnixMilli()%2200) / 1100
			if phase > 1 {
				phase = 2 - phase
			}
			alpha -= .55 * trayPulse(phase)
			p.AnimationFrame()
		}
		p.Fill(r, color.Alpha(alpha), 3)
	})
}

func dot(color s.Color) {
	ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Background(color))
}

// 开关由持久化快照控制，点击、按键和读屏均走同一入口，不用程序化 Set 模拟用户输入。
func traySwitch(label string, on func() bool, disabled func() bool, change func()) {
	ui.ButtonBase().Group().Role(ui.RoleSwitch).Label(label).Checked(on).Disabled(disabled).OnClick(change).
		Style(s.Height(24), s.Radius(10), s.Cursor(s.CursorPointer)).Children(func() { kit.SwitchTrack(on) })
}

// 与旧版 120% × 48% 椭圆光晕保持相同比例，透明度从顶部向阅读区衰减。
func drawAmbient(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	x := 1.2 * r.W / (.48 * r.H)
	p.Transform(ui.Matrix{A: x, D: 1, X: r.Center().X * (1 - x)}, func() {
		p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: .5, Y: -.08}, Radius: .48 * r.H,
			Stops: []ui.GradientStop{{Color: s.Palette.Accent.Alpha(.12)}, {At: .72, Color: s.Palette.Accent.Alpha(0)}}}, 0)
	})
}

// 品牌高光仅覆盖图标的透明蒙版。首次延迟 260ms，悬停时以较短时长重播。
func (v *trayView) brand(size float32) {
	icon := ui.NewBitmap(tintTrayIcon(kit.Glyph("studio").Image(64, 64, color.White), true, false))
	ctx := ui.Current()
	start, duration := ctx.Now().Add(260*time.Millisecond), 1080*time.Millisecond
	mark := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	mark.OnHover(func(inside bool) {
		if inside {
			start, duration = ctx.Now(), 760*time.Millisecond
			mark.Repaint()
		}
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		p.ImageRegion(icon, ui.Rect{}, r, ui.ImageOptions{Tint: s.Palette.Accent})
		elapsed := p.Now().Sub(start)
		if p.ReduceMotion() || elapsed >= duration || v.hidden.Peek() {
			return
		}
		if elapsed < 0 {
			p.RepaintAfter(-elapsed)
			return
		}
		t := float32(elapsed) / float32(duration)
		pos := 2.8*trayEase(t) - .9
		opacity := min(float32(.9), .9*t/.16, .9*(1-t)/.28)
		for i := -3; i <= 3; i++ {
			x := r.X + (pos+.04*float32(i))*r.W
			alpha := opacity * (1 - float32(math.Abs(float64(i)))/4)
			p.Clip(ui.Rect{X: x, Y: r.Y, W: .04 * r.W, H: r.H}, 0, func() {
				p.ImageRegion(icon, ui.Rect{}, r, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
			})
		}
		p.AnimationFrame()
	})
}

func (v *trayView) header() {
	hide := v.ctrl.HideFlyout
	if v.menu {
		hide = v.ctrl.HideMenuFlyout
	}
	ui.Shortcut(0, ui.KeyEscape, hide)
	compact := func() bool { return !v.menu && ui.Current().Size().Get().Width < 380 }
	ui.Row().Style(s.Padding(10, 10, 8, 14), s.Gap(6), s.NoShrink(true), s.When(v.menu, s.Padding(7, 10, 7, 14)), s.When(compact, s.PaddingX(8), s.Gap(4))).Children(func() {
		brand := ui.Row
		if v.menu {
			brand = func() ui.Element {
				return ui.ButtonBase().Label(v.T("trayMenuOpenTrayPanel")).OnClick(v.ctrl.OpenFlyout).Style(s.Cursor(s.CursorPointer), s.Hover(s.Opacity(.8)))
			}
		}
		brand().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
			v.brand(17)
			ui.Text(v.T("trayHeaderBrand")).Style(s.FontSize(13.5), s.When(compact, s.FontSize(12)), s.FontWeight(s.Medium), s.LetterSpacing(-.34), s.TextColor(trayText.Alpha(.89)), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
		})
		if v.menu {
			ui.Spacer()
		}
		ui.Dynamic(v.gatewayBadge)
		if !v.menu {
			ui.Spacer()
			v.mainTabs()
		}
		kit.IconButtonSized("x", v.T("commonClose"), 15, hide).Style(s.NoShrink(true), s.Size(27), s.TextColor(traySecondary))
	})
}

func (v *trayView) gatewayBadge() {
	d, n := v.data.Get(), v.active.Get()
	online := d.loaded && d.IsRunning && d.ProxyPort > 0
	text, tip, tone := v.T("trayHeaderOffline"), v.T("trayHeaderOffline"), s.Palette.Danger
	if !d.loaded {
		text, tip, tone = "…", v.T("topologyTickerLoading"), trayMuted
	} else if online {
		port := strconv.Itoa(d.ProxyPort)
		text, tip, tone = ":"+port, v.T("trayHeaderGatewayOnlineTooltip", "port", port), traySuccessDot
		if n > 0 {
			tip = v.T("trayHeaderGatewayActiveTooltip", "port", port, "inFlight", strconv.Itoa(n))
		}
	}
	ui.Row().Tooltip(tip).Style(s.Gap(6), s.Padding(2, 6, 2, 8), s.Height(22), s.BorderWidth(1), s.BorderColor(trayBorder.Alpha(.42)),
		s.Background(trayBadgeColor), s.Radius(13), s.NoShrink(true), s.When(d.loaded && !online, s.Background(s.Palette.Danger.Alpha(.1)))).Children(func() {
		stateDot(tone, online && n > 0)
		ui.Text(text).Style(trayCaption, s.FontWeight(s.Regular), s.When(!online, s.TextColor(tone)))
		if online && n > 0 {
			ui.Text(strconv.Itoa(n)).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor), s.Padding(0, 6), s.Radius(10), s.Background(trayCountColor))
		}
	})
}

func (v *trayView) footer() {
	ui.Row().Style(s.MinHeight(40), s.Font("system-ui"), s.FontWeight(s.Regular), s.AlignContent(s.Center), s.Padding(5, 8, 5, 14), s.When(v.menu, s.Padding(5, 6, 5, 12)), s.Gap(4), s.NoShrink(true), s.Wrap(true), s.Background(trayFooterColor),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(trayBorder.Alpha(.42))).Children(func() {
		label := v.T("trayFooterLightweightMode")
		on := func() bool { return v.data.Get().lightweight }
		disabled := func() bool { return v.Busy("light") || (v.Svc == nil && v.ctrl.deps.OnSetLightweightMode == nil) }
		change := func() {
			enabled := !v.data.Peek().lightweight
			if v.Svc == nil {
				v.ctrl.deps.OnSetLightweightMode(enabled)
				return
			}
			v.Do("light", func() error { return v.Svc.SetLightweightMode(enabled) }, v.loadSummary)
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.ButtonBase().Disabled(disabled).OnClick(change).Tooltip(v.T("trayFooterLightweightHint")).Style(s.Gap(6), s.Cursor(s.CursorPointer)).Children(func() {
				kit.Icon("feather", 13).Style(s.TextColor(traySecondary), s.Dynamic(func() s.Attr { return s.When(on(), s.TextColor(kit.TitleColor())) }), trayHover)
				ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Regular), s.Y(-1))
			})
			traySwitch(label, on, disabled, change)
		})
		ui.Spacer()
		if !v.menu {
			ui.Dynamic(v.updateButton)
			v.action(v.T("trayFooterMainWindow"), v.ctrl.deps.OnShowWindow, "external-link").Style(s.TextColor(kit.TitleColor), s.FontWeight(s.Medium), s.Background(s.Palette.Accent.Alpha(.08)), s.Hover(s.Background(s.Palette.Accent.Alpha(.15))))
		}
		v.quitButton()
	})
}

func (v *trayView) quitButton() {
	confirm := ui.NewSignal(false)
	ui.Watch(v.hidden.Get, func(hidden, _ bool) {
		if hidden {
			confirm.Set(false)
		}
	})
	quit := func() { confirm.Set(false); v.runAndHide(v.ctrl.deps.OnQuitApp) }
	label, title := v.T("trayFooterQuit"), v.T("trayMenuQuitApp")
	ui.ButtonBase().Label(label).Tooltip(title).Disabled(v.ctrl.deps.OnQuitApp == nil).Style(trayAction, s.TextColor(traySecondary),
		s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.1)))).OnClick(func() {
		if v.active.Peek() > 0 || !v.data.Peek().loaded {
			confirm.Set(true)
			return
		}
		quit()
	}).Children(func() { kit.Icon("power", 13); ui.Text(label) })
	ui.Dialog(confirm, func(panel ui.Element) {
		dismiss := func() { confirm.Set(false) }
		kit.DialogScaffold(panel, kit.DialogSpec{Title: label, Icon: "power", IconColor: s.Palette.Danger, CloseLabel: v.T("commonClose"), OnClose: dismiss}, func() {
			ui.Row().Style(s.Gap(8), kit.MutedStyle, s.Wrap(true)).Children(func() {
				ui.Text(v.T("topologyGatewayActiveSessions")).Style(s.FontWeight(s.Medium))
				ui.Text(func() string {
					if !v.data.Get().loaded && v.active.Get() == 0 {
						return "—"
					}
					return strconv.Itoa(v.active.Get())
				}).Style(trayMono, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning), s.Background(s.Palette.Warning.Alpha(.12)), s.Padding(2, 6), s.Radius(6))
			})
		}, func() {
			kit.DialogOutlineButton(v.T("commonCancel"), "", dismiss).Focus()
			kit.DialogDangerButton(v.T("updateDialogQuitApp"), "", quit).Style(s.PaddingX(7), s.FontSize(12))
		})
	})
}

func (v *trayView) action(label string, fn func(), icon string) ui.Element {
	return ui.ButtonBase().Label(label).Style(trayAction).OnClick(func() { v.runAndHide(fn) }).Children(func() {
		kit.Icon(icon, 13).PassThrough(true)
		ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0), s.When(!v.menu, s.Y(-1))).TooltipTruncated()
	})
}

func (v *trayView) runAndHide(fn func()) {
	if v.menu {
		v.ctrl.HideMenuFlyout()
	} else {
		v.ctrl.HideFlyout()
	}
	if fn != nil {
		fn()
	}
}

// 色值取自与旧页面共用的四套主题，混色比例沿用 TrayShellChrome 和 trayTokens。
func trayPrimary() s.Color      { return kit.Colors().Primary }
func traySurfaceColor() s.Color { return kit.Colors().Surface }
func trayCardColor() s.Color {
	c := kit.Colors()
	if ui.Current().Theme().Dark {
		return c.Card.Mix(c.High, .58)
	}
	return c.Surface.Mix(c.Variant, .56)
}
func trayLedgerColor() s.Color {
	c := kit.Colors()
	if ui.Current().Theme().Dark {
		return c.Surface.Mix(c.Card, .78)
	}
	return c.Surface.Mix(c.Variant, .06)
}
func trayFooterColor() s.Color {
	c := kit.Colors()
	if ui.Current().Theme().Dark {
		return c.Low.Alpha(.65)
	}
	return c.Surface.Mix(c.Variant, .22)
}
func trayBadgeColor() s.Color { c := kit.Colors(); return c.Surface.Mix(c.Variant, .64) }
func trayCountColor() s.Color { c := kit.Colors(); return c.Card.Mix(c.Container, .55) }
