package usage

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var sources = []string{"standalone", "ide", "cli", "vscode"}

func sourceID(id string) string {
	switch id = strings.ToLower(strings.TrimSpace(id)); id {
	case "app":
		return "standalone"
	case "extension":
		return "vscode"
	}
	return id
}

func (d *dashboard) sourceName(id string) string {
	switch sourceID(id) {
	case "standalone":
		return d.T("usageSourceApp")
	case "ide":
		return d.T("usageSourceIde")
	case "cli":
		return d.T("usageSourceCli")
	case "vscode":
		return d.T("usageSourceVsCode")
	}
	return ""
}

var periods = [...]string{"today", "1d", "7d", "14d", "30d"}

func (d *dashboard) presets() []string {
	return []string{d.T("usagePresetToday"), d.T("usagePreset1Day"), d.T("usagePreset7Days"), d.T("usagePreset14Days"), d.T("usagePreset30Days")}
}

func (d *dashboard) setPeriod(index int) {
	q := *d.selection.Peek()
	q.period, q.custom = periods[index], nil
	d.period.Set(index)
	d.change(q)
}

func (d *dashboard) usageControls() {
	ui.DynamicOn(func() *model.CustomDateRange { return d.selection.Get().custom }, func(custom *model.CustomDateRange) {
		name, tip := d.T("usageTimeRangeCustom"), d.T("usageSupportDateAndTime")
		if custom != nil {
			end, endLabel := custom.EndDate+" "+custom.EndTime, d.shortDate(custom.EndDate)
			if custom.FollowNow {
				end, endLabel = d.T("usageFollowNowLabel"), d.T("usagePresetToday")
			}
			name = d.shortDate(custom.StartDate) + "~" + endLabel
			tip = custom.StartDate + " " + custom.StartTime + " – " + end
		}
		dates := kit.Segmented(d.period, append(d.presets(), name)...)
		dates.Style(s.Wrap(true)).Label(d.T("studioDateRangeTitle")).OnChange(func() {
			if i := d.period.Peek(); i >= 0 && i < len(periods) {
				d.setPeriod(i)
				return
			}
			d.period.Set(slices.Index(periods[:], d.selection.Peek().period))
			if custom != nil {
				d.period.Set(len(periods))
			}
			d.dates.Set(true)
		})
		dates.Choice(5).Style(s.PaddingLeft(30), s.Gap(6)).Tooltip(tip).OnClick(func() { d.dates.Set(true) }).Children(func() {
			kit.Icon("calendar", 13).Style(s.Position(s.Absolute), s.Left(10), s.Top(6))
			kit.Icon("chevron-down", 12)
		})
	})
	kit.Spacer()
	wrap(func() {
		d.filterTrigger("model", d.T("usageModelAll"), d.T("usageFilterModelTooltip"))
		d.filterTrigger("source", d.T("usageSourceAll"), d.T("usageFilterSourceTooltip"))
		d.intervalMenu()
		d.refreshButton("usageRefreshAction")
	})
}

func menuChip(open *ui.Signal[bool], hint string, active func() bool) ui.Element {
	return ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Height(32), s.Padding(0, 10), s.Align(s.Center), s.Gap(6), s.FontSize(12),
		s.FontWeight(s.Medium), s.Radius(8), s.TextColor(s.Palette.Text), s.Background(s.Palette.Surface.Alpha(.8)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), hover,
		s.When(func() bool { return open.Get() || active() }, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.09)),
			s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))).Tooltip(hint).OnClick(func() { open.Set(!open.Peek()) })
}

func arrow(open *ui.Signal[bool]) {
	kit.Icon("chevron-down", 12).Style(hoverMotion, s.When(open, s.Rotate(180)))
}

func (d *dashboard) intervalMenu() {
	open := ui.NewSignal(false)
	name := func(n string) string {
		switch n {
		case "0":
			return d.T("usageAutoRefreshOff")
		case "60":
			return d.T("usageRefreshMinutes", "count", "1")
		}
		return d.T("usageRefreshSeconds", "count", n)
	}
	active := func() bool { return d.interval.Get() != "0" }
	label := d.T("usageAutoRefreshTooltip")
	chip := menuChip(open, label, active).Label(label).Children(func() {
		ui.DynamicOn(active, func(on bool) {
			if on {
				d.refreshIcon(12)
			}
		})
		ui.Text(func() string { return name(d.interval.Get()) })
		arrow(open)
	})
	ui.Popover(chip, open, func(panel ui.Element) {
		panel.Style(kit.PopupPanelStyle(), s.MinWidth(136), s.Gap(2))
		for _, n := range []string{"0", "5", "10", "30", "60"} {
			picked := d.interval.Peek() == n
			action(name(n), func() {
				d.interval.Set(n)
				open.Set(false)
				if n != "0" && !picked && !d.pending.Peek() {
					d.loadStats(model.UsageAutoRefresh)
				}
			}).Checked(picked).Style(kit.DropdownOptionStyle(), s.Height(32), s.Justify(s.Start)).Children(func() {
				ui.Text(name(n))
				kit.Spacer()
				if picked {
					kit.Icon("check", 14)
				}
			})
		}
	}, ui.Placement{Align: s.End, Offset: 4})
}

