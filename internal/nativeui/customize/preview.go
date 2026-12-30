package customize

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var layer = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill))

func (e *workbench) canCompare() bool {
	d := e.doc.Get()
	return slices.ContainsFunc(d.Variants, func(v model.EditableThemeVariant) bool { return v.Mode != d.Variants[0].Mode })
}

func (e *workbench) stageView() {
	kit.Toolbar(func() {
		ui.DynamicOn(e.canCompare, func(canCompare bool) {
			names := []string{e.T("themeWorkbenchSceneHome"), e.T("themeWorkbenchSceneChat")}
			icons := []string{"sparkles", "message-square"}
			if canCompare {
				names = append(names, e.T("themeWorkbenchSceneCompare"))
				icons = append(icons, "columns-2")
			}
			segmented(e.scene, icons, names...).Label(e.T("composerHudPreviewBadge"))
		})
		kit.Spacer()
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			if e.canReloadLocal() {
				outline("refresh-cw", "", e.reloadLocalPreview).Disabled(e.busy).Label(e.T("themeWorkbenchReloadLocal")).Tooltip(e.T("themeWorkbenchReloadLocal")).Style(s.Height(32))
			}
			ui.Show(func() bool { return e.scene.Get() != 2 }, func() {
				outline("panel-left", "", e.toggleSidebar).Style(s.Height(32)).Checked(e.sidebar).Label(e.T("themeWorkbenchToggleSidebar")).Tooltip(e.T("themeWorkbenchToggleSidebar"))
			})
			outline("contrast", e.T("themeWorkbenchStrongContrast"), func() { e.strong.Set(!e.strong.Peek()) }).Checked(e.strong).Style(s.Height(32))
			ui.DynamicOn(e.wallpapers.Get, func(visible bool) {
				icon, key := "image-off", "themeWorkbenchWallpaperHidden"
				if visible {
					icon, key = "image", "themeWorkbenchWallpaperShown"
				}
				outline(icon, e.T(key), func() { e.wallpapers.Set(!visible) }).Style(s.Height(32))
			})
			ui.DynamicOn(e.expanded.Get, func(full bool) {
				icon, key := "maximize-2", "themeWorkbenchFullscreen"
				if full {
					icon, key = "minimize-2", "themeWorkbenchExitFullscreen"
				}
				outline(icon, "", func() { e.expanded.Set(!full) }).Checked(full).Label(e.T(key)).Tooltip(e.T(key)).Style(s.Height(32))
			})
		})
	})
	ui.Show(func() bool { return e.doc.Get().Manifest.ComposerPet != nil }, func() { kit.Toolbar(func() { ui.Dynamic(e.petControls) }) })
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(12), kit.TabMotion(e.scene.Get)).Children(func() {
		ui.Dynamic(func() {
			doc, idx, scene := e.doc.Get(), e.variant.Get(), e.scene.Get()
			v := doc.Variants[idx]
			other := slices.IndexFunc(doc.Variants, func(o model.EditableThemeVariant) bool { return o.Mode != v.Mode })
			state := stageState{sidebar: e.sidebar.Get(), wallpapers: e.wallpapers.Get(), strong: e.strong.Get(), pose: e.pose.Get(), stage: e.stage.Get(), pet: doc.Manifest.ComposerPet}
			if scene == 2 && other >= 0 {
				light, dark := v, doc.Variants[other]
				if v.Mode == "dark" {
					light, dark = dark, light
				}
				state.sidebar = false
				state.compact = true
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch), s.When(func() bool { return ui.Current().Size().Get().Width >= 1280 }, s.Direction(s.Horizontal))).Children(func() {
					e.scenePanel(light, state)
					e.scenePanel(dark, state)
				})
			} else {
				state.chat = scene == 1
				e.scenePanel(v, state)
			}
			e.contrastChecks(colorsFor(v, state.strong))
		})
	})
	if !e.Private && len(e.warnings) > 0 {
		ui.Text(strings.Join(e.warnings, " · ")).Style(kit.MutedStyle, s.MaxLines(2)).Tooltip(strings.Join(e.warnings, "\n"))
	}
}

func (e *workbench) toggleSidebar() { e.sidebar.Set(!e.sidebar.Peek()) }

