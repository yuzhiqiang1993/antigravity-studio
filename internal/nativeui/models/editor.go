package models

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type providerEditor struct {
	*screen
	*connection
	initial                    *model.Provider
	original                   []model.ProviderModelBinding
	id, presetID               string
	presets                    []model.ProviderPresetTemplate
	step, category, filter     *ui.Signal[int]
	search, find, message, raw *ui.Signal[string]
	rows                       *ui.Signal[[]*choice]
	modelScroll                *ui.ScrollState
	loading                    *ui.Signal[bool]
	testing                    *ui.Signal[int]
	dirty, closed              bool
	testTotal                  int
}

func newID() string {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func (v *screen) openEditor(d *snapshot, initial *model.Provider) {
	p := model.Provider{ID: "p_" + newID(), Enabled: true, Protocol: protocols[0], MaxRetries: 2}
	step := 0
	if initial != nil {
		p = *initial
		step = 1
	}
	var rows []*choice
	for _, b := range d.bindings[p.ID] {
		rows = append(rows, newChoice(b, true))
	}
	e := &providerEditor{screen: v, connection: newConnection(p), initial: initial, original: d.bindings[p.ID], id: p.ID, presets: d.presets,
		step: ui.NewSignal(step), category: ui.NewSignal(0), filter: ui.NewSignal(0),
		search: ui.NewSignal(""), find: ui.NewSignal(""), message: ui.NewSignal(""), raw: ui.NewSignal(""),
		modelScroll: ui.NewScrollState(), rows: ui.NewSignalFunc(rows, slices.Equal), loading: ui.NewSignal(false), testing: ui.NewSignal(0),
	}
	v.editor.Set(e)
}

func (e *providerEditor) close() {
	e.closed = true
	if e.editor.Peek() == e {
		e.editor.Set(nil)
	}
}
func (e *providerEditor) busy() bool { return e.loading.Get() || e.saving() || e.testing.Get() > 0 }
func (e *providerEditor) mark()      { e.dirty = true; e.message.Set("") }
func (e *providerEditor) changed() {
	e.mark()
	e.raw.Set("")
	for _, row := range e.rows.Peek() {
		row.probe.Set(nil)
	}
}
func (e *providerEditor) goStep(i int) { e.message.Set(""); e.step.Set(i) }

func (e *providerEditor) render(panel ui.Element) {
	title := e.T("providerAddTitle")
	if e.initial != nil {
		title = e.T("providerEditTitle", "name", e.providerName(*e.initial))
	}
	win := ui.Current().Size()
	// 连接表单按内容收起。模型列表按未筛选的行数定高，避免搜索时窗口跳动。
	kit.StyleDialogPanel(panel, title, 880, .92).Style(s.Height(func() s.Length {
		switch e.step.Get() {
		case 1:
			return s.Auto
		case 2:
			if len(e.rows.Get()) < 3 {
				return s.Px(520)
			}
		}
		return s.Px(670)
	}))
	kit.DialogHeading(kit.DialogSpec{Title: title, Icon: "layers", HeaderExtra: e.steps, CloseLabel: e.T("commonClose"), OnClose: func() { e.editor.Set(nil) }, CloseDisabled: e.saving}).
		Style(s.Padding(16, 24), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.55)))
	motion := kit.TabMotion(e.step.Get)
	ui.DynamicOn(e.step.Get, func(step int) {
		ui.Column().Style(motion, fill, s.MinHeight(0), s.Gap(14), s.Padding(16, 24), s.When(step == 2, s.Gap(10), s.Padding(14, 24)),
			s.When(func() bool { return win.Get().Width < 800 }, s.Padding(10, 14), s.Gap(8))).Children(func() {
			switch step {
			case 0:
				e.presetPage()
			case 1:
				e.connectionPage()
			case 2:
				e.selectionPage()
			}
			ui.Dynamic(func() {
				if e.loading.Get() {
					ui.ProgressBar(-1.0).Label(e.T("commonLoading"))
				}
				if msg := e.message.Get(); msg != "" {
					ui.Row().Style(line, s.Radius(8), s.BorderWidth(1), s.Padding(10, 14), tone(s.Palette.Danger)).Children(func() {
						kit.Icon("circle-alert", 16)
						ui.Text(msg).Style(fill, s.FontSize(12), s.MaxLines(3)).Tooltip(msg)
					})
				}
			})
		})
		e.footer(step)
	})
}

