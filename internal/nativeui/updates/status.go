package updates

import (
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	noticeBox   = s.Of(s.Radius(12), s.BorderWidth(1), s.Padding(12), s.FontSize(12), s.LineHeight(1.625))
	statusBox   = s.Of(noticeBox, s.MarginTop(12), s.Gap(8))
	softSurface = s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.35) })
	successText = s.LightDark(s.Hex("#064e3b"), s.Hex("#a7f3d0"))
	success     = badge(successText, "#e6f2ec", "#072e24", .86, .78, "#065f46", "#10b981", .28, .38)
	warning     = badge(s.LightDark(s.Hex("#78350f"), s.Hex("#fde68a")), "#fbf0d9", "#331c08", .88, .80, "#92400e", "#f59e0b", .30, .40)
	errorText   = s.LightDark(s.Hex("#7f1d1d"), s.Hex("#fecaca"))
	danger      = badge(errorText, "#fdecec", "#3b1215", .88, .82, "#b91c1c", "#f87171", .30, .42)
)

var activeBadge = s.Dynamic(func() s.Attr {
	c := kit.Colors()
	fill, edge := c.Lowest.Mix(c.Container, .76), c.Primary.Alpha(.30)
	if ui.Current().Theme().Dark {
		fill, edge = c.Card.Mix(c.Container, .55), kit.TitleColor().Alpha(.38)
	}
	return s.Of(s.TextColor(c.OnContainer), s.Background(fill), s.BorderColor(edge))
})

// 与 studio-badge-* 使用相同的 sRGB 混色比例，底色随用户色板切换。
func badge(text s.Color, light, dark string, lightMix, darkMix float32, edge, darkEdge string, alpha, darkAlpha float32) s.Attr {
	return s.Of(s.TextColor(text), s.BorderColor(s.LightDark(s.Hex(edge).Alpha(alpha), s.Hex(darkEdge).Alpha(darkAlpha))),
		s.Background(func() s.Color {
			c := kit.Colors()
			if ui.Current().Theme().Dark {
				return c.Card.Mix(s.Hex(dark), darkMix)
			}
			return c.Lowest.Mix(s.Hex(light), lightMix)
		}))
}

func (v *screen) statusPanel(r model.UpdateCheckResult, status string) {
	required := r.Enforcement == model.UpdateEnforcementRequired
	if !canDownload(r) && status != "downloading" {
		key := "updateDialogNoCompatibleAsset"
		if assetName(r) != "" {
			key = "updateDialogMissingSignature"
		}
		ui.Text(v.T(key)).Style(s.MarginTop(12), s.TextColor(variantText), s.LineHeight(1.625))
	}
	switch status {
	case "downloading":
		v.progress(required)
	case "completed":
		ui.Dynamic(func() { v.readyNotice(r) })
	case "failed":
		ui.Row().Role(ui.RoleAlert).Style(statusBox, danger, s.Gap(12), s.FontWeight(s.Medium)).Children(func() {
			ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Grow(1)).Children(func() {
				kit.Icon("circle-alert", 15)
				message := func() string { return v.problem("updateDialogDownloadFailed", v.download.Get().Error) }
				ui.Text(message).Style(s.SingleLine(true)).Tooltip(message)
			})
			v.link("updateDialogRestrictedOpenReleases", v.openReleases, nil).Disabled(v.releasesDisabled).
				Style(s.TextColor(errorText), s.Hover(s.TextColor(errorText)), s.Underline(true))
		})
	}
	if required && status != "completed" {
		ui.Dynamic(v.inFlightNotice)
	}
}

func (v *screen) installing() bool {
	return v.Busy(autoKey) || v.leaving.Get() && v.autoTried.Get()
}

