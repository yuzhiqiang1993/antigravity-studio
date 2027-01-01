package composer

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (c *controller) launchPreview(host string, dirty func() bool) {
	svc := c.Svc
	preview := ui.NewSignal[*model.HostLaunchPreview](nil)
	report := ui.NewSignal[*model.HostLaunchVerificationResult](nil)
	failed := ui.NewSignal(false)
	busy := func() bool { return c.saving() || c.Busy("composer.verify") }
	load := func() {
		var value *model.HostLaunchPreview
		c.Load("composer.injections", func() error {
			var err error
			value, err = svc.GetHostLaunchPreview(host)
			return err
		}, func(err error) {
			failed.Set(err != nil || value == nil)
			preview.Set(value)
			if err != nil {
				c.Error(safeError(err))
			}
		})
	}
	load()
	reload := func() { preview.Set(nil); report.Set(nil); failed.Set(false); load() }
	verify := func() {
		c.Confirm(c.T("settingsHostLaunchVerifyBtn"), c.T("settingsHostLaunchVerifyingHint"), func() {
			var result *model.HostLaunchVerificationResult
			report.Set(nil)
			c.Do("composer.verify", func() error {
				var err error
				result, err = svc.VerifyHostLaunchConfig(host)
				return safeError(err)
			}, func() {
				if result != nil {
					report.Set(result)
					preview.Set(&result.Preview)
					failed.Set(false)
				}
			})
		})
	}
	c.previewHeader(dirty, busy, func() bool { return preview.Get() == nil }, verify, reload)
	ui.Dynamic(func() {
		if c.Busy("composer.verify") {
			ui.Text(c.T("settingsHostLaunchVerifyingHint")).Style(outline, s.Padding(8, 10), s.TextColor(kit.TitleColor), s.FontSize(11), s.Background(surface))
		}
		if r := report.Get(); r != nil && !dirty() {
			c.launchReport(r)
		}
		if failed.Get() {
			warningLine(c.T("commonFetchFailed"))
			return
		}
		v := preview.Get()
		if v == nil {
			kit.Muted(c.T("commonLoading"))
			return
		}
		apply := func(change func(*model.AppConfig)) {
			c.Do(saveKey, func() error {
				cfg := svc.GetConfig()
				change(&cfg)
				return safeError(svc.SaveConfig(cfg))
			}, func() { c.Toast(c.T("composerHudConfigSaved")); reload() })
		}
		ui.Row().Style(outline, s.Padding(8, 10), s.Gap(8), s.Align(s.Center), s.Background(surface)).Children(func() {
			kit.Icon("globe", 14).Style(s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Basis(0), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(c.T("settingsHostLaunchProxyEnvTitle")).Style(labelStyle, s.FontSize(12))
				ui.Text(c.T("settingsHostLaunchProxyEnvShortDesc")).Style(launchHint)
			})
			on := ui.NewSignal(v.ProxyEnvEnabled)
			kit.Switch(on, c.T("settingsHostLaunchProxyEnvTitle")).Disabled(busy).OnChange(func() {
				next := on.Peek()
				on.Set(v.ProxyEnvEnabled)
				c.Confirm(c.T("settingsHostLaunchProxyEnvTitle"), c.T("settingsHostLaunchProxyEnvDesc"), func() {
					apply(func(cfg *model.AppConfig) { cfg.HostLaunchProxyEnvEnabled = &next })
				})
			})
		})
		c.injections(v, busy, func(id string, remove bool) {
			apply(func(cfg *model.AppConfig) { setExcluded(cfg, host, id, remove) })
		})
	})
}

func (c *controller) previewHeader(dirty, busy, loading func() bool, verify, reload func()) {
	kit.Toolbar(func() {
		kit.Icon("terminal", 14).Style(s.TextColor(s.Palette.Accent))
		ui.Text(c.T("settingsHostLaunchPreviewTitle")).Style(labelStyle, s.FontSize(12))
		kit.Spacer()
		ui.Show(dirty, func() { kit.Muted(c.T("themeWorkbenchUnsaved")) })
		label := c.T("settingsHostLaunchVerifyBtn")
		ui.ButtonBase().Label(label).Style(outlined, s.Height(22), s.Radius(6), s.TextColor(kit.TitleColor), s.Background(surface), s.BorderColor(s.Palette.Accent.Alpha(.35))).Disabled(func() bool { return busy() || dirty() || loading() }).OnClick(verify).Children(func() {
			ui.Dynamic(func() {
				if c.Busy("composer.verify") {
					spin(kit.Icon("loader-circle", 11))
					ui.Text(c.T("settingsHostLaunchVerifying"))
					return
				}
				kit.Icon("shield-check", 11)
				ui.Text(label)
			})
		})
		kit.IconButtonSized("refresh-cw", c.T("commonRefresh"), 12, reload).Style(demoIcon).Disabled(busy)
	})
}

