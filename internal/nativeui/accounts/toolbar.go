package accounts

import (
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
	powerOut   = ui.CubicBezier(.22, 1, .36, 1)
	easeOut    = ui.CubicBezier(0, 0, .2, 1)
	cssEaseOut = ui.CubicBezier(0, 0, .58, 1)
	iconEase   = ui.CubicBezier(.2, 0, 0, 1)
	feedback   = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}})
	soft       = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut}})
	toolStyle  = s.Of(s.Radius(7), s.Height(28), s.Gap(4), s.Padding(0, 6), s.MinWidth(32), s.FontSize(12), s.FontWeight(s.Medium),
		s.TextColor(func() s.Color { return kit.Colors().VariantText }), s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Text.Alpha(.06))),
		s.When(motionEnabled, s.Pressed(s.Scale(.98))), s.Disabled(s.Opacity(.4)), feedback)
	chipStyle = s.Of(s.Height(28), s.BorderWidth(1), s.Radius(6), s.Padding(0, 8), s.Gap(6), s.FontSize(12), s.FontWeight(s.Medium),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.65) }), s.BorderColor(s.Palette.Border.Alpha(.5)),
		s.Hover(s.Background(s.Palette.Text.Alpha(.06))), s.Pressed(s.Background(s.Palette.Text.Alpha(.10))), feedback)
	noticeStyle = s.Of(line, s.Padding(8, 14), s.FontSize(12), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.25)))
	linkStyle   = s.Of(s.FontSize(12), s.TextColor(kit.TitleColor), s.Underline(true), s.Hover(s.Opacity(.8)), s.When(motionEnabled, s.Pressed(s.Scale(.98))), feedback)
)

func motionEnabled() bool { return !ui.Current().Preferences().ReduceMotion }

var (
	actionLift   = s.Of(s.Y(-1), s.Scale(1.08))
	actionMotion = s.When(motionEnabled, s.GroupHover(actionLift), s.GroupFocusWithin(actionLift),
		ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: iconEase}}),
		s.GroupPressed(s.Y(0), s.Scale(.9), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 70 * time.Millisecond, Ease: iconEase}})))
)

func actionIcon(icon ui.Element) { icon.Style(actionMotion) }

func spinningRefresh(size int) {
	spin := ui.Loop(time.Second, ui.Linear)
	kit.Icon("refresh-cw", size).Style(s.TextColor(s.Palette.Accent), ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * spin.Get()} }))
}

func divider(height int) {
	ui.Box().Style(s.Width(1), s.Height(height), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.55)))
}

func toolDivider() {
	ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 2), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.52)))
}

func (v *page) headerActions() {
	v.browserEntry()
	ui.Dynamic(func() {
		preferred := ""
		switch v.group.Get() {
		case "accountsTierGroupPro":
			preferred = model.PlanTierPro
		case "accountsTierGroupFree":
			preferred = model.PlanTierFree
		}
		v.quotaTier = preferred
		if v.QuotaEntry != nil {
			v.quotaTier = v.QuotaEntry(v.Page, v.estimates.Get(), v.tab.Get(), preferred)
		}
	})
}

func (v *page) browserEntry() {
	ui.Show(func() bool {
		return !v.SidebarPinned("passwords") || !v.SidebarPinned("browsers") || v.profiles.Get().running > 0
	}, v.browserEntryButtons)
}

