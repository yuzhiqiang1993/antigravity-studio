package kit

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"sync/atomic"
	"testing"
	"testing/synctest"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func testWallpaper(t *testing.T) *model.ActiveThemeWallpaper {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return &model.ActiveThemeWallpaper{MimeType: "image/png", DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())}
}

func TestWallpaperLimits(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 8193, 1))); err != nil {
		t.Fatal(err)
	}
	for _, w := range []model.ActiveThemeWallpaper{
		{MimeType: "image/png", DataURL: "https://example.invalid/wall.png"},
		{MimeType: "image/webp", DataURL: testWallpaper(t).DataURL},
		{MimeType: "image/png", DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())},
	} {
		if decodeWallpaper(&w, false) != nil {
			t.Fatal("应忽略外链、伪装格式或尺寸过大的壁纸")
		}
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 900"><rect width="1600" height="900" fill="#fff"/></svg>`
	wall := &model.ActiveThemeWallpaper{MimeType: "image/svg+xml", DataURL: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))}
	if width, height := ui.ImageSize(decodeWallpaper(wall, false)); width != 2048 || height != 1152 {
		t.Fatalf("矢量壁纸未按原比例限制尺寸，得到 %.0f × %.0f", width, height)
	}
}

func TestWindowThemeAppearance(t *testing.T) {
	wall := testWallpaper(t)
	synctest.Test(t, func(t *testing.T) {
		bus := service.NewEventBus()
		cfg := model.AppConfig{ThemeMode: "system", ThemeProfile: model.ThemeProfileConfig{Source: model.ThemeSourcePack, PackID: "test"}}
		var calls atomic.Int32
		var c *ui.Context
		var sidebar s.Color
		var glow bool
		load := func(mode string) model.ActiveThemePayload {
			calls.Add(1)
			off := false
			variant := model.ThemeVariant{Mode: mode, WallpaperOpacity: 1, Studio: &model.ThemeStudioOptions{AmbientGlow: &off},
				Seeds: model.ThemeSeeds{Background: "#000000", Sidebar: "#112233", Primary: "#aa0044"}}
			return model.ActiveThemePayload{Found: true, Variant: variant, Wallpaper: wall}
		}
		tt := ui.NewTester(func() {
			c = ui.Current()
			p := NewPage(&service.StudioService{}, bus, "en-US", false, nil)
			windowTheme(p, func() model.AppConfig { return cfg }, load)
			ui.Effect(func() { sidebar, glow = SidebarColor(), AmbientEnabled() })
		}, 180, 96)
		defer tt.Close()
		settle := func() {
			tt.Frame()
			synctest.Wait()
			tt.Frame()
		}
		settle()
		if calls.Load() != 1 || c.Theme().Dark || sidebar != s.Hex("#112233") || glow || c.Theme().Accent != s.Hex("#aa0044") {
			t.Fatalf("外部主题没有生效，读取 %d 次，侧栏 %v，环境光 %v", calls.Load(), sidebar, glow)
		}
		pixel := func() color.RGBA { return tt.Image().RGBAAt(165, 72) }
		if px := pixel(); px.R != 255 || px.G != 0 {
			t.Fatalf("背景未铺满窗口，像素为 %v", px)
		}
		opacity := .5
		cfg.ThemeProfile.WallpaperOpacity = &opacity
		cfg.ReduceMotion = true
		bus.EmitConfigChanged(cfg)
		settle()
		if px := pixel(); px.R < 126 || px.R > 129 || !c.Preferences().ReduceMotion || calls.Load() != 1 {
			t.Fatalf("透明度或动效偏好未生效，像素为 %v，读取 %d 次", px, calls.Load())
		}
		off := false
		cfg.ThemeProfile.WallpaperEnabled = &off
		bus.EmitConfigChanged(cfg)
		settle()
		if pixel().R != 0 || calls.Load() != 1 || c.Theme().Accent != s.Hex("#aa0044") {
			t.Fatal("关闭壁纸应直接保留配色并释放图像")
		}
		cfg.ThemeProfile.WallpaperEnabled = nil
		bus.EmitConfigChanged(cfg)
		settle()
		if pixel().R == 0 || calls.Load() != 2 {
			t.Fatal("重新打开壁纸时应恢复图片")
		}
		tt.SetPreferences(ui.Preferences{ReduceTransparency: true, TextScale: 1.25})
		settle()
		if pixel().R != 0 || calls.Load() != 2 || c.Theme().FontSize != ui.LightTheme().FontSize*1.25 {
			t.Fatal("系统辅助偏好不应触发重新读包")
		}
		tt.SetDark(true)
		settle()
		if !c.Theme().Dark || calls.Load() != 3 {
			t.Fatalf("系统切换后读取 %d 次", calls.Load())
		}
		for range 5 {
			bus.EmitThemesUpdated()
		}
		settle()
		if calls.Load() != 4 {
			t.Fatal("同一批主题库更新应该只加载一次")
		}
		cfg.ThemeProfile = model.ThemeProfileConfig{}
		bus.EmitConfigChanged(cfg)
		settle()
		if sidebar != s.Transparent || !glow || c.Theme().Accent == s.Hex("#aa0044") {
			t.Fatal("还原内置主题未清理外部样式")
		}
		if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 || len(tt.StaticEffects()) != 0 {
			t.Fatalf("原生响应式诊断 %v，%v，%v", tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects())
		}
	})
}

