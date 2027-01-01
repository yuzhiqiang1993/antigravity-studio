package activity

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 标题上的数量与保留期也分别保留原生版手动刷新、打开日志目录的入口。
func (a *screen) headerInfo() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.ButtonBase().Label(a.T("commonRefresh")).Tooltip(a.T("commonRefresh")).Disabled(a.loading).Style(quiet, s.Height(26), s.Gap(6), s.Radius(14), s.PaddingX(10),
			s.Background(s.Palette.Accent.Alpha(.1)), s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.18)))).OnClick(a.refresh).Children(func() {
			kit.Icon("refresh-cw", 13)
			ui.Text(func() string {
				if page := a.data.Get(); page != nil {
					return strconv.Itoa(page.Statistics.TotalCount)
				}
				return missing
			}).Style(mono, s.FontWeight(s.Semibold), s.FontSize(14))
		})
		ui.ButtonBase().Style(quiet, s.Gap(4), s.Height(24), s.TextColor(s.Palette.TextMuted)).Label(a.T("settingsOpenDirectory")).Tooltip(a.T("activityRetentionHint") + "\n" + a.T("settingsOpenDirectory")).
			Disabled(func() bool { return a.Busy("activity.folder") }).OnClick(func() {
			svc := a.Svc
			a.Do("activity.folder", func() error {
				path, err := svc.GetActivityDbDirectory()
				if err != nil {
					return err
				}
				return svc.RevealInFileManager(path)
			}, nil)
		}).Children(func() {
			kit.Icon("clock", 13)
			ui.Text(func() string {
				if a.prefs.Get().transient {
					return a.T("settingsActivityPersistenceTitle") + " · " + a.T("settingsHostFlagsFilterDisabled")
				}
				if days := a.prefs.Get().retention; days > 0 {
					return a.T("activityRetentionDays", "days", strconv.Itoa(days))
				}
				return a.T("activityRetainedLogsOnly")
			}).Style(s.SingleLine(true))
		})
	})
}

func (a *screen) clearButton() {
	label := a.T("activityClearLogsButton")
	empty := func() bool {
		page, q := a.data.Get(), a.query.Get()
		return page != nil && q.TimeRange == "all" && q.Search == "" && filterCount(q) == 0 && page.Statistics.TotalCount == 0 && len(a.live.Get()) == 0
	}
	ui.ButtonBase().Label(label).Style(quiet, s.Height(32), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Transparent), s.PaddingX(10), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.08)), s.BorderColor(s.Palette.Danger.Alpha(.32))), s.Pressed(s.Scale(.95)), s.Disabled(s.Opacity(.4))).
		Tooltip(func() string {
			if empty() {
				return a.T("activityClearLogsEmptyHint")
			}
			return label
		}).Disabled(func() bool {
		return a.Busy("activity.clear") || a.data.Get() == nil || a.failed.Get() || empty()
	}).OnClick(func() {
		a.ConfirmDanger(a.T("activityClearConfirmTitle"), a.T("activityClearAllConfirmMessage"), a.T("settingsDataClearLogs"), func() {
			a.Do("activity.clear", a.Svc.ClearLogs, func() {
				a.selected.Set(nil)
				a.live.Set(nil)
				a.reset()
				a.Toast(a.T("activityClearSuccess"))
			})
		})
	}).Children(func() { kit.Icon("trash-2", 14); ui.Text(label).Style(s.NoWrap(true)) })
}

