package activity

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const minute = "15:04"

func (a *screen) dateDialog(panel ui.Element) {
	title := a.T("studioDateRangeTitle")
	kit.StyleDialogPanel(panel, title, 480, .88).Style(kit.DialogInset)
	kit.DialogHeading(kit.DialogSpec{Title: title, Icon: "calendar", CloseLabel: a.T("commonClose"), OnClose: func() { a.dates.Set(false) }})
	now := time.Now()
	from, to, follow := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), now, true
	if r := a.query.Peek().CustomRange; r != nil {
		from, _ = time.ParseInLocation(time.DateOnly+" "+minute, r.StartDate+" "+r.StartTime, time.Local)
		follow = r.FollowNow || r.EndDate == ""
		if !follow {
			to, _ = time.ParseInLocation(time.DateOnly+" "+minute, r.EndDate+" "+r.EndTime, time.Local)
		}
	}
	start, end, live := ui.NewSignal(from), ui.NewSignal(to), ui.NewSignal(follow)
	for i, stamp := range []*ui.Signal[time.Time]{start, end} {
		label := a.T([]string{"usageStartTimeLabel", "usageEndTimeLabel"}[i])
		ui.Row().Style(line).Children(func() {
			ui.Text(label).Style(s.Grow(1))
			ui.DateInput(stamp).Label(label).Disabled(func() bool { return i == 1 && live.Get() })
			ui.TimeInput(stamp).Label(label).Disabled(func() bool { return i == 1 && live.Get() })
		})
	}
	kit.Checkbox(live, a.T("usageFollowNowLabel"))
	kit.Muted(a.T("activityRetentionHint"))
	problem := func() string {
		lo, hi := start.Get().Truncate(time.Minute), end.Get().Truncate(time.Minute)
		switch {
		case lo.IsZero() || !live.Get() && hi.IsZero():
			return a.T("studioDateRangeInvalid")
		case lo.After(time.Now()):
			return a.T("studioDateRangeStartInFuture")
		case !live.Get() && hi.Before(lo):
			return a.T("studioDateRangeReversed")
		}
		return ""
	}
	ui.Text(problem).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger)).Hidden(func() bool { return problem() == "" })
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Button(a.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(func() { a.dates.Set(false) })
		ui.PrimaryButton(a.T("commonApply")).Style(kit.DialogPrimaryStyle).Disabled(func() bool { return problem() != "" }).OnClick(func() {
			lo, hi := start.Peek().Truncate(time.Minute), end.Peek().Truncate(time.Minute)
			r := &model.CustomDateRange{StartDate: lo.Format(time.DateOnly), StartTime: lo.Format(minute), FollowNow: live.Peek()}
			if !r.FollowNow {
				r.EndDate, r.EndTime = hi.Format(time.DateOnly), hi.Format(minute)
			}
			q := *a.query.Peek()
			q.TimeRange, q.CustomRange, q.Page = "custom", r, 1
			a.dates.Set(false)
			a.apply(q)
		})
	})
}

type dimension struct {
	label, search string
	selected      *[]string
	facets        []model.ActivityFilterFacet
}

func dimensions(q *model.ActivityQuery, f *model.ActivityFilterFacets) []dimension {
	return []dimension{
		{"activityFilterClientTab", "activityFilterClientSearch", &q.Clients, f.Clients},
		{"activityFilterModels", "activityFilterModelSearch", &q.Models, f.Models},
		{"activityFilterRouteTab", "activityFilterRouteSearch", &q.Routes, f.Routes},
		{"activityFilterSessionTab", "activityFilterSessionSearch", &q.Sessions, f.Sessions},
		{"activityFilterStatusTab", "activityFilterStatusSearch", &q.Statuses, f.Statuses},
		{"activityFilterPurpose", "activityFilterPurposeSearch", &q.CompressionStates, f.CompressionStates},
		{"activityFilterEndpoints", "activitySearchPlaceholder", &q.Endpoints, f.Endpoints},
	}
}

func filterCount(q *model.ActivityQuery) int {
	n := 0
	if q.OnlyAiChat {
		n++
	}
	for _, d := range dimensions(q, &model.ActivityFilterFacets{}) {
		n += len(*d.selected)
	}
	return n
}

