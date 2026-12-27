package accounts

import (
	"errors"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

var strategies = []struct {
	id           model.AccountSelectionStrategy
	label, brief string
}{
	{model.StrategyFailoverRelay, "accountsPoolStrategyRelay", "relayDialogStrategyFailoverBrief"},
	{model.StrategyResetFirst, "accountsPoolStrategyResetFirst", "relayDialogStrategyResetFirstBrief"},
	{model.StrategyStickySession, "accountsPoolStrategySticky", "relayDialogStrategyStickyBrief"},
	{model.StrategyRoundRobin, "accountsPoolStrategyRoundRobin", "relayDialogStrategyRoundRobinBrief"},
}

func (v *page) strategyName(id model.AccountSelectionStrategy) string {
	for _, item := range strategies {
		if item.id == id {
			return v.T(item.label)
		}
	}
	return v.T(strategies[0].label)
}

type poolState struct {
	members       int
	blocked, hint string
	enabled       bool
}

func (v *page) poolState() poolState { return poolSelection(v.data.Get()) }

func poolSelection(d *snapshot) poolState {
	if d == nil {
		return poolState{blocked: "accountsRelayConfigUnavailable"}
	}
	state := poolState{hint: "accountsPoolOffInlineHint"}
	host := false
	for _, e := range d.accounts {
		if e.inPool {
			state.members++
			host = e.login != ""
		}
	}
	switch {
	case len(d.accounts) == 0:
		state.blocked = "accountsRelayNoAccountsTooltip"
	case len(d.accounts) == 1:
		state.blocked = "accountsRelaySingleAccountTooltip"
	case state.members == 0:
		state.blocked = "accountsRelayEmptyPoolTooltip"
	case state.members == 1 && host:
		state.blocked = "accountsRelayHostOnlyPoolTooltip"
	}
	if len(d.accounts) < 2 {
		state.hint = "accountsPoolNeedMoreAccountsHint"
	} else if state.blocked != "" {
		state.hint = "accountsPoolNeedConfigMembersHint"
	}
	state.enabled = d.relay.Enabled && state.blocked == ""
	return state
}

func (v *page) scopeBar() {
	state := ui.NewMemo(v.poolState)
	ui.Row().Style(line, s.Gap(6), s.Wrap(true), s.Padding(6, 16)).Disabled(func() bool { return v.Busy("account-pool") }).Children(func() {
		ui.Dynamic(func() {
			d := v.data.Get()
			if d == nil || d.claudeCount == 0 {
				return
			}
			ui.Row().Style(s.Gap(8), s.MarginRight(2)).Children(func() {
				tabs := kit.Segmented(v.tab, "Gemini", "Claude")
				tabs.Style(s.Height(28), s.Radius(10), s.Padding(2), s.Gap(2)).OnChange(v.tabChanged)
				countSegment(tabs.Choice(0), v.tab, 0, "Gemini", len(d.accounts), s.Palette.Accent, true)
				countSegment(tabs.Choice(1), v.tab, 1, "Claude", d.claudeCount, claudeBrand, true)
				divider(14)
			})
		})
		v.poolSwitch(state)
		ui.Show(func() bool { return state.Get().enabled }, v.poolOptions)
		needsMembers := func() bool { return state.Get().hint == "accountsPoolNeedConfigMembersHint" }
		count := func() string { return v.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(state.Get().members)) }
		ui.ButtonBase().Group().Style(chipStyle, s.When(needsMembers, s.Background(s.Palette.Accent.Alpha(.08)), s.BorderColor(s.Palette.Accent.Alpha(.35)), s.TextColor(s.Palette.Accent))).
			Label(func() string { return v.T("accountsPoolConfigureBtnLabel") + " · " + count() }).Tooltip(v.T("accountsPoolConfigureBtnTooltip")).OnClick(func() { v.Navigate("relay") }).Children(func() {
			ui.Box().Style(s.When(motionEnabled, s.GroupHover(s.Rotate(24)), s.GroupFocusWithin(s.Rotate(24)), settingsTurn)).Children(func() { actionIcon(kit.Icon("settings", 13)) })
			ui.Text(v.T("accountsPoolConfigureBtnLabel"))
			ui.Text("·").Style(s.Opacity(.4))
			ui.Text(count).Style(s.TextColor(s.Palette.TextMuted), s.When(needsMembers, s.TextColor(s.Palette.Accent)))
		})
		ui.Show(func() bool { return !state.Get().enabled }, func() {
			ui.Text(func() string { return v.T(state.Get().hint) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxWidth(s.Fill))
		})
		v.poolButton(state)
	})
}

func (v *page) poolSwitch(state ui.Reader[poolState]) {
	on := func() bool { return state.Get().enabled }
	ui.ButtonBase().Group().Role(ui.RoleSwitch).Checked(on).Label(v.T("accountsPoolShortLabel")).
		Disabled(func() bool { return state.Get().blocked != "" }).Tooltip(func() string {
		if key := state.Get().blocked; key != "" {
			return v.T(key)
		}
		return v.T("accountsPoolSwitchTooltip")
	}).Style(chipStyle, s.Gap(8), s.FontWeight(s.Semibold), s.Disabled(s.Opacity(.5)), s.When(on, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.10)), s.BorderColor(s.Palette.Accent.Alpha(.28)))).
		OnClick(func() {
			d := v.data.Peek()
			if d == nil || state.Peek().blocked != "" {
				return
			}
			next := d.relay
			next.Enabled = !next.Enabled
			v.savePool(d, next, v.T("accountsRelayConfigSaved"))
		}).Children(func() {
		ui.Text(v.T("accountsPoolShortLabel"))
		ui.Row().Style(s.Width(32), s.Height(18), s.Radius(9), s.Background(func() s.Color { return kit.Colors().Highest }),
			s.When(on, s.Background(s.Palette.Accent)), soft).Children(func() {
			ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.X(2), s.Background(s.Palette.TextMuted), s.When(motionEnabled, s.GroupPressed(s.ScaleX(1.25))),
				s.When(on, s.X(16), s.Background(s.Hex("#ffffff"))), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .12)}), soft)
		})
	})
}

