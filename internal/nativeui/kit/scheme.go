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
	if details, ok := windowDetails.Lookup(t); ok {
		return details.title
	}
	if t.Dark {
		return t.Accent
	}
	return Colors().OnContainer
}

// PrimaryInk 取实心主色上的文字和图标色，优先保留主题包提供的前景色。
func PrimaryInk() s.Color {
	return primaryInk(ui.Current().Theme(), Colors().Primary)
}

func primaryInk(t *ui.Theme, fill s.Color) s.Color {
	if fill == t.Accent {
		return t.AccentText
	}
	return primaryText(fill, "")
}

// 浅色蓝底上的白字需要再深一阶。图标、连线和选中态保留原本的强调色。
func primaryButtonColors(t *ui.Theme, fill s.Color) (s.Color, s.Color) {
	if _, custom := windowDetails.Lookup(t); !custom && !t.Dark && fill == skyBlue {
		return fill.Mix(s.Hex("#000"), .12), s.Hex("#fff")
	}
	return fill, primaryInk(t, fill)
}

// PrimarySolidColors 返回实心主色填充和对应的可读前景色（浅色默认天蓝自动压暗配白字）。
func PrimarySolidColors() (s.Color, s.Color) {
	return primaryButtonColors(ui.Current().Theme(), Colors().Primary)
}

// PrimarySolidStyle 返回静态实心主色徽章/标识的底色、边框与前景色。
func PrimarySolidStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		fill, ink := PrimarySolidColors()
		return s.Of(s.Background(fill), s.BorderColor(fill), s.TextColor(ink))
	})
}

// PrimaryCheckedStyle 返回实心主色选中态样式，确保选中且悬停时仍保持高对比度。
func PrimaryCheckedStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		fill, ink := PrimarySolidColors()
		return s.Checked(s.Background(fill), s.BorderColor(fill), s.TextColor(ink))
	})
}

func PrimaryFillStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		return buttonFill(PrimarySolidColors())
	})
}

// 强调标签的底和边框跟随强调色，小字使用标题色。
func StatusTone(tone s.Color) s.Attr {
	text := s.TextColor(tone)
	if tone == s.Palette.Accent {
		text = s.TextColor(TitleColor)
	}
	return s.Of(text, s.Background(tone.Alpha(.09)), s.BorderColor(tone.Alpha(.30)))
}

// Brightness 返回 sRGB 相对亮度 [0, 1]，用于对比度与明暗前景判定。
func Brightness(c s.Color) float64 { return luminance(c) }

// Tonal 返回基于当前主题卡片与语义色混色的柔和强调容器样式。
func Tonal(tone s.Color) s.Attr {
	return s.Dynamic(func() s.Attr {
		t := ui.Current().Theme()
		alpha, border := float32(0.10), float32(0.28)
		if t.Dark {
			alpha, border = 0.16, 0.36
		}
		return s.Of(s.Background(tone.Alpha(alpha)), s.BorderColor(tone.Alpha(border)))
	})
}

// 危险操作与主题主色区分开。深色模式在 OKLCH 空间降明度并保彩度，避免与暗底混色发黑发灰。
func DangerFillStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		t := ui.Current().Theme()
		fill := t.Danger
		if t.Dark {
			fill = darkDangerFill(fill)
		}
		return buttonFill(fill, primaryText(fill, ""))
	})
}

func darkDangerFill(fill s.Color) s.Color {
	l, c, h := toOKLCH(fill)
	if c >= .04 {
		c = min(.19, max(c, .165))
	}
	return fromOKLCH(min(l, .535), c, h)
}

func colorContrast(a, b s.Color) float64 {
	x, y := luminance(a)+.05, luminance(b)+.05
	return max(x, y) / min(x, y)
}

func buttonFill(fill, ink s.Color) s.Attr {
	hover := fill.Mix(s.Hex("#fff"), .06)
	pressed := fill.Mix(s.Hex("#000"), .08)
	if luminance(ink) < .5 {
		hover = fill.Mix(s.Hex("#000"), .06)
		pressed = fill.Mix(s.Hex("#000"), .12)
		if colorContrast(hover, ink) < 4.5 {
			hover = fill.Mix(s.Hex("#fff"), .08)
		}
		if colorContrast(pressed, ink) < 4.5 {
			pressed = fill.Mix(s.Hex("#fff"), .14)
		}
	} else if colorContrast(hover, ink) < 4.5 {
		hover = fill.Mix(s.Hex("#000"), .08)
	}
	// 显式在 Hover/Pressed 中固定前景色，防止外层或基础样式的 Hover(TextColor) 污染文字。
	return s.Of(s.Background(fill), s.BorderColor(fill), s.TextColor(ink),
		s.Hover(s.Background(hover), s.BorderColor(hover), s.TextColor(ink)),
		s.Pressed(s.Background(pressed), s.BorderColor(pressed), s.TextColor(ink)))
}

func baseTheme(dark bool) *ui.Theme {
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	base.InactiveAccent = s.Color{}
	return base
}

func theme(base *ui.Theme, palette Scheme, prefs ui.Preferences) *ui.Theme {
	accent := palette.Primary
	if base.Dark {
		accent = palette.darkAccent()
	}
	t := paletteKey.With(base.WithPreferences(prefs).WithAccent(accent), palette)
	// 窗口失焦时保持原有强调色，不沿用 MyGo 默认的灰色 InactiveAccent。
	t.InactiveAccent = s.Color{}
	t.Background = palette.Background
	t.Surface, t.SurfaceHover, t.SurfacePressed = palette.Card, palette.High, palette.Highest
	t.Border, t.Danger = palette.Border, palette.Error
	t.AccentText = primaryText(accent, "")
	if !base.Dark && accent == skyBlue {
		// 默认控件直接使用天蓝色底，交互时保持深色前景可读。
		t.AccentText = s.Hex("#051422")
		t.AccentHover = accent.Mix(s.Hex("#fff"), .12)
		t.AccentPressed = accent.Mix(s.Hex("#fff"), .04)
	}
	t.Text, t.TextMuted = s.Hex("#0f172a"), s.Hex("#4b5b70")
	t.Success, t.Warning = s.Hex("#1A764C"), s.Hex("#A45909")
	if t.Dark {
		t.Text, t.TextMuted = s.Hex("#f8fafc"), s.Hex("#98a8bd")
		t.Success, t.Warning = s.Hex("#5CC693"), s.Hex("#E8AF54")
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