func (e *providerEditor) steps() {
	start := 0
	if e.initial != nil {
		start = 1
	}
	labels := []string{e.T("providerStepPreset"), e.T("providerStepConnection"), e.T("providerStepModels")}
	window := ui.Current().Size()
	ui.Row().Style(line, s.Gap(6)).Children(func() {
		for i := start; i < len(labels); i++ {
			if i > start {
				ui.Box().Style(s.Width(16), s.Height(1), s.Background(s.Palette.Border), s.When(func() bool { return e.step.Get() >= i }, s.Background(s.Palette.Accent.Alpha(.45))), feedback)
			}
			ui.ButtonBase().Label(labels[i]).Tooltip(labels[i]).Disabled(func() bool { return e.busy() || i >= e.step.Get() }).OnClick(func() { e.goStep(i) }).
				Style(s.Disabled(s.Opacity(1)), s.Gap(6), s.Padding(4, 6), s.Radius(6), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover)), s.When(func() bool { return e.step.Get() == i }, s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold)),
					feedback).Children(func() {
				ui.Box().Style(center, s.Width(20), s.Height(20), s.Radius(99), s.FontSize(13), s.FontWeight(s.Semibold), feedback, s.Dynamic(func() s.Attr {
					c := kit.Colors()
					if i < e.step.Get() {
						return s.Of(s.Background(c.Container), s.TextColor(c.OnContainer), s.BorderWidth(1), s.BorderColor(c.Primary.Alpha(.3)))
					}
					if i == e.step.Get() {
						fill, ink := kit.PrimarySolidColors()
						return s.Of(s.Background(fill), s.TextColor(ink))
					}
					return s.Background(c.Variant)
				})).Children(func() {
					ui.DynamicOn(func() bool { return i < e.step.Get() }, func(past bool) {
						if past {
							kit.Icon("check", 11)
						} else {
							ui.Text(strconv.Itoa(i - start + 1))
						}
					})
				})
				ui.Show(func() bool { return window.Get().Width >= 650 }, func() { ui.Text(labels[i]).Style(s.FontSize(13), s.MaxWidth(125), s.SingleLine(true)) })
			})
		}
	})
}

func (e *providerEditor) footer(step int) {
	window := ui.Current().Size()
	compact := func() bool { return window.Get().Width < 800 || window.Get().Height < 560 }
	large := s.Of(kit.DialogButtonStyle, s.When(compact, s.Height(32), s.Padding(0, 9)))
	ui.Row().Style(kit.DialogActions, s.Padding(14, 24, 16), s.When(compact, s.Padding(8, 14), s.Gap(6))).Children(func() {
		if step > 1 || step == 1 && e.initial == nil {
			ui.DynamicOn(compact, func(small bool) {
				back := func() { e.goStep(step - 1) }
				label := e.T("providerPrevStep")
				if small {
					kit.IconButton("arrow-left", label, back).Style(ghost).Disabled(e.busy)
				} else {
					action("", label, back).Style(large, ghost, s.TextColor(s.Palette.Accent)).Disabled(e.busy)
				}
			})
		}
		if step != 0 && !e.Private {
			ui.Show(func() bool { return e.data.Get().developer }, func() {
				action("", e.T("providerViewModelsResponse"), func() {
					if e.raw.Peek() == "" {
						e.discover(true)
					} else {
						e.showRaw()
					}
				}).Style(outline).Disabled(e.busy)
			})
		}
		kit.Spacer()
		switch step {
		case 1:
			action("", e.manualLabel(), func() { e.goStep(2) }).Style(large, outline, s.FontWeight(s.Medium)).Disabled(e.busy)
		case 2:
			ui.DynamicOn(compact, func(small bool) {
				if small {
					kit.IconButton("refresh-cw", e.T("modelsFetchModels"), e.fetch).Style(outline).Disabled(e.busy)
					return
				}
				ui.Text(func() string { return e.T("providerFilterSelected", "count", strconv.Itoa(len(e.selected()))) }).Style(dim, s.SingleLine(true))
				action("refresh-cw", e.T("modelsFetchModels"), e.fetch).Style(large, outline).Disabled(e.busy)
			})
		}
		kit.DialogOutlineButton(e.T("commonCancel"), "", func() { e.editor.Set(nil) }).Style(large).Disabled(e.saving)
		if step != 0 {
			ui.Dynamic(func() {
				icon, label, click := "", e.T("commonSave"), e.save
				if e.saving() {
					icon, label = "loader-circle", e.T("commonSaving")
				}
				if step == 1 {
					label, click = e.T("modelsFetchModels"), e.fetch
					if e.loading.Get() {
						icon, label = "loader-circle", e.T("modelsFetchingModels")
					}
				}
				action(icon, label, click).Style(large, primary).Disabled(e.busy)
			})
		}
	})
}