func (a *screen) activeFilters() {
	q := a.query.Get()
	if q.Search == "" && filterCount(q) == 0 {
		return
	}
	ui.Row().Style(line, s.NoShrink(true), s.Padding(6, 14), s.Gap(12), s.Radius(12), s.Background(surfaceVariant(.26)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65))).Children(func() {
		ui.Row().Scrollbars(false).Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Overflow(s.ScrollX)).Children(func() {
			if q.Search != "" {
				term := a.Mask(q.Search)
				if a.Private {
					term = "•••"
				}
				chip(a.T("activityFilterSearchChip", "term", short(term, 24))).OnClick(func() {
					a.search.Set("")
					next := *q
					next.Search, next.Page = "", 1
					a.apply(next)
				})
			}
			if q.OnlyAiChat {
				chip(a.T("activityFilterChatChip")).OnClick(func() {
					next := *q
					next.OnlyAiChat, next.Page = false, 1
					a.apply(next)
				})
			}
			for i, d := range dimensions(q, &model.ActivityFilterFacets{}) {
				if len(*d.selected) == 0 {
					continue
				}
				vals := make([]string, 0, len(*d.selected))
				for _, k := range *d.selected {
					vals = append(vals, a.facetLabel(d.label, model.ActivityFilterFacet{Key: k}))
				}
				label := vals[0]
				if len(vals) > 1 {
					label = a.T(d.label) + " (" + strconv.Itoa(len(vals)) + ")"
				}
				chip(short(label, 26)).Tooltip(a.T(d.label) + "  " + strings.Join(vals, ", ")).OnClick(func() {
					next := *q
					*dimensions(&next, &model.ActivityFilterFacets{})[i].selected = nil
					next.Page = 1
					a.apply(next)
				})
			}
		})
		ui.Text(func() string {
			n := 0
			if page := a.data.Get(); page != nil {
				n = page.Total
			}
			return a.T("activityFilterMatched", "count", strconv.Itoa(n))
		}).Style(kit.MutedStyle)
		ui.Button(a.T("activityFilterResetAll")).Style(quiet, s.Padding(3, 0), s.TextColor(kit.TitleColor)).OnClick(a.reset)
	})
}

func (a *screen) facetLabel(dim string, f model.ActivityFilterFacet) string {
	switch dim {
	case "activityFilterClientTab":
		return a.host(f.Key)
	case "activityFilterRouteTab":
		switch f.Key {
		case "__official_passthrough__":
			return a.T("activityFilterGoogleRoute")
		case "__unknown_provider__":
			return a.T("activityUnknownProvider")
		}
	case "activityFilterSessionTab":
		if a.Private {
			return a.T("activityFilterSession") + "  •••"
		}
		if f.Label != "" {
			return clean(f.Label + "  ·  " + f.Key)
		}
	case "activityFilterStatusTab":
		key := map[string]string{"success": "activityFilterSuccess", "failed": "activityFilterFailedStatus", "pending": "activityPending", "retried": "activityFilterRetried"}[f.Key]
		if key != "" {
			return a.T(key)
		}
	case "activityFilterPurpose":
		return a.purpose(f.Key)
	case "activityFilterEndpoints":
		return a.path(f.Key)
	}
	return a.Mask(clean(cmp.Or(f.Label, f.Key, a.T("commonUnknown"))))
}

