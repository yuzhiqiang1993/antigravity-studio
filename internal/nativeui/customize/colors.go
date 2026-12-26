package customize

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type colorField struct {
	key, hint string
	value     *string
}

func fields(v *model.EditableThemeVariant, syntax bool) []colorField {
	if syntax {
		t := &v.Syntax
		return []colorField{
			{"comment", "themeSyntaxCommentHint", &t.Comment}, {"keyword", "themeSyntaxKeywordHint", &t.Keyword},
			{"string", "themeSyntaxStringHint", &t.String}, {"function", "themeSyntaxFunctionHint", &t.Function},
			{"number", "themeSyntaxNumberHint", &t.Number}, {"className", "themeSyntaxClassNameHint", &t.ClassName},
			{"variable", "themeSyntaxVariableHint", &t.Variable}, {"operator", "themeSyntaxOperatorHint", &t.Operator},
			{"punctuation", "themeSyntaxPunctuationHint", &t.Punctuation}, {"property", "themeSyntaxPropertyHint", &t.Property},
			{"deleted", "themeSyntaxDeletedHint", &t.Deleted}, {"inserted", "themeSyntaxInsertedHint", &t.Inserted},
			{"tag", "themeSyntaxTagHint", &t.Tag}, {"constant", "themeSyntaxConstantHint", &t.Constant},
			{"attrName", "themeSyntaxAttrNameHint", &t.AttrName}, {"builtin", "themeSyntaxBuiltinHint", &t.Builtin},
			{"attrValue", "themeSyntaxAttrValueHint", &t.AttrValue}, {"regex", "themeSyntaxRegexHint", &t.Regex},
		}
	}
	t := &v.Seeds
	return []colorField{
		{"background", "themeSeedBackgroundHint", &t.Background}, {"foreground", "themeSeedForegroundHint", &t.Foreground},
		{"primary", "themeSeedPrimaryHint", &t.Primary}, {"primaryForeground", "themeSeedPrimaryForegroundHint", &t.PrimaryForeground},
		{"codeForeground", "themeSeedCodeForegroundHint", &t.CodeForeground}, {"sidebar", "themeSeedSidebarHint", &t.Sidebar},
		{"card", "themeSeedCardHint", &t.Card}, {"homeGlow", "themeSeedHomeGlowHint", &t.HomeGlow},
		{"border", "themeSeedBorderHint", &t.Border}, {"cardBorder", "themeSeedCardBorderHint", &t.CardBorder},
		{"link", "themeSeedLinkHint", &t.Link}, {"success", "themeSeedSuccessHint", &t.Success},
		{"warning", "themeSeedWarningHint", &t.Warning}, {"error", "themeSeedErrorHint", &t.Error},
		{"sidebarStrong", "themeSeedSidebarStrongHint", &t.SidebarStrong}, {"cardStrong", "themeSeedCardStrongHint", &t.CardStrong},
		{"borderStrong", "themeSeedBorderStrongHint", &t.BorderStrong}, {"cardBorderStrong", "themeSeedCardBorderStrongHint", &t.CardBorderStrong},
	}
}

