package usage

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (d *dashboard) dateDialog(panel ui.Element) {
	title := d.T("studioDateRangeTitle")
	kit.StyleDialogPanel(panel, title, 620, .96).Style(kit.DialogInset)
	kit.DialogHeading(kit.DialogSpec{Title: title, Icon: "calendar", CloseLabel: d.T("commonClose"), OnClose: func() { d.dates.Set(false) }})
	now := time.Now().Truncate(time.Minute)
	startOf := func(i int) time.Time {
		switch i {
		case 0:
			return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		case 1:
			return now.Add(-24 * time.Hour)
		default:
			return now.AddDate(0, 0, -[...]int{0, 1, 7, 14, 30}[i])
		}
	}
	index := d.period.Peek()
	if index < 0 || index >= len(periods) {
		index = 0
	}
	start, end, follow := startOf(index), now, true
	if c := d.selection.Peek().custom; c != nil {
		index = -1
		start, _ = time.ParseInLocation("2006-01-02 15:04", c.StartDate+" "+c.StartTime, time.Local)
		follow = c.FollowNow
		if !follow {
			end, _ = time.ParseInLocation("2006-01-02 15:04", c.EndDate+" "+c.EndTime, time.Local)
		}
	}
	from, to, live := ui.NewSignal(start), ui.NewSignal(end), ui.NewSignal(follow)
	preset := ui.NewSignal(index)
	kit.Segmented(preset, d.presets()...).FillEqually().Label(title).Style(s.Wrap(true), s.FontSize(13)).OnChange(func() {
		from.Set(startOf(preset.Peek()))
		to.Set(now)
		live.Set(true)
	})
	rule()
	d.dateFields(from, to, live, preset)
	problem := func() string {
		if from.Get().IsZero() || (!live.Get() && to.Get().IsZero()) {
			return d.T("studioDateRangeInvalid")
		}
		if from.Get().After(time.Now()) {
			return d.T("studioDateRangeStartInFuture")
		}
		if !live.Get() && to.Get().Before(from.Get()) {
			return d.T("studioDateRangeReversed")
		}
		return ""
	}
	ui.Text(problem).Role(ui.RoleAlert).Style(s.NoShrink(true), s.TextColor(s.Palette.Danger)).Hidden(func() bool { return problem() == "" })
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Button(d.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(func() { d.dates.Set(false) })
		ui.PrimaryButton(d.T("commonConfirm")).Style(kit.DialogPrimaryStyle).Disabled(func() bool { return problem() != "" }).OnClick(func() {
			if problem() != "" {
				return
			}
			if i := preset.Peek(); i >= 0 {
				d.dates.Set(false)
				d.setPeriod(i)
				return
			}
			q := *d.selection.Peek()
			q.period = "custom"
			q.custom = &model.CustomDateRange{StartDate: from.Peek().Format(time.DateOnly), StartTime: from.Peek().Format("15:04"), FollowNow: live.Peek()}
			if !live.Peek() {
				q.custom.EndDate, q.custom.EndTime = to.Peek().Format(time.DateOnly), to.Peek().Format("15:04")
			}
			d.period.Set(len(periods))
			d.dates.Set(false)
			d.change(q)
		})
	})
}