func (e *providerEditor) manualLabel() string {
	if len(e.original) > 0 {
		return e.T("providerStepManageExistingModels")
	}
	return e.T("providerSkipFetchManualAdd")
}

func (e *providerEditor) localized(p model.ProviderPresetTemplate) (string, string) {
	if strings.HasPrefix(e.Lang, "zh") {
		return p.Name, p.Description
	}
	return cmp.Or(p.NameEn, p.Name), cmp.Or(p.DescriptionEn, p.Description)
}

func (e *providerEditor) matchingPresets() []model.ProviderPresetTemplate {
	categories := []model.PresetCategory{model.PresetCategoryAll, model.PresetCategoryRecommended,
		model.PresetCategoryOfficial, model.PresetCategoryAggregator, model.PresetCategoryLocalCustom}
	category, q := categories[e.category.Get()], strings.ToLower(strings.TrimSpace(e.search.Get()))
	var matches []model.ProviderPresetTemplate
	for _, p := range e.presets {
		if category != model.PresetCategoryAll && !slices.Contains(p.Categories, category) {
			continue
		}
		fields := []string{p.ID, p.Name, p.NameEn, p.Description, p.DescriptionEn, p.DefaultBaseURL, p.Protocol, protocolName(p.Protocol)}
		if strings.Contains(strings.ToLower(strings.Join(fields, " ")), q) {
			matches = append(matches, p)
		}
	}
	return matches
}

func (e *providerEditor) presetPage() {
	selectMatch := func() {
		matches := e.matchingPresets()
		if len(matches) == 1 {
			name, _ := e.localized(matches[0])
			e.usePreset(matches[0], name)
		} else if len(matches) == 0 && strings.TrimSpace(e.search.Peek()) != "" {
			e.usePreset(model.ProviderPresetTemplate{IsCustomCard: true}, "")
		}
	}
	kit.Toolbar(func() {
		bar := kit.Segmented(e.category, e.T("providerPresetCategoryAll"), e.T("providerPresetCategoryRecommended"),
			e.T("providerPresetCategoryOfficial"), e.T("providerPresetCategoryAggregator"), e.T("providerPresetCategoryLocalCustom"))
		bar.Style(s.Height(32), s.MaxWidth(s.Fill), s.FontSize(12), s.Radius(12)).Label(e.T("providerStepPreset"))
		for i := range 5 {
			bar.Choice(i).Style(s.Padding(0, 9), s.MinHeight(21), s.NoShrink(false), s.MinWidth(0), s.SingleLine(true))
		}
		kit.Spacer()
		hint := e.T("providerSearchPlaceholder")
		input := ui.SearchField(e.search).Placeholder(hint).OnSubmit(selectMatch).Label(hint).Style(s.Width(240), s.Height(36), s.Radius(8), s.FontSize(12))
		input.Focus()
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
	})
	list := ui.ScrollView().Scrollbars(false).Style(kit.ChangeFade(e.category.Get), fill, s.MinHeight(0), s.Padding(0, 2, 8, 0)).Children(func() {
		ui.Dynamic(func() {
			matches := e.matchingPresets()
			if len(matches) == 0 {
				q := e.Mask(strings.TrimSpace(e.search.Get()))
				if q == "" {
					kit.Empty(e.T("providerPresetEmpty"), "")
					return
				}
				kit.Empty(e.T("providerPresetSearchNoResults", "query", q), "")
				ui.Button(e.T("providerPresetSearchEmptyAction", "query", q)).OnClick(selectMatch)
				return
			}
			box := ui.Box()
			width := box.Size()
			box.Style(s.Width(s.Fill), s.Gap(10), s.Dynamic(func() s.Attr { return s.Columns(s.Repeat(max(1, min(3, int(width.Get().Width/255))), s.Fr(1))) })).Children(func() {
				for _, preset := range matches {
					e.presetButton(preset)
				}
			})
		})
	})
	ui.Watch(e.search.Get, func(string, string) { list.ScrollTo(0, 0) })
	ui.Watch(e.category.Get, func(int, int) { list.ScrollTo(0, 0) })
}