func validColor(raw string, opaque bool) bool {
	if !strings.HasPrefix(raw, "#") || len(raw) != 4 && len(raw) != 7 && (opaque || len(raw) != 9) {
		return false
	}
	_, err := s.ParseHex(raw)
	return err == nil
}
func colorOr(raw string, fallback s.Color) s.Color {
	if c, err := s.ParseHex(raw); err == nil {
		return c
	}
	return fallback
}
func hex(c s.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func (e *workbench) colors(syntax bool) {
	v := e.current()
	if syntax {
		kit.Muted(e.T("themeWorkbenchSyntaxHint"))
	} else {
		e.hueControl()
	}
	heading := func(key string) {
		ui.Text(e.T(key)).Style(kit.MutedStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.Margin(9, 2, 2, 2))
	}
	more, first := "themeWorkbenchGroupStrong", 14
	if syntax {
		more, first = "themeWorkbenchSyntaxMore", 8
	}
	for i, f := range fields(&v, syntax)[:first] {
		if !syntax && i == 0 {
			heading("themeWorkbenchGroupCore")
		}
		if !syntax && i == 5 {
			heading("themeWorkbenchGroupExtra")
		}
		e.colorControl(f, i, syntax)
	}
	expanded := ui.NewSignal(false)
	group := ui.CollapsibleBase(expanded)
	group.Trigger.Label(e.T(more)).Style(compactButton, s.Width(s.Fill), s.Height(34), s.MarginTop(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Radius(12), s.TextColor(s.Palette.TextMuted), s.Hover(s.BorderColor(s.Palette.TextMuted))).Children(func() {
		ui.Text(e.T(more))
		kit.Spacer()
		kit.Icon("chevron-right", 14).Style(s.When(expanded, s.Rotate(90)), feedback)
	})
	group.Panel(func(panel ui.Element) {
		panel.Style(s.Gap(6))
		current := e.current()
		for i, f := range fields(&current, syntax)[first:] {
			e.colorControl(f, i+first, syntax)
		}
	})
}

func (e *workbench) colorControl(f colorField, index int, syntax bool) {
	opaque := !syntax && index < 5
	label := e.T(f.hint)
	value := ui.NewSignal(*f.value)
	v := e.current()
	neutral := baseVariant("", "", v.Mode)
	defaultColor := *fields(&neutral, syntax)[index].value
	fallback := colorOr(defaultColor, colorOr(v.Seeds.Primary, s.Hex("#0369a1")))
	chip := ui.NewSignal(colorOr(*f.value, fallback))
	write := func(raw string) {
		e.change(f.key, func(_ *draft, v *model.EditableThemeVariant) { *fields(v, syntax)[index].value = raw })
	}
	ui.Column().Style(s.Gap(6), s.Padding(8, 10), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.24) }), s.FocusWithin(s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.ColorWell(chip).Label(label).Style(s.Width(28), s.Height(28), s.Radius(8), s.Overflow(s.Clip), s.Padding(3, 0), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Scale(1.05)), feedback).OnChange(func() {
				c := chip.Peek()
				if opaque {
					c.A = 255
					chip.Set(c)
				}
				value.Set(hex(c))
				write(value.Peek())
			})
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(1)).Children(func() {
				ui.Text(f.key).Style(s.FontSize(12), s.FontWeight(s.Medium), s.MaxLines(1)).Tooltip(f.key)
				ui.Text(label).Style(kit.MutedStyle, s.FontSize(11), s.MaxLines(1)).Tooltip(label)
			})
			normalize := func(raw string) string {
				raw = strings.TrimSpace(raw)
				if raw != "" && !strings.HasPrefix(raw, "#") {
					raw = "#" + raw
				}
				return strings.ToLower(raw)
			}
			ui.TextInput(value).Placeholder(hex(fallback)).OnChange(func() {
				raw := normalize(value.Peek())
				if raw == "" {
					chip.Set(fallback)
				}
				if validColor(raw, opaque) {
					chip.Set(colorOr(raw, chip.Peek()))
				}
				write(raw)
			}).Label(f.key).Style(s.Width(88), s.FontSize(11), s.Padding(4, 8), s.Background(func() s.Color { return kit.Colors().Surface }), s.BorderColor(func() s.Color {
				if raw := normalize(value.Get()); (raw != "" || opaque) && !validColor(raw, opaque) {
					return s.Palette.Danger
				}
				return s.Palette.Border.Alpha(.8)
			}))
			if !opaque {
				kit.IconButton("rotate-ccw", e.T("commonClear")+" · "+label, func() { value.Set(""); chip.Set(fallback); write("") }).Style(s.Width(24), s.Height(24)).Hidden(func() bool { return value.Get() == "" })
			}
		})
		if !opaque && !syntax {
			alpha := ui.NewSignal(math.Round(float64(chip.Peek().A) * 100 / 255))
			ui.Watch(func() uint8 { return chip.Get().A }, func(a, _ uint8) { alpha.Set(math.Round(float64(a) * 100 / 255)) })
			ui.Row().Style(s.Padding(0, 0, 0, 36), s.Gap(8), s.Align(s.Center), s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Children(func() {
				ui.Text("α")
				ui.Slider(alpha, 5, 100).Style(s.Width(0), s.Grow(1)).Label(e.T("themeColorOpacityLabel", "label", f.key)).OnChange(func() {
					c := chip.Peek().Alpha(float32(math.Round(alpha.Peek()) / 100))
					chip.Set(c)
					value.Set(hex(c))
					write(value.Peek())
				})
				ui.Textf("%.0f%%", alpha).Style(s.Width(32))
			})
		}
	})
}

