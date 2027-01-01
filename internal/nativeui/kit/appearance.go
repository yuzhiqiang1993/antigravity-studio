package kit

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"image"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/wallpaper"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	_ "golang.org/x/image/webp"
)

// 配置快照中的指针每次读取都可能变化。只用影响主题资产选择的值作为读取条件。
type themeRequest struct {
	source, pack, label, id, mode string
	discover, wallpaper           bool
	revision                      int
}

type themeChoice struct {
	request       themeRequest
	mode, palette string
	reduce        bool
	opacity       float64
	preferences   ui.Preferences
}

type themeArtwork struct {
	variant model.ThemeVariant
	wall    themeWallpaper
}

type themeWallpaper struct {
	image  ui.ImageSource
	motion *wallpaper.Motion
}

type themeDetails struct {
	mode    string
	sidebar s.Color
	title   s.Color
	ambient bool
}

var windowDetails = ui.NewThemeKey[themeDetails]()

// SidebarColor 用作侧栏的响应式背景。未指定侧栏颜色时透出窗口底色与环境光。
func SidebarColor() s.Color {
	details, ok := windowDetails.Lookup(ui.Current().Theme())
	if !ok || !details.sidebar.IsSet() {
		return s.Transparent
	}
	return details.sidebar
}

// AmbientEnabled 供环境光图层跟随当前主题包的 studio.ambientGlow。
func AmbientEnabled() bool {
	details, ok := windowDetails.Lookup(ui.Current().Theme())
	return !ok || details.ambient
}

func readThemeChoice(cfg model.AppConfig, revision int) themeChoice {
	choice := themeChoice{mode: model.NormalizeThemeMode(cfg.ThemeMode), palette: cfg.ThemePalette, reduce: cfg.ReduceMotion}
	profile := model.NormalizeThemeProfileConfig(cfg.ThemeProfile)
	if profile.Source == model.ThemeSourceBuiltin {
		return choice
	}
	choice.request = themeRequest{
		source: profile.Source, pack: profile.PackID, label: profile.ThemeLabel, id: profile.ThemeID, mode: choice.mode,
		discover: profile.IsDiscoverAppPluginsEnabled(), wallpaper: profile.IsWallpaperEnabled(), revision: revision,
	}
	if profile.WallpaperOpacity != nil {
		choice.opacity = *profile.WallpaperOpacity
	}
	return choice
}

// 只有一个变体时，实际绘制的深浅色可能与系统请求的模式相反。
func systemSlot(t *ui.Theme) string {
	if details, ok := windowDetails.Lookup(t); ok {
		return details.mode
	}
	if t.Dark {
		return "dark"
	}
	return "light"
}

// WindowTheme 在主窗口内容之前挂载一次。主题解析、文件读取、图像解码全部由页面任务负责。
func WindowTheme(p *Page, cfg func() model.AppConfig) {
	windowTheme(p, cfg, p.Svc.GetActiveTheme)
}