func (v *page) browserEntryButtons() {
	ui.Row().Style(s.Height(36), s.Gap(0), s.Radius(12), s.BorderWidth(1), s.Overflow(s.Clip), s.BorderColor(s.Palette.Border.Alpha(.75)),
		s.Background(func() s.Color {
			c := kit.Colors()
			if ui.Current().Theme().Dark {
				return c.Card.Alpha(.82)
			}
			return c.Lowest.Mix(c.Variant, .08)
		}),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(15, 23, 42, .05)})).Children(func() {
		button := s.Of(toolStyle, s.Height(34), s.Radius(0), s.Padding(0, 12), s.Gap(6), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		ui.Show(func() bool { return !v.SidebarPinned("passwords") }, func() {
			ui.ButtonBase().Group().Style(button).Label(v.T("vaultTitle")).OnClick(func() { v.Navigate("passwords") }).Children(func() {
				actionIcon(kit.Icon("key-round", 14).Style(s.TextColor(kit.TitleColor)))
				ui.Text(v.T("vaultTitle")).Style(s.SingleLine(true))
			})
			ui.Show(func() bool { return !v.SidebarPinned("browsers") }, func() { divider(16) })
		})
		ui.Show(func() bool { return !v.SidebarPinned("browsers") }, func() {
			label := v.T("browserEntryPillLabel")
			ui.ButtonBase().Group().Style(button).Label(label).Tooltip(v.T("browserEntryPillTooltip")).OnClick(func() { v.Navigate("browsers") }).Children(func() {
				actionIcon(kit.Icon("globe", 14).Style(s.TextColor(kit.TitleColor)))
				ui.Text(label).Style(s.SingleLine(true))
				ui.Show(func() bool { return v.profiles.Get().managed > 0 }, func() {
					ui.Text(func() string { return strconv.Itoa(v.profiles.Get().managed) }).Style(s.Padding(2, 6), s.Radius(6), s.Font("monospace"), s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.72) }))
				})
			})
		})
		ui.Show(func() bool { return v.profiles.Get().running > 0 }, func() {
			ui.Show(func() bool { return !v.SidebarPinned("passwords") || !v.SidebarPinned("browsers") }, func() { divider(16) })
			count := func() string { return strconv.Itoa(v.profiles.Get().running) }
			tip := func() string { return v.T("browserTopBarCloseAllTooltip", "count", count()) }
			ui.ButtonBase().Group().Style(button, s.Padding(0, 10), s.Gap(4), s.FontSize(11), s.Font("monospace"), s.TextColor(warn), s.Hover(s.Background(warn.Alpha(.12)), s.TextColor(warn))).Label(tip).Tooltip(tip).Disabled(v.closeBrowsersDisabled).OnClick(v.closeBrowsers).Children(func() {
				actionIcon(kit.Icon("power", 13))
				ui.Text(count)
			})
		})
	})
}

func (v *page) closeBrowsersDisabled() bool {
	return v.profiles.Get().running == 0 || v.Busy("browser-open")
}

func (v *page) closeBrowsers() {
	count := v.profiles.Peek().running
	if count == 0 {
		return
	}
	v.Confirm(v.T("browserTopMenuCloseAll"), v.T("browserTopBarCloseAllTooltip", "count", strconv.Itoa(count)), func() {
		svc := v.Svc
		var closed int
		v.Do("browser-open", func() error {
			var err error
			closed, err = svc.CloseAllManagedBrowserProfiles()
			return err
		}, func() {
			v.Toast(v.T("browserToastClosedAll", "count", strconv.Itoa(closed)))
			v.loadBrowsers()
		})
	})
}

func (v *page) tiers() {
	ui.Dynamic(func() {
		d := v.data.Get()
		if d == nil {
			return
		}
		counts := tierCounts(d, v.tab.Get())
		var labels, keys []string
		for _, k := range tierKeys {
			if k != allTiers && (counts[k] == 0 || k == poolTier && (!v.poolState().enabled || counts[k] == counts[allTiers])) {
				continue
			}
			keys = append(keys, k)
			labels = append(labels, v.T(k))
		}
		index := func(key string) int { return max(0, slices.Index(keys, key)) }
		selected := ui.NewSignal(index(v.group.Peek()))
		ui.Watch(v.group.Get, func(key, _ string) { selected.Set(index(key)) })
		bar := kit.Segmented(selected, labels...)
		bar.Style(s.Height(s.Auto), s.MinHeight(36), s.MaxWidth(s.Fill), s.MinWidth(0), s.Wrap(true), s.Padding(4), s.Gap(0), s.GapY(2), s.Radius(12)).OnChange(func() { v.group.Set(keys[selected.Peek()]) })
		for i, k := range keys {
			countSegment(bar.Choice(i), selected, i, labels[i], counts[k], tierAccent(k), false).OnClick(func() {
				next := i
				if v.group.Peek() == k {
					next = 0
				}
				selected.Set(next)
				v.group.Set(keys[next])
			})
		}
	})
}

