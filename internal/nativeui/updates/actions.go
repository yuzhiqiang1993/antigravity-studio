package updates

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	standardEase   = ui.CubicBezier(.4, 0, .2, 1)
	feedback       = transition(150, standardEase)
	checkFeedback  = transition(200, ui.CubicBezier(.22, 1, .36, 1))
	switchFeedback = transition(200, ui.CubicBezier(0, 0, .2, 1))
	mono           = s.Of(s.Font("monospace"), s.FontFeatures("tnum"))
	secondary      = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	tertiary       = s.LightDark(s.Hex("#475569"), s.Hex("#94a3b8"))
	outline        = s.LightDark(s.Hex("#94a3b8"), s.Hex("#64748b"))
	pill           = s.Of(s.FontSize(11), s.LineHeight(1), s.Padding(2, 10), s.Radius(99), s.TextColor(variantText),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.8) }))
	switchStyle = s.Of(s.Width(38), s.Height(22), s.Radius(11), switchFeedback, s.Background(s.Palette.SurfacePressed),
		s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: outline.Alpha(.42)}),
		s.Dynamic(func() s.Attr { return s.Checked(s.Background(primaryColor()), s.Shadow(s.BoxShadow{})) }), s.Disabled(s.Opacity(.5)))
	thumbStyle = s.Of(s.Width(16), s.Height(16), s.Radius(8), s.X(3), s.Background(outline), switchFeedback,
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}), s.GroupPressed(s.ScaleX(1.25)))
	outlined = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Surface), s.BorderColor(outline)))
	primary = s.Dynamic(func() s.Attr {
		c := primaryColor()
		return s.Of(s.Background(c), s.TextColor(s.Hex("#fff")), s.Hover(s.Background(brightness(c, 1.05))),
			s.Pressed(s.Background(brightness(c, .95))), s.Shadow(s.BoxShadow{Y: 1, Color: s.RGBA(0, 0, 0, .05)}))
	})
	tonal = s.Dynamic(func() s.Attr {
		c, hover := kit.Colors(), .95
		if ui.Current().Theme().Dark {
			hover = 1.10
		}
		return s.Of(s.Background(c.Container), s.TextColor(c.OnContainer), s.Hover(s.Background(brightness(c.Container, hover))),
			s.Pressed(s.Background(brightness(c.Container, .9))))
	})
)

func variantText() s.Color  { return kit.Colors().VariantText }
func primaryColor() s.Color { return kit.Colors().Primary }

func brightness(c s.Color, k float64) s.Color {
	channel := func(v uint8) uint8 { return uint8(min(255, float64(v)*k+.5)) }
	return s.RGB(channel(c.R), channel(c.G), channel(c.B))
}

func transition(ms time.Duration, ease ui.Easing) s.Attr {
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: ms * time.Millisecond, Ease: ease}}),
		s.When(func() bool { return ui.Current().Preferences().ReduceMotion }, ui.Animate(nil)))
}

func spin(icon ui.Element) {
	turn := ui.Loop(time.Second, ui.Linear)
	icon.Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * turn.Get()} }))
}

func (v *screen) button(key string, look s.Attr, busy string, click, icon func()) ui.Element {
	label := v.T(key)
	disabled := v.blocked
	if busy == "updates.releases" {
		disabled = v.releasesDisabled
	}
	button := ui.ButtonBase().Label(label).OnClick(click).Disabled(disabled).Style(s.Cursor(s.CursorPointer), s.MinHeight(32), s.MaxWidth(s.Fill),
		s.Padding(0, 12), s.Gap(6), s.FontSize(12), s.FontWeight(s.Semibold), s.Radius(8), feedback, look,
		s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.4)))
	return button.Children(func() {
		if busy != "" {
			ui.Show(func() bool { return v.Busy(busy) || busy == autoKey && v.leaving.Get() }, func() {
				spin(kit.Icon("loader-circle", 16))
			}, func() {
				if icon != nil {
					icon()
				}
			})
		} else if icon != nil {
			icon()
		}
		ui.Text(label).Style(s.LineHeight(1.333), s.MinWidth(0))
	})
}

func (v *screen) link(key string, click, icon func()) ui.Element {
	label := v.T(key)
	return ui.ButtonBase().Group().Label(label).OnClick(click).Style(s.Cursor(s.CursorPointer), s.Gap(4), s.FontSize(12),
		s.LineHeight(1.333), s.TextColor(variantText), s.Hover(s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(.4))).Children(func() {
		if icon != nil {
			icon()
		}
		ui.Text(label).Style(s.GroupHover(s.Underline(true)))
	})
}