func (e *workbench) hueControl() {
	hue, expanded := ui.NewSignal(0.0), ui.NewSignal(false)
	apply := func(delta float32) {
		e.change("", func(_ *draft, v *model.EditableThemeVariant) { shiftHue(v, delta) })
		e.resetControls()
	}
	ui.Column().Style(s.Padding(8, 12), s.Gap(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Radius(12), s.Background(func() s.Color { return kit.Colors().Container.Alpha(.18) })).Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
			action("sparkles", e.T("themeWorkbenchHueShift"), func() { expanded.Set(!expanded.Peek()) }).Style(s.Height(22), s.Padding(0), s.FontSize(11.5))
			kit.Spacer()
			for _, deg := range []int{-24, -12, 12, 24} {
				outline("", fmt.Sprintf("%+d°", deg), func() { apply(float32(deg)) }).Style(s.Height(22), s.Padding(0, 6), s.Radius(6), s.FontSize(10.5))
			}
		})
		ui.Show(expanded, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Slider(hue, -180, 180).Label(e.T("themeWorkbenchHueShift")).Style(s.Grow(1), s.Width(0))
				ui.Textf("%.0f°", hue)
				outline("", e.T("commonApply"), func() { apply(float32(math.Round(hue.Peek()))) }).Disabled(func() bool { return math.Round(hue.Get()) == 0 })
			})
		})
	})
}

func baseVariant(id, name, mode string) model.EditableThemeVariant {
	v := model.EditableThemeVariant{ID: id + "-" + mode, Label: name, Mode: mode, FileName: mode + ".json"}
	if mode == "dark" {
		v.Seeds = model.ThemeSeeds{Background: "#0d111a", Foreground: "#ebf0f8", Primary: "#38bdf8", PrimaryForeground: "#061522", CodeForeground: "#7dd3fc",
			Sidebar: "#0a0e16e0", Card: "#151b29", HomeGlow: "#38bdf82e", Border: "#33415588", CardBorder: "#29354899", Link: "#60a5fa", Success: "#34d399", Warning: "#fbbf24", Error: "#fb7185"}
		v.Syntax = model.ThemeSyntax{Comment: "#6b7a96", Keyword: "#c084fc", String: "#6ee7b7", Function: "#38bdf8", Number: "#fbbf24", Variable: "#ebf0f8", ClassName: "#f472b6", Operator: "#94a3b8", Inserted: "#34d399", Deleted: "#fb7185"}
	} else {
		v.Seeds = model.ThemeSeeds{Background: "#f5f7fb", Foreground: "#142033", Primary: "#0369a1", PrimaryForeground: "#ffffff", CodeForeground: "#0369a1",
			Sidebar: "#edf2f9e6", Card: "#ffffff", HomeGlow: "#38bdf826", Border: "#94a3b880", CardBorder: "#cbd5e199", Link: "#2563eb", Success: "#15803d", Warning: "#b45309", Error: "#dc2626"}
		v.Syntax = model.ThemeSyntax{Comment: "#64748b", Keyword: "#7c3aed", String: "#15803d", Function: "#0284c7", Number: "#b45309", Variable: "#142033", ClassName: "#db2777", Operator: "#475569", Inserted: "#15803d", Deleted: "#dc2626"}
	}
	return v
}

func linear(channel uint8) float64 {
	f := float64(channel) / 255
	if f <= 0.04045 {
		return f / 12.92
	}
	return math.Pow((f+0.055)/1.055, 2.4)
}
func luminance(c s.Color) float64 { return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B) }
func contrast(fg, bg s.Color) float64 {
	a, b := luminance(fg.Over(bg)), luminance(bg)
	return (max(a, b) + .05) / (min(a, b) + .05)
}

// sRGB 转 OKLCH，反向映射及色域裁剪交给 MyGo。
func lch(c s.Color) (float32, float32, float32) {
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	l := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	x := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	a := 1.9779984951*l - 2.428592205*m + .4505937099*x
	bb := .0259040371*l + .7827717662*m - .808675766*x
	return float32(.2104542553*l + .793617785*m - .0040720468*x), float32(math.Hypot(a, bb)), float32(math.Atan2(bb, a) * 180 / math.Pi)
}
func shiftHue(v *model.EditableThemeVariant, delta float32) {
	for _, syntax := range []bool{false, true} {
		for _, f := range fields(v, syntax) {
			if !syntax {
				switch f.key {
				case "foreground", "primaryForeground", "error", "success", "warning":
					continue
				}
			}
			if c, err := s.ParseHex(*f.value); err == nil {
				l, ch, h := lch(c)
				*f.value = hex(s.Oklch(l, ch, h+delta).Alpha(float32(c.A) / 255))
			}
		}
	}
}
func readable(c, base s.Color, threshold float64) s.Color {
	end := s.RGB(0, 0, 0)
	if luminance(base) < .179 {
		end = s.RGB(255, 255, 255)
	}
	c = c.Over(base)
	for i := 0; i < 40 && contrast(c, base) < threshold; i++ {
		c = c.Mix(end, .12)
	}
	return c
}

