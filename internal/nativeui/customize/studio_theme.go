package customize

import (
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const studioThemeKey = "theme-studio-save"

var (
	studioModes    = []string{"system", "light", "dark"}
	studioModeKeys = []string{"settingsThemeSystem", "settingsThemeLight", "settingsThemeDark"}
	studioSwatches = []struct{ id, key string }{
		{"white", "paletteWhite"}, {"red", "paletteRed"}, {"green", "paletteGreen"}, {"blue", "paletteBlue"},
	}
)

func studioPaletteID(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "red", "rose", "orange", "amber", "yellow":
		return "red"
	case "green", "emerald":
		return "green"
	case "blue", "ocean", "deep_ocean", "teal", "cyan", "purple", "dawn", "violet", "indigo":
		return "blue"
	default:
		return "white"
	}
}

func (g *gallery) loadStudioTheme() {
	svc := g.Svc
	if svc == nil {
		return
	}
	var mode, pal string
	g.Load("theme-studio-cfg", func() error {
		cfg := svc.GetConfig()
		mode = model.NormalizeThemeMode(cfg.ThemeMode)
		pal = studioPaletteID(cfg.ThemePalette)
		return nil
	}, func(err error) {
		if err != nil {
			return
		}
		g.studioMode.Set(mode)
		g.studioPalette.Set(pal)
	})
}

func (g *gallery) saveStudioTheme(mode, pal string) {
	prevMode, prevPal := g.studioMode.Peek(), g.studioPalette.Peek()
	if mode == "" {
		mode = prevMode
	}
	if pal == "" {
		pal = prevPal
	}
	mode, pal = model.NormalizeThemeMode(mode), studioPaletteID(pal)
	if mode == prevMode && pal == prevPal {
		return
	}
	g.studioMode.Set(mode)
	g.studioPalette.Set(pal)
	svc := g.Svc
	if svc == nil {
		return
	}
	g.Do(studioThemeKey, func() error {
		for range 2 {
			cfg := svc.GetConfig()
			cfg.ThemeMode = mode
			cfg.ThemePalette = pal
			err := svc.SaveConfig(cfg)
			if !errors.Is(err, service.ErrConfigConflict) {
				return err
			}
		}
		return service.ErrConfigConflict
	}, func() {
		g.loadStudioTheme()
	})
}

func studioPaletteKey(id string) string {
	for _, item := range studioSwatches {
		if item.id == id {
			return item.key
		}
	}
	return "paletteWhite"
}

func studioModeIcon(mode string) string {
	switch mode {
	case "light":
		return "sun"
	case "dark":
		return "moon"
	default:
		return "monitor"
	}
}

func studioModeKey(mode string) string {
	switch mode {
	case "light":
		return "settingsThemeLight"
	case "dark":
		return "settingsThemeDark"
	default:
		return "settingsThemeSystem"
	}
}

// 将 Studio 自身外观设置收进轻触发器 + 浮层，避免占满一整行垂直空间，同时保留实时色点与一键切换。
func (g *gallery) studioAppearanceButton() {
	open := g.studioOpen
	ui.Watch(g.batch.Get, func(batch, _ bool) {
		if batch && open.Peek() {
			open.Set(false)
		}
	})
	anchor := ui.ButtonBase().Label(g.T("settingsTheme")).Checked(open).Hidden(g.batch).
		Tooltip(func() string {
			return model.AppName + " · " + g.T(studioModeKey(g.studioMode.Get())) + " · " + g.T(studioPaletteKey(g.studioPalette.Get()))
		}).
		OnClick(func() { open.Set(!open.Peek()) }).
		Style(
			compactButton, s.Height(30), s.Padding(0, 8), s.Gap(5),
			s.BorderWidth(1), s.TextColor(s.Palette.Text),
			s.Dynamic(func() s.Attr {
				c := kit.Colors()
				if open.Get() {
					return s.Of(s.Background(c.Container), s.BorderColor(c.Primary), s.TextColor(c.OnContainer))
				}
				return s.Of(s.Background(c.Surface), s.BorderColor(c.Border.Alpha(.8)), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(c.Primary.Alpha(.55))))
			}),
		)
	anchor.Children(func() {
		ui.DynamicOn(g.studioPalette.Get, func(id string) {
			accent, bg := kit.PaletteSwatch(id)
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Size(11), s.Radius(6), s.BorderWidth(1), s.Background(bg), s.BorderColor(s.Palette.BorderStrong.Alpha(.45)))
				ui.Box().Style(s.Size(11), s.MarginLeft(-4), s.Radius(6), s.BorderWidth(1), s.Background(accent), s.BorderColor(func() s.Color { return kit.Colors().Surface }))
			})
		})
		ui.DynamicOn(g.studioMode.Get, func(mode string) {
			kit.Icon(studioModeIcon(mode), 12).Style(s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(func() string { return g.T(studioPaletteKey(g.studioPalette.Get())) }).Style(s.SingleLine(true))
		kit.Icon("chevron-down", 11).Style(s.TextColor(s.Palette.TextMuted), s.When(open, s.Rotate(180)), feedback)
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Label(model.AppName+" · "+g.T("settingsTheme")).Style(kit.PopupPanelStyle(), s.MinWidth(296), s.Padding(12), s.Gap(10))
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			kit.Icon("studio", 14).Style(s.TextColor(s.Palette.Accent))
			ui.Text(model.AppName+" · "+g.T("settingsTheme")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
		})
		g.studioModeSegments()
		g.studioPaletteRow()
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.5)))
		ui.SwitchBase(g.autoplay).Label(g.T("hostThemeAutoplay")).Group().
			Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Radius(8)).
			Tooltip(g.T("hostThemeAutoplayHint")).
			OnChange(func() {
				g.Prefs.ThemePreviewAutoplay = g.autoplay.Peek()
				g.SavePreferences()
			}).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				kit.Icon("play", 12).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(g.T("hostThemeAutoplay")).Style(s.FontSize(12), s.FontWeight(s.Medium))
			})
			kit.Spacer()
			kit.SwitchTrack(g.autoplay.Get)
		})
	}, ui.Placement{Align: s.Start, SwallowOutside: true})
}