func (d *dashboard) filterTrigger(kind, all, hint string) {
	open := ui.NewSignal(false)
	selected := func() []string {
		q := d.selection.Get()
		if kind == "source" {
			return q.sources
		}
		return q.models
	}
	active := func() bool { return len(selected()) > 0 }
	names := ui.NewMemoFunc(func() []string {
		ids := selected()
		labels := make([]string, len(ids))
		for i, id := range ids {
			if kind == "source" {
				labels[i] = d.sourceName(id)
				continue
			}
			labels[i] = d.modelName("", id)
			if v := d.data.Get(); v != nil {
				for _, b := range v.AvailableModels {
					if b.ID == id {
						labels[i] = d.modelName(b.DisplayName, b.ID)
						break
					}
				}
			}
		}
		return labels
	}, slices.Equal[[]string])
	chip := menuChip(open, hint, active).Label(all).Tooltip(func() string {
		labels := names.Get()
		if len(labels) == 0 {
			return hint
		}
		return d.T("usageFilterSelectedPrefix", "count", strconv.Itoa(len(labels)), "items", strings.Join(labels, d.T("usageListSeparator")))
	}).Children(func() {
		ui.Dynamic(func() {
			labels := names.Get()
			if len(labels) == 0 {
				ui.Text(all)
				return
			}
			ui.Text(labels[0]).Style(s.MaxWidth(136), s.SingleLine(true))
			if len(labels) > 1 {
				ui.Text("+"+strconv.Itoa(len(labels)-1)).Style(mono, s.FontSize(11), s.Radius(4), s.Padding(1, 4), s.Background(s.Palette.Accent.Alpha(.1)))
			}
			kit.IconButton("x", d.T("usageFilterClearTooltip"), func() { d.applyFilter(kind, nil) }).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
		})
		arrow(open)
	})
	ui.Popover(chip, open, func(panel ui.Element) { d.filterDialog(kind, panel, open) }, ui.Placement{Align: s.End})
}

func (d *dashboard) applyFilter(kind string, ids []string) {
	q := *d.selection.Peek()
	slices.Sort(ids)
	if kind == "source" {
		q.sources = ids
	} else {
		q.models = ids
	}
	d.change(q)
}

type filterItem struct {
	id, label, count string
	checked          *ui.Signal[bool]
}

func (d *dashboard) options(kind string) []filterItem {
	q := d.selection.Peek()
	var options []filterItem
	if kind == "source" {
		for _, id := range sources {
			options = append(options, filterItem{id, d.sourceName(id), "", ui.NewSignal(slices.Contains(q.sources, id))})
		}
		return options
	}
	seen := make(map[string]bool)
	add := func(id, text string, calls int64) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		callsText := d.T("usageFilterCallCount", "count", d.count(calls), "rawCount", strconv.FormatInt(calls, 10))
		options = append(options, filterItem{id, d.modelName(text, id), callsText, ui.NewSignal(slices.Contains(q.models, id))})
	}
	if data := d.data.Peek(); data != nil {
		for _, m := range data.AvailableModels {
			add(m.ID, m.DisplayName, m.CallCount)
		}
		for _, m := range data.ModelBuckets {
			add(m.ID, m.DisplayName, m.Calls)
		}
	}
	for _, id := range q.models {
		add(id, "", 0)
	}
	return options
}