func (v *screen) readyNotice(r model.UpdateCheckResult) {
	if v.installing() {
		ui.Row().Role(ui.RoleStatus).Style(statusBox, s.FontWeight(s.Semibold), activeBadge).Children(func() {
			spin(kit.Icon("refresh-cw", 14))
			ui.Text(v.T("updateDialogInstallingHint")).Style(s.Grow(1))
		})
		return
	}
	launched := v.launched.Get()
	if v.autoTried.Get() && !launched {
		key := "storeUpdateAutoInstallFailed"
		if r.CanLaunch {
			key = "updateDialogAutoInstallFallbackHint"
		}
		ui.Row().Role(ui.RoleAlert).Style(statusBox, danger, s.Align(s.Start), s.FontWeight(s.Medium)).Children(func() {
			kit.Icon("circle-alert", 15).Style(s.AlignSelf(s.Start), s.MarginTop(2))
			ui.Text(func() string { return v.problem(key, v.autoError.Get()) }).Style(s.MinWidth(0), s.Grow(1))
		})
	} else if launched || !r.CanAutoInstall || v.active.Get() == 0 && !v.settling.Get() {
		key := guideKey(assetName(r), launched)
		if !launched && r.CanAutoInstall {
			key = "updateDialogAutoInstallReady"
		} else if !launched && r.CanLaunch {
			key = "updateDialogPackageReady"
		}
		ui.Row().Role(ui.RoleStatus).Style(statusBox, success, s.Align(s.Start), s.FontWeight(s.Medium)).Children(func() {
			kit.Icon("circle-check", 15).Style(s.AlignSelf(s.Start), s.MarginTop(2))
			ui.Text(v.T(key)).Style(s.MinWidth(0), s.Grow(1))
		})
	}
	v.inFlightNotice()
}

func (v *screen) inFlightNotice() {
	if v.leaving.Get() || v.Busy(autoKey) {
		return
	}
	var text string
	if n := v.active.Get(); n > 0 {
		text = v.T("updateDialogInFlightWarning", "count", strconv.Itoa(n))
	} else if v.settling.Get() {
		text = v.T("updateBeaconSettling")
	} else {
		return
	}
	ui.Row().Role(ui.RoleAlert).Style(statusBox, warning, s.Align(s.Start), s.FontWeight(s.Semibold)).Children(func() {
		kit.Icon("triangle-alert", 15).Style(s.AlignSelf(s.Start), s.MarginTop(2))
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0))
	})
}

func (v *screen) progress(required bool) {
	ui.Column().Style(statusBox, softSurface, s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor)).Children(func() {
				spin(kit.Icon("refresh-cw", 13))
				ui.Text(func() string {
					if connecting(v.download.Get()) {
						return v.T("updateDialogConnecting")
					}
					return v.T("updateDialogDownloading")
				}).Style(s.LineHeight(1.333))
			})
			ui.Show(func() bool { return !connecting(v.download.Get()) }, func() {
				ui.Text(func() string { return transfer(v.download.Get()) }).Style(mono, s.FontSize(11), s.LineHeight(1.5), s.TextColor(variantText))
			})
		})
		v.progressBar(func() s.Color { return kit.Colors().Variant })
		if !required {
			ui.Text(v.T("updateDialogBackgroundHint")).Style(s.FontSize(11), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
		}
	})
}

func (v *screen) progressBar(background func() s.Color) {
	ui.DynamicOn(func() bool { return ratio(v.download.Get()) >= 0 }, func(known bool) {
		v.progressTrack(known, background)
	})
}

func (v *screen) progressTrack(known bool, background func() s.Color) {
	tint := ui.NewMemo(primaryColor)
	track := s.Of(s.Height(6), s.Radius(3), s.Background(background), s.TextColor(tint))
	if known {
		progress := ui.AnimateTo(func() float32 {
			return float32(math.Round(100*ratio(v.download.Get())) / 100)
		}, ui.Animation{Duration: 200 * time.Millisecond, Ease: standardEase})
		ui.ProgressBar(func() float64 { return float64(progress.Get()) }).Label(v.T("updateDialogDownloading")).Style(track)
		return
	}
	// 保留原生进度语义。未知长度使用原版 40% 滑块，减少动态时静态铺满。
	const period = 1100 * time.Millisecond
	start := ui.Current().Now()
	ui.ProgressBar(-1.0).Label(v.T("updateDialogDownloading")).Style(track).Draw(func(p *ui.Painter, r ui.Rect) {
		fill := r
		if !p.ReduceMotion() {
			p.AnimationFrame()
			phase := float32(p.Now().Sub(start)%period) / float32(period)
			fill.W *= .4
			fill.X += fill.W * (-1 + 4.2*standardEase(phase))
		}
		p.Clip(r, 3, func() { p.Fill(fill, tint.Peek(), 3) })
	})
}