func setExcluded(cfg *model.AppConfig, host, id string, remove bool) {
	host = model.NormalizeCoreHostType(host)
	if host == "" || host == model.HostTypeCLI || !model.IsRemovableHostLaunchInjection(id) {
		return
	}
	items := model.NormalizeHostLaunchExcludedInjections(cfg.HostLaunchExcludedInjections)
	if items == nil {
		items = make(map[string][]string)
	}
	items[host] = slices.DeleteFunc(items[host], func(key string) bool { return key == id })
	if remove {
		items[host] = append(items[host], id)
	}
	cfg.HostLaunchExcludedInjections = model.NormalizeHostLaunchExcludedInjections(items)
}

func (c *controller) injections(v *model.HostLaunchPreview, busy func() bool, toggle func(string, bool)) {
	item := func(id, text, source string, removable, excluded bool) {
		ui.Row().Style(s.Gap(6), s.Padding(6, 10), s.Align(s.Center)).Children(func() {
			ui.Text(text).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Font("monospace"), s.FontSize(11.5), s.BreakAll(true), s.MaxLines(3), s.When(excluded, s.Strikethrough(true), s.Opacity(.6))).TooltipTruncated().Selectable()
			if excluded {
				source = "settingsHostLaunchPreviewRemovedTag"
			}
			ui.Text(c.T(source)).Style(s.Background(s.Palette.SurfacePressed.Alpha(.65)), s.TextColor(secondary), s.FontSize(10), s.Padding(2, 6), s.Radius(4))
			if !removable || !model.IsRemovableHostLaunchInjection(id) {
				locked := kit.Icon("lock", 11).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(.55), s.Margin(0, 4))
				switch id {
				case model.HostLaunchInjectionEnvGateway:
					locked.Tooltip(c.T("settingsHostLaunchPreviewLockedGateway"))
				case model.HostLaunchInjectionEnvNoProxy:
					locked.Tooltip(c.T("settingsHostLaunchPreviewLockedNoProxy"))
				}
				return
			}
			if excluded {
				label := c.T("settingsHostLaunchPreviewRestoreBtn")
				ui.ButtonBase().Label(label).Style(textButton, s.Height(20), s.Radius(4), s.FontSize(10)).Disabled(busy).OnClick(func() { toggle(id, false) }).Children(func() { kit.Icon("rotate-ccw", 10); ui.Text(label) })
			} else {
				title := c.T("settingsHostLaunchPreviewRemoveBtn")
				kit.IconButton("x", title, func() { c.ConfirmDanger(title, text, title, func() { toggle(id, true) }) }).Style(demoIcon, s.Hover(s.Background(s.Palette.Danger.Alpha(.12)), s.TextColor(s.Palette.Danger))).Disabled(busy)
			}
		})
	}
	block := func(key string, body func()) {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(c.T(key)).Style(launchHint, s.FontWeight(s.Semibold))
			ui.Column().Style(outline, s.Background(surface), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(body)
		})
	}
	if len(v.AutoArgs) > 0 {
		block("settingsHostLaunchPreviewArgsLabel", func() {
			for i, a := range v.AutoArgs {
				if i > 0 {
					rule()
				}
				item(a.ID, c.safeText(a.Arg), "settingsHostLaunchPreviewSourceHud", a.Removable, a.Excluded)
			}
		})
	}
	block("settingsHostLaunchPreviewEnvLabel", func() {
		if len(v.AutoEnv) == 0 {
			ui.Text(c.T("settingsHostLaunchPreviewEmpty")).Style(launchHint, s.Padding(6, 10))
		}
		seen := make(map[string]bool)
		for _, e := range v.AutoEnv {
			key := strings.ToUpper(e.Key)
			if seen[key] {
				continue
			}
			if len(seen) > 0 {
				rule()
			}
			seen[key] = true
			source := "settingsHostLaunchPreviewSourceProxy"
			if e.Source == "gateway" {
				source = "settingsHostLaunchPreviewSourceGateway"
			}
			value := "•••"
			switch e.ID {
			case model.HostLaunchInjectionEnvHTTPProxy, model.HostLaunchInjectionEnvHTTPSProxy, model.HostLaunchInjectionEnvGateway, model.HostLaunchInjectionEnvNoProxy:
				value = c.safeText(e.Value)
			}
			item(e.ID, key+"="+value, source, e.Removable, e.Excluded)
		}
	})
	switch v.ProxyEnvStatus {
	case "disabled":
		kit.Muted(c.T("settingsHostLaunchPreviewProxyDisabled"))
	case "direct":
		kit.Muted(c.T("settingsHostLaunchPreviewProxyDirect"))
	case "auth_skipped":
		kit.Muted(c.T("settingsHostLaunchPreviewProxyAuthSkipped"))
	case "excluded":
		kit.Muted(c.T("settingsHostLaunchPreviewProxyExcluded"))
	case "unavailable":
		kit.Muted(c.T("settingsHostLaunchPreviewProxyUnavailable"))
	}
}

