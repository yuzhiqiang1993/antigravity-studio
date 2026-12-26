package updates

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 同一窗口的弹窗与信标共用下载、检查和在途状态。只在 UI 线程访问。
var beacons = make(map[*ui.Context]*screen)

// Beacon 常驻侧栏，只有发现新版后才生成布局节点。焦点复查只由这里触发。
func Beacon(p *kit.Page, collapsed func() bool, state *Prompts) {
	c := ui.Current()
	v := newScreen(p)
	beacons[c] = v
	ui.OnCleanup(func() {
		if beacons[c] == v {
			delete(beacons, c)
		}
	})
	v.observe()
	v.watchChecks(state)
	ui.DynamicOn(v.release.Get, func(r model.UpdateCheckResult) {
		if r.HasUpdate {
			v.beacon(r, collapsed)
		}
	})
}

func (v *screen) openDialog() {
	if v.Navigate != nil {
		v.Navigate("updates")
	}
}

func (v *screen) beacon(r model.UpdateCheckResult, collapsed func() bool) {
	minimized, pulse := ui.NewSignal(false), ui.NewSignal(false)
	state := ui.NewMemo(func() string {
		status := phase(r, v.download.Get())
		if status == "completed" && r.CanAutoInstall && (v.active.Get() > 0 || v.settling.Get()) {
			return "waiting"
		}
		return status
	})
	ui.Watch(state.Get, func(status, before string) {
		if status != "idle" && status != "" {
			minimized.Set(false)
		}
		released := before == "waiting" && status == "completed"
		pulse.Set(released)
		if released {
			ui.OnCleanup(ui.Current().After(650*time.Millisecond, func() { pulse.Set(false) }))
		}
	})
	highlight := s.Dynamic(func() s.Attr {
		if !pulse.Get() {
			return s.Of()
		}
		c := primaryColor()
		return s.Of(s.BorderColor(c), s.When(!ui.Current().Preferences().ReduceMotion,
			s.Shadow(s.BoxShadow{Spread: 2, Color: c.Alpha(.20)})))
	})
	ui.DynamicOn(state.Get, func(status string) {
		ui.Show(collapsed, func() { v.compactBeacon(r, status, highlight) }, func() {
			switch status {
			case "downloading":
				v.downloadingBeacon(r.LatestVersion)
			case "waiting":
				v.waitingBeacon(r.LatestVersion)
			case "completed":
				v.readyBeacon(r, highlight)
			case "failed":
				v.failedBeacon(r)
			default:
				ui.Show(minimized, func() { v.miniBeacon(r.LatestVersion) }, func() { v.availableBeacon(r, minimized) })
			}
		})
	})
}

var (
	beaconBase  = s.Of(s.NoShrink(true), s.Width(s.Fill), s.Radius(10), s.BorderWidth(1), s.FontSize(12), s.LineHeight(1.333))
	beaconEnter = s.Of(s.Enter(s.Y(6), s.Opacity(0)), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}, Pose: true, Opacity: true, Colors: true,
	}), s.When(func() bool { return ui.Current().Preferences().ReduceMotion }, ui.Animate(nil)))
	beaconCard    = s.Of(beaconBase, beaconEnter, s.Direction(s.Vertical), s.Align(s.Stretch), s.Padding(10), s.Radius(12), s.Gap(8))
	beaconText    = s.Of(s.MinWidth(0), s.SingleLine(true))
	beaconHeading = s.Of(s.Gap(6), s.FontWeight(s.Bold), s.LineHeight(1.25))
	beaconMeta    = s.Of(mono, beaconText, s.FontSize(11), s.LineHeight(1.5), s.TextColor(secondary))
	beaconClick   = s.Of(s.Cursor(s.CursorPointer), s.Pressed(s.Scale(.99)))
	beaconButton  = s.Of(s.Height(30), s.Width(s.Fill), s.Radius(8), s.PaddingX(8), s.Gap(6), s.Cursor(s.CursorPointer),
		s.FontSize(12), s.FontWeight(s.Semibold), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.6)), feedback)
	highSurface  = s.Background(func() s.Color { return kit.Colors().High })
	primaryHover = s.Dynamic(func() s.Attr { return s.Hover(s.BorderColor(primaryColor())) })
)

