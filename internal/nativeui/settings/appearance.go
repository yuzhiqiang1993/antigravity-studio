package settings

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 色样表示各自的背景与预览主色，不受当前激活色板覆盖。
var swatches = []struct {
	id, key            string
	accent, background s.Color
}{
	{"white", "paletteWhite", s.Hex("#0284C7"), s.LightDark(s.Hex("#ffffff"), s.Hex("#090d16"))},
	{"red", "paletteRed", s.Hex("#e11d48"), s.LightDark(s.Hex("#f2e7ea"), s.Hex("#14080b"))},
	{"green", "paletteGreen", s.Hex("#059669"), s.LightDark(s.Hex("#e4ece6"), s.Hex("#06140d"))},
	{"blue", "paletteBlue", s.Hex("#0284C7"), s.LightDark(s.Hex("#dee6ef"), s.Hex("#0b132b"))},
}

var radioCard = s.Of(s.Cursor(s.CursorPointer), s.Radius(12), s.BorderWidth(1), s.MinWidth(0), s.BorderColor(s.Palette.Border.Alpha(.65)),
	s.Dynamic(func() s.Attr {
		c := kit.Colors()
		return s.Of(s.Background(c.Surface.Mix(c.Low, .75)), s.Hover(s.BorderColor(c.Primary.Alpha(.62))),
			s.Checked(s.Background(c.Surface.Mix(c.Container, .34)), s.BorderColor(c.Primary), s.TextColor(kit.TitleColor()), s.FontWeight(s.Semibold)))
	}), s.FontWeight(s.Medium), s.Pressed(s.BorderColor(s.Palette.Accent)), tileMotion)

func checkMark(checked func() bool) {
	ui.Box().Style(s.Size(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong.Alpha(.55)),
		s.Dynamic(func() s.Attr {
			if checked() {
				return s.Of(s.Background(primary()), s.BorderColor(primary()))
			}
			return s.Attr{}
		}), feedback).Children(func() {
		ui.Show(checked, func() { kit.Icon("check", 10).Style(s.TextColor(s.Hex("#ffffff"))) })
	})
}

func (e *editor) themePicker() {
	label := e.T("settingsTheme")
	ui.Text(label).Style(s.FontSize(13), s.LineHeight(1.5), s.FontWeight(s.Medium))
	selected := follow(func() string { return model.NormalizeThemeMode(e.preview().ThemeMode) })
	size := e.size
	accent := func() s.Color {
		id := palette(e.preview().ThemePalette)
		for _, swatch := range swatches {
			if swatch.id == id {
				return swatch.accent
			}
		}
		return swatches[0].accent
	}
	ui.RadioGroup(func() {
		for _, option := range []struct{ id, key string }{{"system", "settingsThemeSystem"}, {"light", "settingsThemeLight"}, {"dark", "settingsThemeDark"}} {
			name := e.T(option.key)
			ui.RadioBase(selected, option.id).Label(name).Tooltip(name).Disabled(e.locked).DimDisabled(false).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *string { return &c.ThemeMode }, option.id))
			}).Style(radioCard, s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.SpaceBetween), s.Height(102), s.Padding(10)).Children(func() {
				thumbnail(option.id, accent)
				ui.Row().Style(s.Width(s.Fill), s.PaddingX(2), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true))
					checkMark(func() bool { return selected.Get() == option.id })
				})
			})
		}
	}).Style(s.Width(s.Fill), s.Gap(12), s.Columns(s.Repeat(1, s.Fr(1))), s.When(func() bool { return size.Get().Width >= 480 }, s.Columns(s.Repeat(3, s.Fr(1))))).Label(label)
}

