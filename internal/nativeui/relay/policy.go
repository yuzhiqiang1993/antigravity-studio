package relay

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// base 与编辑项同时创建。后台快照更新时，绝不将未保存的草稿迁移到新版本上。
type draft struct {
	base                               settings
	enabled                            *ui.Signal[bool]
	strategy                           *ui.Signal[model.AccountSelectionStrategy]
	fiveHourThreshold, weeklyThreshold *ui.Signal[string]
	cooldown                           *ui.Signal[string]
	excluded                           *ui.Signal[map[string]bool]
}

func newDraft(base settings) *draft {
	cfg := base.config
	thresholds := cfg.QuotaThresholds()
	excluded := make(map[string]bool, len(cfg.ExcludedAccountIDs))
	for _, id := range cfg.ExcludedAccountIDs {
		excluded[id] = true
	}
	return &draft{base: base, enabled: ui.NewSignal(cfg.Enabled), strategy: ui.NewSignal(cfg.Strategy),
		fiveHourThreshold: ui.NewSignal(strconv.Itoa(thresholds.FiveHour)), weeklyThreshold: ui.NewSignal(strconv.Itoa(thresholds.Weekly)), cooldown: ui.NewSignal(strconv.Itoa(cfg.RateLimitCooldownSeconds)),
		excluded: ui.NewSignalFunc(excluded, maps.Equal)}
}

func sameConfig(a, b model.AccountPoolRelayConfig) bool {
	return a.Enabled == b.Enabled && a.Strategy == b.Strategy && a.CandidateMinPercent == b.CandidateMinPercent &&
		a.FiveHourMinPercent == b.FiveHourMinPercent && a.WeeklyMinPercent == b.WeeklyMinPercent &&
		a.RateLimitCooldownSeconds == b.RateLimitCooldownSeconds && slices.Equal(a.ExcludedAccountIDs, b.ExcludedAccountIDs)
}

func (d *draft) dirty() bool {
	base := d.base.config
	thresholds := base.QuotaThresholds()
	excluded := d.excluded.Get()
	if d.enabled.Get() != base.Enabled || d.strategy.Get() != base.Strategy || d.fiveHourThreshold.Get() != strconv.Itoa(thresholds.FiveHour) ||
		d.weeklyThreshold.Get() != strconv.Itoa(thresholds.Weekly) ||
		d.cooldown.Get() != strconv.Itoa(base.RateLimitCooldownSeconds) || len(excluded) != len(base.ExcludedAccountIDs) {
		return true
	}
	for _, id := range base.ExcludedAccountIDs {
		if !excluded[id] {
			return true
		}
	}
	return false
}

func (d *draft) value() model.AccountPoolRelayConfig {
	cfg := d.base.config
	cfg.Enabled = d.enabled.Peek()
	cfg.Strategy = d.strategy.Peek()
	fiveHour, _ := strconv.Atoi(d.fiveHourThreshold.Peek())
	weekly, _ := strconv.Atoi(d.weeklyThreshold.Peek())
	if thresholds := cfg.QuotaThresholds(); thresholds.FiveHour != fiveHour || thresholds.Weekly != weekly {
		cfg.SetQuotaThresholds(fiveHour, weekly)
	}
	cfg.RateLimitCooldownSeconds, _ = strconv.Atoi(d.cooldown.Peek())
	cfg.ExcludedAccountIDs = slices.Sorted(maps.Keys(d.excluded.Peek()))
	return cfg
}

func (d *draft) include(rows []member, selected bool) {
	next := maps.Clone(d.excluded.Peek())
	for _, m := range rows {
		if m.issue != "" {
			continue
		}
		if selected {
			delete(next, m.id)
		} else {
			next[m.id] = true
		}
	}
	d.excluded.Set(next)
}

type selectionState struct {
	selected, selectable int
	blocked              string
}

func selection(rows []member, excluded map[string]bool) selectionState {
	var state selectionState
	var onlyHost bool
	for _, m := range rows {
		if m.issue != "" {
			continue
		}
		state.selectable++
		if !excluded[m.id] {
			state.selected++
			onlyHost = m.host
		}
	}
	switch {
	case len(rows) == 0:
		state.blocked = "accountsRelayNoAccountsTooltip"
	case len(rows) == 1:
		state.blocked = "accountsRelaySingleAccountTooltip"
	case state.selected == 0:
		state.blocked = "accountsRelayEmptyPoolTooltip"
	case state.selected == 1 && onlyHost:
		state.blocked = "accountsRelayHostOnlyPoolTooltip"
	}
	return state
}

