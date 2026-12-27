package overview

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	primaryHost = s.Of(s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.Hover(s.Background(s.Palette.Text.Alpha(.85)), s.TextColor(s.Palette.Background)))
	updateStyle = s.Of(activeButton, s.Height(16), s.MinHeight(0), s.FontSize(9.5), s.Padding(0, 4), s.Radius(4))
	appGlyph    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M2 20 9 5Q12 0 15 5L22 20 Q12 6 2 20Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"/></svg>`))
)

func hostIcon(k string, size int) {
	switch k {
	case model.HostTypeApp:
		ui.Icon(appGlyph).Style(s.Width(size), s.Height(size))
	case model.HostTypeExtension:
		kit.Icon("puzzle", size)
	case model.HostTypeIDE:
		kit.Icon("code", size)
	case model.HostTypeCLI:
		kit.Icon("square-terminal", size)
	default:
		kit.Icon("monitor", size)
	}
}

func hostButton(label string, icon func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(button, s.Height(24), s.Padding(0, 6), s.Radius(5), s.FontSize(10), s.FontWeight(s.Medium), s.Gap(4),
		s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().Card.Alpha(.35)
			}
			return kit.Colors().Surface.Alpha(.72)
		}),
		s.BorderColor(s.Palette.Border.Alpha(.78)), s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.SurfacePressed))).Children(func() {
		icon()
		ui.Text(label).Style(s.SingleLine(true))
	})
}

// 实际有流量的宿主始终可见，尚未接入的宿主在原位展开。
func (d *dashboard) hostColumn(pins *anchors) {
	expanded := ui.NewSignal(false)
	ui.DynamicOn(func() [4]bool {
		var primary [4]bool
		hosts, live := d.hosts.Get(), d.live.Get()
		for i, key := range hostOrder {
			primary[i] = connected(hosts[key])
			for _, r := range live {
				if r.host == key {
					primary[i] = true
					break
				}
			}
		}
		return primary
	}, func(primary [4]bool) {
		var other []int
		for i, k := range hostOrder {
			if primary[i] {
				pins.hosts[i] = d.hostCard(k)
			} else {
				other = append(other, i)
			}
		}
		if len(other) == 0 {
			return
		}
		all := len(other) == len(hostOrder)
		ui.Column().Style(node, s.BorderStyle(s.Dashed), s.Background(s.Palette.Surface.Alpha(.78)), s.Padding(0, 10)).Children(func() {
			ui.Row().Style(s.Gap(4), s.Padding(6, 0), s.Wrap(true)).Children(func() {
				if all {
					kit.Icon("link", 13).Style(s.TextColor(kit.TitleColor))
					ui.Text(d.T("hostDiscoveryTitle")).Style(strong, s.Grow(1), s.FontSize(12))
				} else {
					ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start), s.Gap(6), s.TextColor(secondary), s.Hover(s.TextColor(s.Palette.Accent)), feedback).
						Label(d.T("hostOtherToolsToggle")).Tooltip(d.T("hostOtherToolsHint")).OnClick(func() { expanded.Set(!expanded.Peek()) }).Children(func() {
						kit.Icon("plus", 12)
						ui.Text(d.T("hostOtherTools")).Style(line, s.FontSize(11))
						d.idleStatus(other)
					})
				}
				d.detection(all)
				if !all {
					d.arrow(expanded, "hostOtherToolsToggle", "hostOtherToolsToggle", 18)
				}
			})
			ui.Show(func() bool { return all || expanded.Get() }, func() {
				ui.Column().Style(reveal(260), s.Padding(6, 0, 9), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Gap(6)).Children(func() {
					for i, idx := range other {
						d.idleRow(hostOrder[idx], i, all)
					}
				})
			})
		})
	})
}

func (d *dashboard) detection(all bool) {
	tip := "hostCheckVersionsHint"
	if all {
		tip = "hostDiscoveryHint"
	}
	ui.ButtonBase().Style(s.Gap(4), s.Padding(2, 6), s.Radius(4), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Accent)), feedback).
		Disabled(func() bool { return d.checking() || d.hosts.Get() == nil && !d.failed.Get() }).Tooltip(d.T(tip)).OnClick(d.checkVersions).Children(func() {
		ui.Show(func() bool { return d.Busy("detect") || d.hosts.Get() == nil && !d.failed.Get() }, func() { kit.Spinner().Style(s.Width(10), s.Height(10)); ui.Text(d.T("hostStatusChecking")) }, func() { kit.Icon("rotate-cw", 10); ui.Text(d.T("hostCheckAction")) })
	})
	kit.IconButton("refresh-cw", d.T("commonRefresh"), d.refresh).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted)).Disabled(d.checking)
}

