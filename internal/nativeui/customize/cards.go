package customize

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	cardGrid   = s.Of(s.Columns(s.RepeatAutoFill(s.Fr(1).Min(308))), s.Gap(16), s.Width(s.Fill))
	emptyStyle = s.Of(s.Width(s.Fill), s.Radius(16), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border))
	cardStyle  = s.Of(s.Width(s.Fill), s.Background(func() s.Color { return kit.Colors().Surface }), s.Radius(16), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}),
		s.Hover(s.BorderColor(s.Palette.TextMuted.Alpha(.8)), s.Shadow(s.BoxShadow{Y: 2, Blur: 5, Color: s.RGBA(0, 0, 0, .10)})),
		ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Animation{Duration: 360 * time.Millisecond, Ease: standard}}))
)

// 网格也可能随父容器一起挂载。使用关键帧保证首批卡片和切页都按同一节奏进场。
func cardEnter(i int) s.Attr {
	progress := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: 210 * time.Millisecond, Value: 1, Ease: quick}}, ui.KeyframeOptions{Delay: time.Duration(min(11, i)) * 18 * time.Millisecond})
	return s.Of(ui.LiveOpacity(progress), ui.LivePose(func() s.Transform { return s.Transform{Y: 8 * (1 - progress.Get())} }))
}

func (g *gallery) showCard(c card, i int) {
	selected := func() bool { return g.batch.Get() && g.selection.Has(c.key()) }
	toggle := func() {
		if !g.busy() && c.selectable() {
			g.selection.Toggle(c.key())
		}
	}
	ui.Column().Group().PopoverMenu(func(m *ui.Menu) {
		if !g.batch.Peek() && !g.busy() {
			g.cardMenu(c, m)
		}
	}).Style(cardStyle, cardEnter(i),
		s.When(func() bool { return !g.batch.Get() && c.ActiveInHost }, s.BorderColor(s.Palette.Accent.Alpha(.55)), s.Hover(s.BorderColor(s.Palette.Accent))),
		s.When(selected, s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Accent.Alpha(.35)})),
		s.When(func() bool { return g.batch.Get() && !c.selectable() }, s.Opacity(.55))).Children(func() {
		g.cover(c)
		ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(10, 14)).Disabled(g.batch).Children(func() {
			if !g.Private && c.Description != "" {
				ui.Text(c.Description).Style(s.FontSize(12), s.MaxLines(2), s.LineHeight(1.625), s.TextColor(s.Palette.TextMuted)).Tooltip(c.Description)
			}
			ui.Column().Style(s.Grow(1), s.Gap(10), s.Justify(s.End)).Children(func() {
				g.authorRow(c)
				g.cardActions(c)
			})
		})
		ui.Show(g.batch, func() {
			ui.ButtonBase().Style(layer, s.Cursor(s.CursorPointer)).Label(g.Mask(c.title())).Checked(selected).Disabled(func() bool { return !c.selectable() || g.busy() }).OnClick(toggle)
		})
	})
}

func (g *gallery) cardActions(c card) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		if c.Source == community && c.remote != nil {
			tip := g.T("hostThemeDownloadsLabel")
			if n := c.remote.SizeBytes; n > 0 {
				switch {
				case n < 1024:
					tip += fmt.Sprintf(" · %d B", n)
				case n < 1<<20:
					tip += fmt.Sprintf(" · %.1f KB", float64(n)/1024)
				default:
					tip += fmt.Sprintf(" · %.1f MB", float64(n)/(1<<20))
				}
			}
			count := fmt.Sprint(c.remote.Downloads)
			row := ui.Row().Style(s.Grow(1), s.Width(40), s.Gap(4), s.Align(s.Center), s.TextColor(s.Palette.TextMuted)).Tooltip(tip)
			size := row.Size()
			row.Children(func() {
				kit.Icon("download", 12)
				ui.Text(func() string {
					if size.Get().Width < 104 {
						return count
					}
					return g.T("hostThemeDownloadsCount", "count", count, "rawCount", count)
				}).Style(s.FontSize(11.5), s.MaxLines(1))
			})
		} else {
			kit.IconButton("download", g.T("hostThemeExportArchive"), func() { g.export(c.Source, c.PackID) }).Style(s.Size(26)).Disabled(g.busy)
			if !g.Private && c.Directory != "" {
				kit.IconButton("folder-open", g.T("hostThemeRevealDir"), func() { g.reveal(c.Directory) }).Style(s.Size(26)).Disabled(g.busy)
			}
		}
		ui.Show(func() bool { _, ok := removable(c, g.local.Get().Packs); return ok }, func() {
			kit.IconButton("trash-2", g.T("hostThemeUninstall"), func() {
				if target, ok := removable(c, g.local.Peek().Packs); ok {
					g.remove(target)
				}
			}).Style(s.Size(26), s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.08)))).Disabled(g.busy)
		})
		if c.Source != community {
			kit.Spacer()
		}
		outline("sliders-horizontal", g.T("hostThemePreviewBtn"), func() { g.open(c) }).Disabled(g.busy)
		switch {
		case c.HasUpdate:
			primary("circle-arrow-up", g.installText(c), func() { g.install(c) }).Disabled(g.busy)
		case c.installedID() == "":
			primary("", g.installText(c), func() { g.install(c) }).Disabled(g.busy)
		default:
			apply := func() {
				if c.HasLight != c.HasDark {
					g.activate(c, "")
					return
				}
				g.apply.Set(&c)
			}
			var button ui.Element
			if c.ActiveInHost {
				button = action("check", g.T(c.activeKey()), apply).Checked(true).Label(g.T("hostThemeApplyBtn"))
			} else {
				button = primary("zap", g.T("hostThemeApplyBtn"), apply)
			}
			if c.HasLight == c.HasDark {
				g.modeMenu(button, c)
			}
			button.Disabled(g.busy)
		}
	})
}