type strategyChoice struct {
	id                            model.AccountSelectionStrategy
	label, brief, tooltip, detail string
}

var strategies = []strategyChoice{
	{model.StrategyFailoverRelay, "accountsPoolStrategyRelay", "relayDialogStrategyFailoverBrief", "relayDialogStrategyFailoverTooltip", "relayDialogStrategyFailoverDesc"},
	{model.StrategyResetFirst, "accountsPoolStrategyResetFirst", "relayDialogStrategyResetFirstBrief", "relayDialogStrategyResetFirstTooltip", "relayDialogStrategyResetFirstDesc"},
	{model.StrategyStickySession, "accountsPoolStrategySticky", "relayDialogStrategyStickyBrief", "relayDialogStrategyStickyTooltip", "relayDialogStrategyStickyDesc"},
	{model.StrategyRoundRobin, "accountsPoolStrategyRoundRobin", "relayDialogStrategyRoundRobinBrief", "relayDialogStrategyRoundRobinTooltip", "relayDialogStrategyRoundRobinDesc"},
}

func (v *page) policy(d *draft) {
	state := ui.NewMemo(func() selectionState { return selection(v.live.Get().members, d.excluded.Get()) })
	stale := func() bool {
		latest := v.live.Get()
		return d.base.revision != latest.revision || !sameConfig(d.base.config, latest.config)
	}
	edited := ui.NewMemo(d.dirty)
	busy := func() bool { return v.Busy(saveKey) }
	ui.Row().Scrollbars(false).Style(content, s.Align(s.Stretch), s.Gap(16), s.When(compact, s.Direction(s.Vertical), s.Overflow(s.Scroll))).Disabled(busy).Children(func() {
		ui.ScrollView().Scrollbars(false).Style(outline, s.Width(288), s.NoShrink(true), s.Radius(16), s.MinHeight(0), s.Padding(12), s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().Card.Alpha(.68)
			}
			return low()
		}), s.When(compact, s.Width(s.Fill), s.Overflow(s.Visible))).Children(func() { v.controls(d, state) })
		ui.Column().Scrollbars(false).Style(content, s.Overflow(s.Scroll), s.When(compact, s.NoShrink(true), s.Overflow(s.Visible))).Children(func() {
			ui.Column().Style(s.Gap(8), s.When(func() bool { return !compact() }, s.MinHeight(s.Fill))).Children(func() {
				v.candidates(d, state, func() bool { return stale() || edited.Get() })
			})
		})
	})
	ui.Column().Style(s.Gap(8), s.NoShrink(true), s.Padding(12, 0, 0)).Children(func() {
		invalid := func() bool { return stale() || v.saveError.Get() != "" || v.loadFailed.Get() }
		ui.Show(invalid, func() {
			ui.Text(func() string {
				if stale() {
					return v.T("accountsRelayConfigStale")
				}
				return v.saveError.Get()
			}).Role(ui.RoleAlert).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
		})
		ui.Show(func() bool { return d.strategy.Get() != d.base.config.Strategy }, func() {
			ui.Text(func() string {
				return v.T("relayDialogStrategyChangePreview", "from", model.SelectionStrategyLabel(d.base.config.Strategy, v.Lang), "to", model.SelectionStrategyLabel(d.strategy.Get(), v.Lang))
			}).Style(s.FontSize(12), s.TextColor(kit.TitleColor), s.LineHeight(1.4))
		})
		ui.Row().Style(footer).Children(func() {
			v.tools()
			ui.Text(v.backgroundProgress).Style(flexText, subtle).Tooltip(v.backgroundProgress)
			ui.Show(func() bool { return edited.Get() || invalid() }, func() {
				action(v.T("accountsRelayConfigRefreshDraft"), outlined, func() { v.discard(d) }, nil).Disabled(busy)
			})
			action(v.T("commonCancel"), kit.DialogOutlineStyle, func() { v.leave("dismiss") }, nil).Disabled(busy)
			ui.ButtonBase().Label(v.T("accountsRelaySaveAction")).Style(kit.DialogPrimaryStyle).Disabled(func() bool { return busy() || stale() || v.loadFailed.Get() }).
				OnClick(func() { v.save(d) }).Children(func() {
				ui.Show(busy, func() { spinner(14).Label(v.T("commonSaving")) })
				ui.Text(v.T("accountsRelaySaveAction"))
			})
		})
	})
}