func (v *page) poolOptions() {
	ui.Dynamic(func() {
		d := v.data.Get()
		if d == nil {
			return
		}
		name := v.strategyName(d.relay.Strategy)
		percent := strconv.Itoa(model.EffectiveCandidateMinPercent(d.relay.CandidateMinPercent))
		strategy := poolOption(v.T("accountsPoolStrategyPrefix"), name, "").Tooltip(v.T("accountsPoolStrategyTooltip")).MenuBase(ui.NewSignal(false))
		strategy.Popup(func(panel ui.Element) {
			panel.Scrollbars(false).Style(menuPanel, kit.PopoverMotion(), s.Origin(0, 0), s.Width(264), s.Gap(1))
			for _, opt := range strategies {
				selected := d.relay.Strategy == opt.id
				strategy.Item().Style(menuItem, s.Height(s.Auto), s.Padding(6, 10), s.Gap(8), s.Align(s.Start), s.When(selected, s.Background(s.Palette.Accent.Alpha(.10)))).Label(v.T(opt.label)).OnClick(func() {
					next := d.relay
					next.Strategy = opt.id
					v.savePool(d, next, v.T("accountsPoolStrategyLabel", "strategy", v.T(opt.label)))
				}).Children(func() {
					kit.Icon("check", 12).Style(s.When(!selected, s.Opacity(0)), s.TextColor(s.Palette.Accent))
					ui.Column().Style(stretch, s.Gap(2)).Children(func() {
						ui.Text(v.T(opt.label)).Style(s.When(selected, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent)))
						ui.Text(v.T(opt.brief)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				})
			}
		}, ui.Placement{Align: s.Start})
		threshold := poolOption(v.T("accountsPoolThresholdPrefix"), percent+"%", v.T("accountsPoolThresholdSuffix")).Tooltip(v.T("accountsPoolThresholdTooltip", "percent", percent)).MenuBase(ui.NewSignal(false))
		threshold.Popup(func(panel ui.Element) {
			panel.Scrollbars(false).Style(menuPanel, kit.PopoverMotion(), s.Origin(0, 0), s.Width(160))
			for _, pct := range []int{1, 3, 5, 10, 15, 20} {
				label := strconv.Itoa(pct) + "%"
				if pct == 5 {
					label += " (" + v.T("accountsPoolThresholdDefaultSuffix") + ")"
				}
				menuOption(threshold, label, pct == model.EffectiveCandidateMinPercent(d.relay.CandidateMinPercent), func() {
					next := d.relay
					next.CandidateMinPercent = pct
					v.savePool(d, next, v.T("accountsPoolThreshold", "percent", strconv.Itoa(pct)))
				})
			}
		})
	})
}

func poolOption(prefix, value, suffix string) ui.Element {
	return ui.ButtonBase().Style(chipStyle).Label(prefix + " " + value + suffix).Children(func() {
		ui.Text(prefix).Style(s.TextColor(func() s.Color { return kit.Colors().VariantText }))
		ui.Row().Style(s.Gap(2)).Children(func() {
			ui.Text(value).Style(s.SingleLine(true), s.MaxWidth(120), s.FontWeight(s.Semibold))
			kit.Icon("chevron-down", 13)
		})
		if suffix != "" {
			ui.Text(suffix).Style(s.TextColor(s.Palette.TextMuted))
		}
	})
}

// 快捷操作使用用户看到的同一份配置和版本。更新失败时开关保持服务端状态。
func (v *page) savePool(base *snapshot, next model.AccountPoolRelayConfig, notice string) {
	if latest := v.data.Peek(); latest == nil || latest.revision != base.revision {
		v.Toast(v.T("accountsRelayConfigStale"))
		return
	}
	svc, revision := v.Svc, base.revision
	stale := errors.New(v.T("accountsRelayConfigStale"))
	v.Do("account-pool", func() error {
		err := svc.SetRelayConfig(next, revision)
		if errors.Is(err, service.ErrConfigConflict) {
			v.Post(v.reload)
			return stale
		}
		return err
	}, func() { v.reload(); v.Toast(notice) })
}

func (v *page) poolButton(state ui.Reader[poolState]) {
	open := ui.NewSignal(false)
	enabled := func() bool { return state.Get().enabled }
	trigger := ui.ButtonBase().Label(v.T("accountsPoolQuotaOverview")).Style(chipStyle, s.Margin(0, 0, 0, s.AutoMargin), s.Gap(8), s.When(open, s.BorderColor(s.Palette.Accent.Alpha(.55))), s.When(func() bool { return !enabled() }, s.Opacity(.75))).
		Tooltip(func() string {
			key := "accountsPoolQuotaTooltipDisabled"
			if enabled() {
				key = "accountsPoolQuotaTooltip"
			}
			if d := v.data.Get(); d != nil && poolFamily(d.pool, v.tab.Get()) != nil {
				return v.T(key) + "\n" + v.poolLabel(d.pool, v.tab.Get())
			}
			return v.T(key)
		}).OnClick(func() { open.Set(!open.Peek()) })
	trigger.Children(func() {
		ui.Dynamic(func() {
			d, tab := v.data.Get(), v.tab.Get()
			if d == nil {
				return
			}
			color := []s.Color{proAccent, claudeBrand}[tab]
			if !enabled() {
				color = s.Palette.TextMuted
			}
			dot(8, color)
			family := poolFamily(d.pool, tab)
			if family == nil {
				family = &model.ComposerHUDPoolFamily{}
			}
			for i, w := range []*model.ComposerHUDPoolWindow{family.FiveHour, family.Weekly} {
				label := v.T([]string{"accountsPoolQuotaFiveHourLabel", "accountsPoolQuotaWeeklyLabel"}[i])
				text, color := "--", s.Palette.TextMuted
				if w != nil && w.Capacity > 0 {
					text, color = remainingCapacity(w), quotaColor(w.Remaining/w.Capacity)
				}
				ui.Row().Style(s.Gap(4)).Children(func() {
					ui.Text(label).Style(s.TextColor(func() s.Color { return kit.Colors().VariantText }))
					ui.Text(text).Style(s.Font("monospace"), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(color))
				})
			}
			if enabled() && family.Available < family.Members {
				if family.Available == 0 {
					dot(6, bad)
				} else {
					dot(6, warn)
				}
			}
		})
		kit.Icon("chevron-down", 14).Style(s.When(open, s.Rotate(180)), soft)
	})
	v.poolSummary(trigger, open)
}