func countSegment(item ui.Element, selected *ui.Signal[int], index int, label string, count int, color s.Color, small bool) ui.Element {
	name := fmt.Sprintf("%s  %d", label, count)
	return item.Label(name).Tooltip(name).Style(s.Height(26), s.Gap(12), s.Padding(0, 12), s.FontSize(12), s.Radius(8), s.NoShrink(true), s.Checked(s.TextColor(color)),
		s.When(small, s.Height(22), s.MinHeight(22), s.Padding(0, 8), s.Gap(8), s.FontSize(11), s.Radius(7))).Children(func() {
		ui.Row().Style(s.Height(14), s.Padding(0, 6), s.Radius(8), s.Font("monospace"), s.FontSize(10), s.FontWeight(s.Semibold), s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.75) }), s.When(small, s.Height(13), s.Padding(0, 4), s.FontSize(9)),
			s.When(func() bool { return selected.Get() == index }, s.TextColor(color), s.Background(color.Alpha(.14))), feedback).Children(func() { ui.Text(strconv.Itoa(count)) })
	})
}

func (v *page) toolbar() {
	panel := ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)),
		s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(15, 23, 42, .05)}), soft)
	size := v.BodySize(panel)
	panel.Children(func() {
		ui.Row().Style(line, s.Wrap(true), s.Padding(10, 16), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8), s.MinWidth(0), s.MaxWidth(s.Fill), s.Wrap(true)).Children(func() {
				v.search(size)
				v.sortButton()
			})
			thresholds := v.toolWidths()
			right := ui.Row().Style(s.MinWidth(func() s.Length {
				if v.jobs.Get().screening && v.jobs.Get().running {
					return 264 + 34
				}
				return 264
			}), s.MaxWidth(s.Fill), s.Grow(1), s.Justify(s.End))
			right.Children(func() { v.tools(right.Size(), thresholds) })
		})
		ui.Box().Style(s.Height(1), s.Background(s.Palette.Border.Alpha(.5)))
		ui.Show(func() bool { return v.data.Get() != nil }, v.scopeBar, func() {
			ui.Row().Style(line, s.Height(40), s.Padding(0, 16)).Children(func() {
				kit.Spinner()
				kit.Muted(v.T("commonLoading"))
			})
		})
	})
}

func (v *page) search(size ui.Reader[ui.Size]) {
	ui.Row().Style(chipStyle, s.Height(36), s.Padding(0, 4, 0, 12), s.Gap(8), s.MaxWidth(s.Fill), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.55) }),
		s.Width(func() s.Length {
			if v.tag.Get() != "" || v.untagged.Get() {
				return 340
			}
			return s.Px(max(256, min(340, size.Get().Width/4)))
		}), s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
		kit.Icon("search", 16).Style(s.TextColor(func() s.Color { return kit.Colors().VariantText }))
		ui.Show(func() bool { return v.tag.Get() != "" || v.untagged.Get() }, func() {
			ui.ButtonBase().Style(toolStyle, s.Height(20), s.MaxWidth(100), s.FontSize(11), s.Background(s.Palette.Accent.Alpha(.12))).Label(v.T("accountsTagAll")).OnClick(func() { v.tag.Set(""); v.untagged.Set(false) }).Children(func() {
				ui.Text(func() string {
					if v.untagged.Get() {
						return v.T("accountsTagUntagged")
					}
					return v.tag.Get()
				}).Style(s.SingleLine(true))
				kit.Icon("x", 12)
			})
		})
		var input ui.Element
		label := v.T("accountsSearchPlaceholder")
		ui.TextInput(v.query).Search().Password(v.Private).Placeholder(label).Label(label).Ref(&input).Style(stretch, s.Height(32), s.FontSize(12), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.Focused(s.BorderWidth(0), s.Background(s.Transparent)))
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
		ui.Show(func() bool { return v.query.Get() != "" }, func() {
			ui.ButtonBase().Style(toolStyle, s.Width(16), s.MinWidth(16), s.Height(16), s.Padding(2)).Label(v.T("commonClearInput")).OnClick(func() { v.query.Set(""); input.Focus() }).Children(func() { kit.Icon("x", 12) })
		})
		divider(20)
		tagButton := ui.ButtonBase().Style(toolStyle, s.Height(32), s.Radius(4)).Label(v.T("accountsTagFilter")).Disabled(func() bool { return v.data.Get() == nil }).Children(func() {
			kit.Icon("tag", 15)
			ui.Text(v.T("accountsTagFilter")).Style(s.SingleLine(true))
			kit.Icon("chevron-down", 14)
		})
		v.tagMenu(tagButton)
	})
}

