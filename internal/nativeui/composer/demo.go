package composer

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 页面示例与宿主隔离。示例的星形按钮只切换译文，放大入口保留真实用量和需确认的模型试用。
type example struct {
	*controller
	spot                        *ui.Signal[int]
	collapsed, folded, polished *ui.Signal[bool]
}

var (
	micro     = s.Of(s.FontSize(10.5), s.FontWeight(s.Medium), s.LineHeight(1.45))
	demoLine  = s.Of(s.Align(s.Center), s.Gap(6), s.Wrap(true), micro)
	demoMuted = s.Of(micro, s.TextColor(s.Palette.TextMuted))
	demoIcon  = s.Of(s.Width(20), s.Height(20), s.Radius(5), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Scale(.97)), focusRing, feedback)
)

func (c *controller) demo() {
	e := example{c, ui.NewSignal(0), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)}
	ui.Column().Style(outline, s.Width(s.Fill), s.Radius(16), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Background(func() s.Color { return low().Alpha(.6) }), s.Padding(10, 14), s.Gap(10)).Children(func() {
		e.header()
		ui.Show(func() bool { return !e.collapsed.Get() }, func() {
			showSide := func() bool { cfg := c.config(); return !cfg.HidePoolQuota && visible(cfg.EffectivePoolSidebar()) }
			ui.Box().Style(s.Width(s.Fill), s.Gap(10), s.Columns(func() s.TrackList {
				if showSide() && ui.Current().Size().Get().Width >= 1024 && (c.width.Get().Width == 0 || c.width.Get().Width >= 780) {
					return s.Tracks(s.Fixed(224), s.Fr(1))
				}
				return s.Repeat(1, s.Fr(1))
			})).Children(func() {
				ui.Show(showSide, e.sidebar)
				ui.Column().Style(card, s.Padding(14, 10, 6, 10), s.Gap(8)).Children(func() {
					ui.DynamicOn(e.folded.Get, func(fold bool) {
						if fold {
							ui.Row().Style(s.Justify(s.End)).Children(func() {
								ui.ButtonBase().Label(c.T("composerHudPreviewExpand")).Style(demoIcon, outline, s.Background(low)).OnClick(func() { e.folded.Set(false) }).Children(func() { kit.Icon("chevron-up", 11) })
							})
						} else {
							e.top()
						}
					})
					e.prompt()
					e.bottom()
				})
			})
		})
	})
}

func (e example) header() {
	ui.Row().Style(kit.ToolbarStyle, s.Justify(s.SpaceBetween)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Row().Style(demoLine, s.Wrap(false), s.Gap(4), s.Padding(2, 8), s.Radius(99), s.Background(func() s.Color { return kit.Colors().Container }), s.TextColor(func() s.Color { return kit.Colors().OnContainer }), s.FontWeight(s.Semibold)).Children(func() {
				kit.Icon("sparkles", 11)
				ui.Text(e.T("composerHudPreviewBadge"))
			})
			ui.Text(e.T("composerHudPreviewHint")).Style(hintStyle)
		})
		ui.Row().Style(demoLine, s.Gap(4)).Children(func() {
			ui.Show(func() bool { return !e.collapsed.Get() }, func() {
				for i, key := range []string{"composerHudPreviewSpotAll", "composerHudPreviewSpotQuota", "composerHudPreviewSpotUsage", "composerHudPreviewSpotPerf", "composerHudPreviewSpotPolish"} {
					pick := func() bool { return e.spot.Get() == i }
					ui.ButtonBase().Label(e.T(key)).Checked(pick).Style(outlined, s.Radius(99), s.Height(22), s.FontWeight(s.Medium), s.Background(surface), s.TextColor(secondary),
						s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.60)), s.TextColor(s.Palette.Text)),
						s.Dynamic(func() s.Attr { return s.Checked(s.Background(primary()), s.BorderColor(primary()), s.TextColor(white)) })).OnClick(func() {
						e.spot.Set(i)
						if i == 4 || i == 0 {
							e.polished.Set(i == 4)
						}
					}).Children(func() { ui.Text(e.T(key)) })
				}
			})
			title := func() string {
				if e.collapsed.Get() {
					return e.T("composerHudPreviewExpand")
				}
				return e.T("composerHudPreviewCollapse")
			}
			ui.ButtonBase().Label(title).Style(textButton, s.Height(22), s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Medium), s.Radius(99), s.Gap(2), s.Hover(s.TextColor(s.Palette.Text))).OnClick(func() { e.collapsed.Set(!e.collapsed.Peek()) }).Children(func() {
				ui.Text(title)
				kit.Icon("chevron-up", 12).Style(s.When(e.collapsed, s.Rotate(180)), feedback)
			})
			kit.IconButton("maximize-2", e.T("composerHudPreviewBadge")+" · "+e.T("navActivity"), func() { e.dialog.Set("preview") }).Style(demoIcon).Disabled(func() bool { return e.prefs.Get() == nil || e.saving() })
		})
	})
}

