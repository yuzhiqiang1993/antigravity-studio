package models

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (e *providerEditor) visibleRows() []*choice {
	search, filter := strings.ToLower(strings.TrimSpace(e.find.Get())), e.filter.Get()
	var out []*choice
	for _, r := range e.rows.Get() {
		on, b := r.checked.Get(), r.binding.Get()
		if filter == 1 && !on || filter == 2 && on || filter == 3 && (!on || !incomplete(*b)) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(b.DisplayName+" "+b.ProviderModelID+" "+b.ProviderVendor), search) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (e *providerEditor) selected() []*choice {
	var rows []*choice
	for _, r := range e.rows.Get() {
		if r.checked.Get() {
			rows = append(rows, r)
		}
	}
	return rows
}

func (e *providerEditor) filters(compact func() bool, incompleteCount ui.Reader[int]) {
	ui.Dynamic(func() {
		total, n := len(e.rows.Get()), len(e.selected())
		labels := []string{e.T("providerFilterAll", "count", strconv.Itoa(total)), e.T("providerFilterSelected", "count", strconv.Itoa(n)), e.T("providerFilterUnselected", "count", strconv.Itoa(total-n)), e.T("providerFilterIncomplete", "count", strconv.Itoa(incompleteCount.Get()))}
		if compact() {
			ui.MenuButton(labels[e.filter.Get()], func(m *ui.Menu) {
				for i, label := range labels {
					m.Item(label).Checked(e.filter.Peek() == i).OnClick(func() { e.filter.Set(i) })
				}
			}).Style(s.Width(150), s.Height(32), s.FontSize(13)).Label(e.T("providerStepModels"))
			return
		}
		bar := kit.Segmented(e.filter, labels...)
		bar.Label(e.T("providerStepModels")).Style(s.Height(32), s.MaxWidth(s.Fill), s.Padding(2), s.FontSize(13), s.Radius(8))
		for i := range 4 {
			bar.Choice(i).Style(s.MinHeight(22), s.Padding(0, 8), s.NoShrink(false), s.MinWidth(0))
		}
		if incompleteCount.Get() > 0 {
			bar.Choice(3).Style(s.TextColor(s.Palette.Warning))
		}
	})
}

func (e *providerEditor) selectionPage() {
	visible := ui.NewMemoFunc(e.visibleRows, slices.Equal)
	window := ui.Current().Size()
	compact := func() bool { return window.Get().Width < 800 }
	incompleteCount := ui.NewMemo(func() int {
		n := 0
		for _, r := range e.selected() {
			if incomplete(*r.binding.Get()) {
				n++
			}
		}
		return n
	})
	ui.Row().Style(kit.ToolbarStyle, s.Gap(10)).Children(func() {
		hint := e.T("providerSearchModelsPlaceholder")
		input := ui.SearchField(e.find).Label(hint).Placeholder(hint).Style(s.MinWidth(150), s.Grow(1), s.Basis(160), s.Height(34), s.FontSize(13))
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
		e.filters(compact, incompleteCount)
		add := e.T("providerAddNewModel")
		action("plus", add, e.addManual).Label("+  "+add).Style(tonal, s.FontSize(13), s.Height(32), s.Padding(0, 10)).Disabled(e.busy)
	})
	ui.Dynamic(func() {
		if len(e.rows.Get()) > autoSelectionLimit && len(e.selected()) == 0 {
			ui.Text(e.T("providerModelSelectionHint", "total", strconv.Itoa(len(e.rows.Get())))).Style(activeBadge, s.MaxLines(2), s.Padding(6, 10))
		}
		if n := incompleteCount.Get(); n > 0 {
			ui.Row().Style(line, tone(s.Palette.Warning), s.Padding(8, 12), s.Radius(8), s.BorderWidth(1)).Children(func() {
				kit.Icon("info", 16)
				ui.Text(e.T("providerIncompleteWarningMessage", "count", strconv.Itoa(n))).Style(fill, s.FontSize(12), s.MaxLines(2)).TooltipTruncated()
				action("", e.T("providerFilterIncomplete", "count", strconv.Itoa(n)), func() { e.find.Set(""); e.filter.Set(3) }).Style(s.Height(26), s.Padding(0, 6))
			})
		}
	})
	ui.Show(func() bool { return len(e.rows.Get()) > 0 }, func() {
		ui.Row().Style(kit.ToolbarStyle, s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				shown := visible.Get()
				all := len(shown) > 0 && !slices.ContainsFunc(shown, func(r *choice) bool { return !r.checked.Get() })
				label := e.T("providerSelectAll", "count", strconv.Itoa(len(shown)))
				if all {
					label = e.T("providerUnselectAll")
				}
				action("", label, func() {
					for _, r := range shown {
						r.checked.Set(!all)
					}
					e.mark()
				}).Style(ghost, s.FontSize(13), s.Padding(0, 8)).Disabled(func() bool { return len(shown) == 0 || e.busy() })
			})
			ui.Dynamic(func() {
				label, icon := e.T("providerTestAll"), "activity"
				if pending := e.testing.Get(); pending > 0 {
					label, icon = e.T("providerTestingProgress", "done", strconv.Itoa(e.testTotal-pending), "total", strconv.Itoa(e.testTotal)), "loader-circle"
				}
				action(icon, label, func() { e.testRows(e.selected(), true) }).Style(ghost, s.Height(28), s.FontSize(13), s.TextColor(kit.TitleColor)).Disabled(func() bool { return e.busy() || len(e.selected()) == 0 })
			})
			kit.Spacer()
			e.batchLimits()
		})
	})
	ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
		ui.Column().Style(fill, center, s.Gap(12)).Children(func() {
			kit.Icon("layers", 36).Style(dim)
			ui.Dynamic(func() {
				query := strings.TrimSpace(e.find.Get())
				label := e.T("providerAddNewModel")
				if query != "" {
					label = e.T("providerManualAddWithQuery", "query", e.Mask(query))
					kit.Muted(e.T("providerNoModelsFound", "query", e.Mask(query)))
				} else {
					kit.Muted(e.T("providerNoModelsEmptyPrompt"))
				}
				if e.filter.Get() != 0 || query != "" {
					kit.DialogOutlineButton(e.T("commonReset"), "rotate-ccw", func() { e.find.Set(""); e.filter.Set(0) })
				}
				if query != "" || e.filter.Get() == 0 {
					action("plus", label, e.addManual).Style(primary, s.MaxWidth(s.Fill)).Disabled(e.busy)
				}
			})
		})
	})
	ui.List(visible, func(r *choice) string { return r.binding.Peek().BindingID }, func(r *choice, _ ui.ListRow) { e.catalogRow(r) }).Label(e.T("providerStepModels")).RowStyle(s.Padding(0)).Style(kit.ChangeFade(e.filter.Get), fill, s.MinHeight(0), s.Gap(8), s.Padding(0, 2, 4, 0), s.When(func() bool { return len(visible.Get()) == 0 }, s.Grow(0), s.Height(0))).Scrollbars(false).TrackScroll(e.modelScroll)
	// 首次挂载（含从模型编辑返回）由 TrackScroll 恢复原位置。
	query, filter := e.find.Peek(), e.filter.Peek()
	ui.Effect(func() {
		next, mode := e.find.Get(), e.filter.Get()
		if next != query || mode != filter {
			query, filter = next, mode
			e.modelScroll.ScrollTo(0, 0)
		}
	})
}