func (a *screen) filterDialog(panel ui.Element) {
	title := a.T("activityFilterTitle")
	kit.StyleDialogPanel(panel, title, 800, .88).Style(kit.DialogInset, s.Height(670))
	kit.DialogHeading(kit.DialogSpec{Title: title, Icon: "funnel", CloseLabel: a.T("commonClose"), OnClose: func() { a.filters.Set(false) }, SubtitleView: func() {
		ui.Text(func() string {
			if page := a.data.Get(); page != nil {
				return a.T("activityFilterMatching", "matching", strconv.Itoa(page.Total), "total", strconv.Itoa(page.Statistics.TotalCount))
			}
			return ""
		}).Style(s.TextColor(s.Palette.TextMuted))
	}})
	facets := ui.NewSignal[*model.ActivityFilterFacets](nil)
	failed := ui.NewSignal(false)
	q, svc := *a.query.Peek(), a.Svc
	load := func() {
		var result *model.ActivityFilterFacets
		a.Load("activity.facets", func() error {
			var err error
			result, err = svc.GetActivityFilterFacets(100, &q)
			return err
		}, func(err error) {
			if !a.filters.Peek() {
				return
			}
			if err != nil || result == nil {
				failed.Set(true)
				return
			}
			facets.Set(result)
		})
	}
	load()
	ui.Dynamic(func() {
		if failed.Get() {
			a.retry(func() { failed.Set(false); load() })
		} else if f := facets.Get(); f != nil {
			a.filterBody(q, f)
		} else {
			kit.Muted(a.T("activityFilterLoading"))
		}
		if facets.Get() == nil {
			kit.Spacer()
			ui.Button(a.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(func() { a.filters.Set(false) })
		}
	})
}

type option struct {
	key, label string
	count      int64
	checked    *ui.Signal[bool]
}

// 旧区间选过但已不在新候选前 100 的条件仍可见、可取消。
func (a *screen) choices(d dimension) []option {
	items := make([]option, 0, len(d.facets))
	for _, f := range d.facets {
		label := a.facetLabel(d.label, f)
		if a.Private && d.label == "activityFilterSessionTab" {
			label += "  #" + strconv.Itoa(len(items)+1)
		}
		items = append(items, option{f.Key, label, f.Count, ui.NewSignal(slices.Contains(*d.selected, f.Key))})
	}
	for _, key := range *d.selected {
		if !slices.ContainsFunc(items, func(it option) bool { return it.key == key }) {
			items = append(items, option{key, a.facetLabel(d.label, model.ActivityFilterFacet{Key: key}), -1, ui.NewSignal(true)})
		}
	}
	return items
}

func checkedCount(items []option) int {
	n := 0
	for _, it := range items {
		if it.checked.Get() {
			n++
		}
	}
	return n
}

func (a *screen) filterBody(q model.ActivityQuery, f *model.ActivityFilterFacets) {
	groups := dimensions(&q, f)
	all := make([][]option, len(groups))
	searches := make([]ui.Signal[string], len(groups))
	for i, d := range groups {
		all[i] = a.choices(d)
	}
	current, core := ui.NewSignal(0), ui.NewSignal(q.OnlyAiChat)
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.4)), s.Radius(12), s.Overflow(s.Clip)).Children(func() {
		ui.Column().Style(s.Width(188), s.MaxWidth(s.Percent(40)), s.Padding(6), s.Gap(4), s.Background(surfaceVariant(.32)), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.4))).Children(func() {
			ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(1)).Children(func() {
				for i, d := range groups {
					a.facetTab(d.label, all[i], current, i)
				}
			})
			ui.CheckboxBase(core).Group().Label(a.T("activityFilterCoreChat")).Style(kit.DropdownOptionStyle(), line, s.Padding(9, 8), s.Background(s.Palette.Border.Alpha(.2))).Children(func() {
				kit.Icon("sparkles", 14)
				ui.Text(a.T("activityFilterCoreChat")).Style(s.Grow(1), s.FontSize(12), s.SingleLine(true)).TooltipTruncated()
				kit.CheckMark(core.Get)
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(12), s.Gap(8), kit.ChangeFade(current.Get)).Children(func() {
			ui.DynamicOn(current.Get, func(i int) { a.facetOptions(groups[i], all[i], i, &searches[i]) })
		})
	})
	a.selectedFacets(all)
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Text(func() string {
			total := 0
			for _, items := range all {
				total += checkedCount(items)
			}
			if core.Get() {
				total++
			}
			return a.T("activityFilterSelectedCount", "count", strconv.Itoa(total))
		}).Style(s.TextColor(s.Palette.TextMuted))
		kit.Spacer()
		ui.Button(a.T("activityFilterResetAll")).Style(quiet, s.Height(32), s.PaddingX(12)).OnClick(func() {
			for i, items := range all {
				searches[i].Set("")
				for _, it := range items {
					it.checked.Set(false)
				}
			}
			core.Set(false)
		})
		ui.Button(a.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(func() { a.filters.Set(false) })
		ui.PrimaryButton(a.T("commonApply")).Style(kit.DialogPrimaryStyle).OnClick(func() {
			for i, d := range groups {
				*d.selected = nil
				for _, it := range all[i] {
					if it.checked.Peek() {
						*d.selected = append(*d.selected, it.key)
					}
				}
			}
			q.Page, q.OnlyAiChat = 1, core.Peek()
			a.filters.Set(false)
			a.apply(q)
		})
	})
}

func matchesOption(it option, term string, private bool) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	return term == "" || strings.Contains(strings.ToLower(it.label), term) || !private && strings.Contains(strings.ToLower(it.key), term)
}

func (a *screen) filteredOptions(items []option, needle string) []option {
	term := strings.ToLower(strings.TrimSpace(needle))
	if term == "" {
		return items
	}
	var hits []option
	for _, it := range items {
		if matchesOption(it, term, a.Private) {
			hits = append(hits, it)
		}
	}
	return hits
}

func (a *screen) optionList(items []option, search *ui.Signal[string], label string) {
	results := ui.NewMemoFunc(func() []option { return a.filteredOptions(items, search.Get()) }, nil)
	list := ui.List(results, func(it option) string { return it.key }, func(it option, _ ui.ListRow) {
		ui.CheckboxBase(it.checked).Group().Label(it.label).Style(kit.DropdownOptionStyle(), line, s.FontSize(12), s.Padding(8), s.MarginBottom(3)).Children(func() {
			kit.CheckMark(it.checked.Get)
			ui.Text(it.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(it.label)
			if it.count >= 0 {
				kit.Muted(strconv.FormatInt(it.count, 10))
			}
		})
	}).Style(s.Grow(1), s.MinHeight(0)).Label(label)
	list.Hidden(func() bool { return len(results.Get()) == 0 }).Scrollbars(false)
	ui.Watch(search.Get, func(string, string) { list.ScrollTo(0, s.Start) })
	ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
			kit.Muted(a.T("activityFilterNoMatches"))
			kit.DialogQuietButton(a.T("commonClearInput"), "x", func() { search.Set("") }).Hidden(func() bool { return search.Get() == "" })
		})
	})
}

