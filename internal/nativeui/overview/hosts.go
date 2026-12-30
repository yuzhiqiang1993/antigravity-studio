package overview

import (
	"cmp"
	"errors"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var hostInfo = map[string]struct{ subtitle, official string }{
	model.HostTypeApp:       {"hostAppSubtitle", model.AppDownloadURL},
	model.HostTypeExtension: {"hostExtensionSubtitle", model.ExtensionDownloadURL},
	model.HostTypeIDE:       {"hostIdeSubtitle", model.IDEDownloadURL},
	model.HostTypeCLI:       {"hostCliSubtitle", "https://antigravity.google/download#antigravity-cli"},
}

func hostName(k string) string {
	if k == model.HostTypeExtension {
		return "Antigravity for VS Code"
	}
	return model.HostDisplayName(k)
}

func connected(h model.HostDetailedStatus) bool {
	return h.IntegrationState == model.IntegrationManaged && h.ConfigurationState != model.ConfigStateNeedsUpdate
}

func (d *dashboard) connection(h model.HostDetailedStatus, n *ui.Memo[int]) {
	label := func() string {
		switch {
		case h.RestartRequired || h.RuntimeRouteState == model.HostRuntimeRouteRestartRequired:
			return d.T("hostRestartRequiredLabel")
		case h.PassthroughActive || h.RuntimeRouteState == model.HostRuntimeRouteDirectPassthrough:
			return d.T("hostPassthroughRunningStatus")
		case h.ConfigurationState == model.ConfigStateNeedsUpdate:
			return d.T("hostUpdateShortAction")
		case !connected(h):
			return d.T("hostDirectLabel")
		case h.LocalGeminiApiKeyActive:
			return d.T("hostLocalApiKeyInline")
		case n.Get() > 0:
			return d.T("hostConnectedLabel") + " " + d.T("hostActiveSessionsLabel", "count", count(n.Get()))
		default:
			return d.T("hostConnectedLabel") + " " + d.T("hostStandbyInline")
		}
	}
	color := s.Palette.TextMuted
	if connected(h) {
		color = s.Palette.Accent
	}
	if h.RestartRequired || h.RuntimeRouteState == model.HostRuntimeRouteRestartRequired || h.PassthroughActive || h.RuntimeRouteState == model.HostRuntimeRouteDirectPassthrough || h.LocalGeminiApiKeyActive || h.ConfigurationState == model.ConfigStateNeedsUpdate {
		color = s.Palette.Warning
	}
	ui.Row().Style(s.Gap(6), s.MaxWidth(s.Percent(78)), s.MinWidth(0)).Tooltip(label).Children(func() {
		dot(color, 6)
		if connected(h) && color == s.Palette.Accent {
			ui.Text(d.T("hostConnectedLabel")).Style(strong, s.FontSize(10.5), s.TextColor(kit.TitleColor))
			ui.Text(func() string {
				if n.Get() > 0 {
					return d.T("hostActiveSessionsLabel", "count", count(n.Get()))
				}
				return d.T("hostStandbyInline")
			}).Style(muted, s.FontSize(10))
			return
		}
		ui.Text(label).Style(line, s.FontSize(10.5), s.TextColor(color))
	})
}

func (d *dashboard) hostActions(h model.HostDetailedStatus, ok bool) {
	k := h.Type
	ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Padding(6, 0, 0), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.5))).Children(func() {
		switch {
		case !ok:
			hostButton(d.T("hostRefreshStatusMenu"), func() { kit.Icon("rotate-cw", 10) }).OnClick(d.refresh).Disabled(d.checking)
		case !h.IsInstalled:
			key := "hostDownloadLink"
			if k == model.HostTypeCLI {
				key = "hostCliInstallManual"
			}
			hostButton(d.T(key), func() { kit.Icon("download", 10) }).Style(primaryHost).OnClick(func() { d.openOfficial(k) })
			hostButton(d.T("hostSpecifyPathMenu"), func() { kit.Icon("folder-search", 10) }).OnClick(func() { d.configure(h) })
		default:
			d.proxyButton(h)
			d.processButtons(h)
		}
		kit.Spacer()
		hostButton(d.T("hostMoreBtn"), func() { kit.Icon("ellipsis", 11) }).Style(s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted)).Menu(func(m *ui.Menu) { d.hostMenu(m, h) }).Disabled(d.checking).Tooltip(d.T("hostMoreSettingsTitle"))
	})
}