func (d *dashboard) idleStatus(other []int) {
	ui.Dynamic(func() {
		running := false
		for _, i := range other {
			h := d.hosts.Get()[hostOrder[i]]
			if h.HasUpdate {
				ui.Text(d.T("hostOtherToolsUpdate")).Style(badge(s.Palette.Warning), s.FontSize(9), s.Radius(10), s.SingleLine(true))
				return
			}
			running = running || h.IsRunning
		}
		if running {
			ui.Text(d.T("hostOtherToolsRunning")).Style(badge(s.Palette.Accent), s.FontSize(9), s.Radius(10), s.SingleLine(true))
			return
		}
		ui.Text(count(len(other))).Style(muted, mono, s.FontSize(10))
	})
}

func (d *dashboard) idleRow(k string, index int, all bool) {
	row := ui.Column().Style(s.Padding(6, 8), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Gap(6),
		s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().High.Alpha(.7)
			}
			return kit.Colors().Low.Alpha(.88)
		}),
		s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.6))), transition(150, fastOutSlowIn))
	if all {
		row.Style(s.Padding(8, 10))
	} else {
		row.Style(ui.LiveOpacity(enterValue(0, 1, 220, (index+1)*40)), ui.LivePose(ui.AnimatedPose{Y: enterValue(-6, 0, 220, (index+1)*40)}))
	}
	row.Children(func() {
		ui.Dynamic(func() {
			h, ok := d.hosts.Get()[k]
			h.Type = k
			checking := !ok && d.hosts.Get() == nil && !d.failed.Get()
			size := 20
			if all {
				size = 24
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(size), s.Height(size), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center), s.When(h.IsRunning, activeButton)).Children(func() { hostIcon(k, size/2+2) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Gap(6)).Children(func() { ui.Text(hostName(k)).Style(strong, s.FontSize(11.5)).Tooltip(hostName(k)); d.version(h) })
					ui.Row().Style(s.Gap(6), s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Children(func() {
						switch {
						case checking:
							kit.Spinner().Style(s.Width(9), s.Height(9))
							ui.Text(d.T("hostStatusChecking"))
						case !ok:
							ui.Text(d.T("commonUnknown"))
						case !h.IsInstalled:
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted))
							ui.Text(d.T("hostStatusNotInstalled"))
						case h.PassthroughActive:
							dot(s.Palette.Warning, 6)
							ui.Text(d.T("hostPassthroughRunningStatus")).Style(s.SingleLine(true), s.TextColor(s.Palette.Warning)).Tooltip(d.T("hostPassthroughTooltip"))
						case h.IsRunning:
							dot(s.Palette.Accent, 6)
							ui.Text(d.T("hostStatusRunning")+" · "+d.T("hostDirectLabel")).Style(s.SingleLine(true), s.TextColor(secondary))
						default:
							dot(s.Palette.TextMuted, 6)
							ui.Text(d.T("hostIdleReady"))
						}
					})
				})
				kit.IconButton("ellipsis", d.T("hostMoreBtn"), nil).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted)).Menu(func(m *ui.Menu) { d.hostMenu(m, h) }).Disabled(d.checking)
			})
			ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
				path := "hostConfigureLaunch"
				if k == model.HostTypeCLI {
					path = "hostConfigurePath"
				}
				hostButton(d.T("hostPathShortBtn"), func() { kit.Icon("folder-search", 10) }).Tooltip(d.T(path)).OnClick(func() { d.configure(h) })
				if h.IsInstalled && k != model.HostTypeCLI {
					d.processButtons(h)
				}
				kit.Spacer()
				switch {
				case checking:
					ui.Box().Style(s.Width(50), s.Height(20), s.Radius(6), s.Background(s.Palette.Border.Alpha(.45)))
				case !ok:
					hostButton(d.T("hostRefreshStatusMenu"), func() { kit.Icon("rotate-cw", 10) }).OnClick(d.refresh).Disabled(d.checking)
				case h.IsInstalled:
					d.proxyButton(h)
				default:
					key := "hostDownloadLink"
					if k == model.HostTypeCLI {
						key = "hostCliInstallManual"
					}
					hostButton(d.T(key), func() { kit.Icon("download", 10) }).OnClick(func() { d.openOfficial(k) })
				}
			})
		})
	})
}