func (d *dashboard) filterDialog(kind string, panel ui.Element, open *ui.Signal[bool]) {
	title, width, height := d.T("usageFilterModelTooltip"), 360, 360
	if kind == "source" {
		title, width, height = d.T("usageFilterSourceTooltip"), 320, 204
	}
	options := d.options(kind)
	// 长译文不能把确认按钮挤到第二行，挤掉唯一的匹配项。
	panel.Label(title).Style(kit.PopupPanelStyle(), s.Width(func() s.Length {
		needed := float32(92)
		for _, label := range []string{d.T("usageFilterSelectedReset", "count", strconv.Itoa(len(options))), d.T("commonCancel"), d.T("commonConfirm")} {
			needed += ui.Current().ShapeText(label, s.Of(s.FontSize(13), s.FontWeight(s.Medium)), 0).Width
		}
		return s.Px(max(float32(width), needed))
	}), s.MaxWidth(s.Percent(95)), s.Height(height), s.MaxHeight(s.Percent(85)), s.Padding(8), s.Gap(6), s.FontSize(12))
	if kind == "model" {
		panel.Style(s.Height(min(height, 126+max(1, len(options))*34)))
	}
	search := ui.NewSignal("")
	matches := func() []filterItem {
		term := strings.ToLower(strings.TrimSpace(search.Get()))
		if term == "" {
			return options
		}
		var result []filterItem
		for _, item := range options {
			if strings.Contains(strings.ToLower(item.label+" "+d.Mask(item.id)), term) {
				result = append(result, item)
			}
		}
		return result
	}
	if kind == "model" {
		label := d.T("usageModelSearchPlaceholder")
		field := ui.SearchField(search).Placeholder(label).OnSubmit(func() {
			if items := ui.Untrack(matches); len(items) == 1 {
				items[0].checked.Set(!items[0].checked.Peek())
			}
		}).Label(label).Style(s.Width(s.Fill), s.Height(32))
		field.Focus()
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
		ui.Dynamic(func() {
			items := matches()
			if len(items) == 0 {
				kit.Muted(d.T("usageFilterNoMatch"))
				return
			}
			selectAll := slices.ContainsFunc(items, func(item filterItem) bool { return !item.checked.Get() })
			label := d.T("usageFilterDeselectMatched")
			if selectAll {
				label = d.T("usageFilterSelectMatched")
			}
			row(func() {
				kit.Muted(d.T("usageFilterMatchCount", "count", strconv.Itoa(len(items))))
				kit.Spacer()
				ui.Button(label).Style(s.FontSize(11), s.Padding(3, 6)).OnClick(func() {
					for _, opt := range items {
						opt.checked.Set(selectAll)
					}
				})
			})
		})
	}
	list := ui.List(matches, func(item filterItem) string { return item.id }, func(item filterItem, _ ui.ListRow) {
		ui.CheckboxBase(item.checked).Group().Label(item.label).Tooltip(d.Mask(item.id)).Style(kit.DropdownOptionStyle(), s.Width(s.Fill), s.Height(32), s.Justify(s.Start)).Children(func() {
			kit.CheckMark(item.checked.Get)
			ui.Text(item.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			if item.count != "" {
				kit.Muted(item.count)
			}
		})
	}).RowHeight(34).Label(title).Style(s.Grow(1), s.MinHeight(0))
	list.Scrollbars(false)
	ui.Watch(search.Get, func(string, string) { list.ScrollTo(0, s.Start) })
	d.filterActions(kind, options, open)
}

func (d *dashboard) filterActions(kind string, options []filterItem, open *ui.Signal[bool]) {
	ui.Row().Style(kit.DialogActions, s.Wrap(false), s.PaddingTop(8), s.Gap(6)).Children(func() {
		reset := func() string {
			count := 0
			for _, item := range options {
				if item.checked.Get() {
					count++
				}
			}
			if count == 0 {
				return d.T("usageFilterClearTooltip")
			}
			return d.T("usageFilterSelectedReset", "count", strconv.Itoa(count))
		}
		ui.ButtonBase().Label(reset).Tooltip(reset).Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start), s.FontSize(12), s.Height(30), s.Radius(7), s.PaddingX(6), s.TextColor(s.Palette.TextMuted), hover).OnClick(func() {
			for _, item := range options {
				item.checked.Set(false)
			}
		}).Children(func() { ui.Text(reset).Style(s.MinWidth(0), s.SingleLine(true)) })
		kit.DialogOutlineButton(d.T("commonCancel"), "", func() { open.Set(false) }).Style(s.Height(30), s.PaddingX(10), s.NoShrink(true))
		ui.PrimaryButton(d.T("commonConfirm")).Style(kit.DialogPrimaryStyle, s.Height(30), s.PaddingX(10), s.NoShrink(true)).OnClick(func() {
			var ids []string
			for _, opt := range options {
				if opt.checked.Peek() {
					ids = append(ids, opt.id)
				}
			}
			open.Set(false)
			d.applyFilter(kind, ids)
		})
	})
}