func (v *page) sortButton() {
	changed := func() bool { return v.by.Get() != priority || !v.desc.Get() }
	ui.Row().Style(chipStyle, s.Height(36), s.MaxWidth(340), s.Padding(0), s.Gap(0), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.4) }),
		s.When(changed, s.Background(s.Palette.Accent.Alpha(.12)), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent))).Children(func() {
		direction := func(desc bool) string {
			if desc {
				return v.T("accountsDirectionDesc")
			}
			return v.T("accountsDirectionAsc")
		}
		label := func() string {
			name := v.T(v.by.Get())
			if changed() {
				name += " · " + direction(v.desc.Get())
			}
			return name
		}
		sort := ui.ButtonBase().Style(toolStyle, s.Height(34), s.Padding(0, 8, 0, 10), s.Gap(6), s.Shrink(1), s.MinWidth(0), s.When(changed, s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))).
			Label(label).Tooltip(func() string { return label() + "\n" + v.sortHint() + "\n" + v.T("accountsDisplayOnlyHint") }).Children(func() {
			ui.Dynamic(func() {
				switch v.by.Get() {
				case emailOrder:
					kit.Icon("mail", 16)
				case claudeOrder:
					dot(14, claudeBrand)
				default:
					kit.Icon("list-filter", 16)
				}
			})
			ui.Text(label).Style(s.SingleLine(true))
			kit.Icon("chevron-down", 12)
		})
		v.sortMenu(sort)
		divider(16)

		ui.ButtonBase().Style(toolStyle, s.Height(34), s.Width(32)).Label(func() string { return direction(v.desc.Get()) }).Tooltip(func() string {
			if v.by.Get() == priority {
				return v.T("accountsRoutingDirectionHint")
			}
			return v.T("accountsDirectionSection") + " · " + direction(v.desc.Get()) + " → " + direction(!v.desc.Get())
		}).OnClick(func() { v.desc.Set(!v.desc.Peek()) }).Children(func() {
			ui.Show(v.desc, func() { kit.Icon("arrow-down", 14) }, func() { kit.Icon("arrow-up", 14) })
		})
	})
}

func (v *page) sortHint() string {
	key := "accountsDefaultSortHint"
	switch v.by.Get() {
	case priority:
		if v.tab.Get() == 1 {
			key = "accountsSortByClaudePriorityTooltip"
		}
	case emailOrder:
		key = "accountsSortByEmailAscTooltip"
	case claudeOrder:
		key = "accountsSortByClaudeAvailabilityTooltip"
	default:
		key = []string{"accountsGeminiFieldSortHint", "accountsClaudeFieldSortHint"}[v.tab.Get()]
	}
	return v.T(key, "descending", strconv.FormatBool(v.desc.Get()), "isQuota", strconv.FormatBool(v.by.Get() == fiveLeft || v.by.Get() == weekLeft))
}

func (v *page) sortMenu(trigger ui.Element) {
	m := trigger.MenuBase(ui.NewSignal(false))
	m.Popup(func(panel ui.Element) {
		panel.Scrollbars(false).Style(menuPanel, kit.PopoverMotion(), s.Width(260), s.Origin(0, 0))
		group := func(title string, keys ...string) {
			sectionTitle(v.T(title))
			for _, key := range keys {
				menuOption(m, v.T(key), v.by.Peek() == key, func() { v.by.Set(key); v.desc.Set(key == priority || key == fiveLeft || key == weekLeft) })
			}
			ui.Divider()
		}
		smart := []string{priority}
		if v.tab.Peek() == 1 {
			smart = append(smart, claudeOrder)
		}
		group("accountsSortSectionSmart", smart...)
		group("accountsSortSectionQuota", fiveLeft, weekLeft, fiveReset, weekReset)
		group("accountsSortSectionBasic", emailOrder)
		sectionTitle(v.T("accountsDirectionSection"))
		current := 0
		if v.desc.Peek() {
			current = 1
		}
		direction := ui.NewSignal(current)
		bar := kit.Segmented(direction, v.T("accountsDirectionAsc"), v.T("accountsDirectionDesc")).FillEqually()
		bar.Style(s.Height(28), s.Padding(2)).OnChange(func() { v.desc.Set(direction.Peek() == 1); m.Close() })
		for i := range 2 {
			bar.Choice(i).Style(s.Height(22), s.MinHeight(22), s.Padding(0, 6), s.FontSize(11), s.Gap(4)).Children(func() {
				if i == 0 {
					kit.Icon("arrow-up", 13)
				} else {
					kit.Icon("arrow-down", 13)
				}
			})
		}
	}, ui.Placement{Align: s.Start, Offset: 5})
}