func (d *dashboard) proxyButton(h model.HostDetailedStatus) {
	if connected(h) {
		hostButton(d.T("hostDisconnectBtn"), func() { kit.Icon("unlink", 10) }).Tooltip(d.T("hostDisconnectTitle")).Disabled(func() bool { return d.checking() || !h.CanDisable }).OnClick(func() { d.toggle(h.Type, false) })
		return
	}
	key := "hostConnectBtn"
	if h.ConfigurationState == model.ConfigStateNeedsUpdate {
		key = "hostUpdateShortAction"
	}
	hostButton(d.T(key), func() {
		if h.ConfigurationState == model.ConfigStateNeedsUpdate {
			kit.Icon("rotate-cw", 10)
		} else {
			kit.Icon("link", 10)
		}
	}).Style(primaryHost, s.When(h.ConfigurationState == model.ConfigStateNeedsUpdate, badge(s.Palette.Warning))).Tooltip(d.T("hostConnectTitle")).Disabled(func() bool { return d.checking() || !h.CanEnable }).OnClick(func() { d.toggle(h.Type, true) })
}

func (d *dashboard) processButtons(h model.HostDetailedStatus) {
	k := h.Type
	if k == model.HostTypeCLI {
		if !connected(h) {
			return
		}
		ctx := ui.Current()
		copied := ui.NewSignal(false)
		var cancel func()
		var seq int
		ui.OnCleanup(func() {
			seq++
			if cancel != nil {
				cancel()
			}
		})
		hostButton(d.T("hostLaunchCmdBtn"), func() { ui.Show(copied, func() { kit.Icon("check", 10) }, func() { kit.Icon("copy", 10) }) }).Style(activeButton).Tooltip(d.T("hostCopyLaunchCmdTitle")).OnClick(func() {
			cmd := "agy-studio"
			if port := d.hub.Peek().port; model.ValidGoProxyPort(port) && port != model.DefaultGoProxyPort {
				prefix := model.CloudCodeURLEnv + "=" + model.LoopbackHTTPURL(port)
				if runtime.GOOS == "windows" {
					prefix = `$env:CLOUD_CODE_URL='` + model.LoopbackHTTPURL(port) + `';`
				}
				cmd = prefix + " " + cmd
			}
			seq++
			request := seq
			d.copyThen(cmd, "hostCliLaunchCommandCopied", func() {
				if request != seq {
					return
				}
				if cancel != nil {
					cancel()
				}
				copied.Set(true)
				cancel = ctx.After(2*time.Second, func() { copied.Set(false) })
			})
		})
		return
	}
	disabled := func() bool { return d.checking() || !h.CanLaunch }
	if !h.IsRunning {
		hostButton(d.T("hostLaunchClientBtn"), func() { kit.Icon("play", 10) }).Tooltip(d.T("hostLaunchClientTitle")).Disabled(disabled).OnClick(func() { d.control(k, "launch", false) })
		return
	}
	label := "hostRestart"
	if h.RestartRequired {
		label = "hostRestartToApplyBtn"
	}
	hostButton(d.T(label), func() { kit.Icon("rotate-cw", 10) }).Style(s.When(h.RestartRequired, badge(s.Palette.Warning))).Tooltip(d.T("hostRestartProcessTitle")).Disabled(disabled).OnClick(func() { d.confirmProcess(k, "restart") })
	hostButton(d.T("hostCloseBtn"), func() { kit.Icon("power", 10) }).Style(s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.1)))).Tooltip(d.T("hostTerminateProcessTitle")).Disabled(d.checking).OnClick(func() { d.confirmProcess(k, "terminate") })
}

func (d *dashboard) hostMenu(m *ui.Menu, h model.HostDetailedStatus) {
	k := h.Type
	scope, path := "hostAppCliAuthScope", "hostConfigureLaunch"
	if k == model.HostTypeIDE {
		scope = "hostIdeAuthScope"
	}
	if k == model.HostTypeCLI {
		path = "hostSpecifyPathMenu"
	}
	label := d.T(scope)
	if addr := str(h.ActiveEmail); addr != "" && !h.ActiveEmailFromFallback {
		label += "  " + d.currentAccountLabel(addr)
	}
	m.Item(label).Disabled(true)
	m.Separator()
	m.Item(d.T("hostRefreshStatusMenu")).OnClick(d.checkVersions)
	m.Item(d.T("commonRefresh")).OnClick(d.refresh)
	m.Item(d.T(path)).OnClick(func() { d.configure(h) })
	if h.IntegrationState == model.IntegrationManaged && !connected(h) && h.CanDisable {
		m.Item(d.T("hostDisconnectTitle")).OnClick(func() { d.toggle(k, false) })
	}
	if h.LocalGeminiApiKeyActive && k == model.HostTypeApp {
		m.Item(d.T("hostLocalApiKeyClearBtn")).Danger().OnClick(func() { d.clearKey(k, nil) })
	}
	m.Item(d.T("hostOfficialDocsMenu")).OnClick(func() { d.openOfficial(k) })
}