func (v *page) controls(d *draft, state *ui.Memo[selectionState]) {
	title := v.T("accountsRelayEnableSwitch")
	on := ui.NewSignal(false)
	blocked := func() bool { return state.Get().blocked != "" }
	ui.Watch(func() bool { return !blocked() && d.enabled.Get() }, func(value, _ bool) { on.Set(value) })
	kit.CheckCard(on, title).Disabled(blocked).Tooltip(func() string {
		if blocked() {
			return v.T(state.Get().blocked)
		}
		return v.T("accountsRelayEnableHint")
	}).OnChange(func() { d.enabled.Set(on.Peek()) }).Style(line, s.Width(s.Fill), s.Padding(9, 10)).Children(func() {
		kit.CheckMark(on.Get)
		ui.Text(title).Style(flexText, s.FontWeight(s.Semibold), s.FontSize(13))
	})
	ui.Dynamic(func() {
		if reason := state.Get().blocked; reason != "" {
			ui.Text(v.T(reason)).Style(subtle, s.TextColor(s.Palette.Warning), s.Margin(6, 0, 0))
		} else if !d.enabled.Get() {
			kit.Muted(v.T("accountsPoolOffInlineHint"))
		}
	})
	ui.Column().Style(s.Gap(6), s.Margin(10, 0, 12)).Children(func() {
		choice(v.T("accountsRelayThresholdLabel"), d.fiveHourThreshold, []int{1, 2, 3, 5, 10, 15, 20}, "%").Tooltip(v.T("accountsRelayThresholdHint"))
		choice(v.T("accountsRelayWeeklyThresholdLabel"), d.weeklyThreshold, []int{1, 2, 3, 5, 10, 15, 20}, "%").Tooltip(v.T("accountsRelayThresholdHint"))
		choice(v.T("accountsRelayCooldownLabel"), d.cooldown, []int{15, 30, 60, 120, 300}, "s")
	})
	ui.Text(v.T("relayDialogStrategyLabel")).Style(topLine, subtle, s.Padding(10, 4, 6), s.FontWeight(s.Semibold), s.LineHeight(1.5))
	ui.Text(v.T("relayDialogStrategySceneHint")).Style(subtle, s.LineHeight(1.5), s.Margin(0, 4, 6))
	ui.RadioGroup(func() {
		for _, opt := range strategies {
			selected := func() bool { return d.strategy.Get() == opt.id }
			ui.RadioBase(d.strategy, opt.id).Label(v.T(opt.label)).Tooltip(v.T(opt.tooltip)).Style(line, s.Cursor(s.CursorPointer), s.Width(s.Fill),
				s.Padding(6, 8), s.Radius(12), s.MinHeight(45), s.TextColor(s.Palette.Text), feedback,
				s.Dynamic(func() s.Attr {
					c := kit.Colors()
					return s.Of(s.Hover(s.Background(c.Variant.Alpha(.6))), s.Checked(s.Background(c.Container), s.TextColor(c.OnContainer)))
				}),
			).Children(func() {
				ui.Box().Style(s.Width(4), s.Height(16), s.NoShrink(true), s.Radius(2), feedback, s.Background(func() s.Color {
					if selected() {
						return primary()
					}
					return s.Transparent
				}))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1), s.LineHeight(1.375)).Children(func() {
					ui.Row().Style(line).Children(func() {
						ui.Text(v.T(opt.label)).Style(small, s.Grow(1))
						ui.Show(selected, func() { kit.Icon("check", 13) })
					})
					ui.Text(v.T(opt.brief)).Style(subtle, s.SingleLine(true), s.TextColor(func() s.Color {
						if selected() {
							return kit.Colors().OnContainer.Alpha(.8)
						}
						return s.Palette.TextMuted
					}), feedback)
				})
			})
		}
	}).Label(v.T("relayDialogStrategyLabel")).Style(s.Gap(4))
}

func choice(title string, selected *ui.Signal[string], presets []int, suffix string) ui.Element {
	current, _ := strconv.Atoi(selected.Peek())
	if !slices.Contains(presets, current) {
		presets = append(presets, current)
		slices.Sort(presets)
	}
	values := make([]string, len(presets))
	for i, n := range presets {
		values[i] = strconv.Itoa(n)
	}
	return ui.Row().Style(line).Children(func() {
		ui.Text(title).Style(flexText, s.FontSize(12), s.TextColor(secondary)).TooltipTruncated()
		kit.DialogSelect(selected, values, func(base string) string { return base + suffix }).Label(title).Style(field, s.MinWidth(58), s.When(suffix == "s",
			s.MinWidth(68)), s.Padding(0, 10), s.FontWeight(s.Semibold), s.NoShrink(true), s.TextColor(func() s.Color {
			if suffix == "%" {
				return kit.TitleColor()
			}
			return s.Palette.Text
		}))
	})
}