func discovery(r model.UpdateCheckResult) (string, string, s.Attr) {
	switch r.Enforcement {
	case model.UpdateEnforcementRequired:
		return "updateBeaconRequiredTitle", "triangle-alert", s.Of(danger, s.Hover(s.BorderColor(s.Palette.Danger)))
	case model.UpdateEnforcementRecommended:
		return "updateBeaconRecommendedTitle", "circle-arrow-up", s.Of(warning, s.Hover(s.BorderColor(s.Palette.Warning)))
	default:
		return "updateBeaconTitle", "circle-arrow-up", s.Of(activeBadge, primaryHover)
	}
}

func (v *screen) compactBeacon(r model.UpdateCheckResult, state string, highlight s.Attr) {
	_, icon, look := discovery(r)
	size := 18
	key := "updateBeaconCollapsedDiscovered"
	switch state {
	case "downloading":
		key = "updateBeaconCollapsedDownloading"
	case "waiting":
		key, icon, look = "updateBeaconCollapsedWaiting", "clock", s.Of(warning, s.Hover(s.BorderColor(s.Palette.Warning)))
	case "completed":
		key, icon, size = "updateBeaconCollapsedReady", "rotate-cw", 17
		look = s.Of(primary, s.BorderColor(primaryColor), s.TextColor(s.Palette.AccentText), highlight)
	case "failed":
		key, icon, look = "updateBeaconCollapsedFailed", "circle-alert", s.Of(danger, s.Hover(s.BorderColor(s.Palette.Danger)))
	}
	label := ui.NewMemo(func() string {
		switch state {
		case "downloading":
			return v.T(key, "version", r.LatestVersion, "progress", v.transferLabel(true))
		case "waiting":
			return v.T(key, "version", r.LatestVersion, "count", strconv.Itoa(max(1, v.active.Get())))
		}
		return v.T(key, "version", r.LatestVersion)
	})
	ui.ButtonBase().Label(label).Tooltip(label).TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 6}).
		OnClick(v.openDialog).Style(beaconBase, s.Height(46), s.Cursor(s.CursorPointer), feedback, look, s.Pressed(s.Scale(.95))).Children(func() {
		if state == "downloading" {
			v.progressRing()
		} else {
			kit.Icon(icon, size)
		}
	})
}

func (v *screen) miniBeacon(version string) {
	label := v.T("updateBeaconAvailableMini", "version", version)
	ui.ButtonBase().Label(label).OnClick(v.openDialog).Style(beaconBase, beaconClick, beaconEnter, activeBadge,
		s.Height(34), s.PaddingX(10), s.Gap(6), s.FontWeight(s.Semibold), primaryHover).Children(func() {
		kit.Icon("circle-arrow-up", 14)
		ui.Text(label).Style(beaconText, mono, s.Grow(1))
		kit.Icon("chevron-right", 14).Style(s.Opacity(.75))
	})
}

func (v *screen) availableBeacon(r model.UpdateCheckResult, minimized *ui.Signal[bool]) {
	key, icon, look := discovery(r)
	meta := "v" + r.LatestVersion
	if r.AssetSize > 0 {
		meta += " · " + bytesText(r.AssetSize)
	}
	ui.Column().Style(beaconCard, look).Children(func() {
		ui.Row().Style(beaconHeading).Children(func() {
			kit.Icon(icon, 14)
			ui.Text(v.T(key)).Style(beaconText, s.Grow(1))
			if r.Enforcement != model.UpdateEnforcementRequired {
				label := v.T("updateBeaconCollapseTooltip")
				ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() { minimized.Set(true) }).Style(s.Size(22), s.NoShrink(true),
					s.Cursor(s.CursorPointer), s.Radius(6), s.Opacity(.7), feedback,
					s.Dynamic(func() s.Attr { return s.Hover(s.Opacity(1), s.Background(primaryColor().Alpha(.14))) })).Children(func() {
					kit.Icon("chevron-down", 14)
				})
			}
		})
		ui.Text(meta).TooltipTruncated().Style(beaconMeta)
		v.beaconAction("updateBeaconReview", v.openDialog, s.BorderColor(s.Palette.Text.Alpha(.25)), s.Hover(s.BorderColor(s.Palette.Text)))
	})
}