func windowTheme(p *Page, cfg func() model.AppConfig, load func(string) model.ActiveThemePayload) {
	c := p.window
	revision := ui.NewSignal(0)
	p.On("config_updated", revision.Notify)
	p.On("themes_updated", func() { revision.Set(revision.Peek() + 1) })
	choice := ui.NewMemo(func() themeChoice { return readThemeChoice(cfg(), revision.Get()) })
	picture := ui.NewSignal(themeWallpaper{})
	opacity := ui.NewSignal(1.0)
	layer := s.Of(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
		s.Opacity(func() float64 { return cmp.Or(choice.Get().opacity, opacity.Get()) }))
	ui.DynamicOn(picture.Get, func(w themeWallpaper) {
		if w.motion != nil {
			w.motion.View(ui.Cover).Style(layer)
		} else if w.image != nil {
			ui.Image(func() ui.ImageSource { return w.image }).Fit(ui.Cover).IgnoreInput(true).AccessHidden(true).Style(layer)
		}
	})

	var current themeChoice
	var active *themeArtwork
	apply := func() {
		if active == nil {
			picture.Set(themeWallpaper{})
			ApplyTheme(model.AppConfig{ThemeMode: current.mode, ThemePalette: current.palette, ReduceMotion: current.reduce})
			return
		}
		current.applyExternal(c, active.variant)
		if current.preferences.ReduceTransparency || !current.request.wallpaper {
			picture.Set(themeWallpaper{})
			return
		}
		opacity.Set(cmp.Or(active.variant.WallpaperOpacity, 1.0))
		picture.Set(active.wall)
	}
	ui.Watch(func() themeChoice {
		next := choice.Get()
		next.opacity = 0 // 仅由壁纸样式绑定，无须重建整个窗口色板。
		prefs := c.Preferences()
		next.preferences = ui.Preferences{TextScale: prefs.TextScale, HighContrast: prefs.HighContrast, ReduceTransparency: prefs.ReduceTransparency}
		if next.request.mode == "system" {
			next.request.mode = systemSlot(c.Theme())
		}
		return next
	}, func(next, _ themeChoice) {
		if next.mode == "system" && current.mode != "" && current.mode != "system" && next.request.pack != "" {
			// 从强制模式返回时，先解除窗口锁定，再读桌面的真实模式。
			c.SetThemes(nil, nil)
			next.request.mode = systemSlot(c.Theme())
		}
		if next == current {
			return
		}
		previous := current.request
		current = next
		req := next.request
		// 关闭壁纸只需释放已解码的图像。切换壁纸或刷新同名主题时保留当前配色。
		if !req.wallpaper && active != nil && p.reads["window-theme"] == nil {
			active.wall = themeWallpaper{}
			previous.wallpaper = false
		}
		identity := previous
		identity.revision, identity.wallpaper = req.revision, req.wallpaper
		if req != identity {
			active = nil
		}
		apply()
		if req == previous || req.pack == "" {
			return
		}
		var result *themeArtwork
		p.Load("window-theme", func() error {
			payload := load(req.mode)
			if payload.Found && p.Ctx.Err() == nil {
				result = &themeArtwork{variant: payload.Variant}
				if req.wallpaper && payload.Wallpaper != nil {
					result.wall = loadWallpaper(payload.Wallpaper, payload.Variant.Mode == "dark")
				}
			}
			return nil
		}, func(error) {
			// 切回内置色板不发起新读取，也必须丢弃此前尚未完成的外部主题。
			if current.request == req {
				active = result
				apply()
			}
		})
	})
}

func (choice themeChoice) applyExternal(c *ui.Context, v model.ThemeVariant) {
	t := externalPalette(v, choice.preferences, choice.request.mode)
	switch {
	case choice.mode != "system":
		c.SetTheme(t)
	case choice.request.mode == "dark":
		c.SetThemes(baseTheme(false), t)
	default:
		c.SetThemes(t, baseTheme(true))
	}
	if choice.reduce {
		c.SetMotion(ui.MotionReduced)
	} else {
		c.SetMotion(ui.MotionSystem)
	}
}