func (v *page) rules(d *draft) {
	show := ui.NewSignal(false)
	title := v.T("relayDialogStrategyRulesHelp")
	anchor := ui.ButtonBase().Label(title).Expanded(show).OnClick(func() { show.Set(!show.Peek()) }).Style(plain, s.Gap(4), s.Padding(4, 6),
		s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.08)))).Children(func() {
		kit.Icon("info", 12)
		ui.Text(title)
		kit.Icon("chevron-down", 12).Style(feedback, s.When(show, s.Rotate(180)))
	})
	ui.Popover(anchor, show, func(panel ui.Element) {
		panel.Label(title).Style(kit.PopoverMotion(), s.Width(420), s.MaxWidth(func() s.Length { return s.Px(ui.Current().Size().Get().Width * .72) }), s.MaxHeight(func() s.Length {
			size := ui.Current().Size().Get()
			if size.Width < 640 {
				return s.Px(min(300, size.Height*.35))
			}
			return s.Px(min(360, size.Height*.4))
		}), s.Padding(16), s.Radius(12), s.Background(func() s.Color { return kit.Colors().High }))
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(328), s.MinHeight(0), s.Gap(8), s.FontSize(12), s.LineHeight(1.625), s.TextColor(secondary)).Children(func() {
			for _, opt := range strategies {
				if opt.id == d.strategy.Peek() {
					ui.Text(v.T(opt.label)).Style(small, s.TextColor(s.Palette.Text))
					ui.Text(v.T(opt.detail))
				}
			}
			ui.Text(v.T("accountsRelayThresholdHint")).Style(topLine, s.Margin(4, 0, 0), s.Padding(12, 0, 0))
			ui.Text(v.T("accountsRelayEnableHint"))
			kit.Muted(v.T("accountsUnifiedPoolHint"))
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
}

func (v *page) rank(m member, included, pending bool) {
	live, family := v.live.Get(), v.family.Get()
	key, tone := "relayDialogStandbyNormal", neutralBadge
	var extra string
	switch {
	case m.issue == "accountsDisabled":
		key = m.issue
	case m.issue != "":
		key, tone = m.issue, errorBadge
	case !included:
		key = "relayDialogStandbyExcluded"
	case m.host:
		key = "relayDialogHostAccount"
	case m.quotaError:
		key, tone = "accountsQuotaFetchFailed", warningBadge
	case !live.config.Enabled:
		key = "accountsPoolQuotaStatusPaused"
	case !pending && !v.loadFailed.Get() && family == live.family && m.id == live.standby:
		key, tone = "relayDialogStandbyPrimary", successBadge
	}
	if m.issue == "" && live.config.Enabled {
		for _, a := range live.assignments {
			group := a.SchedulingGroup
			if group == "" {
				group = a.Family
			}
			if !strings.EqualFold(group, family) {
				continue
			}
			if a.ServingAccountID == m.id && included {
				key, tone = "accountsBadgeRelayServing", activeBadge
			}
			if a.HostAccountID == m.id && m.host {
				switch a.SuspendedReason {
				case model.SuspendedReasonRateLimited:
					extra = v.T("accountsBadgeSuspendedRateLimitedLabel")
				case model.SuspendedReasonQuotaLow:
					extra = v.T("accountsBadgeSuspendedQuotaLowLabel")
				case model.SuspendedReasonPreemptive:
					extra = v.T("accountsBadgeSuspendedPreemptiveLabel")
				}
			}
		}
	}
	if m.cooldown != "" {
		extra = strings.TrimSpace(extra + "  " + v.T("accountsPoolQuotaMemberLocked") + " · " + m.cooldown)
	}
	tip := v.T(key)
	switch key {
	case "relayDialogStandbyExcluded":
		tip = v.T("relayDialogStandbyExcludedTooltip")
	case "accountsDisabled":
		tip = v.T("accountsDisabledTooltip")
	}
	ui.Column().Style(s.MaxWidth(135), s.Align(s.End)).Children(func() {
		ui.Text(v.T(key)).Style(badge, tone, s.MaxWidth(135)).Tooltip(tip)
		if extra != "" {
			ui.Text(extra).Style(subtle, s.SingleLine(true), s.TextColor(s.Palette.Warning)).Tooltip(extra)
		}
	})
}