func (e *providerEditor) presetButton(preset model.ProviderPresetTemplate) {
	name, description := e.localized(preset)
	tag := preset.TagText
	if !strings.HasPrefix(e.Lang, "zh") {
		key := map[string]string{"OFFICIAL": "providerPresetTagOfficial", "AGGREGATOR": "providerPresetTagRouter", "LOCAL": "providerPresetTagLocal", "CUSTOM": "providerPresetCustomName"}[preset.TagType]
		if key != "" {
			tag = e.T(key)
		}
	}
	selected := e.presetID == preset.ID
	color, err := s.ParseHex(preset.IconColor)
	if err != nil || preset.IsCustomCard {
		color = s.Palette.Accent
	}
	if preset.IsCustomCard {
		name = e.T("providerPresetCustomName")
	}
	ui.ButtonBase().Label(name).Tooltip(name+" — "+description+"\n"+preset.DefaultBaseURL).OnClick(func() { e.usePreset(preset, name) }).
		Style(s.Width(s.Fill), s.MinHeight(66), s.Padding(10, 12), s.Gap(12), s.Radius(12), s.Justify(s.Start),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)), s.Background(func() s.Color { return kit.Colors().Surface }),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)), s.Pressed(s.Scale(.98)), feedback,
			s.When(selected, s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08))),
			s.When(preset.IsCustomCard, s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Accent.Alpha(.55)), s.Background(s.Palette.Accent.Alpha(.05)), s.Hover(s.Background(s.Palette.Accent.Alpha(.12))))).Children(func() {
		ui.Box().Style(center, s.Width(32), s.Height(32), s.Radius(8), s.Background(color.Alpha(.15)), s.TextColor(color), s.FontSize(13), s.FontWeight(s.Bold)).Children(func() {
			if preset.IsCustomCard {
				kit.Icon("plus", 16).Style(s.TextColor(kit.TitleColor))
			} else {
				ui.Text(preset.IconChar)
			}
		})
		ui.Column().Style(fill, s.Gap(2)).Children(func() {
			ui.Row().Style(line, s.Gap(6)).Children(func() {
				title := ui.Text(strings.TrimSuffix(name, " "+tag)).Style(fill, s.SingleLine(true), s.FontWeight(s.Semibold), s.FontSize(13.5)).TooltipTruncated()
				if selected || preset.IsCustomCard {
					title.Style(s.TextColor(kit.TitleColor))
				}
				if tag != "" && !preset.IsCustomCard {
					ui.Text(tag).Style(s.Padding(2, 6), s.Radius(4), s.FontSize(10), s.MaxWidth(92), s.SingleLine(true),
						s.Background(func() s.Color { return kit.Colors().Variant }), s.TextColor(s.Palette.TextMuted))
				}
			})
			ui.Text(description).Style(dim, s.FontSize(12), s.LineHeight(1.35), s.MaxLines(2)).TooltipTruncated()
		})
	})
}

func (e *providerEditor) usePreset(p model.ProviderPresetTemplate, name string) {
	if p.IsCustomCard {
		name = strings.TrimSpace(e.search.Peek())
	}
	apply := func() {
		cfg := model.Provider{ID: e.id, Name: name, BaseURL: p.DefaultBaseURL, Protocol: cmp.Or(p.Protocol, protocols[0]), Enabled: true, MaxRetries: 2}
		if p.ID == "vertex_ai" {
			cfg.GCPLocation = new("global")
		}
		e.presetID = p.ID
		e.connection = newConnection(cfg)
		e.rows.Set(nil)
		e.raw.Set("")
		e.find.Set("")
		e.filter.Set(0)
		e.dirty = false
		e.goStep(1)
	}
	if e.dirty {
		e.ConfirmDiscard(e.T("providerDiscardConfirmMessage"), apply)
	} else {
		apply()
	}
}

func (e *providerEditor) showRaw() {
	if e.Private || !e.data.Peek().developer {
		return
	}
	e.details.Set(&details{title: e.T("providerViewModelsResponse"), body: e.raw.Peek(), json: true})
}

func (e *providerEditor) fetch() { e.discover(false) }