func (g *gallery) invite(i int) {
	ui.Column().Style(emptyStyle, cardEnter(i), s.Gap(16), s.Padding(20), s.Background(func() s.Color { return kit.Colors().Low.Alpha(.45) }), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.6))), feedback).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(.13)), s.TextColor(s.Palette.Accent)).Children(func() { kit.Icon("sparkles", 17) })
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(g.T("hostThemeSubmitCardTitle")).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			kit.Muted(g.T("hostThemeSubmitCardDesc"))
		})
		kit.Spacer()
		kit.Toolbar(func() {
			primary("arrow-up-right", g.T("hostThemeSubmitCardAction"), g.submit)
			outline("star", g.T("hostThemeRepoStarAction"), func() { g.link(cmp.Or(g.cloud.Peek().Repository, model.ThemesRepositoryURL)) })
			outline("plus", g.T("hostThemeCreateBtn"), g.create).Disabled(g.busy)
		})
	})
}

type coverColors struct{ bg, fg, surface, primary, tint, ink, edge s.Color }

func coverPalette(c card) coverColors {
	var palette model.ThemePreviewPalette
	for _, v := range c.Themes {
		if palette.Background == "" || v.Mode == "light" {
			palette = v.Preview
		}
		if c.CoverBackground != "" && strings.EqualFold(v.Preview.Background, c.CoverBackground) {
			palette = v.Preview
			break
		}
	}
	bg := colorOr(cmp.Or(c.CoverBackground, palette.Background), s.Hex("#0d111a"))
	fg, tint, ink, edge := s.Hex("#f8fafc"), s.RGBA(0, 0, 0, .35), s.RGBA(255, 255, 255, .92), s.RGBA(255, 255, 255, .3)
	if luminance(bg) > .45 {
		fg, tint, ink, edge = s.Hex("#0f172a"), s.RGBA(255, 255, 255, .72), s.Hex("#334155"), s.RGBA(0, 0, 0, .15)
	}
	return coverColors{bg, colorOr(palette.Foreground, fg), colorOr(palette.Surface, s.Hex("#151b29")), colorOr(palette.Primary, s.Hex("#38bdf8")), tint, ink, edge}
}

func (g *gallery) cover(c card) {
	p := coverPalette(c)
	box := ui.Column().Style(s.Height(176), s.NoShrink(true), s.Width(s.Fill), s.Background(p.bg), s.Overflow(s.Clip), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.55)))
	pic := g.thumbnail(c)
	if pic == nil && c.Source == community && c.HasWallpaper {
		pic = g.visibleCover(box, c)
	}
	box.Children(func() {
		paletteCover(p)
		if pic != nil {
			ui.Show(func() bool { return pic.Get() != nil }, func() {
				ui.Box().Style(layer, s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}})).Children(func() {
					ui.Image(pic).Fit(ui.Cover).ObjectPosition(.5, 0).Style(layer, s.Origin(.5, .35), s.GroupHover(s.Scale(1.035)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 560 * time.Millisecond, Ease: standard}}))
				})
			})
		}
		ui.Box().Style(layer, ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: p.bg.Alpha(0)}, {At: .46, Color: p.bg.Alpha(0)}, {At: .66, Color: p.bg.Alpha(.36)}, {At: .84, Color: p.bg.Alpha(.86)}, {At: 1, Color: p.bg},
		}}))
		ui.ButtonBase().Style(layer).Label(g.Mask(c.title()) + " · " + g.T("hostThemePreviewBtn")).Disabled(func() bool { return g.batch.Get() || g.busy() }).OnClick(func() { g.open(c) })
		ui.Row().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(10), s.Left(12), s.Right(12), s.Gap(6), s.Align(s.Center)).Children(func() { g.badges(c, p) })
		ui.Row().Style(s.Position(s.Absolute), s.Left(16), s.Right(16), s.Bottom(12), s.Align(s.End), s.Gap(12), s.TextColor(p.fg)).Children(func() { g.footer(c, p) })
	})
}

