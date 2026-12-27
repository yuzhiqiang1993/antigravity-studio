package activity

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	line    = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.FontSize(13))
	mono    = s.Of(s.Font("monospace"), s.FontFeatures("tnum"))
	active  = s.Of(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.10)), s.BorderColor(s.Palette.Accent.Alpha(.48)))
	control = s.Of(s.Height(36), s.Radius(12), s.Padding(0, 12), s.Gap(6), s.Align(s.Center), s.Justify(s.Center),
		s.Direction(s.Horizontal), s.FontSize(12), s.FontWeight(s.Semibold), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(surfaceVariant(0)), s.TextColor(secondary), s.Hover(s.Background(s.Palette.Border.Alpha(.16)), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Disabled(s.Opacity(.45)), feedback)
	quiet = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Padding(0), s.Gap(6), s.Radius(6), s.BorderWidth(0),
		s.Background(s.Transparent), s.TextColor(secondary), s.FontSize(12), s.FontWeight(s.Medium), s.Hover(s.Background(s.Palette.Border.Alpha(.16))),
		s.Pressed(s.Background(s.Palette.SurfacePressed)), feedback)
)

func secondary() s.Color { return kit.Colors().VariantText }
func surfaceVariant(fraction float32) func() s.Color {
	return func() s.Color { colors := kit.Colors(); return colors.Surface.Mix(colors.Variant, fraction) }
}

func rule(height int) {
	ui.Box().Style(s.Width(1), s.Height(height), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.70)))
}

func chip(label string) ui.Element {
	return ui.ButtonBase().Label(label).Style(control, s.Height(22), s.Radius(8), s.FontWeight(s.Medium), s.Padding(0, 10), s.Gap(4), s.NoShrink(true),
		s.BorderColor(s.Palette.Accent.Alpha(.32)), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.55))), s.Pressed(s.Scale(.98))).Children(func() {
		ui.Text(label).Style(s.NoWrap(true))
		kit.Icon("x", 11).Style(s.TextColor(s.Palette.TextMuted))
	})
}

func (a *screen) toolbar() {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
		s.Background(func() s.Color { return kit.Colors().Low.Alpha(.86) }), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, .045)})).Children(func() {
		ui.Row().Style(line, s.Wrap(true), s.Gap(10), s.Padding(10, 14)).Children(func() {
			ui.Row().Scrollbars(false).Style(s.Overflow(s.ScrollX), s.MaxWidth(s.Fill)).Children(a.timeControls)
			a.searchField()
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.End), s.Gap(10)).Children(func() {
				a.filterButton()
				rule(16)
				a.followButton()
			})
		})
		ui.Row().Style(line, s.Gap(10), s.Wrap(true), s.Padding(8, 14), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45)),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.18) })).Children(func() {
			a.statusButtons()
			rule(16)
			a.viewMenu()
			ui.Row().Scrollbars(false).Style(s.Grow(1), s.Basis(480), s.MaxWidth(s.Fill), s.Overflow(s.ScrollX), s.Justify(s.End)).Children(a.summary)
		})
	})
	ui.Dynamic(a.activeFilters)
}

