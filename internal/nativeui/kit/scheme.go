package kit

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var paletteKey = ui.NewThemeKey[Scheme]()

func paletteName(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "green", "emerald":
		return "green"
	case "red", "rose", "orange", "amber", "yellow":
		return "red"
	case "purple", "dawn", "violet", "indigo", "blue", "ocean", "deep_ocean", "teal", "cyan":
		return "blue"
	default:
		return "white"
	}
}

func Colors() Scheme {
	t := ui.Current().Theme()
	if scheme, ok := paletteKey.Lookup(t); ok {
		return scheme
	}
	scheme := schemes["white"][0]
	if t.Dark {
		scheme = schemes["white"][1]
	}
	scheme.Background, scheme.Surface, scheme.Border = t.Background, t.Surface, t.Border
	scheme.Card, scheme.Low, scheme.High = t.Surface, t.Surface, t.SurfaceHover
	scheme.Primary, scheme.OnContainer, scheme.Container = t.Accent, t.Accent, t.Surface.Mix(t.Accent, .16)
	return scheme
}

func TitleColor() s.Color {
	t := ui.Current().Theme()
	if t.Dark {
		return t.Accent
	}
	return Colors().OnContainer
}

func theme(base *ui.Theme, palette Scheme, prefs ui.Preferences) *ui.Theme {
	accent := palette.Primary
	if base.Dark {
		switch palette.Primary {
		case s.Hex("#047857"):
			accent = s.Hex("#34d399")
		case s.Hex("#be123c"):
			accent = s.Hex("#fb7185")
		default:
			accent = s.Hex("#38bdf8")
		}
	}
	t := paletteKey.With(base.WithPreferences(prefs).WithAccent(accent), palette)
	t.Background = palette.Background
	t.Surface, t.SurfaceHover, t.SurfacePressed = palette.Card, palette.High, palette.Highest
	t.Border, t.Danger = palette.Border, palette.Error
	t.Text, t.TextMuted = s.Hex("#0f172a"), s.Hex("#4b5b70")
	if t.Dark {
		t.Text, t.TextMuted = s.Hex("#f8fafc"), s.Hex("#98a8bd")
	}
	t.Radius = 8
	t.Spacing = 3.5
	t.Font = loadFont()
	t.TooltipDelay = 420 * time.Millisecond
	t.Scrollbar = s.Transparent
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 0.01, ThumbWidth: 0.01,
		Track: s.Transparent, Thumb: s.Transparent, Hover: s.Transparent, Active: s.Transparent,
	}
	return t
}

func ApplyTheme(cfg model.AppConfig) {
	c := ui.Current()
	scheme := schemes[paletteName(cfg.ThemePalette)]
	prefs := c.Preferences()
	light, dark := theme(ui.LightTheme(), scheme[0], prefs), theme(ui.DarkTheme(), scheme[1], prefs)
	switch model.NormalizeThemeMode(cfg.ThemeMode) {
	case "light":
		c.SetTheme(light)
	case "dark":
		c.SetTheme(dark)
	default:
		c.SetThemes(light, dark)
	}
	if cfg.ReduceMotion {
		c.SetMotion(ui.MotionReduced)
	} else {
		c.SetMotion(ui.MotionSystem)
	}
}

// Ambient 与旧版 studio-ambient-background / studio-ambient-glows 的角度和色标一致。
func Ambient() {
	ui.Dynamic(func() {
		t := ui.Current().Theme()
		c, ok := paletteKey.Lookup(t)
		if !ok || !AmbientEnabled() || !t.Dark && c.Background == s.Hex("#fff") {
			return
		}
		bg := c.Background
		stops := []ui.GradientStop{{Color: bg}, {At: .2, Color: bg}, {At: .5, Color: c.Container.Alpha(.30)}, {At: .8, Color: c.SecondaryContainer.Alpha(.35)}, {At: 1, Color: bg}}
		primary, mid, top, corner := float32(.12), float32(.04), float32(.08), float32(.04)
		if t.Dark {
			stops = []ui.GradientStop{{Color: c.Surface}, {At: .3, Color: c.Low}, {At: .7, Color: c.Card}, {At: 1, Color: c.Surface}}
			primary, mid, top, corner = .14, .05, .10, .08
		}
		layer := s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill))
		ui.Box().IgnoreInput(true).AccessHidden(true).Style(layer, ui.GradientFill(ui.LinearGradient{Angle: 135, Stops: stops}))
		glow := func(x, y float32, stops ...ui.GradientStop) {
			ui.Box().IgnoreInput(true).AccessHidden(true).Style(layer, ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: x, Y: y}, Stops: stops}))
		}
		glow(.06, .92, ui.GradientStop{Color: c.Secondary.Alpha(corner)}, ui.GradientStop{At: .6, Color: s.Transparent})
		glow(.40, .05, ui.GradientStop{Color: c.Tertiary.Alpha(top)}, ui.GradientStop{At: .65, Color: s.Transparent})
		glow(.92, .08, ui.GradientStop{Color: c.Primary.Alpha(primary)}, ui.GradientStop{At: .4, Color: c.Primary.Alpha(mid)}, ui.GradientStop{At: .7, Color: s.Transparent})
	})
}