func (e *providerEditor) discover(debug bool) {
	provider, problem := e.build(e.initial, e.id, "models")
	if problem != "" {
		e.message.Set(e.T(problem))
		return
	}
	e.message.Set("")
	e.loading.Set(true)
	e.raw.Set("")
	svc, private, developer := e.Svc, e.Private, e.data.Peek().developer
	var response model.ProviderModelCatalogResult
	e.Load("models.discovery", func() error {
		response = svc.FetchProviderModels(provider)
		key := model.StringOrEmpty(provider.APIKey)
		for i := range response.Models {
			item := &response.Models[i]
			if containsKey(item.ID, key) {
				item.ID = ""
			}
			if containsKey(item.DisplayName, key) {
				item.DisplayName = ""
			}
			if containsKey(item.Vendor, key) {
				item.Vendor = ""
			}
		}
		if private || !developer {
			response.RawBody = ""
		} else {
			response.RawBody = safeJSON(response.RawBody, provider)
		}
		return nil
	}, func(err error) {
		if e.editor.Peek() != e {
			return
		}
		e.loading.Set(false)
		e.raw.Set(response.RawBody)
		if debug && response.RawBody != "" {
			e.showRaw()
			return
		}
		if err != nil || response.ErrorMessage != "" || response.StatusCode >= 400 {
			msg := e.T("providerCatalogFetchFailed")
			if !private {
				msg = redact(cmp.Or(response.ErrorMessage, msg)+"\n"+response.ErrorHint, provider)
				if response.Endpoint != "" {
					msg = e.T("providerCatalogEndpointError", "error", strings.TrimSpace(msg), "endpoint", redact(publicURL(response.Endpoint), provider))
				}
			}
			if response.StatusCode > 0 {
				msg = "HTTP " + strconv.Itoa(response.StatusCode) + " · " + msg
			}
			e.message.Set(msg)
			return
		}
		if debug {
			e.message.Set(e.T("providerCatalogRawMissing"))
			return
		}
		rows, n, kept := mergeDiscovery(e.rows.Peek(), response.Models, provider)
		if n == 0 {
			e.message.Set(e.T("providerCatalogEmpty", "action", e.manualLabel()))
			return
		}
		e.rows.Set(rows)
		e.filter.Set(0)
		e.find.Set("")
		e.mark()
		e.goStep(2)
		if kept > 0 {
			e.Toast(e.T("providerCatalogMerged", "count", strconv.Itoa(n), "kept", strconv.Itoa(kept)))
		} else if n > 8 {
			e.Toast(e.T("providerModelSelectionHint", "total", strconv.Itoa(n)))
		} else {
			e.Toast(e.T("providerCatalogFetched", "count", strconv.Itoa(n)))
		}
	})
}

func (e *providerEditor) save() {
	p, problem := e.build(e.initial, e.id, "save")
	if problem != "" {
		e.goStep(1)
		e.message.Set(e.T(problem))
		return
	}
	var bindings []model.ProviderModelBinding
	saved := make(map[string]bool)
	for _, row := range e.rows.Peek() {
		if !row.checked.Peek() {
			continue
		}
		b := *row.binding.Peek()
		if incomplete(b) {
			e.filter.Set(3)
			e.find.Set("")
			e.message.Set(e.T("providerTokenLimitRequiredPrompt"))
			return
		}
		if errKey := alignProtocol(&b, p.Protocol); errKey != "" {
			e.message.Set(e.Mask(b.EffectiveDisplayName()) + " · " + e.T(errKey))
			return
		}
		saved[b.BindingID] = true
		bindings = append(bindings, b)
	}
	if len(bindings) == 0 {
		e.message.Set(e.T("providerModelsRequired"))
		return
	}
	run := func() {
		if e.editor.Peek() != e {
			return
		}
		e.saveProvider(p, bindings, e.initial, e.original, func() {
			e.close()
			e.tab.Set(p.ID)
			e.query.Set("")
			e.Toast(e.T("providerSaved", "name", e.providerName(p), "count", strconv.Itoa(len(bindings))))
		})
	}
	var removed []string
	for _, b := range e.original {
		if !saved[b.BindingID] {
			removed = append(removed, b.EffectiveDisplayName())
		}
	}
	if len(removed) > 0 {
		e.ConfirmDanger(e.T("modelsDeleteModelConfirmTitle"), e.T("modelsRemoveModelMessage", "name", strings.Join(removed, e.T("modelsListSeparator"))), e.T("commonDelete"), run)
		return
	}
	run()
}