func (e example) zone(first, last int, body func()) ui.Element {
	return ui.Box().Style(outline, s.BorderStyle(s.Dashed), s.Radius(12), s.BorderColor(s.Palette.Accent.Alpha(.55)), s.Background(s.Palette.Accent.Alpha(.03)),
		transition(200, standard), s.When(func() bool { idx := e.spot.Get(); return idx >= first && idx <= last }, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.06)), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Accent.Alpha(.12)})),
		s.When(func() bool {
			idx := e.spot.Get()
			return idx != 0 && (idx >= 3 && first == 1 || first == 3 && idx < first)
		}, s.Opacity(.45), s.Background(s.Transparent), s.BorderColor(s.Palette.Border.Alpha(.45)))).Children(body)
}

func (e example) tag(key string, right bool) {
	ui.Text(e.T(key)).Style(pillStyle, s.Position(s.Absolute), s.Top(-10), s.When(!right, s.Left(10)), s.When(right, s.Right(8)), s.Padding(0, 6), s.FontSize(9.5), s.LineHeight(1.68), s.FontWeight(s.Semibold), s.Background(surface), s.TextColor(kit.TitleColor), s.BorderColor(s.Palette.Accent.Alpha(.35))).IgnoreInput(true)
}

func (e example) highlight(idx, dim int) s.Attr {
	return s.Of(feedback, s.When(func() bool { return e.spot.Get() == idx }, s.Radius(6), s.Background(s.Palette.Accent.Alpha(.10)), s.Shadow(s.BoxShadow{Spread: 1.5, Color: s.Palette.Accent.Alpha(.70)})), s.When(func() bool { return e.spot.Get() == dim }, s.Opacity(.5)))
}

func (e example) top() {
	e.zone(1, 2, func() {
		e.tag("composerHudPreviewTopTag", false)
		ui.Row().Style(demoLine, s.Justify(s.SpaceBetween), s.GapX(12), s.Padding(0, 4)).Children(func() {
			ui.Row().Style(demoLine, e.highlight(1, 2), s.Padding(2, 0)).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Hex("#94a3b8cc")))
				ui.Text(e.T("composerHudPreviewStatusIdle") + "  ·").Style(demoMuted)
				ui.Text(e.T("composerHudPreviewStrategy")).Style(s.TextColor(kit.TitleColor))
				ui.Text("·").Style(demoMuted)
				kit.Icon("arrow-left-right", 11).Style(s.TextColor(kit.TitleColor))
				ui.Text(e.Mask("studio.demo@gmail.com")).Style(s.Font("monospace"), s.FontWeight(s.Semibold))
				ui.Text("›").Style(demoMuted)
				ui.Text("gemini-4-neon-xhigh").Style(s.Font("monospace"), s.TextColor(kit.TitleColor), s.Background(s.Palette.Accent.Alpha(.11)), s.Radius(6), s.Padding(2, 6))
			})
			ui.Row().Style(demoLine).Children(func() {
				ui.Row().Style(demoLine, e.highlight(1, 2), s.Padding(2, 4)).Children(func() {
					ui.Text(e.T("composerHudPreviewQuotaFiveHour")).Style(s.TextColor(warning), s.FontWeight(s.Semibold))
					ui.Text("·").Style(demoMuted)
					ui.Text(e.T("composerHudPreviewQuotaWeekly")).Style(s.TextColor(success), s.FontWeight(s.Semibold))
				})
				separator()
				kit.Icon("eye", 12).Style(s.TextColor(s.Palette.TextMuted))
				ui.ButtonBase().Label(e.T("composerHudPreviewCollapse")).Style(demoIcon, s.Width(16), s.Height(16)).OnClick(func() { e.folded.Set(true) }).Children(func() { kit.Icon("chevron-down", 12) })
			})
		})
		ui.Row().Style(demoLine, s.Justify(s.SpaceBetween), s.GapX(12), s.Padding(2, 4), e.highlight(2, 1)).Children(func() {
			ui.Row().Style(demoLine, s.GapX(10)).Children(func() {
				metric(e.T("composerHudPreviewInputLabel"), "386K", s.Palette.Text)
				metric(e.T("composerHudPreviewOutputLabel"), "1.2K", s.Palette.Text)
				metric(e.T("composerHudPreviewCacheLabel"), "96%·370K", success)
				separator()
				metric(e.T("composerHudPreviewSpeedLabel"), "≈218 t/s", s.Palette.Text)
			})
			ui.Row().Style(demoLine).Children(func() {
				ui.Text("12.4M").Tooltip(e.T("composerHudPreviewUsageLabel"))
				ui.Text("·").Style(demoMuted)
				ui.Text("$4.28").Style(s.FontWeight(s.Semibold)).Tooltip(e.T("composerHudPreviewCostLabel"))
				separator()
				ui.Text(e.T("composerHudPreviewTurnsSummary")).Style(s.TextColor(secondary))
			})
		})
	}).Style(s.Direction(s.Vertical), s.Padding(8, 12), s.Gap(4), s.Width(s.Fill))
}

func metric(key, value string, color s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() { ui.Text(key).Style(demoMuted); ui.Text(value).Style(s.TextColor(color)) })
}