// 先按旧版容器断点展开，再检查当前语言实际字宽，避免长译文截断。
func (v *page) toolWidths() [4]float32 {
	widths := [4]float32{332, 504, 588, 732}
	if model.IsChineseLanguage(v.Lang) {
		widths = [4]float32{332, 416, 468, 560}
	}
	textWidth := func(key string) float32 {
		return ui.Current().ShapeText(v.T(key), s.Of(s.FontSize(12), s.FontWeight(s.Medium)), 0).Width
	}
	minimum := float32(238)
	for i, keys := range [][]string{{"accountsCardViewButton"}, {"accountsAddAccountButton", "accountsRefreshQuotaButton"}, {"accountsAutoRefreshButton"}, {"accountsMoreActionsTooltip"}} {
		for _, key := range keys {
			minimum += textWidth(key) + 5
		}
		if i == 0 {
			minimum += 14
		}
		widths[i] = max(widths[i], minimum)
	}
	return widths
}

func (v *page) tools(size ui.Reader[ui.Size], thresholds [4]float32) {
	var previous float32
	if v.toolsSize != nil {
		previous = v.toolsSize.Peek().Width
	} else if v.ContentWidth != nil {
		// 首帧按搜索框、默认排序和工具栏间距预留空间，实测后以右侧容器为准。
		w := ui.Untrack(v.ContentWidth)
		search := max(256, min(340, w/4))
		sort := ui.Current().ShapeText(v.T(priority), s.Of(s.FontSize(12), s.FontWeight(s.Medium)), 0).Width + 92
		previous = w - 34 - search - sort - 18
		if previous < 264 {
			previous = w - 34
		}
	}
	v.toolsSize = size
	room := func(minimum float32) bool {
		width := size.Get().Width
		if width == 0 {
			width = previous
		}
		if v.jobs.Get().screening && v.jobs.Get().running {
			width -= 34
		}
		return width >= minimum
	}
	button := func(label string, minimum float32, icon func()) ui.Element {
		return ui.ButtonBase().Group().Style(toolStyle, s.Height(32)).Label(v.T(label)).Children(func() {
			icon()
			ui.Show(func() bool { return room(minimum) }, func() { ui.Text(v.T(label)).Style(s.SingleLine(true)) })
		})
	}
	ui.Row().Style(chipStyle, s.Height(36), s.Radius(8), s.Padding(0, 4), s.Gap(2), s.MaxWidth(s.Fill), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.4) })).Children(func() {
		button("accountsAddAccountButton", thresholds[1], func() { actionIcon(kit.Icon("user-plus", 18).Style(s.TextColor(s.Palette.Accent))) }).
			Tooltip(v.T("accountsAddAccountTooltip")).OnClick(func() { v.authorize(nil, false) })
		refreshing := func() bool { return v.Busy("refresh") }
		button("accountsRefreshQuotaButton", thresholds[1], func() {
			ui.Show(refreshing, func() { spinningRefresh(16) }, func() { actionIcon(kit.Icon("refresh-cw", 16)) })
		}).
			Tooltip(v.T("accountsRefreshAllTooltip")).Disabled(func() bool { d := v.data.Get(); return d == nil || len(d.accounts) == 0 || refreshing() }).OnClick(func() { v.refreshDialog(nil) })
		button("accountsAutoRefreshButton", thresholds[2], func() {
			actionIcon(kit.Icon("timer", 18).Style(s.When(v.autoRefreshActive, s.TextColor(s.Palette.Accent))))
		}).
			Tooltip(v.autoRefreshTip).Disabled(func() bool { return v.data.Get() == nil }).OnClick(v.refreshSettings)
		toolDivider()
		v.displayButton(func() bool { return room(thresholds[0]) })
		v.PrivacyIcon()
		ui.Show(func() bool { return v.data.Get() != nil && v.jobs.Get().screening && v.jobs.Get().running }, func() {
			ui.ButtonBase().Style(toolStyle).Tooltip(func() string { return v.jobs.Get().summary(v.Page) }).Label(v.T("claudeScreeningTitle")).OnClick(func() { v.jobDialog(true) }).Children(func() { spinningRefresh(15) })
		})
		toolDivider()
		more := button("accountsMoreActionsTooltip", thresholds[3], func() {
			ui.Show(func() bool { return v.jobs.Get().running && !v.jobs.Get().screening }, func() { spinningRefresh(15) }, func() { actionIcon(kit.Icon("ellipsis-vertical", 18)) })
		}).Tooltip(func() string {
			if j := v.jobs.Get(); j.running {
				return j.summary(v.Page)
			}
			return v.T("accountsMoreActionsTooltip")
		}).Disabled(func() bool { return v.data.Get() == nil })
		v.more(more)
	})
}