func (g *gallery) badges(c card, p coverColors) {
	badge := func(icon, key string, bg, fg s.Color) ui.Element {
		return ui.Row().Style(s.Align(s.Center), s.Padding(2, 8), s.Gap(4), s.FontWeight(s.Medium), s.FontSize(10.5), s.Height(20), s.Radius(12), s.Background(bg), s.TextColor(fg)).Children(func() {
			if icon != "" {
				kit.Icon(icon, 10)
			}
			ui.Text(g.T(key)).Style(s.SingleLine(true))
		})
	}
	white := s.Hex("#ffffff")
	ui.Show(g.batch, func() {
		selected := func() bool { return g.selection.Has(c.key()) }
		ui.Box().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.BorderWidth(1), s.BorderColor(white.Alpha(.8)), s.Background(s.RGBA(0, 0, 0, .35)), s.TextColor(white), s.When(selected, s.Background(s.Palette.Accent), s.BorderWidth(0))).Children(func() { ui.Show(selected, func() { kit.Icon("check", 13) }) })
	}, func() {
		if c.isNew(time.Now()) {
			badge("sparkles", "hostThemeBadgeNew", s.Hex("#0d9488").Alpha(.92), white)
		}
		if c.remote != nil && c.remote.HasComposerPet {
			badge("ghost", "hostThemeBadgePet", p.tint, p.ink)
		}
	})
	kit.Spacer()
	switch {
	case c.HasUpdate:
		badge("circle-arrow-up", "hostThemeUpdateBadge", s.Hex("#f59e0b").Alpha(.95), white).Tooltip(strings.Trim(c.InstalledVersion+" → "+c.Version, " →"))
	case c.ActiveInHost:
		badge("check", "hostThemeActiveBadge", s.Palette.Accent.Alpha(.95), white).Tooltip(g.T(c.activeKey()))
	case c.InstalledInApp:
		badge("check", "hostThemeInstalledBadge", s.Hex("#059669").Alpha(.9), white)
	}
	if c.HasLight != c.HasDark {
		key := "hostThemeModeDark"
		if c.HasLight {
			key = "hostThemeModeLight"
		}
		badge("", key, p.tint, p.ink)
	}
}

func (g *gallery) footer(c card, p coverColors) {
	ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(g.Mask(c.title())).Style(s.MaxLines(1), s.FontSize(15), s.FontWeight(s.Semibold), s.LetterSpacing(-.35)).Tooltip(g.Mask(c.title()))
			if v := strings.TrimLeft(strings.TrimSpace(c.Version), "vV"); v != "" {
				ui.Text("v"+v).Style(s.NoShrink(true), s.FontSize(10), s.Padding(2, 6), s.Radius(6), s.Background(p.tint), s.TextColor(p.ink))
			}
			if c.remote != nil {
				if ts, err := time.Parse(time.RFC3339, cmp.Or(c.remote.UpdatedAt, c.remote.PublishedAt)); err == nil {
					day := ts.Local().Format(time.DateOnly)
					ui.Text(day).Style(s.FontSize(10), s.NoShrink(true), s.Opacity(.7)).Tooltip(g.T("hostThemeUpdatedAtTooltip", "date", day))
				}
			}
		})
		if g.Private {
			return
		}
		id, url := cmp.Or(c.UID, c.PackID), cmp.Or(c.Homepage, c.Repository)
		link := ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Opacity(.75), s.Hover(s.Opacity(1)), s.AlignSelf(s.Start), s.MaxWidth(s.Fill))
		if url != "" {
			link.Label(g.T("hostThemeOpenThemeRepo")).Disabled(g.batch).OnClick(func() { g.link(url) })
		}
		link.Children(func() {
			ui.Text(id).Style(s.FontSize(10.5), s.MaxLines(1))
			if url != "" {
				kit.Icon("arrow-up-right", 10)
			}
		})
	})
	ui.Row().Style(s.NoShrink(true), s.Gap(4), s.Radius(12), s.Padding(4, 8), s.Background(p.tint), s.BorderWidth(1), s.BorderColor(p.edge.Alpha(.12))).Children(func() {
		for _, col := range []s.Color{p.bg, p.surface, p.primary, p.fg} {
			ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(col), s.BorderWidth(1), s.BorderColor(p.edge))
		}
	})
}