func (v *screen) waitingBeacon(version string) {
	title := v.T("updateBeaconReady", "version", version)
	text := func() string {
		if v.settling.Get() {
			return v.T("updateBeaconSettling")
		}
		return v.T("updateBeaconWaitingIdle", "count", strconv.Itoa(max(1, v.active.Get())))
	}
	ui.ButtonBase().Label(func() string { return title + " · " + text() }).OnClick(v.openDialog).Style(beaconCard, beaconClick, warning,
		s.Gap(6), s.Hover(s.BorderColor(s.Palette.Warning))).Children(func() {
		ui.Row().Style(beaconHeading).Children(func() {
			kit.Icon("clock", 14)
			ui.Text(title).Style(beaconText, mono)
		})
		ui.Row().Style(s.Gap(4), s.FontSize(11), s.LineHeight(1.5), s.FontWeight(s.Medium)).Children(func() {
			ui.Text(text).Style(beaconText, s.Grow(1))
			kit.Icon("chevron-right", 13).Style(s.Opacity(.8))
		})
	})
}

func (v *screen) beaconAction(key string, click func(), attrs ...s.Attr) {
	label := v.T(key)
	button := ui.ButtonBase().Label(label).OnClick(click).Style(beaconButton, highSurface, s.BorderWidth(1)).Style(attrs...)
	if key == "updateDialogRetryDownload" {
		button.Disabled(v.blocked)
	}
	button.Children(func() { ui.Text(label).Style(beaconText).TooltipTruncated() })
}

func (v *screen) beaconLink(icon, title string, ready bool) {
	ui.ButtonBase().Group().Label(title).OnClick(v.openDialog).Style(beaconHeading, s.Cursor(s.CursorPointer)).Children(func() {
		kit.Icon(icon, 14).Style(s.When(ready, s.TextColor(s.Palette.Success)))
		ui.Text(title).Style(beaconText, s.Grow(1), s.When(ready, mono))
		arrow := kit.Icon("chevron-right", 13).Style(s.Opacity(.8))
		if ready {
			arrow.Style(s.TextColor(s.Palette.TextMuted), s.Dynamic(func() s.Attr { return s.GroupHover(s.TextColor(kit.TitleColor())) }))
		}
	})
}

func (v *screen) failedBeacon(r model.UpdateCheckResult) {
	ui.Column().Style(beaconCard, danger).Children(func() {
		v.beaconLink("circle-alert", v.T("updateBeaconFailed"), false)
		key, click := "updateBeaconReview", v.openDialog
		if canDownload(r) {
			key, click = "updateDialogRetryDownload", func() { v.startDownload(r) }
		}
		v.beaconAction(key, click, s.BorderColor(s.LightDark(s.Hex("#b91c1c").Alpha(.30), s.Hex("#f87171").Alpha(.42))),
			s.Hover(s.Background(s.Palette.Danger.Alpha(.12))))
	})
}

func (v *screen) readyBeacon(r model.UpdateCheckResult, highlight s.Attr) {
	label := func() string {
		switch {
		case v.installing():
			return v.T("updateDialogInstalling")
		case r.CanAutoInstall:
			return v.T("updateDialogAutoInstall")
		case r.CanLaunch:
			return v.T("updateDialogInstallNow")
		default:
			return v.T("updateBeaconReview")
		}
	}
	click := func() {
		if !r.CanAutoInstall || v.active.Peek() > 0 || v.settling.Peek() || v.launched.Peek() {
			v.openDialog()
			return
		}
		v.confirm(r, automatic)
	}
	ui.Column().Style(beaconCard, highSurface, s.TextColor(s.Palette.Text),
		s.BorderColor(func() s.Color { return primaryColor().Alpha(.45) }), highlight).Children(func() {
		v.beaconLink("circle-check", v.T("updateBeaconReady", "version", r.LatestVersion), true)
		ui.ButtonBase().Label(label).Disabled(v.blocked).OnClick(click).Style(beaconButton, primary, s.TextColor(s.Palette.AccentText)).Children(func() {
			ui.DynamicOn(v.installing, func(on bool) {
				icon := kit.Icon("rotate-cw", 13)
				if on {
					spin(icon)
				}
			})
			ui.Text(label).Style(beaconText).TooltipTruncated()
		})
	})
}