func (v *page) autoRefreshActive() bool {
	d := v.data.Get()
	return d != nil && d.refresh.enabled && (d.refresh.activeSec > 0 || d.refresh.idleSec > 0)
}

func (v *page) interval(seconds int) string {
	key := "quotaRefreshUnitSecond"
	if seconds >= 3600 && seconds%3600 == 0 {
		seconds /= 3600
		key = "quotaRefreshUnitHour"
	} else if seconds >= 60 && seconds%60 == 0 {
		seconds /= 60
		key = "quotaRefreshUnitMinute"
	}
	return strconv.Itoa(seconds) + " " + v.T(key)
}

func (v *page) autoRefreshTip() string {
	if !v.autoRefreshActive() {
		return v.T("accountsAutoRefreshDisabledTooltip")
	}
	r := v.data.Get().refresh
	bg := v.T("accountsQuotaRefreshManual")
	if r.background {
		bg = v.interval(r.idleSec)
	}
	return v.T("accountsAutoRefreshActiveTooltip", "activeDesc", v.interval(r.activeSec), "bgDesc", bg)
}

func (v *page) hiddenMatches() {
	ui.Dynamic(func() {
		pref, rows, q := v.prefs.Get(), v.visible.Get(), norm(v.query.Get())
		if len(rows) == 0 {
			return
		}
		message, action := "", "accountsHiddenTagRevealAction"
		if tag := v.tag.Get(); tag != "" && !pref.tags {
			message = v.T("accountsHiddenTagMatchHint", "tag", tag, "count", strconv.Itoa(len(rows)))
		} else if q != "" {
			for _, e := range rows {
				if strings.Contains(norm(e.Profile.Email+"\n"+e.Profile.Name), q) {
					continue
				}
				if pref.note == "accountsCardViewNoteHidden" && strings.Contains(norm(value(e.CustomNote)), q) {
					message, action = v.T("accountsHiddenNoteMatchHint"), "accountsHiddenNoteRevealAction"
					break
				}
				if !pref.tags && strings.Contains(norm(strings.Join(e.Tags, "\n")), q) {
					message = v.T("accountsHiddenSearchTagMatchHint")
				}
			}
		}
		if message == "" {
			return
		}
		ui.Row().Style(noticeStyle).Children(func() {
			ui.Text(message).Style(stretch, s.SingleLine(true)).Tooltip(message)
			ui.ButtonBase().Style(chipStyle).Label(v.T(action)).OnClick(func() {
				if action == "accountsHiddenNoteRevealAction" {
					pref.note = "accountsCardViewNoteFilled"
				} else {
					pref.tags = true
				}
				v.prefs.Set(pref)
			}).Children(func() { ui.Text(v.T(action)) })
		})
	})
}