// 两组基准值来自原版 deriveExternalTheme，分别涵盖半透明显式卡片和自动派生卡片。
func TestExternalPalette(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		seeds model.ThemeSeeds
		want  [14]string
	}{
		{"light", model.ThemeSeeds{Background: "#f5f7fb", Foreground: "#142033", Primary: "#0369a1", PrimaryForeground: "#ffffff", Card: "#ffffff90", CardBorder: "#cbd5e199", Border: "#94a3b880"},
			[14]string{"#c7eaff", "#002350", "#625092", "#fbfcfd", "#f4f5f6", "#fbfcfd", "#eaebec", "#dee5ec", "#424c5b", "#112f49", "#68559a", "#616772", "#c4cdd9", "#ffffff"}},
		{"dark", model.ThemeSeeds{Background: "#0d111a", Foreground: "#ebf0f8", Primary: "#38bdf8", PrimaryForeground: "#061522"},
			[14]string{"#004a73", "#cdffff", "#a7a3fb", "#0d111a", "#13171f", "#191e27", "#242832", "#3e424b", "#bfc3cc", "#cbe7f8", "#a7a3fb", "#8e929b", "#5d616a", "#061522"}},
	} {
		theme := externalPalette(model.ThemeVariant{Mode: tc.mode, Seeds: tc.seeds}, ui.Preferences{}, tc.mode)
		if theme.MenuHighlight == theme.Accent || colorContrast(theme.MenuHighlightText, theme.MenuHighlight) < 4.5 {
			t.Fatal("外部主题的菜单高亮对比度不足")
		}
		p, ok := paletteKey.Lookup(theme)
		if !ok {
			t.Fatal("外部色板未接入窗口共享颜色")
		}
		got := [...]s.Color{p.Container, p.OnContainer, p.BrandMiddle, p.Surface, p.Low, p.Card, p.High, p.Border, p.VariantText, p.Secondary, p.Tertiary, theme.TextMuted, theme.BorderStrong, theme.AccentText}
		for i, hex := range tc.want {
			if got[i] != s.Hex(hex) {
				t.Errorf("%s 颜色 %d = #%02x%02x%02x，期望 %s", tc.mode, i, got[i].R, got[i].G, got[i].B, hex)
			}
		}
	}
}

func TestWindowThemeSingleVariantAndStaleRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bus := service.NewEventBus()
		cfg := model.AppConfig{ThemeMode: "system", ThemeProfile: model.ThemeProfileConfig{Source: model.ThemeSourcePack, PackID: "one"}}
		wait := make(chan struct{})
		var light, dark atomic.Int32
		var c *ui.Context
		tt := ui.NewTester(func() {
			c = ui.Current()
			p := NewPage(&service.StudioService{}, bus, "zh-CN", false, nil)
			windowTheme(p, func() model.AppConfig { return cfg }, func(mode string) model.ActiveThemePayload {
				if mode == "light" {
					light.Add(1)
				} else {
					dark.Add(1)
					<-wait
				}
				return model.ActiveThemePayload{Found: true, Variant: model.ThemeVariant{Mode: "dark", Seeds: model.ThemeSeeds{Primary: "#ffeebb"}}}
			})
		}, 180, 96)
		defer tt.Close()
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		synctest.Wait()
		if !c.Theme().Dark || light.Load() != 1 || dark.Load() != 0 {
			t.Fatal("单变体回退导致重复读取")
		}
		tt.SetDark(true)
		synctest.Wait()
		if dark.Load() != 1 {
			t.Fatal("窗口未继续跟随系统模式")
		}
		cfg.ThemeProfile = model.ThemeProfileConfig{}
		bus.EmitConfigChanged(cfg)
		tt.Frame()
		close(wait)
		synctest.Wait()
		tt.Frame()
		if c.Theme().Accent == s.Hex("#ffeebb") {
			t.Fatal("过期的异步主题覆盖了内置色板")
		}
	})
}