func (c *controller) launchReport(result *model.HostLaunchVerificationResult) {
	expanded := ui.NewSignal(result.Overall != "ok")
	color := success
	switch result.Overall {
	case "warn":
		color = warning
	case "fail":
		color = s.Palette.Danger
	}
	ui.Column().Style(outline, s.Background(color.Alpha(.08)), s.BorderColor(color.Alpha(.3)), s.TextColor(color), s.FontSize(11)).Children(func() {
		label := func() string {
			if expanded.Get() {
				return c.T("settingsHostLaunchVerifyHideDetails")
			}
			return c.T("settingsHostLaunchVerifyShowDetails")
		}
		ui.ButtonBase().Label(label).Expanded(expanded).Style(s.Width(s.Fill), s.Gap(8), s.Padding(8, 10), s.Hover(s.Background(color.Alpha(.06))), s.Radius(8), feedback).OnClick(func() { expanded.Set(!expanded.Peek()) }).Children(func() {
			if result.Overall == "ok" {
				kit.Icon("circle-check", 13)
			} else {
				kit.Icon("triangle-alert", 13)
			}
			ui.Text(c.safeText(result.Summary)).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Semibold))
			if len(result.Checks) > 0 {
				ui.Text(label)
				kit.Icon("chevron-down", 12).Style(s.When(expanded, s.Rotate(180)), feedback)
			}
		})
		ui.Show(expanded.Get, func() {
			keys := map[string]string{"host_path": "settingsHostLaunchCheckHostPath", "loopback_bypass": "settingsHostLaunchCheckLoopback", "proxy_tunnel": "settingsHostLaunchCheckProxyTunnel", "oauth_reachability": "settingsHostLaunchCheckOAuth"}
			for _, check := range result.Checks {
				rule()
				ui.Row().Style(s.Background(surface), s.Padding(6, 10), s.Gap(6), s.Align(s.Center), s.TextColor(s.Palette.Text)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2), s.MinWidth(0)).Children(func() {
						title := c.T(keys[check.ID])
						if check.LatencyMs >= 1000 {
							title += fmt.Sprintf(" · %.2f s", float64(check.LatencyMs)/1000)
						} else if check.LatencyMs > 0 {
							title += fmt.Sprintf(" · %dms", check.LatencyMs)
						}
						ui.Text(title).Style(s.FontWeight(s.Semibold))
						ui.Text(c.safeText(check.Summary + " " + check.Detail)).Style(launchHint)
					})
					switch check.Status {
					case "ok":
						statusBadge(c.T("activityFilterSuccess"), success)
					case "fail":
						statusBadge(c.T("activityFilterFailedStatus"), s.Palette.Danger)
					case "warn":
						statusBadge(c.T("announcementBadgeWarning"), warning)
					default:
						kit.Muted(c.T("settingsNetworkDiagStatusSkip"))
					}
				})
			}
		})
	})
}