type stageState struct {
	chat, compact, sidebar, wallpapers, strong bool
	stage, pose                                string
	pet                                        *model.ThemeComposerPet
}

func (e *workbench) scenePanel(v model.EditableThemeVariant, state stageState) {
	p := colorsFor(v, state.strong)
	ui.Column().Style(s.MinHeight(0), s.MinWidth(0), s.Grow(1), s.Background(p.side.Over(p.bg)), s.TextColor(p.fg), s.FontSize(11), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 2, Blur: 5, Color: s.RGBA(0, 0, 0, .08)})).Children(func() {
		if !state.sidebar {
			e.previewChrome(p, true, state.compact)
		}
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Padding(0, 8, 8, 8), s.When(state.sidebar, s.Padding(8, 8, 8, 0))).Children(func() {
			if state.sidebar {
				e.previewSidebar(p)
			}
			ui.Column().Style(s.Width(0), s.Grow(1), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(14), s.Overflow(s.Clip)).Children(func() { e.sceneContent(v, p, state) })
		})
		if state.compact {
			ui.Text(e.mode(v.Mode)).Style(s.Position(s.Absolute), s.Bottom(10), s.Right(10), s.Padding(2, 8), s.FontSize(10), s.FontWeight(s.Semibold), s.Radius(6), s.Background(s.RGBA(0, 0, 0, .55)), s.TextColor(s.Hex("#fff")))
		}
	})
}

func (e *workbench) sceneContent(v model.EditableThemeVariant, p palette, state stageState) {
	spec := v.Wallpapers.Home
	if state.chat {
		spec = v.Wallpapers.Chat
	}
	if spec == nil {
		spec = v.Wallpapers.Background
	}
	if !state.wallpapers {
		spec = nil
	}
	var notes []string
	if spec != nil {
		if note := e.wallpaper(spec, v.Mode, state.strong, ui.Cover, !state.chat); note != "" {
			notes = append(notes, note)
		}
		if !state.chat {
			homeFade(p.bg)
		}
	}
	if !state.chat {
		ui.Box().Style(layer, ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .5, Y: 0}, Stops: []ui.GradientStop{{Color: p.glow}, {At: .5, Color: s.Transparent}}}))
	} else {
		ui.Row().Style(s.Padding(10, 14), s.Align(s.Center), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.border)).Children(func() {
			ui.Text(e.T("themePreviewLightPresets")).Style(s.FontWeight(s.Medium), s.MaxLines(1))
			kit.Spacer()
			kit.Icon("ellipsis-vertical", 12)
			kit.Icon("panel-right", 12)
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.AlignSelf(s.Center), s.Grow(1), s.MinHeight(0), s.Padding(32, 28, 20, 28), s.When(state.compact, s.Padding(7, 14)), s.When(state.chat, s.Padding(14, 20), s.MaxWidth(490), s.Gap(8))).Children(func() {
		if state.chat && state.wallpapers && v.Wallpapers.ChatColumn != nil {
			if note := e.wallpaper(v.Wallpapers.ChatColumn, v.Mode, state.strong, ui.FillBox, false); note != "" {
				notes = append(notes, note)
			}
		}
		if state.chat {
			ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() { e.chatSample(v, p) })
		} else {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Overflow(s.Clip)).Children(func() {
				label := e.T("themePreviewGreeting")
				if spec != nil {
					label = e.T("themePreviewWelcome")
				} else if !state.compact {
					ui.Icon(brandMark).Style(s.Width(36), s.Height(36), s.TextColor(p.accent), s.Opacity(.8))
				}
				ui.Text(label).Style(s.FontSize(16), s.MaxLines(1), s.FontWeight(s.Medium), s.LetterSpacing(-.3), s.When(state.compact, s.FontSize(13)), s.When(spec != nil, s.Padding(10, 20), s.Radius(16), s.BorderWidth(1), s.BorderColor(p.cardBorder), s.Background(p.bg.Alpha(.76))))
			})
		}
		if note := e.sprite(v.Mode, state.stage, state.pose, state.pet); note != "" {
			notes = append(notes, note)
		}
		e.composerSample(p, state)
	})
	if len(notes) != 0 {
		ui.Text(strings.Join(notes, " · ")).Style(s.Padding(5), s.FontSize(11), s.TextColor(s.Palette.Warning), s.MaxLines(2))
	}
}