func (e *providerEditor) catalogRow(r *choice) {
	ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.BorderWidth(1), s.Padding(12, 14), s.Gap(10),
		s.BorderColor(s.Palette.Border.Alpha(.45)), s.Background(func() s.Color { return kit.Colors().Surface }),
		s.When(r.checked, s.Background(s.Palette.Accent.Alpha(.035)), s.BorderColor(s.Palette.Accent.Alpha(.24))), feedback).Children(func() {
		ui.Row().Style(line, s.Gap(10)).Children(func() {
			kit.Checkbox(r.checked, "").Label(func() string { return r.binding.Get().EffectiveDisplayName() }).
				Disabled(e.busy).OnChange(e.mark).Style(center, s.Size(24))
			ui.Column().Style(fill, s.Gap(2)).Children(func() {
				ui.Text(func() string { return r.binding.Get().EffectiveDisplayName() }).Style(s.SingleLine(true), s.FontSize(14), s.FontWeight(s.Semibold)).TooltipTruncated()
				ui.Text(func() string {
					b := r.binding.Get()
					if b.ProviderVendor != "" {
						return b.ProviderVendor + " · " + b.ProviderModelID
					}
					return b.ProviderModelID
				}).Style(dim, s.SingleLine(true)).TooltipTruncated()
			})
			kit.IconButton("pencil", e.T("browserActionEdit"), func() { e.editChoice(r) }).Style(ghost, s.Width(26), s.Height(26)).Disabled(e.busy)
			kit.IconButton("trash-2", e.T("modelsDeleteModel"), func() {
				e.ConfirmDanger(e.T("modelsDeleteModelConfirmTitle"), e.T("modelsRemoveModelMessage", "name", r.binding.Peek().EffectiveDisplayName()), e.T("modelsDeleteModel"), func() {
					e.rows.Set(slices.DeleteFunc(slices.Clone(e.rows.Peek()), func(item *choice) bool { return item == r }))
					e.mark()
				})
			}).Style(ghost, s.Width(26), s.Height(26), s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.09)))).Disabled(e.busy)
			e.testChoice(r)
		})
		if !e.Private {
			ui.DynamicOn(r.probe.Get, func(probe *probe) {
				if probe != nil && !probe.pending && probe.result.Status != "success" && probe.result.Error != "" {
					ui.Text(e.Mask(probe.result.Error)).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.MaxLines(3)).TooltipTruncated()
				}
			})
		}
		ui.DynamicOn(r.binding.Get, func(b *model.ProviderModelBinding) { e.catalogCapabilities(r, *b) })
	})
}