func (d *dashboard) openOfficial(k string) {
	url := hostInfo[k].official
	svc := d.Svc
	d.Do("openHost", func() error { return safeError(svc.OpenExternalURL(url)) }, nil)
}

func (d *dashboard) updateButton(h model.HostDetailedStatus) {
	version := strings.TrimPrefix(d.display(h.LatestVersion), "v")
	label := "v" + version
	if h.Type != model.HostTypeCLI {
		tip := d.T("hostNewVersionAvailableTitle", "version", version)
		ui.ButtonBase().Label(label).Tooltip(tip).Style(updateStyle, s.Padding(0, 5, 0, 6), s.Gap(2)).OnClick(func() { d.openOfficial(h.Type) }).Children(func() {
			ui.Text(label).Style(mono, s.SingleLine(true))
			kit.Icon("arrow-up-right", 9).Style(s.Opacity(.76))
		})
		return
	}
	open := ui.NewSignal(false)
	tip := d.T("hostCliUpgradeTitle", "version", version)
	ui.ButtonBase().Label(label).Tooltip(tip).Style(updateStyle, s.Padding(0, 4.5, 0, 6), s.Gap(2),
		s.When(open, s.Background(s.Palette.Warning.Alpha(.20)), s.BorderColor(s.Palette.Warning.Alpha(.58)))).
		PopoverMenuButton(func(m *ui.Menu) {
			d.cliUpgradeMenu(m, h.Type, version)
		}, cliUpgradeMenuOptions(open)).Children(func() {
		ui.Text(label).Style(mono, s.SingleLine(true))
		kit.Icon("chevron-down", 9).Style(s.Opacity(.76), transition(150, fastOutSlowIn), s.Rotate(func() float32 {
			if open.Get() {
				return 180
			}
			return 0
		}))
	})
}

func (d *dashboard) cliUpgradeMenu(m *ui.Menu, hostType, version string) {
	m.Style(s.Background(kit.PopupSurface()))
	if !ui.Current().Preferences().ReduceMotion {
		m.Style(s.Enter(s.Scale(.97), s.Opacity(0)), transition(150, ui.CubicBezier(0, 0, .58, 1)))
	}
	item := func(label, icon string) *ui.MenuItem {
		return m.Item(label).Content(func(ui.MenuItemContent) {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.Icon(icon, 13).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(label).Style(s.FontSize(12), s.SingleLine(true))
			})
		})
	}
	m.Item(d.T("hostCliUpgradeMenuTitle", "version", version)).Disabled(true).Content(func(ui.MenuItemContent) {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			dot(s.Palette.Warning, 6)
			ui.Text(d.T("hostCliUpgradeMenuTitle", "version", version)).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	})
	m.Separator()
	item(d.T("hostCliUpgradeOpenPage"), "external-link").OnClick(func() { d.openOfficial(hostType) })
	copyCommand := func(key, cmd string) {
		item(d.T(key), "terminal").OnClick(func() { d.Confirm(d.T(key), cmd, func() { d.copyText(cmd, "hostCliUpgradeCommandCopied") }) })
	}
	if runtime.GOOS == "windows" {
		copyCommand("hostCliUpgradeCopyPowerShell", `Remove-Item "$env:LOCALAPPDATA\agy\bin\agy.exe" -Force -ErrorAction SilentlyContinue; irm https://antigravity.google/cli/install.ps1 | iex`)
		copyCommand("hostCliUpgradeCopyCmd", `(if exist "%LOCALAPPDATA%\agy\bin\agy.exe" del /f /q "%LOCALAPPDATA%\agy\bin\agy.exe") && curl -fsSL https://antigravity.google/cli/install.cmd -o install.cmd && install.cmd && del install.cmd`)
	} else {
		copyCommand("hostCliUpgradeCopyCommand", `rm -f "$HOME/.local/bin/agy" && curl -fsSL https://antigravity.google/cli/install.sh | bash`)
	}
}