func TestThemeHidesBuiltinScrollbars(t *testing.T) {
	check := func(name string, th *ui.Theme) {
		t.Helper()
		st := (ui.ScrollbarStyle{}).Resolve(th)
		if th.Scrollbar.A != 0 || st.Thumb.A != 0 || st.Hover.A != 0 || st.Active.A != 0 || st.Track.A != 0 || st.TrackWidth >= 1 {
			t.Fatalf("%s 滚动条未隐藏: theme=%+v resolved=%+v", name, th.Scrollbar, st)
		}
	}
	check("light", theme(ui.LightTheme(), schemes["white"][0], ui.Preferences{HighContrast: true}))
	check("dark", theme(ui.DarkTheme(), schemes["white"][1], ui.Preferences{HighContrast: true}))
	check("external", externalPalette(model.ThemeVariant{Mode: "dark", Seeds: model.ThemeSeeds{Background: "#090d16"}}, ui.Preferences{HighContrast: true}, "dark"))
}

func TestNativeAccentAndStatusContrast(t *testing.T) {
	contrast := func(a, b s.Color) float64 {
		x, y := luminance(a)+.05, luminance(b)+.05
		return max(x, y) / min(x, y)
	}
	for id, pair := range schemes {
		for i, base := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
			p := pair[i]
			th := theme(base, p, ui.Preferences{})
			if th.MenuHighlight == th.Accent || contrast(th.MenuHighlightText, th.MenuHighlight) < 4.5 {
				t.Errorf("%s dark=%t 菜单高亮或前景色异常", id, th.Dark)
			}
			for _, tone := range []s.Color{th.Accent, th.Success, th.Warning, th.Danger} {
				ink := tone
				if tone == th.Accent && !th.Dark {
					ink = p.OnContainer
				}
				if ratio := contrast(ink, th.Surface); ratio < 4.5 {
					t.Errorf("%s dark=%t 卡片正文面文字对比度 %.2f", id, th.Dark, ratio)
				}
				// 深色全表面叠 9% 胶囊底须 >= 4.5；浅色允许在不压黑语义色相的前提下在有色外底保持 >= 3.5。
				minTint := 4.5
				if !th.Dark {
					minTint = 3.5
				}
				for _, surface := range []s.Color{th.Background, th.Surface, th.SurfaceHover} {
					if ratio := contrast(ink, tone.Alpha(.09).Over(surface)); ratio < minTint {
						t.Errorf("%s dark=%t 文字与标签底色对比度 %.2f", id, th.Dark, ratio)
					}
				}
			}
			for _, fill := range []s.Color{th.Accent, th.AccentHover, th.AccentPressed} {
				if ratio := contrast(th.AccentText, fill); ratio < 4.5 {
					t.Errorf("%s dark=%t 选中态前景对比度 %.2f", id, th.Dark, ratio)
				}
			}
			baseFill, ink := primaryButtonColors(th, p.Primary)
			for _, fill := range []s.Color{baseFill, baseFill.Mix(s.Hex("#fff"), .06), baseFill.Mix(s.Hex("#000"), .08)} {
				if ratio := contrast(ink, fill); ratio < 4.5 {
					t.Errorf("%s dark=%t 按钮文字对比度 %.2f", id, th.Dark, ratio)
				}
			}
		}
	}
}

func TestExternalThemeUsesReadableInkWithoutReplacingSeed(t *testing.T) {
	primary := s.Hex("#40162d")
	theme := externalPalette(model.ThemeVariant{Mode: "dark", Seeds: model.ThemeSeeds{Background: "#130d10", Primary: "#40162d", Error: "#351720"}}, ui.Preferences{Accent: s.Hex("#298b47")}, "dark")
	details, ok := windowDetails.Lookup(theme)
	if !ok || theme.Accent != primary || theme.AccentText != s.Hex("#fff") {
		t.Fatal("系统强调色不应覆盖主题包按钮的底色或前景色")
	}
	if (luminance(details.title)+.05)/(luminance(theme.Surface)+.05) < 4.5 {
		t.Fatal("深色主题标题对比度不足")
	}
	if (luminance(theme.Danger)+.05)/(luminance(theme.Danger.Alpha(.09).Over(theme.Surface))+.05) < 4.5 {
		t.Fatal("错误提示在带色底上对比度不足")
	}
}