func paired(src model.EditableThemeVariant, id string) model.EditableThemeVariant {
	mode := "light"
	if src.Mode == "light" {
		mode = "dark"
	}
	v := baseVariant(id, src.Label, mode)
	accent := colorOr(src.Seeds.Primary, s.Hex("#0284c7"))
	_, ch, h := lch(accent)
	bgL, fgL, cardL, sideL, pL := float32(.965), float32(.22), float32(.992), float32(.935), float32(.49)
	if mode == "dark" {
		bgL, fgL, cardL, sideL, pL = .16, .93, .21, .13, .73
	}
	soft := func(l float32) s.Color { return s.Oklch(l, min(.025, ch*.18), h) }
	base, card := soft(bgL), soft(cardL)
	primary := readable(s.Oklch(pL, max(.08, min(.20, ch)), h), s.Hex(v.Seeds.PrimaryForeground), 4.8)
	v.Seeds.Background = hex(base)
	v.Seeds.Card = hex(card)
	v.Seeds.Foreground = hex(soft(fgL))
	v.Seeds.Sidebar = hex(soft(sideL).Alpha(.89))
	v.Seeds.Primary = hex(primary)
	v.Seeds.HomeGlow = hex(primary.Alpha(.16))
	v.Seeds.CodeForeground = hex(readable(primary, card, 4.6))
	v.Seeds.Link = hex(readable(primary, base, 4.6))
	target := fields(&v, true)
	for i, f := range fields(&src, true) {
		if color, err := s.ParseHex(*f.value); err == nil {
			threshold := 4.6
			if f.key == "comment" || f.key == "operator" || f.key == "punctuation" {
				threshold = 3.5
			}
			*target[i].value = hex(readable(readable(color, base, threshold), card, threshold))
		}
	}
	v.Syntax.Variable = v.Seeds.Foreground
	return v
}

type palette struct{ bg, fg, accent, button, code, side, card, border, cardBorder, link, glow, comment s.Color }

func colorsFor(v model.EditableThemeVariant, strong bool) palette {
	seed := v.Seeds
	fallback := baseVariant("", "", v.Mode).Seeds
	if strong {
		seed.Sidebar = cmp.Or(seed.SidebarStrong, seed.Sidebar)
		seed.Card = cmp.Or(seed.CardStrong, seed.Card)
		seed.Border = cmp.Or(seed.BorderStrong, seed.Border)
		seed.CardBorder = cmp.Or(seed.CardBorderStrong, seed.CardBorder)
	}
	bg, fg := colorOr(seed.Background, s.Hex(fallback.Background)), colorOr(seed.Foreground, s.Hex(fallback.Foreground))
	p := colorOr(seed.Primary, s.Hex(fallback.Primary))
	white, black := s.RGB(255, 255, 255), s.RGB(0, 0, 0)
	button := white
	if contrast(black, p) > contrast(white, p) {
		button = black
	}
	card, side := bg.Mix(white, .72), bg.Mix(black, .04)
	if v.Mode == "dark" {
		card, side = bg.Mix(white, .06), bg.Mix(black, .2)
	}
	border := colorOr(seed.Border, fg.Alpha(.12))
	return palette{bg, fg, p, colorOr(seed.PrimaryForeground, button), colorOr(seed.CodeForeground, p), colorOr(seed.Sidebar, side), colorOr(seed.Card, card), border,
		colorOr(seed.CardBorder, border), colorOr(seed.Link, p), colorOr(seed.HomeGlow, p.Alpha(.12)), colorOr(v.Syntax.Comment, fg.Mix(bg, .43))}
}

func fillCore(v *model.EditableThemeVariant) {
	p := colorsFor(*v, false)
	v.Seeds.Background = cmp.Or(v.Seeds.Background, hex(p.bg))
	v.Seeds.Foreground = cmp.Or(v.Seeds.Foreground, hex(p.fg))
	v.Seeds.Primary = cmp.Or(v.Seeds.Primary, hex(p.accent))
	v.Seeds.PrimaryForeground = cmp.Or(v.Seeds.PrimaryForeground, hex(p.button))
	v.Seeds.CodeForeground = cmp.Or(v.Seeds.CodeForeground, hex(p.code))
}