func (a *screen) facetTab(key string, items []option, current *ui.Signal[int], i int) {
	label := a.T(key)
	count := ui.NewMemo(func() int { return checkedCount(items) })
	ui.ButtonBase().Label(func() string {
		if n := count.Get(); n > 0 {
			return label + "  (" + strconv.Itoa(n) + ")"
		}
		return label
	}).Checked(func() bool { return current.Get() == i }).Style(kit.DropdownOptionStyle(), s.Height(28), s.PaddingX(8), s.Justify(s.Start), s.FontSize(12)).OnClick(func() { current.Set(i) }).Children(func() {
		switch i {
		case 0:
			kit.Icon("laptop", 15)
		case 1:
			kit.Icon("cpu", 15)
		case 2:
			kit.Icon("network", 15)
		case 3:
			kit.Icon("message-square", 15)
		case 4:
			kit.Icon("activity", 15)
		case 5:
			kit.Icon("sparkles", 15)
		default:
			kit.Icon("globe", 15)
		}
		ui.Text(label).Style(s.Grow(1), s.SingleLine(true)).TooltipTruncated()
		ui.Show(func() bool { return count.Get() > 0 }, func() {
			ui.Text(func() string { return strconv.Itoa(count.Get()) }).Style(mono, s.Radius(10), s.MinWidth(18), s.TextAlign(s.Center), s.FontSize(10), s.FontWeight(s.Bold), s.Padding(2, 4), s.Background(s.Palette.Accent.Alpha(.18)))
		})
	})
}

func (a *screen) facetOptions(d dimension, items []option, i int, search *ui.Signal[string]) {
	hints := []string{"activityFilterClientHint", "activityFilterModelHint", "activityFilterRouteHint", "activityFilterSessionHint", "activityFilterStatusHint", "activityFilterPurposeDesc", "activitySearchPlaceholder"}
	kit.Toolbar(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(a.T(d.label)).Style(s.FontWeight(s.Bold))
			ui.Text(a.T(hints[i])).Style(kit.MutedStyle, s.FontSize(11))
		})
		ui.Button(func() string {
			if strings.TrimSpace(search.Get()) != "" {
				return a.T("usageFilterSelectMatched")
			}
			return a.T("activityModelLatencyFilterSelectAll")
		}).Style(quiet, s.TextColor(kit.TitleColor), s.FontSize(12), s.Height(26)).Disabled(func() bool { return len(a.filteredOptions(items, search.Get())) == 0 }).OnClick(func() {
			for _, it := range a.filteredOptions(items, search.Peek()) {
				it.checked.Set(true)
			}
		})
		ui.Button(func() string { return a.T("activityFilterClearCategory", "count", strconv.Itoa(checkedCount(items))) }).Style(quiet, s.FontSize(11), s.TextColor(negative), s.Height(24)).Hidden(func() bool { return checkedCount(items) == 0 }).OnClick(func() {
			for _, it := range items {
				it.checked.Set(false)
			}
		})
	})
	field := ui.SearchField(search).Label(a.T(d.search)).Placeholder(a.T(d.search)).Style(s.Width(s.Fill), s.Height(32), s.FontSize(12))
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { field.Focus() })
	separator()
	a.optionList(items, search, a.T(d.label))
}

func (a *screen) selectedFacets(all [][]option) {
	ui.Dynamic(func() {
		var picked []option
		for _, group := range all {
			for _, it := range group {
				if it.checked.Get() {
					picked = append(picked, it)
				}
			}
		}
		if len(picked) == 0 {
			return
		}
		ui.Row().Style(line, s.Padding(6, 12), s.Height(36), s.NoShrink(true), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.3)), s.Background(surfaceVariant(.35))).Children(func() {
			kit.Icon("funnel", 11).Style(s.TextColor(kit.TitleColor))
			ui.Text(a.T("activityFilterSelected")).Style(kit.MutedStyle, s.FontSize(11), s.NoWrap(true))
			ui.Row().Scrollbars(false).Style(s.Gap(6), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0)).Children(func() {
				for _, it := range picked {
					chip(short(it.label, 18)).Style(s.FontSize(11)).Tooltip(it.label).OnClick(func() { it.checked.Set(false) })
				}
			})
		})
	})
}