func (d *dashboard) version(h model.HostDetailedStatus) {
	if h.Version != "" {
		ui.Text("v"+strings.TrimPrefix(d.display(h.Version), "v")).Style(muted, mono, s.FontSize(9.5), s.TextColor(secondary))
	}
	if h.HasUpdate && h.LatestVersion != "" {
		d.updateButton(h)
	}
}

func (d *dashboard) hostCard(k string) ui.Element {
	n := ui.NewMemo(func() int {
		total := 0
		for _, r := range d.live.Get() {
			if r.host == k {
				total++
			}
		}
		return total
	})
	card := ui.Column().Style(node, s.MinHeight(95), s.Padding(8, 10), s.Gap(6), s.Justify(s.SpaceBetween), transition(200, fastOutSlowIn),
		s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().High.Alpha(.84)
			}
			return kit.Colors().Low
		}),
		s.BorderColor(func() s.Color {
			h := d.hosts.Get()[k]
			if h.RestartRequired || h.LocalGeminiApiKeyActive {
				return s.Palette.Warning.Alpha(.6)
			}
			return s.Palette.Border.Alpha(.85)
		}),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: s.RGBA(15, 23, 42, .06)}), s.Hover(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Y: 4, Blur: 8, Spread: -1, Color: s.RGBA(15, 23, 42, .14)})))
	size := card.Size()
	card.Children(func() {
		ui.Dynamic(func() {
			h, ok := d.hosts.Get()[k]
			h.Type = k
			ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.Y(2), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.When(connected(h), activeButton), s.TextColor(s.Palette.Text)).Children(func() { hostIcon(k, 16) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
							ui.Text(func() string {
								if w := size.Get().Width; w > 0 && w < 300 {
									return d.hostShortName(k)
								}
								return hostName(k)
							}).Style(strong, s.FontSize(12.5), s.FontWeight(s.Bold)).Tooltip(hostName(k))
							if h.Version != "" {
								ui.Text("v"+strings.TrimPrefix(d.display(h.Version), "v")).Style(line, mono, s.FontSize(9.5), s.TextColor(secondary))
							}
						})
						d.hostState(h, ok)
					})
					ui.Row().Style(s.Gap(6), s.MinHeight(16)).Children(func() {
						ui.Text(func() string {
							if size.Get().Width < 300 {
								return ""
							}
							return d.T(hostInfo[k].subtitle)
						}).Style(muted, s.FontSize(9.5), s.Grow(1))
						if h.HasUpdate && h.LatestVersion != "" {
							d.updateButton(h)
						}
						if ok && h.IsInstalled {
							d.connection(h, n)
						}
					})
				})
			})
			if k == model.HostTypeApp && connected(h) && h.LocalGeminiApiKeyActive {
				ui.Row().Style(badge(s.Palette.Warning), s.Padding(6, 8), s.Gap(6), s.Radius(8), s.Align(s.Start)).Children(func() {
					kit.Icon("triangle-alert", 12)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.FontSize(10)).Children(func() {
						ui.Text(d.T("hostLocalApiKeyBannerTitle"))
						ui.Text(d.T("hostLocalApiKeyBannerDesc")).Style(s.FontWeight(s.Regular))
					})
					hostButton(d.T("hostLocalApiKeyClearBtn"), func() { kit.Icon("trash-2", 10) }).Style(s.TextColor(s.Palette.Warning), s.MaxWidth(s.Percent(40))).Disabled(d.checking).OnClick(func() { d.clearKey(k, nil) })
				})
			}
			d.hostActions(h, ok)
		})
	})
	return card
}

func (d *dashboard) hostState(h model.HostDetailedStatus, ok bool) {
	key, color := "hostStatusStopped", s.Palette.TextMuted
	switch {
	case !ok:
		key = "commonUnknown"
	case !h.IsInstalled:
		key = "hostStatusNotInstalled"
	case h.Type == model.HostTypeCLI:
		key = "hostReadyLabel"
	case h.IsRunning:
		key, color = "hostStatusRunning", s.Palette.Accent
	}
	ui.Row().Style(badge(color), s.Height(20), s.Radius(10), s.FontSize(9.5), s.MinWidth(0), s.MaxWidth(s.Percent(46))).Children(func() {
		if ok && h.IsInstalled {
			dot(color, 6)
		}
		text := func() string {
			if !ok && d.hosts.Get() == nil && !d.failed.Get() {
				return d.T("hostStatusChecking")
			}
			return d.T(key)
		}
		ui.Text(text).Style(s.SingleLine(true)).Tooltip(text)
	})
}