func externalPalette(v model.ThemeVariant, prefs ui.Preferences, slot string) *ui.Theme {
	seed := v.Seeds
	if prefs.HighContrast {
		seed.Card = cmp.Or(seed.CardStrong, seed.Card)
		seed.Border = cmp.Or(seed.BorderStrong, seed.Border)
		seed.CardBorder = cmp.Or(seed.CardBorderStrong, seed.CardBorder)
		seed.Sidebar = cmp.Or(seed.SidebarStrong, seed.Sidebar)
	}
	base := ui.LightTheme()
	defaults := schemes["white"][0]
	bg, fg, primary, danger := defaults.Background, s.Hex("#0f172a"), defaults.Primary, defaults.Error
	if v.Mode == "dark" {
		base = ui.DarkTheme()
		defaults = schemes["white"][1]
		bg, fg, primary, danger = defaults.Background, s.Hex("#f8fafc"), defaults.darkAccent(), defaults.Error
	}
	bg = seedColor(seed.Background, bg, bg)
	colors := surfaceColors(bg, seed.Card, base.Dark)
	colors.Primary = seedColor(seed.Primary, primary, bg)
	colors.Error = seedColor(seed.Error, danger, bg)
	fg = readable(seedColor(seed.Foreground, fg, bg), 7, base.Dark, colors.Surface, colors.Card)
	accentRoles(&colors, fg, base.Dark)
	border, outline := float32(.18), float32(.38)
	if base.Dark {
		border, outline = .22, .36
	}
	colors.Border = seedColor(seed.CardBorder, bg.Mix(fg, border), colors.Surface)
	backgrounds := []s.Color{bg, colors.Surface, colors.Card, colors.High}
	colors.VariantText = readable(fg.Mix(colors.Surface, .2), 5.5, base.Dark, backgrounds...)
	// 沿用 Studio 控件的字体、间距和交互尺寸，仅自定义颜色。最后一次性应用桌面辅助偏好。
	t := theme(base, colors, ui.Preferences{}).WithAccent(colors.Primary)
	t.Text = fg
	t.TextMuted = readable(fg.Mix(colors.Surface, .42), 4.5, base.Dark, backgrounds...)
	t.BorderStrong = seedColor(seed.Border, bg.Mix(fg, outline), bg)
	t.AccentText = primaryText(colors.Primary, seed.PrimaryForeground)
	// 状态标签会叠加一层同色浅底。主题装载时预先校正，列表渲染无需逐行计算。
	status := func(ink s.Color) s.Color {
		var tinted [4]s.Color
		for i, surface := range backgrounds {
			tinted[i] = ink.Alpha(.09).Over(surface)
		}
		return readable(ink, 4.6, base.Dark, tinted[:]...)
	}
	t.Success = status(seedColor(seed.Success, t.Success, bg))
	t.Warning = status(seedColor(seed.Warning, t.Warning, bg))
	t.Danger = status(colors.Error)
	title := colors.OnContainer
	if base.Dark {
		title = colors.Primary
	}
	details := themeDetails{mode: slot, ambient: true, title: readable(title, 5.5, base.Dark, backgrounds...)}
	if v.Studio != nil && v.Studio.AmbientGlow != nil {
		details.ambient = *v.Studio.AmbientGlow
	}
	if sidebar, err := s.ParseHex(seed.Sidebar); err == nil {
		details.sidebar = sidebar
		if prefs.ReduceTransparency {
			details.sidebar = sidebar.Over(bg)
		}
	}
	// 保留主题包选定的主色，继续应用系统字号、对比度等辅助偏好。
	prefs.Accent = s.Color{}
	return windowDetails.With(menuPalette(t.WithPreferences(prefs), prefs.HighContrast), details)
}

// 与旧版 deriveSurfaceRamp 的各级表面色一致，显式提供的卡片色优先。
func surfaceColors(bg s.Color, card string, dark bool) Scheme {
	p := Scheme{Background: bg, Surface: seedColor(card, bg, bg)}
	if dark {
		p.Variant = adjustColor(p.Surface, .08, .9)
		p.Lowest, p.Low = adjustColor(bg, -.04, .9), adjustColor(bg, .025, .95)
		p.Card = adjustColor(bg, .055, .95)
		p.High, p.Highest = adjustColor(p.Surface, .1, .95), adjustColor(p.Surface, .16, .9)
	} else {
		if card == "" {
			p.Surface = adjustColor(bg, .015, .7)
		}
		p.Variant = adjustColor(p.Surface, -.045, .95)
		p.Lowest, p.Low = adjustColor(p.Surface, .03, .5), adjustColor(p.Surface, -.02, .85)
		p.Card = adjustColor(p.Surface, -.025, .85)
		p.High, p.Highest = adjustColor(p.Surface, -.05, .95), adjustColor(p.Surface, -.09, 1)
	}
	if card != "" {
		p.Card = p.Surface
	}
	return p
}