func TestBuiltinThemeAccents(t *testing.T) {
	for _, tc := range []struct{ name, day, night, container, title string }{
		{"white", "#0284C7", "#38BDF8", "#E0F2FE", "#075985"},
		{"blue", "#0284C7", "#38BDF8", "#E0F2FE", "#075985"},
		{"green", "#047857", "#34D399", "#D1FAE5", "#064E3B"},
		{"red", "#BE123C", "#FB7185", "#FFE4E6", "#881337"},
	} {
		pair := schemes[tc.name]
		light := theme(ui.LightTheme(), pair[0], ui.Preferences{})
		dark := theme(ui.DarkTheme(), pair[1], ui.Preferences{})
		swatch, _ := PaletteSwatch(tc.name)
		if light.Accent != s.Hex(tc.day) || dark.Accent != s.Hex(tc.night) ||
			pair[0].Container != s.Hex(tc.container) || pair[0].OnContainer != s.Hex(tc.title) ||
			light.Resolve(swatch) != light.Accent || dark.Resolve(swatch) != dark.Accent {
			t.Errorf("%s 主色、选中态或设置色样不一致", tc.name)
		}
	}
}

func TestInactiveWindowKeepsAccentColor(t *testing.T) {
	check := func(name string, mount func(), want s.Color) {
		t.Helper()
		var painted s.Color
		var active ui.Reader[bool]
		tt := ui.NewTester(func() {
			active = ui.Current().WindowActive()
			mount()
			ui.Row().Style(s.Width(64), s.Height(32)).Children(func() {
				ui.Box().Style(s.Width(32), s.Height(32), s.Background(s.Palette.Accent))
				ui.Box().Style(s.Width(32), s.Height(32)).Draw(func(p *ui.Painter, r ui.Rect) {
					painted = p.Theme().Accent
					p.Fill(r, painted, 0)
				})
			})
		}, 64, 32)
		defer tt.Close()
		tt.Frame()
		beforeStyle := tt.Image().RGBAAt(16, 16)
		beforePaint := tt.Image().RGBAAt(48, 16)
		tt.SetWindowActive(false)
		afterStyle := tt.Image().RGBAAt(16, 16)
		afterPaint := tt.Image().RGBAAt(48, 16)
		if active.Peek() {
			t.Fatalf("%s 失焦后 WindowActive 仍为 true", name)
		}
		wantRGBA := color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}
		if beforeStyle != wantRGBA || afterStyle != wantRGBA || beforePaint != wantRGBA || afterPaint != wantRGBA || painted != want {
			t.Fatalf("%s 失焦后强调色改变: style=%v->%v paint=%v->%v theme=%v want=%v",
				name, beforeStyle, afterStyle, beforePaint, afterPaint, painted, wantRGBA)
		}
	}
	check("builtin-light", func() {
		ApplyTheme(model.AppConfig{ThemeMode: "light", ThemePalette: "white"})
	}, s.Hex("#0284C7"))
	check("builtin-dark", func() {
		ApplyTheme(model.AppConfig{ThemeMode: "dark", ThemePalette: "white"})
	}, s.Hex("#38BDF8"))
	check("external-light", func() {
		th := externalPalette(model.ThemeVariant{Mode: "light", Seeds: model.ThemeSeeds{Primary: "#aa0044"}}, ui.Preferences{}, "light")
		ui.Current().SetTheme(th)
	}, s.Hex("#aa0044"))
}