func (g *gallery) studioModeSegments() {
	idx := ui.NewSignal(0)
	ui.Watch(g.studioMode.Get, func(mode, _ string) {
		for i, id := range studioModes {
			if id == mode {
				idx.Set(i)
				return
			}
		}
		idx.Set(2)
	})
	labels := make([]string, len(studioModeKeys))
	for i, key := range studioModeKeys {
		labels[i] = g.T(key)
	}
	bar := kit.Segmented(idx, labels...)
	bar.Label(g.T("settingsTheme")).Style(s.Padding(2), s.NoShrink(true)).Disabled(func() bool { return g.Busy(studioThemeKey) }).OnChange(func() {
		g.saveStudioTheme(studioModes[idx.Peek()], "")
	})
	icons := []string{"monitor", "sun", "moon"}
	for i, ic := range icons {
		bar.Choice(i).Style(s.Height(24), s.MinHeight(24), s.Padding(0, 9), s.Gap(5), s.FontSize(12)).Children(func() {
			kit.Icon(ic, 12).Style(s.Order(-1))
		})
	}
}

func (g *gallery) studioPaletteRow() {
	ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(6)).Children(func() {
		for _, item := range studioSwatches {
			name := g.T(item.key)
			accent, bg := kit.PaletteSwatch(item.id)
			picked := func() bool { return g.studioPalette.Get() == item.id }
			ui.ButtonBase().Label(name).Tooltip(g.T("settingsThemePalette")+" · "+name).Checked(picked).
				Disabled(func() bool { return g.Busy(studioThemeKey) }).
				OnClick(func() { g.saveStudioTheme("", item.id) }).
				Style(
					s.Height(30), s.Width(s.Fill), s.Padding(0, 10), s.Radius(8), s.Gap(6), s.Align(s.Center),
					s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
					s.BorderWidth(1), s.Cursor(s.CursorPointer), s.Pressed(s.Scale(.97)), feedback,
					s.Dynamic(func() s.Attr {
						c := kit.Colors()
						if picked() {
							return s.Of(s.Background(c.Container), s.BorderColor(c.Primary), s.TextColor(c.OnContainer), s.FontWeight(s.Semibold))
						}
						return s.Of(s.Background(c.Surface), s.BorderColor(c.Border.Alpha(.65)), s.Hover(s.BorderColor(c.Primary.Alpha(.65))))
					}),
				).Children(func() {
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Size(12), s.Radius(6), s.BorderWidth(1), s.Background(bg), s.BorderColor(s.Palette.BorderStrong.Alpha(.45)))
					ui.Box().Style(s.Size(12), s.MarginLeft(-4), s.Radius(6), s.BorderWidth(1), s.Background(accent), s.BorderColor(func() s.Color { return kit.Colors().Surface }))
				})
				ui.Text(name).Style(s.SingleLine(true))
			})
		}
	})
}