func accentRoles(p *Scheme, fg s.Color, dark bool) {
	l, c, h := toOKLCH(p.Primary)
	var on, tertiaryContainer s.Color
	mix, low, high := float32(.2), .42, .58
	if dark {
		p.Container = fromOKLCH(max(.24, min(.38, l*.55)), min(.14, c*.8), h)
		on = adjustColor(p.Primary, .3, .5)
		p.SecondaryContainer = p.High
		mix, low, high = .18, .58, .76
	} else {
		p.Container = fromOKLCH(.92, min(.08, c*.45), h)
		on = adjustColor(p.Primary, -.25, .9)
		p.SecondaryContainer = p.Variant
	}
	p.OnContainer = readable(on, 5.5, dark, p.Container)
	p.Secondary = readable(fg.Mix(p.Primary, mix), 4.5, dark, p.Background, p.Card)
	p.Tertiary = fromOKLCH(max(low, min(high, l)), max(.08, min(.18, c*.9)), h+52*math.Pi/180)
	if dark {
		tertiaryContainer = p.Background.Mix(p.Tertiary, .24)
	} else {
		tertiaryContainer = s.Hex("#fff").Mix(p.Tertiary, .16)
	}
	p.BrandMiddle = readable(p.Tertiary, 5, dark, tertiaryContainer)
}

func seedColor(seed string, fallback, background s.Color) s.Color {
	if value, err := s.ParseHex(seed); err == nil {
		return value.Over(background)
	}
	return fallback
}

func linear(channel uint8) float64 {
	v := float64(channel) / 255
	if v <= .04045 {
		return v / 12.92
	}
	return math.Pow((v+.055)/1.055, 2.4)
}

func luminance(c s.Color) float64 {
	return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
}

// 主题规范按 sRGB 通道裁剪，直接使用支持广色域的 style.Oklch 会改变超出色域的种子色。
func toOKLCH(color s.Color) (float64, float64, float64) {
	r, g, b := linear(color.R), linear(color.G), linear(color.B)
	l := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	x := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	a := 1.9779984951*l - 2.428592205*m + .4505937099*x
	bb := .0259040371*l + .7827717662*m - .808675766*x
	return .2104542553*l + .793617785*m - .0040720468*x, math.Hypot(a, bb), math.Atan2(bb, a)
}

func fromOKLCH(light, chroma, hue float64) s.Color {
	channel := func(v float64) uint8 {
		v = max(0, min(1, v))
		if v <= .0031308 {
			return uint8(math.Round(255 * v * 12.92))
		}
		return uint8(math.Round(255 * (1.055*math.Pow(v, 1/2.4) - .055)))
	}
	a, b := chroma*math.Cos(hue), chroma*math.Sin(hue)
	cube := func(v float64) float64 { return v * v * v }
	l := cube(light + .3963377774*a + .2158037573*b)
	m := cube(light - .1055613458*a - .0638541728*b)
	x := cube(light - .0894841775*a - 1.291485548*b)
	return s.RGB(channel(4.0767416621*l-3.3077115913*m+.2309699292*x),
		channel(-1.2684380046*l+2.6097574011*m-.3413193965*x), channel(-.0041960863*l-.7034186147*m+1.707614701*x))
}

func adjustColor(color s.Color, delta, scale float64) s.Color {
	l, c, h := toOKLCH(color)
	return fromOKLCH(max(.02, min(.99, l+delta)), min(.32, c*scale), h)
}