func homeFade(bg s.Color) {
	ui.Box().Style(layer, ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: bg.Alpha(0), At: 0}, {Color: bg.Alpha(0), At: .16}, {Color: bg.Alpha(.35), At: .44}, {Color: bg.Alpha(.74), At: .68}, {Color: bg.Alpha(.94), At: .86}, {Color: bg, At: 1},
	}}))
}

var brandMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="36" height="36" viewBox="0 0 40 40"><path d="M20 7.5C22.4 7.5 24.3 9.2 26.2 13.6L32.8 29.2C33.8 31.6 31.4 33.7 29.1 32.1C26.2 30.1 23.6 25.4 20 25.4C16.4 25.4 13.8 30.1 10.9 32.1C8.6 33.7 6.2 31.6 7.2 29.2L13.8 13.6C15.7 9.2 17.6 7.5 20 7.5Z" fill="currentColor"/></svg>`))

func (e *workbench) previewChrome(p palette, collapsed, compact bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(18), s.TextColor(p.fg.Alpha(.7)), s.When(collapsed, s.Padding(0, 12), s.Height(32))).Children(func() {
		ui.Row().Style(s.Gap(5)).Children(func() {
			for _, col := range []string{"#ff5f57", "#febc2e", "#28c840"} {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex(col)))
			}
		})
		if !compact {
			kit.IconButton("panel-left", e.T("themeWorkbenchToggleSidebar"), e.toggleSidebar).Style(s.Width(16), s.Height(16), s.TextColor(p.fg.Alpha(.7)))
		}
		kit.Icon("arrow-left", 11)
		kit.Icon("arrow-right", 11).Style(s.Opacity(.55))
		kit.Icon("search", 11)
		if collapsed {
			kit.Spacer()
			kit.Icon("ellipsis-vertical", 11)
			kit.Icon("panel-right", 12)
		}
	})
}

func (e *workbench) previewSidebar(p palette) {
	ui.Column().Style(s.Width(168), s.Padding(0, 10), s.Gap(10), s.FontSize(10.5), s.Overflow(s.Clip)).Children(func() {
		e.previewChrome(p, false, false)
		ui.Row().Style(s.Padding(6, 10), s.Gap(6), s.Align(s.Center), s.Background(p.card), s.BorderColor(p.cardBorder), s.BorderWidth(1), s.Radius(8)).Children(func() {
			kit.Icon("plus", 11)
			ui.Text(e.T("themePreviewNewConversation")).Style(s.MaxLines(1))
		})
		for _, item := range []struct{ icon, key string }{{"clock", "themePreviewAutomations"}, {"sliders-horizontal", "themePreviewCustomizations"}, {"folder", "themePreviewWorkspaces"}, {"message-square", "themePreviewConversations"}} {
			ui.Row().Style(s.Gap(6), s.Padding(2, 8), s.Align(s.Center)).Children(func() { kit.Icon(item.icon, 11); ui.Text(e.T(item.key)).Style(s.MaxLines(1)) })
		}
		for _, key := range []string{"themePreviewBackoff", "themePreviewLightPresets", "themePreviewWebhook"} {
			active := key == "themePreviewLightPresets"
			workspace := "acme-payments"
			if active {
				workspace = "antigravity-studio"
			}
			ui.Column().Style(s.Gap(2), s.Padding(6, 8), s.Radius(8), s.When(active, s.Background(p.card))).Children(func() {
				ui.Text(e.T(key)).Style(s.MaxLines(1), s.FontWeight(s.Medium))
				ui.Text(workspace).Style(s.MaxLines(1), s.FontSize(9.5), s.Opacity(.65))
			})
		}
		kit.Spacer()
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(4, 8)).Children(func() { kit.Icon("settings", 11); ui.Text(e.T("navSettings")) })
	})
}

func (e *workbench) composerSample(p palette, state stageState) {
	key, control, policy := "themePreviewAsk", "lock", "policyPresetDefault"
	if state.chat {
		key, control, policy = "themePreviewReply", "shield", "themePreviewTurbo"
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(440), s.AlignSelf(s.Center), s.NoShrink(true), s.Padding(4), s.FontSize(10), s.Background(p.card.Mix(p.bg, .14)), s.BorderWidth(1), s.BorderColor(p.cardBorder), s.Radius(16)).Children(func() {
		if !state.chat {
			ui.Row().Style(s.Padding(4, 10, 6, 10), s.Gap(5), s.Align(s.Center)).Children(func() {
				kit.Icon("sparkles", 10).Style(s.TextColor(p.accent))
				ui.Text(e.T("themePreviewNewWorkspace")).Style(s.MaxLines(1))
				kit.Icon("chevron-down", 10)
				if !state.compact {
					kit.Icon("folder", 10)
					ui.Text("antigravity-studio").Style(s.Opacity(.65), s.MaxLines(1))
					kit.Icon("chevron-down", 10)
				}
			})
		}
		ui.Column().Style(s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(12), s.Padding(8, 12), s.Gap(10)).Children(func() {
			ui.Text(e.T(key)).Style(s.FontSize(11), s.TextColor(p.fg.Alpha(.65)), s.MaxLines(1))
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				kit.Icon("plus", 12)
				ui.Text("Gemini 4 Neon").Style(s.MaxLines(1))
				kit.Icon("chevron-down", 10)
				kit.Spacer()
				if !state.compact {
					kit.Icon(control, 10)
					ui.Text(e.T(policy)).Style(s.Opacity(.7), s.MaxLines(1))
					kit.Icon("chevron-down", 10)
					kit.Icon("mic", 11)
				}
				ui.Box().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(12), s.Background(p.accent), s.TextColor(p.button)).Children(func() { kit.Icon("arrow-right", 11) })
			})
		})
	})
}

// 根据词典中的占位符顺序渲染文件、行内代码和链接，各语言无需拆句。
func (e *workbench) previewLine(key string, fields map[string]ui.Span) ui.Element {
	text := e.T(key)
	var spans []ui.Span
	for text != "" {
		before, rest, ok := strings.Cut(text, "{")
		spans = append(spans, ui.Span{Text: before})
		if !ok {
			break
		}
		var name string
		name, text, _ = strings.Cut(rest, "}")
		if field, ok := fields[name]; ok {
			spans = append(spans, field)
		}
	}
	return ui.Spans(spans)
}

func (e *workbench) chatSample(v model.EditableThemeVariant, p palette) {
	file := e.Mask(v.FileName)
	if e.Private || file == "" {
		file = v.Mode + ".json"
	}
	if !strings.Contains(file, "/") {
		file = "themes/" + file
	}
	e.previewLine("themePreviewQuestion", map[string]ui.Span{"file": {Text: file, Style: s.Of(s.Font("monospace"), s.TextColor(p.code))}}).Style(s.AlignSelf(s.End), s.MaxWidth(s.Percent(82)), s.MaxLines(2), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder), s.Radius(12), s.Padding(8, 12))
	ui.Row().Style(s.Align(s.Center), s.FontSize(10), s.Gap(4), s.Opacity(.65)).Children(func() {
		ui.Text(e.T("themePreviewThought", "seconds", "2"))
		kit.Icon("chevron-right", 10)
	})
	ui.Row().Style(s.Align(s.Center), s.FontSize(10.5), s.Gap(5), s.TextColor(p.fg.Alpha(.65)), s.Wrap(true)).Children(func() {
		kit.Icon("circle-check", 12).Style(s.TextColor(colorOr(v.Seeds.Success, s.Palette.Success)))
		e.previewLine("themePreviewValidated", map[string]ui.Span{"file": {Text: file, Style: s.TextColor(p.link)}})
		for _, check := range []struct {
			key   string
			color s.Color
		}{{"themePreviewNoWarnings", colorOr(v.Seeds.Warning, s.Palette.Warning)}, {"themePreviewNoErrors", colorOr(v.Seeds.Error, s.Palette.Danger)}} {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(check.color))
				ui.Text(e.T(check.key)).Style(s.FontSize(9.5))
			})
		}
	})
	e.previewLine("themePreviewResponse", map[string]ui.Span{
		"code": {Text: "codeForeground", Style: s.Of(s.Font("monospace"), s.TextColor(p.code), s.Background(p.fg.Alpha(.06)), s.Radius(4), s.Padding(2, 4))},
		"link": {Text: e.T("themePreviewLink"), Style: s.TextColor(p.link)},
	}).Style(s.LineHeight(1.625))
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Font("monospace"), s.Background(p.fg.Alpha(.04)), s.Radius(8), s.Padding(12), s.BorderWidth(1), s.BorderColor(p.cardBorder)).Children(func() {
		ui.Text("// "+e.T("themePreviewCodeComment")).Style(s.TextColor(p.comment), s.FontSize(11), s.MaxLines(1))
		t := v.Syntax
		line := func(tokens ...string) {
			ui.Row().Style(s.Gap(4), s.Overflow(s.Clip)).Children(func() {
				for i := 0; i < len(tokens); i += 2 {
					ui.Text(tokens[i]).Style(s.TextColor(colorOr(tokens[i+1], p.code)), s.FontSize(11), s.NoWrap(true))
				}
			})
		}
		line("const", t.Keyword, "theme", t.Variable, ":", t.Punctuation, "Theme", t.ClassName, "=", t.Operator, "palette", t.Function, "(", t.Punctuation, fmt.Sprintf("%q", v.Mode), t.String, ",", t.Punctuation, "1", t.Number, ")", t.Punctuation)
		line("<", t.Punctuation, "code", t.Tag, "class", t.AttrName, "=", t.Operator, `"theme"`, t.AttrValue, ">", t.Punctuation, "String", t.Builtin, "(", t.Punctuation, "/^#/", t.Regex, ")", t.Punctuation, "</code>", t.Tag)
		line("−", cmp.Or(t.Deleted, v.Seeds.Error), "primary", t.Property, "=", t.Operator, "DEFAULT", t.Constant)
		line("+", cmp.Or(t.Inserted, v.Seeds.Success), "primary", t.Property, "=", t.Operator, fmt.Sprintf("%q", v.Seeds.Primary), t.String)
	})
}

func (e *workbench) contrastChecks(p palette) {
	card := p.card.Over(p.bg)
	ui.Row().Style(kit.ToolbarStyle, s.Gap(10), s.Padding(8, 14), s.NoShrink(true), s.BorderWidth(1), s.Radius(12), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Background(func() s.Color { return kit.Colors().Surface }), s.FontSize(11)).Children(func() {
		all := true
		for _, item := range []struct {
			key    string
			fg, bg s.Color
			min    float64
		}{
			{"themeWorkbenchContrastBody", p.fg, p.bg, 4.5}, {"themeWorkbenchContrastButton", p.button, p.accent, 4.5},
			{"themeWorkbenchContrastCode", p.code, card, 3}, {"themeWorkbenchContrastComment", p.comment, card, 3},
		} {
			ratio := contrast(item.fg, item.bg)
			color := s.Palette.Success
			grade := "AA"
			if ratio >= 7 {
				grade = "AAA"
			}
			if ratio < item.min {
				all = false
				color = s.Palette.Warning
				grade = fmt.Sprintf("<%g", item.min)
			}
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Tooltip(fmt.Sprintf("%.2f ∶ 1  /  ≥ %.1f", ratio, item.min)).Children(func() {
				ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), ui.GradientFill(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{At: .5, Color: item.fg}, {At: .5, Color: item.bg}}}))
				ui.Text(e.T(item.key)).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(fmt.Sprintf("%.1f:1", ratio)).Style(s.FontWeight(s.Semibold))
				ui.Text(grade).Style(s.TextColor(color), s.Background(color.Alpha(.15)), s.Radius(4), s.Padding(1, 4), s.FontSize(10), s.FontWeight(s.Bold))
			})
		}
		kit.Spacer()
		if all {
			kit.Icon("circle-check", 12).Style(s.TextColor(s.Palette.Success))
			ui.Text(e.T("themeWorkbenchContrastAllPass")).Style(s.TextColor(s.Palette.TextMuted))
		} else {
			kit.Icon("circle-alert", 12).Style(s.TextColor(s.Palette.Warning))
			ui.Text(e.T("themeWorkbenchContrastWarn")).Style(s.TextColor(s.Palette.TextMuted))
		}
	})
}