func (e *editor) palettePicker() {
	label := e.T("settingsThemePalette")
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Wrap(true), s.GapX(12), s.GapY(2)).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.LineHeight(1.5), s.FontWeight(s.Medium))
		ui.Text(e.T("settingsThemePaletteDescription")).Style(caption)
	})
	selected := follow(func() string { return palette(e.preview().ThemePalette) })
	ui.RadioGroup(func() {
		for _, item := range swatches {
			name := e.T(item.key)
			ui.RadioBase(selected, item.id).Label(name).Tooltip(name).Disabled(e.locked).DimDisabled(false).OnChange(func() {
				e.submit(field(e.preview(), func(c *model.AppConfig) *string { return &c.ThemePalette }, item.id))
			}).Style(radioCard, s.Height(46), s.PaddingX(14), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.NoShrink(true)).Children(func() {
					ui.Box().Style(s.Size(16), s.Radius(8), s.BorderWidth(1), s.Background(item.background), s.BorderColor(s.Palette.BorderStrong.Alpha(.45)))
					ui.Box().Style(s.Size(16), s.MarginLeft(-4), s.Radius(8), s.BorderWidth(1), s.Background(item.accent), s.BorderColor(surface))
				})
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13))
				ui.Show(func() bool { return selected.Get() == item.id }, func() {
					ui.Box().Style(s.Size(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(primary)).Children(func() { kit.Icon("check", 10).Style(s.TextColor(s.Hex("#fff"))) })
				})
			})
		}
	}).Label(label).Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10))
}

// 每个预览窗口都是原生布局，左右分屏和单色模式都随控件等比扩展。
func thumbnail(mode string, accent func() s.Color) {
	light, dark := s.Hex("#f8fafc"), s.Hex("#0d131f")
	white, night := s.Hex("#ffffff"), s.Hex("#111827")
	border, edge := s.Hex("#e2e8f0"), s.Hex("#1e293b")
	gray, slate := s.Hex("#cbd5e1"), s.Hex("#334155")
	box := ui.Row().Style(s.Width(s.Fill), s.Height(56), s.Overflow(s.Clip), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.60)))
	if mode == "system" {
		box.Style(s.Columns(s.Repeat(2, s.Fr(1)))).Children(func() {
			for _, half := range []struct {
				bg, card, edge, line s.Color
				fraction             float32
			}{{light, white, border, gray, 75}, {dark, night, edge, slate, 66.67}} {
				ui.Row().Style(s.Height(s.Fill), s.Gap(6), s.Padding(6), s.Background(half.bg)).Children(func() {
					if half.bg == light {
						ui.Box().Style(s.Width(14), s.Radius(3), s.Background(border))
					}
					ui.Column().Style(s.Grow(1), s.Gap(4), s.PaddingTop(2)).Children(func() {
						ui.Box().Style(s.Height(6), s.Width(s.Percent(half.fraction)), s.Radius(3), s.Background(accent))
						ui.Box().Style(s.Height(4), s.Radius(2), s.Background(half.line))
						ui.Box().Style(s.Height(16), s.MarginTop(s.AutoMargin), s.Radius(3), s.BorderWidth(1), s.BorderColor(half.edge), s.Background(half.card))
					})
				})
			}
		})
		return
	}
	bg, card, head, lineColor, short := light, white, s.Hex("#64748b"), gray, border
	if mode == "dark" {
		bg, card, head, lineColor, short, border = dark, night, s.Hex("#94a3b8"), slate, slate, edge
	}
	box.Style(s.Padding(6), s.Gap(6), s.Background(bg), s.BorderColor(border)).Children(func() {
		ui.Column().Style(s.Width(20), s.Radius(4), s.Gap(4), s.Padding(4), s.Background(card)).Children(func() {
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(accent))
			ui.Box().Style(s.Width(9), s.Height(4), s.Radius(2), s.Background(lineColor))
			ui.Box().Style(s.Width(8), s.Height(4), s.Radius(2), s.Background(short))
		})
		ui.Column().Style(s.Grow(1), s.Gap(6), s.PaddingTop(2)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
				ui.Box().Style(s.Width(40), s.Height(6), s.Radius(3), s.Background(head))
				ui.Box().Style(s.Width(16), s.Height(6), s.Radius(3), s.Background(accent))
			})
			ui.Row().Style(s.Grow(1), s.Gap(6), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(border), s.Background(card), s.PaddingX(6), s.Radius(4)).Children(func() {
				ui.Box().Style(s.Size(10), s.Radius(5), s.Background(accent), s.Opacity(.85))
				ui.Box().Style(s.Grow(1), s.Height(4), s.Radius(2), s.Background(lineColor))
			})
		})
	})
}
