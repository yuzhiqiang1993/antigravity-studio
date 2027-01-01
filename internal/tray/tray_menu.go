package tray

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var trayStrategies = []struct{ key, description string }{
	{model.StrategyResetFirst, "trayStrategySummaryResetFirst"},
	{model.StrategyFailoverRelay, "trayStrategySummaryFailoverRelay"},
	{model.StrategyStickySession, "trayStrategySummaryStickySession"},
	{model.StrategyRoundRobin, "trayStrategySummaryRoundRobin"},
}

func formatTrayShortcut(raw string) string {
	if raw == "" {
		return ""
	}
	if k, err := ui.ParseKeyShortcut(raw); err == nil && !k.IsZero() {
		return k.String()
	}
	return ""
}

func (v *trayView) contextMenu() {
	ui.ScrollView().Scrollbars(false).Style(s.Padding(0, 10, 10), s.Gap(8), s.MinHeight(0)).Children(func() {
		v.relayCard()
		ui.Column().Style(trayLedger).Children(func() {
			row := s.Of(s.Width(s.Fill), s.MinHeight(36), s.Padding(6, 12), s.Gap(8), s.FontSize(12), s.FontWeight(s.Regular), s.Radius(0), s.Justify(s.Start))
			v.action(v.T("trayMenuOpenTrayPanel"), v.ctrl.OpenFlyout, "layout-grid").Style(row, s.TextColor(kit.TitleColor)).Children(func() {
				ui.Spacer()
				ui.Show(func() bool { return formatTrayShortcut(v.data.Get().trayShortcut) != "" }, func() {
					ui.Text(func() string { return formatTrayShortcut(v.data.Get().trayShortcut) }).Style(trayMono, s.FontSize(10.5), s.TextColor(traySecondary))
				})
				kit.Icon("chevron-right", 13).Style(s.TextColor(traySecondary))
			})
			ui.Box().Style(s.Height(1), s.Background(trayBorder.Alpha(.42)))
			v.action(v.T("trayMenuOpenMainWindow"), v.ctrl.deps.OnShowWindow, "external-link").Style(row).Children(func() {
				ui.Spacer()
				ui.Show(func() bool { return formatTrayShortcut(v.data.Get().windowShortcut) != "" }, func() {
					ui.Text(func() string { return formatTrayShortcut(v.data.Get().windowShortcut) }).Style(trayMono, s.FontSize(10.5), s.TextColor(traySecondary))
				})
			})
			ui.Show(func() bool { return v.data.Get().WindowVisible }, func() {
				ui.Box().Style(s.Height(1), s.Background(trayBorder.Alpha(.42)))
				v.action(v.T("trayMenuHideMainWindow"), v.ctrl.deps.OnHideWindow, "eye-off").Style(row)
			})
		})
	})
}

func (v *trayView) relayCard() {
	available := func() bool { d := v.data.Get(); return d.loaded && d.RelayPoolDisabledReason == "" }
	enabled := func() bool { return available() && v.data.Get().relay.Enabled }
	busy := func() bool { return !v.data.Get().loaded || v.Busy("relay") }
	save := func(on bool, strategy string) {
		d := v.data.Peek()
		cfg := d.relay
		if !d.loaded || (on && d.RelayPoolDisabledReason != "") || (cfg.Enabled == on && cfg.Strategy == strategy) {
			return
		}
		cfg.Enabled, cfg.Strategy = on, strategy
		v.Do("relay", func() error {
			err := v.Svc.SetRelayConfig(cfg, d.revision)
			if err != nil {
				v.Post(v.loadSummary)
			}
			return err
		}, v.loadSummary)
	}
	ui.Column().Style(trayCard, s.Padding(10), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			title := v.T("trayMenuSchedulingTitle")
			kit.Icon("layers", 13).Style(s.TextColor(traySecondary), s.Dynamic(func() s.Attr { return s.When(enabled(), s.TextColor(kit.TitleColor())) }), trayHover)
			ui.Text(title).Style(trayTitle, s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			ui.Show(func() bool { return !enabled() && v.data.Get().loaded }, func() {
				ui.Text(v.T("trayMenuPrimaryOnly")).Style(trayCaption, s.Padding(1, 6), s.Radius(12), s.Background(trayBorder.Alpha(.42)), s.MinWidth(0), s.MaxWidth(90), s.SingleLine(true)).TooltipTruncated()
			})
			ui.Spacer()
			ui.Box().Tooltip(v.disabledHint).Children(func() {
				traySwitch(title, enabled, func() bool { return !available() || busy() }, func() {
					cfg := v.data.Peek().relay
					save(!cfg.Enabled, cfg.Strategy)
				})
			})
		})
		ui.Show(func() bool { return v.data.Get().loaded && !available() }, func() {
			ui.Row().Role(ui.RoleStatus).Style(s.Align(s.Start), s.Gap(6), s.Padding(6, 8), s.Radius(8), s.Background(traySurfaceColor)).Children(func() {
				kit.Icon("info", 13).Style(s.TextColor(kit.TitleColor), s.MarginTop(2))
				ui.Text(v.disabledHint).Style(trayCaption, s.LineHeight(1.55), s.Grow(1), s.MinWidth(0))
			})
		}, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				for i := 0; i < len(trayStrategies); i += 2 {
					ui.Row().Style(s.Gap(6)).Children(func() {
						for _, strategy := range trayStrategies[i : i+2] {
							label := model.SelectionStrategyLabel(strategy.key, v.Lang)
							selected := func() bool { return enabled() && v.data.Get().relay.Strategy == strategy.key }
							ui.ButtonBase().Label(label).Checked(selected).Tooltip(v.T(strategy.description)).Disabled(func() bool { return !available() || busy() }).
								Style(trayAction, s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(30.5), s.Padding(6, 8), s.BorderWidth(1), s.FontSize(11), s.BorderColor(trayBorder.Alpha(.45)),
									s.Background(traySurfaceColor), s.Dynamic(func() s.Attr {
										return s.Checked(s.Background(trayPrimary().Alpha(.15)), s.TextColor(kit.TitleColor()), s.FontWeight(s.Semibold), s.BorderColor(trayPrimary().Alpha(.42)))
									}), s.Pressed(s.Scale(.98))).
								OnClick(func() { save(v.data.Peek().RelayPoolDisabledReason == "", strategy.key) }).Children(func() {
								ui.Text(label).Style(trayLine).TooltipTruncated()
								ui.Show(selected, func() { kit.Icon("check", 11) })
							})
						}
					})
				}
			})
		})
	})
}

func (v *trayView) disabledHint() string {
	switch v.data.Get().RelayPoolDisabledReason {
	case "empty_pool":
		return v.T("trayMenuNeedMoreEmptyPool")
	case "host_only_pool":
		return v.T("trayMenuNeedMoreHostOnlyPool")
	case "single_account":
		return v.T("trayMenuNeedMoreSingleAccount")
	case "":
		return ""
	default:
		return v.T("trayMenuNeedMoreNoAccounts")
	}
}