func (e example) prompt() {
	ui.Row().Style(s.Padding(10, 14, 0, 14), s.Gap(8), s.Align(s.Start), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
		ui.Row().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Align(s.Center)).Children(func() {
			ui.Text(func() string {
				if e.polished.Get() {
					return e.T("composerHudPreviewPolishedPrompt")
				}
				return e.T("composerHudPreviewDraftPrompt")
			}).Style(s.FontSize(12.5), s.LineHeight(1.625), s.MinWidth(0))
			ui.Box().Style(s.Width(1.5), s.Height(14), s.Background(s.Palette.Accent.Alpha(.8)))
		})
		ui.Show(e.polished.Get, func() {
			ui.Row().Style(demoLine, s.Padding(2, 8), s.Radius(99), s.Background(success.Alpha(.12)), s.TextColor(success)).Children(func() { kit.Icon("sparkles", 10); ui.Text(e.T("composerHudPreviewPolishedTag")) })
		})
	})
}

func (e example) bottom() {
	ui.Row().Style(kit.ToolbarStyle, s.Padding(12, 10, 8, 10), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Row().Style(demoLine, s.TextColor(s.Palette.TextMuted), s.Opacity(.75)).Children(func() {
			kit.Icon("plus", 14)
			kit.Icon("sparkles", 11)
			ui.Text("Gemini Neon Extra High").Style(s.FontSize(11.5))
			kit.Icon("chevron-down", 11)
		})
		ui.Row().Style(demoLine, s.Gap(8)).Children(func() {
			e.zone(3, 4, func() {
				e.tag("composerHudPreviewBottomTag", true)
				ui.Row().Style(demoLine, s.Gap(8), s.Padding(2, 4), e.highlight(3, 4)).Children(func() {
					metric(e.T("composerHudPreviewTtftLabel"), "1.42 s", s.Palette.Text)
					metric(e.T("composerHudPreviewDurationLabel"), "8.65 s", s.Palette.Text)
					metric(e.T("composerHudPreviewSpeedLabel"), "≈191 t/s", s.Palette.Text)
					separator()
					ui.Row().Style(demoLine, s.Gap(4), s.Wrap(false), s.NoShrink(true)).Children(func() {
						ui.Box().Style(s.Width(14), s.Height(14)).Draw(contextRing)
						ui.Text("75%")
						ui.Text("· 386K/512K").Style(demoMuted)
					})
				})
				separator()
				tip := e.T("composerHudPreviewPolishBtnTitle")
				ui.ButtonBase().Label(tip).Tooltip(tip).Checked(e.polished).Style(demoIcon, s.Width(24), s.Height(24), s.TextColor(kit.TitleColor),
					s.Hover(s.Background(s.Palette.Accent.Alpha(.14))), s.When(func() bool { return !e.polished.Get() && e.spot.Get() == 4 }, s.Shadow(s.BoxShadow{Spread: 1.5, Color: s.Palette.Accent})),
					s.Dynamic(func() s.Attr { return s.Checked(s.Background(primary()), s.TextColor(white), fineShadow) })).OnClick(func() {
					e.spot.Set(4)
					e.polished.Set(!e.polished.Peek())
				}).Children(func() { kit.Icon("sparkles", 13) })
			}).Style(demoLine, s.Direction(s.Horizontal), s.Padding(4, 8))
			ui.Show(func() bool { return e.width.Get().Width >= 576 }, func() {
				ui.Row().Style(demoLine, s.TextColor(s.Palette.TextMuted), s.Opacity(.7)).Children(func() {
					kit.Icon("shield", 12)
					ui.Text(e.T("composerHudPreviewModeFast"))
					kit.Icon("chevron-down", 10)
					kit.Icon("mic", 13)
					ui.Box().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(12), s.Background(primary)).Children(func() { kit.Icon("arrow-right", 13).Style(s.TextColor(white)) })
				})
			})
		})
	})
}

func contextRing(p *ui.Painter, r ui.Rect) {
	var ring, progress ui.Path
	ring.Circle(r.X+7, r.Y+7, 4.8)
	p.StrokePath(&ring, 1.75, s.Palette.Text.Alpha(.18))
	progress.MoveTo(r.X+7, r.Y+2.2)
	for i := 1; i <= 24; i++ {
		a := float64(i) * math.Pi / 16
		progress.LineTo(r.X+7+4.8*float32(math.Sin(a)), r.Y+7-4.8*float32(math.Cos(a)))
	}
	p.StrokePath(&progress, 1.75, s.Hex("#d97706"))
}

func (e example) sidebar() {
	e.zone(1, 1, func() {
		e.tag("composerHudPoolSidebarShort", false)
		sidebarLines(64, 112)
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.DynamicOn(func() model.ComposerHUDSidebarConfig { return e.config().EffectivePoolSidebar() }, func(v model.ComposerHUDSidebarConfig) {
				e.demoQuota(v, nil).Style(s.When(func() bool { return e.spot.Get() == 1 }, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.07))))
			})
			e.sidebarFoot()
		})
	}).Style(s.Direction(s.Vertical), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(8))
}