func cliUpgradeMenuOptions(open *ui.Signal[bool]) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.Start, Offset: 4},
		Open:      open,
		Panel: s.Of(s.MinWidth(212), s.MaxHeight(320), s.Radius(12), s.Padding(6, 4), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 32, Spread: -6, Color: s.RGBA(15, 23, 42, .20)}, s.BoxShadow{Y: 2, Blur: 6, Spread: -2, Color: s.RGBA(15, 23, 42, .06)}),
			s.Origin(0, 0)),
		Item:      s.Of(s.Radius(8), s.Padding(6, 10), s.FontSize(12), s.MinHeight(28)),
		Separator: s.Margin(4, 0),
	}
}

func (d *dashboard) notices() {
	ui.Dynamic(func() {
		seen := map[string]bool{}
		for _, k := range hostOrder {
			h := d.hosts.Get()[k]
			if value := str(h.ExternalEndpoint); value != "" && !seen[value] {
				seen[value] = true
				msg := d.T("hostExternalEnvironmentNotice", "endpoint", d.endpoint(value))
				d.notice(msg, "hostMigrateSharedEnvironment", func() {
					d.Confirm(d.T("hostMigrateSharedEnvironment"), msg, func() {
						svc := d.Svc
						d.Do("host", func() error { return safeError(svc.MigrateSharedHostEnvironment()) }, func() { d.Toast(d.T("overviewEnvMigratedSuccess")); d.refresh() })
					})
				})
			}
		}
	})
}

func (d *dashboard) notice(msg, key string, action func()) {
	ui.Row().Style(badge(s.Palette.Warning), s.Gap(12), s.Padding(12, 16), s.FontSize(12), s.FontWeight(s.Medium), s.Radius(12), transition(200, fastOutSlowIn)).Children(func() {
		kit.Icon("triangle-alert", 18)
		ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.LineHeight(1.6), s.BreakAll(true))
		ui.ButtonBase().Style(button, s.TextColor(s.Palette.Warning), s.MaxWidth(s.Percent(40)), s.BorderColor(s.Palette.Warning.Alpha(.32)), s.Hover(s.Background(s.Palette.Warning.Alpha(.16)))).Disabled(d.checking).OnClick(action).Children(func() { kit.Icon("arrow-right-left", 13); ui.Text(d.T(key)).Style(s.SingleLine(true)) })
	})
}

func (d *dashboard) toggle(k string, enable bool) {
	svc := d.Svc
	var result *model.HostProxyToggleResult
	d.Do("host", func() error {
		var err error
		if enable {
			result, err = svc.InjectHostProxy(k)
		} else {
			result, err = svc.RestoreHostProxy(k)
		}
		return safeError(err)
	}, func() {
		d.loadOverview()
		if result == nil {
			d.Error(errors.New(d.T("commonUnknownError")))
			return
		}
		d.toggleResult(k, enable, *result)
	})
}

func (d *dashboard) toggleResult(k string, enable bool, result model.HostProxyToggleResult) {
	effect := result.Effect
	hot := effect == model.HostToggleEffectHotRPC || effect == model.HostToggleEffectHotManaged || effect == model.HostToggleEffectHotPassthrough
	if result.CanOneClickRestart && (hot || result.RestartRequired || effect == model.HostToggleEffectRestartRequired) {
		title, detail := "hostRestartGuideTitle", "hostRestartGuideConnectDetail"
		if !enable {
			detail = "hostRestartGuideDisconnectDetail"
		} else if result.RestartRequired {
			title, detail = "hostRestartGuideRequiredTitle", "hostRestartGuideDetail"
		}
		name := hostName(k)
		d.Confirm(d.T(title, "hostName", name), d.T(detail, "hostName", name)+"\n\n"+d.T("hostRestartGuideNote"), func() { d.control(k, "restart", !enable) })
		return
	}
	key := "overviewProxyDirectSuccess"
	switch {
	case k == model.HostTypeCLI && !enable && result.RestartRequired:
		key = "hostToggleCliRestoreNotice"
	case k == model.HostTypeCLI && enable && effect == model.HostToggleEffectConfiguredOffline:
		key = "hostToggleCliConfiguredNotice"
	case enable && effect == model.HostToggleEffectConfiguredOffline:
		key = "hostToggleOfflineConfiguredNotice"
	case enable && hot:
		key = "hostToggleHotConnectedNotice"
	case hot:
		key = "hostToggleHotPassthroughNotice"
	case enable:
		key = "overviewProxyTakeoverSuccess"
	}
	d.Toast(d.T(key, "host", hostName(k)))
}

func hostSetting(m map[string]string, k string) string {
	if k == model.HostTypeExtension {
		return cmp.Or(m[k], m[model.HostTypeVSCode])
	}
	return m[k]
}