func (a *screen) timeControls() {
	presets := []string{"today", "1d", "7d", "14d", "30d", "custom", "all"}
	choice := ui.NewSignal(slices.Index(presets, a.query.Peek().TimeRange))
	ui.Watch(func() string { return a.query.Get().TimeRange }, func(v, _ string) { choice.Set(slices.Index(presets, v)) })
	seg := kit.Segmented(choice, a.T("usagePresetToday"), a.T("usagePreset1Day"), a.T("usagePreset7Days"), a.T("usagePreset14Days"), a.T("usagePreset30Days"), "", a.T("activityTimeAll"))
	seg.Style(s.Height(36), s.FontSize(12), s.Radius(12), s.Padding(4), s.Gap(0))
	seg.Choice(0).Tooltip(a.T("activityTimeTodayHint"))
	seg.Choice(1).Tooltip(a.T("activityTimeDayHint"))
	seg.Choice(6).Tooltip(a.T("activityRetentionHint"))
	for i := range presets {
		seg.Choice(i).Style(s.Padding(0, 12), s.Radius(8))
	}
	open := func() { a.dates.Set(true) }
	seg.Choice(5).Label(a.T("usageTimeRangeCustom")).OnClick(open).Tooltip(func() string {
		if r := a.query.Get().CustomRange; r != nil {
			return r.StartDate + " " + r.StartTime + " — " + strings.TrimSpace(cmp.Or(r.EndDate, a.T("activityTimeNow"))+" "+r.EndTime)
		}
		return a.T("usageSupportDateAndTime")
	}).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.Icon("calendar", 13)
			ui.Text(func() string {
				if r := a.query.Get().CustomRange; r != nil {
					end := cmp.Or(r.EndDate, a.T("activityTimeNow"))
					if r.StartDate == end {
						return end
					}
					return r.StartDate + " ~ " + end
				}
				return a.T("usageTimeRangeCustom")
			}).Style(s.MaxWidth(200), s.SingleLine(true))
			kit.Icon("chevron-down", 12)
		})
	})
	seg.Label(a.T("activityTimeRangeLabel")).OnChange(func() {
		q := *a.query.Peek()
		preset := presets[choice.Peek()]
		if preset == "custom" {
			choice.Set(slices.Index(presets, q.TimeRange))
			open()
			return
		}
		q.Page, q.TimeRange, q.CustomRange = 1, preset, nil
		a.apply(q)
	})
}

func (a *screen) searchField() {
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	run := func() {
		stop()
		q := *a.query.Peek()
		term := strings.TrimSpace(a.search.Peek())
		if clean(term) == redacted {
			a.search.Set("")
			term = ""
			a.Toast(a.T("commonHideSecret"))
		}
		if term == q.Search {
			return
		}
		q.Search, q.Page = term, 1
		a.apply(q)
	}
	ui.SearchField(a.search).Placeholder(a.T("activitySearchPlaceholder")).OnSubmit(run).OnChange(func() {
		stop()
		cancel = ui.Current().After(200*time.Millisecond, run)
	}).Style(s.Width(145), s.MinWidth(145), s.Grow(1), s.MaxWidth(240), s.Height(36), s.Radius(12), s.FontSize(13), s.FontWeight(s.Medium), s.Background(surfaceVariant(0)),
		s.When(func() bool { return strings.TrimSpace(a.search.Get()) != "" }, s.BorderColor(s.Palette.Accent.Alpha(.48))), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
}

func (a *screen) filterButton() {
	count := ui.NewMemo(func() int { return filterCount(a.query.Get()) })
	has := func() bool { return count.Get() > 0 }
	ui.ButtonBase().Group().Label(a.T("activityFilterButton")).Style(control, s.When(has, active)).OnClick(func() { a.filters.Set(true) }).Children(func() {
		kit.Icon("funnel", 14).Style(actionMotion)
		ui.Text(a.T("activityFilterButton")).Style(s.NoWrap(true))
		ui.Show(has, func() {
			ui.Text(func() string { return strconv.Itoa(count.Get()) }).Style(mono, s.FontSize(11), s.FontWeight(s.Bold), s.Background(s.Palette.Accent.Alpha(.16)), s.Padding(1, 6), s.Radius(12))
		})
	})
}

func (a *screen) followButton() {
	label := func() (string, string) {
		q := a.query.Get()
		switch {
		case !followsNow(q):
			return "activityAutoScrollButton", "activityAutoScrollTimeHint"
		case q.Page > 1:
			return "activityAutoScrollResumeFirstPage", "activityAutoScrollFirstPageHint"
		case a.prefs.Get().auto:
			return "activityAutoScrollButton", "activityAutoScrollOnHint"
		default:
			return "activityAutoScrollPaused", "activityAutoScrollOffHint"
		}
	}
	title := func() string { key, _ := label(); return a.T(key) }
	ui.ButtonBase().Label(title).Tooltip(func() string { _, key := label(); return a.T(key) }).Style(control, s.Gap(8), s.When(a.following, active),
		s.When(func() bool { q := a.query.Get(); return q.Page > 1 && followsNow(q) }, s.TextColor(warning), s.BorderColor(warning.Alpha(.4)), s.Background(warning.Alpha(.08)))).
		Disabled(func() bool { return !followsNow(a.query.Get()) || a.Busy("activity.auto") }).OnClick(a.toggleAuto).Children(func() {
		ui.Dynamic(func() {
			if a.following() {
				gentleDot(8, false)
				return
			}
			q := a.query.Get()
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Palette.TextMuted.Alpha(.55)), s.When(q.Page > 1 && followsNow(q), s.Background(warning)))
		})
		ui.Text(title).Style(s.NoWrap(true))
	})
}

