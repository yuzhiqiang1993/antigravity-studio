package overview

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 与 webMotion 的 power2.out、power3.out、power3.inOut 和 CSS 默认过渡同源。
var (
	power2        = ui.CubicBezier(.22, 1, .36, 1)
	power3        = ui.CubicBezier(.16, 1, .3, 1)
	power3Both    = ui.CubicBezier(.645, .045, .355, 1)
	fastOutSlowIn = ui.CubicBezier(.4, 0, .2, 1)
	feedback      = s.Of(s.Cursor(s.CursorPointer), transition(150, fastOutSlowIn), s.Pressed(s.Scale(.95)), s.Disabled(s.Opacity(.5)))
	mono          = s.Of(s.Font("monospace"), s.FontFeatures("tnum"))
	success       = s.Palette.Success
	secondary     = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	button        = s.Of(s.Height(30), s.Padding(0, 10), s.Gap(8), s.FontSize(12), s.FontWeight(s.Semibold), s.Radius(8), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.TextColor(secondary), s.MaxWidth(s.Fill), s.MinWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong), s.TextColor(s.Palette.Text)), feedback)
	activeButton = s.Of(s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent.Alpha(.36)), s.Background(s.Palette.Accent.Alpha(.12)),
		s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.22)), s.BorderColor(s.Palette.Accent.Alpha(.6))))
)

func transition(ms time.Duration, ease ui.Easing) s.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: ms * time.Millisecond, Ease: ease}})
}

func enterValue(from, to float32, duration, delay int) *ui.Animated {
	return ui.Keyframes([]ui.Keyframe{{Value: from}, {At: time.Duration(duration) * time.Millisecond, Value: to, Ease: power2}}, ui.KeyframeOptions{Delay: time.Duration(delay) * time.Millisecond})
}

func reveal(exitMS time.Duration) s.Attr {
	return s.Of(s.Overflow(s.Clip), s.Enter(s.Collapse(true), s.Opacity(0)), s.Exit(s.Collapse(true), s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 320 * time.Millisecond, Ease: power3}, ExitDuration: exitMS * time.Millisecond, ExitEase: power3Both}))
}

func dot(color s.Color, size int) {
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size), s.Background(color))
}

func separator(height int) {
	ui.Box().Style(s.Width(1), s.Height(height), s.Background(s.Palette.TextMuted.Alpha(.35)))
}

func badge(color s.Color) s.Attr {
	return s.Of(s.Align(s.Center), s.BorderWidth(1), s.Radius(4), s.Padding(1, 6), s.Gap(4), s.FontSize(11), s.FontWeight(s.Semibold),
		kit.StatusTone(color))
}

func (d *dashboard) compactHeader() bool {
	width := ui.Current().Size().Get().Width
	if d.ContentWidth != nil {
		width = d.ContentWidth()
	}
	return width-kit.TitleBar().Get().Right < 740
}

func (d *dashboard) catalogButton() {
	anchor := ui.ButtonBase().Style(button, s.MaxWidth(440), s.When(d.showCatalog, activeButton), s.When(d.compactHeader, s.MaxWidth(152))).Expanded(d.showCatalog).Label(d.catalogLabel).Tooltip(d.T("catalogHeaderTooltip")).OnClick(func() { d.showCatalog.Set(!d.showCatalog.Peek()) }).Children(func() {
		ui.Dynamic(func() {
			c := d.catalog.Get()
			switch {
			case c == nil || d.Busy("syncCatalog"):
				kit.Spinner().Style(s.Width(13), s.Height(13))
				ui.Text(d.catalogLabel).Style(s.SingleLine(true))
			case c.health.Status != model.UpstreamStatusHealthy || c.missing:
				dot(s.Palette.Warning, 6)
				ui.Text(d.catalogLabel).Style(s.SingleLine(true), s.TextColor(s.Palette.Warning))
			default:
				if c.health.FromDiskCache {
					dot(s.Palette.TextMuted, 6)
				} else {
					dot(s.Palette.Success, 6)
				}
				if d.compactHeader() {
					ui.Text(d.catalogCount(c)).Style(s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
					return
				}
				if host := d.catalogHost(c); host != "" {
					ui.Text(host).Style(s.SingleLine(true), s.TextColor(s.Palette.Text))
				}
				if email := c.health.CatalogAccountEmail; email != "" {
					ui.Text("·").Style(s.Opacity(.5))
					ui.Text(d.currentAccountLabel(email)).Style(s.SingleLine(true), s.MaxWidth(230), s.FontWeight(s.Medium)).TooltipTruncated()
					d.tierBadge(email)
				}
				separator(12)
				ui.Text(d.catalogCount(c)).Style(s.SingleLine(true), s.FontSize(11), s.FontWeight(s.Medium))
			}
		})
		kit.Icon("chevron-right", 13).Style(s.Opacity(.7), transition(150, fastOutSlowIn), s.Rotate(func() float32 {
			if d.showCatalog.Get() {
				return 90
			}
			return 0
		}))
	})
	ui.Popover(anchor, d.showCatalog, d.catalogDialog, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6, EdgeMargin: 10, SwallowOutside: true})
}

func (d *dashboard) composerButton() {
	ui.ButtonBase().Label(d.hudLabel).Tooltip(func() string {
		if d.compactHeader() {
			return d.hudLabel()
		}
		return d.T("composerHudHeaderConfigureTooltip")
	}).Style(button, s.When(d.compactHeader, s.Size(30), s.Padding(0)), s.Dynamic(func() s.Attr {
		if slices.ContainsFunc(d.cdp.Get(), func(h model.HostCDPStatus) bool { return h.State == model.HostCDPStateInjected }) {
			return activeButton
		}
		return s.Attr{}
	})).OnClick(func() { d.showHUD.Set(true); d.loadCDP() }).Children(func() {
		ui.Show(func() bool { return d.Busy("cdpAction") || d.cdp.Get() == nil && !d.cdpFailed.Get() }, func() { kit.Spinner().Style(s.Width(13), s.Height(13)) }, func() { kit.Icon("sparkles", 13) })
		ui.Show(d.compactHeader, nil, func() {
			ui.Text(d.T("composerHudHeaderLabel")).Style(s.SingleLine(true))
			separator(12)
			ui.Text(d.hudStatus).Style(s.FontSize(11), s.FontWeight(s.Medium), s.SingleLine(true))
			kit.Icon("chevron-right", 13).Style(s.Opacity(.7))
		})
	})
}

func (d *dashboard) arrow(open *ui.Signal[bool], expand, collapse string, size int) {
	label := func() string {
		if open.Get() {
			return d.T(collapse)
		}
		return d.T(expand)
	}
	ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(size), s.Height(size), s.Radius(8), s.TextColor(s.Palette.TextMuted), feedback, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		kit.Icon("chevron-down", 14).Style(transition(280, power2), s.Rotate(func() float32 {
			if open.Get() {
				return 180
			}
			return 0
		}))
	})
}