func (v *screen) checkActions() {
	v.button("updateDialogRestrictedOpenReleases", outlined, "updates.releases", v.openReleases, nil)
	ui.ButtonBase().Label(v.checkLabel).Disabled(func() bool {
		return !v.prefs.Get().loaded || v.blocked() || v.download.Get().Status == "downloading"
	}).OnClick(func() { v.check(manualCheck) }).Style(s.Cursor(s.CursorPointer), s.MarginLeft(s.AutoMargin), s.MinHeight(36), s.Radius(12), s.Padding(0, 16),
		s.Gap(6), s.FontSize(13), s.FontWeight(s.Semibold), s.Background(primaryColor), s.TextColor(s.Hex("#fff")),
		checkFeedback, s.Hover(s.Opacity(.9)), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.6))).Children(func() {
		ui.DynamicOn(v.checking.Get, func(checking bool) {
			icon := kit.Icon("refresh-cw", 14)
			if checking {
				spin(icon)
			}
		})
		ui.Text(v.checkLabel)
	})
}

func (v *screen) checkLabel() string {
	if v.checking.Get() {
		return v.T("settingsCheckingUpdate")
	}
	return v.T("settingsCheckUpdateBtn")
}

func (v *screen) releasesDisabled() bool {
	return v.Busy("updates.releases") || v.leaving.Get() || v.Busy(autoKey)
}

func (v *screen) actions(r model.UpdateCheckResult, status string) {
	required := r.Enforcement == model.UpdateEnforcementRequired
	if status == "completed" || required || canIgnore(r, v.download.Peek()) {
		ui.Row().Style(s.Wrap(true), s.GapX(12), s.GapY(6), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
			v.secondaryActions(r, status)
		})
	}
	ui.Row().Style(s.MarginLeft(s.AutoMargin), s.MinWidth(0), s.MaxWidth(s.Fill), s.Wrap(true), s.Gap(8), s.Justify(s.End)).Children(func() {
		switch {
		case status == "downloading":
			v.button("updateDialogCancelDownload", outlined, changeKey, func() { v.cancelDownload(r) }, nil)
			if !required {
				v.button("updateDialogBackgroundDownload", primary, "", func() {
					v.Toast(v.T("updateDialogBackgroundToast"))
					v.dismiss()
				}, nil)
			}
		case !canDownload(r):
			v.button("updateDialogRestrictedOpenReleases", primary, "updates.releases", v.openReleases, nil)
		default:
			if !required {
				v.button("updateDialogLater", outlined, "", v.dismiss, nil)
			}
			switch status {
			case "completed":
				ui.Dynamic(func() { v.installButtons(r) })
			case "failed":
				v.button("updateDialogRetryDownload", primary, changeKey, func() { v.startDownload(r) }, func() { kit.Icon("refresh-cw", 14) })
			default:
				v.button("updateDialogDownloadNow", primary, changeKey, func() { v.startDownload(r) }, downloadIcon)
			}
		}
	})
}

func (v *screen) secondaryActions(r model.UpdateCheckResult, status string) {
	if status == "completed" {
		v.link("updateDialogShowInFolder", func() { v.Do("updates.reveal", v.Svc.ShowUpdateInFolder, nil) }, func() { kit.Icon("folder-open", 14) }).
			Tooltip(assetName(r)).Disabled(func() bool { return v.blocked() || v.Busy("updates.reveal") }).
			Style(s.Gap(6), s.FontWeight(s.Medium), s.Dynamic(func() s.Attr { c := kit.TitleColor(); return s.Of(s.TextColor(c), s.Hover(s.TextColor(c))) }))
	}
	if r.Enforcement == model.UpdateEnforcementRequired {
		v.link("updateDialogRestrictedOpenReleases", v.openReleases, func() { kit.Icon("external-link", 13) }).
			Disabled(v.releasesDisabled).Style(s.FontWeight(s.Medium))
		v.link("updateDialogQuitApp", func() { v.confirm(r, quit) }, func() { kit.Icon("power", 13) }).Disabled(v.blocked).Style(s.Hover(s.TextColor(s.Palette.Danger)))
	} else if canIgnore(r, v.download.Peek()) {
		v.link("updateDialogIgnoreVersion", func() { v.ignore(r) }, nil).Disabled(v.blocked)
	}
}

func downloadIcon() { kit.Icon("download", 14) }
func restartIcon()  { kit.Icon("rotate-cw", 14) }

func (v *screen) installButtons(r model.UpdateCheckResult) {
	if v.launched.Get() {
		icon := downloadIcon
		if r.CanAutoInstall {
			icon = restartIcon
		}
		v.button("updateDialogQuitAndInstall", primary, changeKey, func() { v.confirm(r, quit) }, icon)
		return
	}
	if !r.CanAutoInstall {
		if r.CanLaunch {
			v.button("updateDialogInstallNow", primary, changeKey, func() { v.confirm(r, manual) }, downloadIcon)
		}
		return
	}
	key, look := "updateDialogAutoInstall", primary
	if v.installing() {
		key = "updateDialogInstalling"
	} else {
		if v.autoTried.Get() && r.CanLaunch {
			v.button("updateDialogInstallNow", tonal, changeKey, func() { v.confirm(r, manual) }, downloadIcon)
		}
		if v.active.Get() > 0 || v.settling.Get() {
			key, look = "updateDialogForceAutoInstall", s.Of(warning, s.BorderWidth(1), s.Hover(s.Opacity(.95)))
		}
	}
	v.button(key, look, autoKey, func() { v.confirm(r, automatic) }, restartIcon)
}