// 日历只改当前选中的端点，保留两端时间。选择开始日不会取消“跟随当前时刻”。
func (d *dashboard) dateFields(from, to *ui.Signal[time.Time], live *ui.Signal[bool], preset *ui.Signal[int]) {
	startMonth := func(day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	}
	active := ui.NewSignal(0)
	month := ui.NewSignal(startMonth(from.Peek()))
	reset := func() { preset.Set(-1) }
	ui.Watch(preset.Get, func(i, _ int) {
		if i >= 0 {
			active.Set(0)
			month.Set(startMonth(from.Peek()))
		}
	})
	ui.Row().Scrollbars(false).Style(s.Gap(20), s.Wrap(true), s.Align(s.Start), s.MinHeight(0), s.MaxHeight(func() s.Length { return s.Px(max(120, ui.Current().Size().Get().Height-240)) }),
		s.Overflow(s.Scroll)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(240), s.Gap(12)).Children(func() {
			ui.Text(d.T("usageSupportDateAndTime")).Style(s.TextColor(s.Palette.TextMuted))
			for i, field := range []*ui.Signal[time.Time]{from, to} {
				label := d.T([...]string{"usageStartTimeLabel", "usageEndTimeLabel"}[i])
				disabled := func() bool { return i == 1 && live.Get() }
				selectField := func() { active.Set(i); month.Set(startMonth(field.Peek())) }
				focused := func(on bool) {
					if on {
						selectField()
					}
				}
				ui.Row().Style(s.Padding(10), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), hoverMotion,
					s.When(func() bool { return active.Get() == i && !disabled() }, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.12)))).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.ButtonBase().Label(label).Disabled(disabled).OnClick(selectField).Style(s.Justify(s.Start), s.AlignSelf(s.Start)).
							Children(func() { ui.Text(label).Style(muted, s.FontSize(13)) })
						ui.DateInput(field).Label(label).Disabled(disabled).OnFocus(focused).OnChange(func() { reset(); selectField() }).Style(s.FontSize(13),
							s.FontWeight(s.Medium), s.Height(30), s.Padding(0, 3))
					})
					ui.TimeInput(field).Label(label).Disabled(disabled).OnFocus(focused).OnChange(reset).Style(s.Height(30), s.FontSize(13))
				})
			}
			kit.Checkbox(live, d.T("usageFollowNowLabel")).OnChange(func() {
				if live.Peek() {
					to.Set(time.Now().Truncate(time.Minute))
					active.Set(0)
					month.Set(startMonth(from.Peek()))
				} else {
					active.Set(1)
					month.Set(startMonth(to.Peek()))
				}
				reset()
			})
		})
		d.monthGrid(month, from, to, func(day time.Time) {
			reset()
			setDay := func(field *ui.Signal[time.Time]) {
				t := field.Peek()
				field.Set(time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, time.Local))
			}
			if active.Peek() == 0 {
				setDay(from)
				if !live.Peek() && day.Format(time.DateOnly) > to.Peek().Format(time.DateOnly) {
					setDay(to)
				}
			} else {
				setDay(to)
				if day.Format(time.DateOnly) < from.Peek().Format(time.DateOnly) {
					setDay(from)
				}
			}
		})
	})
}

func (d *dashboard) monthGrid(month, from, to *ui.Signal[time.Time], choose func(time.Time)) {
	today := time.Now().Format(time.DateOnly)
	ui.Column().Style(s.Grow(1), s.Basis(280), s.Padding(12), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.8)),
		s.Background(s.Palette.Surface)).Children(func() {
		row(func() {
			kit.IconButton("chevron-left", d.T("studioDateRangePreviousMonth"), func() { month.Set(month.Peek().AddDate(0, -1, 0)) }).Style(s.Width(24), s.Height(24))
			ui.Text(func() string { return i18n.FormatDate(d.Lang, month.Get(), i18n.DateOptions{Skeleton: "yMMMM"}) }).Style(s.Grow(1), s.TextAlign(s.Center), s.FontWeight(s.Bold))
			kit.IconButton("chevron-right", d.T("studioDateRangeNextMonth"), func() { month.Set(month.Peek().AddDate(0, 1, 0)) }).Disabled(func() bool {
				return month.Get().Format("2006-01") >= today[:7]
			}).Style(s.Size(26), s.Disabled(s.Opacity(.35)))
		})
		ui.Box().Style(s.Columns(s.Repeat(7, s.Fr(1))), s.Gap(4)).Children(func() {
			for _, label := range i18n.Weekdays(d.Lang, i18n.Abbreviated, false) {
				ui.Text(label).Style(muted, s.FontSize(13), s.TextAlign(s.Center), s.PaddingY(2), s.SingleLine(true))
			}
			ui.Dynamic(func() {
				first := month.Get()
				end := first.AddDate(0, 1, 0)
				for range int(first.Weekday()) {
					ui.Box()
				}
				for day := first; day.Before(end); day = day.AddDate(0, 0, 1) {
					key := day.Format(time.DateOnly)
					selected := func() bool { return key == from.Get().Format(time.DateOnly) || key == to.Get().Format(time.DateOnly) }
					inside := func() bool { return key > from.Get().Format(time.DateOnly) && key < to.Get().Format(time.DateOnly) }
					ui.ButtonBase().Label(key).Disabled(key > today).Checked(selected).OnClick(func() { choose(day) }).
						Style(s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.FontSize(13), s.Radius(8), s.TextColor(s.Palette.Text), hover, s.Pressed(s.Scale(.9)),
							s.When(inside, s.Background(s.Palette.Accent.Alpha(.08))), s.Disabled(s.Opacity(.45), s.Cursor(s.CursorNotAllowed)),
							kit.PrimaryCheckedStyle(), s.Checked(s.FontWeight(s.Bold))).Children(func() { ui.Text(strconv.Itoa(day.Day())) })
				}
			})
		})
	})
}