func primaryText(primary s.Color, seed string) s.Color {
	bg := luminance(primary) + .05
	contrast := func(c s.Color) float64 { l := luminance(c) + .05; return max(l/bg, bg/l) }
	if preferred, err := s.ParseHex(seed); err == nil && contrast(preferred) >= 4.5 {
		return preferred
	}
	black, white := s.Hex("#0f172a"), s.Hex("#fff")
	if contrast(white) >= contrast(black) {
		return white
	}
	return black
}

// 沿用原有 24 步 OKLCH 亮度搜索，结果须同时适用于窗口、卡片和悬停表面。
func readable(color s.Color, target float64, dark bool, surfaces ...s.Color) s.Color {
	levels := make([]float64, len(surfaces))
	for i, surface := range surfaces {
		levels[i] = luminance(surface) + .05
	}
	contrast := func(c s.Color) float64 {
		l, worst := luminance(c)+.05, math.Inf(1)
		for _, bg := range levels {
			worst = min(worst, max(l/bg, bg/l))
		}
		return worst
	}
	best, score := color, contrast(color)
	if score >= target {
		return color
	}
	l, c, h := toOKLCH(color)
	for _, lighter := range []bool{dark, !dark} {
		for i := 1; i <= 24; i++ {
			step := float64(i) / 24
			next := l * (1 - step)
			if lighter {
				next += .985 * step
			}
			candidate := fromOKLCH(next, c*(1-step*.55), h)
			if ratio := contrast(candidate); ratio >= target {
				return candidate
			} else if ratio > score {
				best, score = candidate, ratio
			}
		}
	}
	return best
}

func loadWallpaper(w *model.ActiveThemeWallpaper, dark bool) themeWallpaper {
	if w.MimeType == "image/svg+xml" && len(w.DataURL) <= base64.StdEncoding.EncodedLen(wallpaper.MaxMotionBytes)+32 {
		if motion := wallpaper.ParseMotion(wallpaperBytes(w), 1600, w.Rendering == "pixelated"); motion != nil {
			return themeWallpaper{motion: motion}
		}
	}
	return themeWallpaper{image: decodeWallpaper(w, dark)}
}

// 只接收 GetActiveTheme 经 ValidateWallpaperFile 校验的内联资源，绝不从路径或 URL 加载。
func wallpaperBytes(w *model.ActiveThemeWallpaper) []byte {
	limit := 4 << 20
	switch w.MimeType {
	case "image/svg+xml":
		limit = 512 << 10
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil
	}
	encoded, ok := strings.CutPrefix(w.DataURL, "data:"+w.MimeType+";base64,")
	if !ok || len(encoded) > base64.StdEncoding.EncodedLen(limit) {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 || len(raw) > limit {
		return nil
	}
	return raw
}

// 不在动画子集内的 SVG 在后台按原宽高比栅格化一次，窗口缩放时复用静态图。
func decodeWallpaper(w *model.ActiveThemeWallpaper, dark bool) ui.ImageSource {
	const maxSide = 2048
	raw := wallpaperBytes(w)
	if len(raw) == 0 {
		return nil
	}
	var bitmap *ui.Bitmap
	if w.MimeType == "image/svg+xml" {
		svg, err := ui.ParseSVG(raw)
		if err != nil {
			return nil
		}
		x, y := svg.Size()
		if !(x > 0 && y > 0 && x <= 32768 && y <= 32768) {
			return nil
		}
		scale := float64(maxSide) / float64(max(x, y))
		width, height := max(1, int(math.Round(float64(x)*scale))), max(1, int(math.Round(float64(y)*scale)))
		bitmap = ui.NewBitmap(svg.WithDark(dark).Image(width, height, nil))
	} else {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || "image/"+format != w.MimeType || cfg.Width <= 0 || cfg.Height <= 0 ||
			cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16<<20 {
			return nil
		}
		bitmap, err = ui.DecodeBitmapScaled(raw, maxSide)
		if err != nil {
			return nil
		}
	}
	if w.Rendering == "pixelated" {
		bitmap.Pixelated()
	}
	return bitmap
}