func (a *screen) toggleAuto() {
	next := !a.prefs.Peek().auto
	if a.query.Peek().Page > 1 {
		a.page(1)
		if !next {
			return
		}
	}
	svc := a.Svc
	a.Do("activity.auto", func() error { return svc.SetActivityAutoScroll(next) }, func() {
		prefs := a.prefs.Peek()
		prefs.auto = next
		a.prefs.Set(prefs)
		if next {
			a.scrollToTop(true)
		}
	})
}

func (a *screen) statusButtons() {
	chosen := func() int {
		st := a.query.Get().Statuses
		if len(st) == 1 && st[0] == "failed" {
			return 1
		}
		return 0
	}
	current := ui.NewSignal(0)
	ui.Watch(chosen, func(n, _ int) { current.Set(n) })
	seg := kit.Segmented(current, a.T("activityStatusAll"), a.T("activityStatusFailed"))
	seg.Style(s.Height(32), s.FontSize(12), s.Radius(12), s.Padding(4), s.Gap(0))
	apply := func(i int) {
		q := *a.query.Peek()
		q.Page, q.Statuses = 1, nil
		if i == 1 {
			q.Statuses = []string{"failed"}
		}
		a.apply(q)
	}
	seg.OnChange(func() { apply(current.Peek()) })
	seg.Choice(0).OnClick(func() {
		if len(a.query.Peek().Statuses) > 0 {
			apply(0)
		}
	})
	for i := range 2 {
		tone := s.Palette.Accent
		if i == 1 {
			tone = s.Palette.Danger
		}
		count := func() int {
			if page := a.data.Get(); page != nil {
				if i == 0 {
					return page.Statistics.TotalCount
				}
				return page.Statistics.FailedCount
			}
			return 0
		}
		part := seg.Choice(i).Style(s.Gap(6), s.Padding(0, 10), s.Radius(8), s.MinHeight(22))
		if i == 1 {
			disabled := func() bool { return count() == 0 && chosen() != 1 }
			part.Disabled(disabled).Tooltip(func() string {
				if disabled() {
					return a.T("activityNoErrorsHint")
				}
				return ""
			}).Style(s.Checked(s.TextColor(tone)), s.Disabled(s.Opacity(.4)))
		}
		part.Children(func() {
			ui.Text(func() string { return strconv.Itoa(count()) }).Style(mono, s.FontSize(10), s.FontWeight(s.Semibold), s.Radius(9), s.Padding(1, 6),
				s.Background(s.Palette.TextMuted.Alpha(.06)), s.When(func() bool { return current.Get() == i }, s.Background(tone.Alpha(.10))))
			if i == 1 {
				ui.Show(func() bool { return count() > 0 }, func() { ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(tone)) })
			}
		})
	}
}