func (a *screen) footer() {
	total := func() int {
		if page := a.data.Get(); page != nil {
			return page.Total
		}
		return 0
	}
	ui.Row().Style(line, s.NoShrink(true), s.FontSize(12), s.FontWeight(s.Medium), s.Padding(10, 0, 24, 0), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.70)), s.Gap(16), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.TextColor(secondary)).Children(func() {
			ui.Text(a.T("activityTotalLabel"))
			ui.Text(func() string { return strconv.Itoa(total()) }).Style(mono, s.TextColor(s.Palette.Text), s.FontWeight(s.Bold))
			ui.Text(func() string {
				key := "activityEntriesUnit"
				if total() == 1 {
					key = "activityEntryUnit"
				}
				return a.T(key, "total", strconv.Itoa(total()))
			})
			ui.Show(func() bool { return a.query.Get().Page > 1 }, func() {
				label := func() string {
					if followsNow(a.query.Get()) {
						return a.T("activityBackToLive")
					}
					return a.T("activityBackToFirstPage")
				}
				ui.ButtonBase().Label(a.T("activityBackToFirstPage")).Style(quiet, s.MarginLeft(6), s.Height(22), s.PaddingX(8), s.Gap(4), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor),
					s.Background(s.Palette.Accent.Alpha(.12)), s.Hover(s.Background(s.Palette.Accent.Alpha(.20)))).OnClick(func() { a.page(1) }).Children(func() { kit.Icon("zap", 12); ui.Text(label) })
			})
		})
		// 独立嵌入、不带页面标题时仍能从分页栏进入清空确认。
		if !a.headerMounted {
			a.clearButton()
		}
		kit.Spacer()
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			for _, n := range []int{20, 50, 100} {
				ui.Button(strconv.Itoa(n)).Style(quiet, mono, s.PaddingX(10), s.Height(22), s.BorderWidth(1), s.BorderColor(s.Transparent),
					s.When(func() bool { return a.query.Get().PageSize == n }, active, s.FontWeight(s.Bold))).OnClick(func() {
					q := *a.query.Peek()
					if q.PageSize != n {
						q.Page, q.PageSize = 1, n
						a.apply(q)
					}
				})
			}
			kit.Muted(a.T("activityPerPage"))
		})
		a.pagination()
	})
}

func (a *screen) pagination() {
	pages := func() int {
		if page := a.data.Get(); page != nil {
			return max(1, page.TotalPages)
		}
		return a.query.Get().Page
	}
	first := func() bool { return a.query.Get().Page <= 1 }
	last := func() bool { return a.query.Get().Page >= pages() }
	arrow := s.Of(control, s.Width(28), s.Height(28), s.Padding(0), s.Radius(8), s.Disabled(s.Opacity(.4)))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		kit.IconButton("chevron-left", a.T("hostThemePrevPage"), func() { a.page(a.query.Peek().Page - 1) }).Style(arrow).Disabled(first)
		ui.Row().Style(mono, s.Align(s.Center), s.Gap(5), s.FontWeight(s.Semibold)).Children(func() {
			jump := ui.NewSignal(strconv.Itoa(a.query.Peek().Page))
			ui.Watch(func() int { return a.query.Get().Page }, func(n, _ int) { jump.Set(strconv.Itoa(n)) })
			field := ui.TextInput(jump).OnSubmit(func() {
				n, err := strconv.Atoi(strings.TrimSpace(jump.Peek()))
				if err != nil {
					n = a.query.Peek().Page
				}
				n = min(max(n, 1), pages())
				jump.Set(strconv.Itoa(n))
				a.page(n)
			})
			field.Label(a.T("activityPageTitle")).Style(mono, s.Width(func() s.Length { return s.Px(float32(8*len(strconv.Itoa(pages())) + 16)) }), s.MinWidth(36), s.MaxWidth(68), s.Height(28), s.Padding(0, 4), s.Radius(7),
				s.FontSize(12), s.FontWeight(s.Semibold), s.TextAlign(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
			field.OnFocus(func(focused bool) {
				if focused {
					field.SetTextSelection(0, len(jump.Peek()))
				} else {
					jump.Set(strconv.Itoa(a.query.Peek().Page))
				}
			})
			field.OnShortcut(0, ui.KeyEscape, func() { jump.Set(strconv.Itoa(a.query.Peek().Page)) })
			ui.Text("/")
			ui.Button(func() string { return strconv.Itoa(pages()) }).Style(quiet, mono, s.Height(22), s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)).OnClick(func() { a.page(pages()) })
		})
		kit.IconButton("chevron-right", a.T("hostThemeNextPage"), func() { a.page(a.query.Peek().Page + 1) }).Style(arrow).Disabled(last)
	})
}