func (e *providerEditor) testChoice(r *choice) {
	ui.DynamicOn(r.probe.Get, func(result *probe) {
		label, icon, style := e.T("providerTestBtn"), "", outline
		if result != nil {
			switch {
			case result.pending:
				label, icon = e.T("providerTesting"), "loader-circle"
			case result.result.Status != "success":
				label, style = e.T("providerTestFailed"), tone(s.Palette.Danger)
			default:
				label, style = duration(result.result.LatencyMs), tone(s.Palette.Success)
			}
		}
		run := func() { e.testRows([]*choice{r}, false) }
		action(icon, label, func() {
			if result != nil && !result.pending && result.result.Status != "success" {
				e.failure(result.result, ping, r.binding.Peek().EffectiveDisplayName(), run)
				return
			}
			run()
		}).Style(style, s.Height(26), s.Padding(0, 10), s.Radius(6)).Disabled(e.busy)
	})
}

func (e *providerEditor) catalogCapabilities(r *choice, b model.ProviderModelBinding) {
	ui.Row().Style(kit.ToolbarStyle, s.Gap(6)).Children(func() {
		e.limitMenu(r, true, firstLimit(b.TokenLimits.ContextWindow, b.TokenLimits.InputTokenLimit))
		e.limitMenu(r, false, firstLimit(b.TokenLimits.OutputTokenLimit))
		kit.Spacer()
		change := func(edit func(*model.ProviderModelBinding)) {
			next := *r.binding.Peek()
			edit(&next)
			r.binding.Set(&next)
			e.mark()
		}
		capability := func(key string, active bool, click func()) ui.Element {
			icon := ""
			if key == "modelsShowFast" {
				icon = "zap"
			}
			return action(icon, e.T(key), click).Style(s.Height(28), s.Radius(7), s.FontSize(13), s.Padding(0, 8), s.TextColor(kit.TitleColor), s.When(!active, s.TextColor(s.Palette.TextMuted)),
				s.When(active, s.Background(s.Palette.Accent.Alpha(.09))), s.Hover(s.Background(s.Palette.Text.Alpha(.07)))).Checked(active).Disabled(e.busy)
		}
		vision := slices.Contains(b.Capabilities.InputModalities, "image")
		capability("modelsVision", vision, func() { change(func(next *model.ProviderModelBinding) { setVision(&next.Capabilities, !vision) }) }).Disabled(func() bool { return e.busy() || vision && len(b.Capabilities.InputModalities) == 1 })
		capability("modelsTools", b.Capabilities.Tools, func() {
			change(func(next *model.ProviderModelBinding) { next.Capabilities.Tools = !next.Capabilities.Tools })
		})
		capability("modelsReasoningConfig", hasReasoning(b.Capabilities.Reasoning), func() { e.editChoice(r) })
		if b.CanOfferFast(e.protocol.Peek()) {
			capability("modelsShowFast", b.ShowFast, func() { change(func(next *model.ProviderModelBinding) { next.ShowFast = !next.ShowFast }) }).Tooltip(e.T("modelsFastHint"))
		}
	})
	if b.ShowFast && b.CanOfferFast(e.protocol.Peek()) {
		kit.Muted(e.T("modelsFastHint"))
	}
}

func (e *providerEditor) limitMenu(r *choice, input bool, n int64) {
	prefix, title := "providerOutputTokenPrefix", "providerCustomOutputTokenTitle"
	if input {
		prefix, title = "providerInputTokenPrefix", "providerCustomInputTokenTitle"
	}
	display := tokenLabel(n)
	if n <= 0 {
		display = e.T("commonNotSet")
	}
	label := e.T(prefix, "label", display)
	set := func(value int64) {
		b := *r.binding.Peek()
		setLimit(&b, input, value)
		r.binding.Set(&b)
		e.mark()
	}
	custom := ui.NewSignal(false)
	ui.ButtonBase().Style(chip, s.FontSize(13), s.Height(28), s.BorderWidth(0), s.Padding(0, 4), s.When(func() bool { return n <= 0 && r.checked.Get() }, tone(s.Palette.Warning)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.07)))).Disabled(e.busy).Label(label).PopoverMenuButton(func(m *ui.Menu) {
		kit.StyleMenu(m)
		for _, option := range tokenOptions(input) {
			m.Item(tokenLabel(option)).Checked(option == n).OnClick(func() { set(option) })
		}
		m.Separator()
		m.Item(e.T("providerCustomTokenOption")).OnClick(func() { custom.Set(true) })
		if n > 0 {
			m.Item(e.T("providerClearTokenOption")).OnClick(func() { set(0) })
		}
	}, kit.MenuOptions(140, 360, false)).Children(func() { ui.Text(label).Style(s.SingleLine(true)); kit.Icon("chevron-down", 14) })
	ui.DialogFor(custom, func(_ bool, panel ui.Element) {
		e.tokenDialog(panel, e.T(title, "model", r.binding.Peek().EffectiveDisplayName()), input, func() { custom.Set(false) }, set)
	})
}