func (a *screen) viewMenu() {
	open := ui.NewSignal(false)
	current := func() string {
		density, mode := a.T("activityDensityCompact"), a.T("activityModeCluster")
		if a.detailed.Get() {
			density = a.T("activityDensityDetailed")
		}
		if a.timeline.Get() {
			mode = a.T("activityModeTimeline")
		}
		return density + " · " + mode
	}
	anchor := ui.ButtonBase().Label(a.T("activityViewLabel")).Style(control, s.Height(32), s.PaddingX(10), s.When(open, active)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		kit.Icon("sliders-horizontal", 13)
		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Text(a.T("activityViewLabel")).Style(s.FontWeight(s.Medium))
			ui.Text(current).Style(s.SingleLine(true), s.TextColor(s.Palette.Text)).TooltipTruncated()
		})
		kit.Icon("chevron-down", 12).Style(s.Opacity(.7), s.When(open, s.Rotate(180)), feedback)
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Style(kit.PopoverMotion(), s.MinWidth(208), s.Padding(4), s.Gap(2), s.Radius(12), s.Background(surfaceVariant(0)))
		for i, keys := range [][3]string{{"activityViewDensityLabel", "activityDensityCompact", "activityDensityDetailed"}, {"activityViewModeLabel", "activityModeCluster", "activityModeTimeline"}} {
			if i > 0 {
				separator()
			}
			ui.Text(a.T(keys[0])).Style(kit.MutedStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(4, 8))
			for j, key := range keys[1:] {
				value := j == 1
				state := a.detailed
				if i == 1 {
					state = a.timeline
				}
				isCurrent := func() bool { return state.Get() == value }
				ui.ButtonBase().Label(a.T(key)).Style(quiet, s.Height(32), s.PaddingX(8), s.Justify(s.Start), s.When(isCurrent, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08)))).OnClick(func() {
					state.Set(value)
					a.SaveListMode(a.detailed.Peek(), a.timeline.Peek(), false)
					open.Set(false)
				}).Children(func() {
					ui.Text(a.T(key)).Style(s.Grow(1))
					kit.Icon("check", 14).Style(s.Invisible(func() bool { return !isCurrent() }))
				})
			}
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start})
}

func separator() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.5)))
}

func (a *screen) summary() {
	stats := func() model.ActivityStatistics {
		if page := a.data.Get(); page != nil {
			return page.Statistics
		}
		return model.ActivityStatistics{}
	}
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Height(32), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)), s.Background(surfaceVariant(0)), s.Overflow(s.Clip), s.FontSize(12)).Children(func() {
		ui.ButtonBase().Group().Label(a.T("activityMetricLatencyDrillTitle")).Style(quiet, s.Height(s.Fill), s.PaddingX(10), s.Radius(0), s.Hover(s.Background(s.Palette.Accent.Alpha(.08)))).Tooltip(func() string {
			v := stats()
			return a.splitTooltip(v.ExactP50Tps, v.ExactTpsSamples, v.EstimatedP50Tps, v.EstimatedTpsSamples) + "\n" + a.T("activitySplitP50E2eLabel") + "  " + rate(v.P50E2eTps, false) + "\n" + a.T("activityMetricLatencyDrillTitle")
		}).Disabled(func() bool { return a.data.Get() == nil }).OnClick(func() { a.latency.Set(true) }).Children(func() {
			kit.Icon("zap", 12).Style(s.TextColor(warning))
			for i, key := range []string{"activityMetricFirstToken", "activityMetricTps", "activityMetricDuration"} {
				if i > 0 {
					rule(12)
				}
				ui.Text(a.T(key)).Style(kit.MutedStyle, s.NoWrap(true))
				ui.Text(func() string {
					v := stats()
					switch i {
					case 0:
						return compactDuration(measured(v.AverageFirstTokenMs, v.FirstTokenSamples))
					case 1:
						return summaryRate(v)
					default:
						return compactDuration(measured(v.AverageDuration, v.DurationSamples))
					}
				}).Style(mono, s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.NoWrap(true))
			}
			kit.Icon("arrow-up-right", 12).Style(s.GroupHover(s.X(2), s.Y(-2), s.TextColor(s.Palette.Accent)), feedback)
		})
		rule(16)
		ui.Row().Style(s.Height(s.Fill), s.Align(s.Center), s.Gap(6), s.PaddingX(10), s.Background(surfaceVariant(.35))).Tooltip(a.T("activityMetricCacheHitTooltip")).Children(func() {
			kit.Icon("database", 12).Style(s.TextColor(success))
			ui.Text(a.T("activityMetricCacheHit")).Style(kit.MutedStyle, s.NoWrap(true))
			ui.Text(func() string {
				v := stats()
				if v.CacheSamples > 0 {
					return fmt.Sprintf("%.1f%%", v.CacheHitRate)
				}
				return missing
			}).Style(mono, s.FontWeight(s.Bold), s.FontSize(12.5), s.TextColor(success))
			ui.Show(func() bool { return stats().CacheSamples > 0 }, func() {
				ui.Text(func() string { return fmt.Sprintf("(%d)", stats().CacheSamples) }).Style(mono, s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}