func TestPrimaryAndDangerFillHoverContrast(t *testing.T) {
	regionContrast := func(img *image.RGBA, r ui.Rect, width float32) (bg, fg color.RGBA, best float64) {
		scale := float32(img.Bounds().Dx()) / width
		x0, y0 := int((r.X+4)*scale), int((r.Y+3)*scale)
		x1, y1 := int((r.X+r.W-4)*scale), int((r.Y+r.H-3)*scale)
		bg = img.RGBAAt(int((r.X+6)*scale), int((r.Y+r.H/2)*scale))
		bgC := s.Color{R: bg.R, G: bg.G, B: bg.B, A: 255}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px := img.RGBAAt(x, y)
				if ratio := colorContrast(bgC, s.Color{R: px.R, G: px.G, B: px.B, A: 255}); ratio > best {
					best, fg = ratio, px
				}
			}
		}
		return bg, fg, best
	}
	cases := []struct {
		name           string
		mount          func()
		wantLightWhite bool
	}{
		{"white-light", func() { ApplyTheme(model.AppConfig{ThemeMode: "light", ThemePalette: "white"}) }, true},
		{"white-dark", func() { ApplyTheme(model.AppConfig{ThemeMode: "dark", ThemePalette: "white"}) }, false},
		{"green-light", func() { ApplyTheme(model.AppConfig{ThemeMode: "light", ThemePalette: "green"}) }, false},
		{"green-dark", func() { ApplyTheme(model.AppConfig{ThemeMode: "dark", ThemePalette: "green"}) }, false},
		{"red-light", func() { ApplyTheme(model.AppConfig{ThemeMode: "light", ThemePalette: "red"}) }, false},
		{"red-dark", func() { ApplyTheme(model.AppConfig{ThemeMode: "dark", ThemePalette: "red"}) }, false},
		{"ext-bright", func() {
			ui.Current().SetTheme(externalPalette(model.ThemeVariant{Mode: "dark", Seeds: model.ThemeSeeds{Background: "#0f172a", Foreground: "#f8fafc", Primary: "#facc15"}}, ui.Preferences{}, "dark"))
		}, false},
		{"ext-dark", func() {
			ui.Current().SetTheme(externalPalette(model.ThemeVariant{Mode: "light", Seeds: model.ThemeSeeds{Background: "#ffffff", Foreground: "#0f172a", Primary: "#1e293b"}}, ui.Preferences{}, "light"))
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(func() {
				tc.mount()
				ui.Row().Style(s.Gap(8), s.Padding(8)).Children(func() {
					// 模拟底层自带 Hover(TextColor(Accent)) 的基础按钮，验证 PrimaryFillStyle 悬停时不串色。
					ui.ButtonBase().Label("Primary").Style(
						s.Width(76), s.Height(28), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.TextColor(s.Palette.Accent)), PrimaryFillStyle(),
					).Children(func() { ui.Text("MM").Style(s.FontSize(13), s.FontWeight(s.Bold)) })
					ui.ButtonBase().Label("Danger").Style(
						s.Width(76), s.Height(28), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.TextColor(s.Palette.Danger)), DangerFillStyle(),
					).Children(func() { ui.Text("MM").Style(s.FontSize(13), s.FontWeight(s.Bold)) })
					ui.Row().Label("Badge").Style(
						s.Width(76), s.Height(24), s.Align(s.Center), s.Justify(s.Center),
						PrimarySolidStyle(), s.Radius(99),
					).Children(func() { ui.Text("MM").Style(s.FontSize(12), s.FontWeight(s.Bold)) })
				})
			}, 280, 48)
			defer tt.Close()
			tt.SetScale(2)
			tt.Frame()
			for _, label := range []string{"Primary", "Danger"} {
				rect, ok := tt.Find(label)
				if !ok {
					t.Fatalf("未找到 %s 按钮", label)
				}
				if bg, fg, ratio := regionContrast(tt.Image(), rect, 280); ratio < 4.5 {
					t.Fatalf("%s 静息态对比度不足 %.2f (bg=%v fg=%v)", label, ratio, bg, fg)
				}
				if err := tt.Hover(label); err != nil {
					t.Fatal(err)
				}
				if bg, fg, ratio := regionContrast(tt.Image(), rect, 280); ratio < 4.5 {
					t.Fatalf("%s 悬停态对比度不足 %.2f (bg=%v fg=%v)", label, ratio, bg, fg)
				}
			}
			badgeRect, ok := tt.Find("Badge")
			if !ok {
				t.Fatal("未找到 Badge")
			}
			bg, fg, ratio := regionContrast(tt.Image(), badgeRect, 280)
			if ratio < 4.5 {
				t.Fatalf("Badge 对比度不足 %.2f (bg=%v fg=%v)", ratio, bg, fg)
			}
			if tc.wantLightWhite && (fg.R < 235 || fg.G < 235 || fg.B < 235) {
				t.Fatalf("浅色默认实心主色徽章应为深蓝底白字，实际 bg=%v fg=%v", bg, fg)
			}
		})
	}
}