func (e *providerEditor) batchLimits() {
	batch := ui.NewSignal(0)
	for i, key := range []string{"providerBatchSetContext", "providerBatchSetOutput"} {
		action("", e.T(key), func() { batch.Set(i + 1) }).Style(ghost, s.Height(28), s.FontSize(13), s.Padding(0, 8)).Disabled(func() bool { return e.busy() || len(e.selected()) == 0 })
	}
	ui.DialogFor(batch, func(which int, panel ui.Element) {
		title := e.T("providerBatchOutputTitle")
		if which == 1 {
			title = e.T("providerBatchContextTitle")
		}
		e.tokenDialog(panel, title, which == 1, func() { batch.Set(0) }, func(n int64) {
			for _, r := range e.selected() {
				b := *r.binding.Peek()
				setLimit(&b, which == 1, n)
				r.binding.Set(&b)
			}
			e.mark()
		})
	})
}

func (e *providerEditor) tokenDialog(panel ui.Element, title string, input bool, close func(), set func(int64)) {
	kit.StyleDialogPanel(panel, title, 440, .88).Style(kit.DialogInset)
	kit.DialogHeading(kit.DialogSpec{Title: title, Icon: "gauge", CloseLabel: e.T("commonClose"), OnClose: close})
	value := ui.NewSignal("")
	tokenField(e.Page, e.T("modelsTokenUnit"), value, input)
	ui.Text(func() string {
		if n := parseTokens(value.Get(), 1024); n > 0 && n <= math.MaxUint32 {
			return e.T("providerCustomTokenParsed", "tokens", groupedTokens(n))
		}
		return e.T("providerCustomTokenHint")
	}).Style(fieldHint)
	ui.Row().Style(kit.DialogActions).Children(func() {
		kit.DialogOutlineButton(e.T("commonCancel"), "", close)
		action("", e.T("commonApply"), func() {
			n := parseTokens(value.Peek(), 1024)
			apply := func() { close(); set(n) }
			if n == 0 {
				e.Confirm(e.T("commonClear"), e.T("providerClearTokenOption"), apply)
			} else {
				apply()
			}
		}).Style(kit.DialogPrimaryStyle).Disabled(func() bool {
			n := parseTokens(value.Get(), 1024)
			return n == 0 && value.Get() != "" || n > math.MaxUint32
		})
	})
}

// 只顺序探测本次勾选的模型，关闭后停止发起后续请求。
func (e *providerEditor) testRows(rows []*choice, batch bool) {
	if e.editor.Peek() != e || len(rows) == 0 || e.busy() {
		return
	}
	provider, problem := e.build(e.initial, e.id, "generate")
	if problem != "" {
		e.message.Set(e.T(problem))
		return
	}
	svc := e.Svc
	e.message.Set("")
	e.testTotal = len(rows)
	e.testing.Set(len(rows))
	for _, r := range rows {
		r.probe.Set(&probe{pending: true})
	}
	index, passed := 0, 0
	var next func()
	next = func() {
		if e.editor.Peek() != e || index >= len(rows) {
			return
		}
		row := rows[index]
		index++
		b := *row.binding.Peek()
		var result model.ModelTestResult
		e.Load("models.inline."+b.BindingID, func() error {
			start := time.Now()
			r := svc.TestProviderModelInline(provider, b.ProviderModelID)
			result = sanitizeResult(provider, r, nil, start)
			return nil
		}, func(error) {
			if e.editor.Peek() != e {
				return
			}
			row.probe.Set(&probe{result: result})
			e.testing.Set(e.testing.Peek() - 1)
			if result.Status == "success" {
				passed++
			} else if !batch {
				e.failure(result, ping, b.EffectiveDisplayName(), func() { e.testRows(rows, false) })
			}
			if e.testing.Peek() == 0 && batch {
				e.Toast(e.T("modelsBatchSummary", "passed", strconv.Itoa(passed), "failed", strconv.Itoa(len(rows)-passed)))
			}
			next()
		})
	}
	next()
}
