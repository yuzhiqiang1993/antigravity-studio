package network

import (
	"cmp"
	"errors"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (f *proxyForm) clearTest() {
	f.testID++
	f.testing.Set(false)
	f.test.Set(nil)
	f.clearVerification()
}

func (f *proxyForm) clearVerification() {
	f.verifyID++
	f.verifying.Set(false)
	f.verification.Set(nil)
}

func (v *screen) testBar() {
	f := v.proxy
	ui.Dynamic(func() {
		cfg := f.draft()
		text, color := v.routeDescription(cfg, v.saved.Get().inspection), s.Palette.TextMuted
		icon, label := "arrow-right", v.T("settingsOutboundTest")
		if key := v.proxyError(); key != "" {
			text, color = v.T(key), s.Palette.Danger
			if key == "settingsOutboundAuthUsername" {
				text = join(text, v.T("commonNotSet"))
			}
		} else if f.testing.Get() {
			icon, label = "loader-circle", v.T("settingsOutboundTesting")
			text, color = label, s.Palette.Accent
		} else if r := f.test.Get(); r != nil {
			text, color = v.testSummary(r, cfg)
		}
		ui.Row().Style(tile, s.Padding(6, 12), s.Align(s.Center), s.Radius(6), s.When(color != s.Palette.TextMuted, tone(color))).Children(func() {
			dot(8, color)
			ui.Text(text).Role(ui.RoleStatus).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(3), s.BreakAll(true), s.LineHeight(1.4), s.FontSize(12), s.TextColor(color)).TooltipTruncated()
			action(icon, label, outline, v.testOutbound).Style(s.Height(28), s.NoShrink(true), s.MaxWidth(s.Percent(50)), s.Radius(8), s.Padding(0, 10), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.85) })).Disabled(func() bool { return f.testing.Get() || v.saving() || v.proxyError() != "" })
		})
	})
}

func (v *screen) testOutbound() {
	f := v.proxy
	if f.testing.Peek() || v.saving() || v.proxyError() != "" {
		return
	}
	f.clearTest()
	f.testing.Set(true)
	id, cfg, svc := f.testID, f.draft(), v.Svc
	var result *model.OutboundProxyTestResult
	v.Load("network.test", func() error {
		var err error
		result, err = svc.TestOutboundProxy(cfg)
		return err
	}, func(err error) {
		if id != f.testID {
			return
		}
		f.testing.Set(false)
		if err != nil || result == nil {
			result = &model.OutboundProxyTestResult{Error: v.T("accountsProxyTestUnavailable")}
		}
		f.test.Set(result)
		if f.forward.Peek() && !f.verifying.Peek() {
			v.verifyHost()
		}
	})
}

func (v *screen) testSummary(r *model.OutboundProxyTestResult, cfg model.OutboundProxyConfig) (string, s.Color) {
	if r.FellBackToDirect {
		return v.T("settingsOutboundTestFallback"), s.Palette.Warning
	}
	// 上游非成功响应可能附带响应正文。只显示状态码或过滤后的传输层说明。
	reason := v.detail(cmp.Or(r.Warning, r.Error))
	if r.StatusCode >= 300 && (!r.Success || reason == "") {
		reason = "HTTP " + strconv.Itoa(r.StatusCode)
		if r.StatusCode == 429 {
			reason = v.T("sidebarNetworkServiceRateLimited")
		}
		if r.StatusCode == 407 {
			reason = join(reason, v.T("settingsOutboundAuthTitle"))
		}
	}
	if auth := cfg.Auth; auth != nil && ((auth.Password != "" && strings.Contains(reason, auth.Password)) || (auth.Username != "" && strings.Contains(reason, auth.Username))) {
		reason = ""
	}
	if !r.Success {
		return v.T("settingsOutboundTestFailed", "error", cmp.Or(reason, v.T("commonUnknownError"))), s.Palette.Danger
	}
	suffix := ""
	if !v.Private && (r.RegionCode != "" || r.CountryName != "") {
		suffix = v.T("accountsProxyEgressTooltipSuffix", "region", v.region(r.RegionCode, r.CountryName))
	}
	if r.Warning != "" || !r.SessionVerified {
		return v.T("settingsOutboundTestWarningPrefix") + cmp.Or(reason, v.T("commonUnknown")) + suffix, s.Palette.Warning
	}
	endpoint := v.route(r.EndpointLabel)
	if r.Direct {
		endpoint = v.T("settingsOutboundDirectRoute")
	}
	return v.T("settingsOutboundTestSuccess", "endpoint", endpoint, "latencyMs", strconv.FormatInt(r.LatencyMs, 10)) + v.T("settingsOutboundTestSessionVerified") + suffix, s.Palette.Success
}

func (v *screen) hostSettings() {
	f := v.proxy
	v.BindSpotlight(setting("globe", v.T("settingsHostLaunchProxyEnvTitle"), v.T("settingsHostLaunchProxyEnvDesc"), func() {
		ui.Dynamic(func() {
			icon, label := "shield-check", v.T("settingsHostLaunchVerifyBtn")
			if f.verifying.Get() {
				icon, label = "loader-circle", v.T("settingsHostLaunchVerifying")
			}
			action(icon, label, outline, v.verifyHost).Style(s.Radius(16), s.Padding(0, 10), s.TextColor(kit.TitleColor), s.FontSize(11)).Disabled(func() bool { return f.verifying.Get() || v.saving() || f.testing.Get() })
		})
		kit.Switch(f.forward, v.T("settingsHostLaunchProxyEnvTitle")).Disabled(v.saving).OnChange(v.toggleForward)
	}).Style(s.Padding(8, 12), s.Margin(-8, -12)), "hostForward", 10, false)
	ui.Dynamic(func() {
		if f.verifying.Get() {
			note("loader-circle", v.T("settingsHostLaunchVerifyingHint"), s.Palette.Accent)
			return
		}
		if r := f.verification.Get(); r != nil {
			v.hostResult(r)
		}
	})
}

func (v *screen) hostResult(r *model.HostLaunchVerificationResult) {
	key, color := checkStatus(r.Overall)
	open := ui.NewSignal(r.Overall != model.NetworkCheckOK)
	summary := cmp.Or(v.detail(r.Summary), v.T(key))
	ui.Column().Style(tone(color), s.Radius(8)).Children(func() {
		if len(r.Checks) == 0 {
			ui.Text(summary).Style(s.Padding(8, 10), s.FontSize(11))
			return
		}
		label := func() string {
			if open.Get() {
				return v.T("settingsHostLaunchVerifyHideDetails")
			}
			return v.T("settingsHostLaunchVerifyShowDetails")
		}
		ui.ButtonBase().Label(label).Expanded(open).OnClick(func() { open.Set(!open.Peek()) }).Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(8, 10), s.Radius(8), s.Hover(s.Background(color.Alpha(.06))), feedback).Children(func() {
			kit.Icon(checkIcon(r.Overall), 14)
			ui.Text(summary).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.FontWeight(s.Semibold))
			ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(s.Medium))
			kit.Icon("chevron-down", 12).Style(s.When(open, s.Rotate(180)), feedback)
		})
		ui.Show(open, func() {
			ui.Column().Style(s.Gap(4), s.Padding(6, 10), s.Background(surface), s.Radius(8)).Children(func() {
				for _, c := range r.Checks {
					v.checkRow(c.ID, c.Status, c.LatencyMs, join(c.Summary, c.Detail), true)
				}
			})
		})
	})
}

func (v *screen) toggleForward() {
	f, svc := v.proxy, v.Svc
	desired := f.forward.Peek()
	// 开关显示持久化状态，失败时不会留下虚假的已启用状态。
	f.forward.Set(v.saved.Peek().forward)
	f.clearVerification()
	failed := errors.New(v.T("settingsConfigSaveFailed", "error", v.T("commonUnknownError")))
	v.Do(saveKey, func() error {
		cfg := svc.GetConfig()
		if cfg.IsHostLaunchProxyEnvEnabled() == desired {
			return nil
		}
		cfg.HostLaunchProxyEnvEnabled = &desired
		if err := svc.SaveConfig(cfg); err != nil {
			return failed
		}
		return nil
	}, func() {
		v.Toast(v.T("settingsConfigSaved"))
		v.reload()
	})
}

func (v *screen) verifyHost() {
	f := v.proxy
	if f.verifying.Peek() {
		return
	}
	f.clearVerification()
	f.verifying.Set(true)
	id, svc := f.verifyID, v.Svc
	var result *model.HostLaunchVerificationResult
	v.Load("network.verify", func() error {
		var err error
		result, err = svc.VerifyHostLaunchConfig("")
		return err
	}, func(err error) {
		if id != f.verifyID {
			return
		}
		f.verifying.Set(false)
		if err != nil || result == nil {
			result = &model.HostLaunchVerificationResult{Overall: model.NetworkCheckFail, Summary: v.T("settingsNetworkDiagFailed")}
		}
		// 不让界面长期持有启动预览中的环境变量和参数。
		f.verification.Set(&model.HostLaunchVerificationResult{Overall: result.Overall, Summary: result.Summary, Checks: result.Checks})
	})
}

func (v *screen) gatewayBlocked() bool {
	port, saved := parsePort(v.gateway.Get()), v.saved.Get()
	return !model.ValidGoProxyPort(port) || v.saving() || saved == nil || (saved.running && saved.port == port && cmp.Or(saved.configuredPort, saved.port) == port)
}

func (v *screen) gatewayCard() {
	invalid := func() bool { return !model.ValidGoProxyPort(parsePort(v.gateway.Get())) }
	v.BindSpotlight(panel("network", v.T("settingsLocalProxyTitle"), 15, func() {
		ui.Dynamic(func() {
			cfg := v.saved.Get()
			if !cfg.running {
				badge(v.T("sidebarNetworkGatewayDown"), s.Palette.Danger)
				return
			}
			badge(v.T("sidebarNetworkGatewayHealthy"), s.Palette.Success)
			if !v.Private {
				action("copy", model.LoopbackAddress(cfg.port), plain, func() { copyText(v.Page, model.LoopbackHTTPURL(cfg.port), "commonCopied") }).Style(s.FontSize(11), s.Font("monospace"), s.Padding(0, 6)).Tooltip(v.T("overviewGatewayRunningTooltip", "port", strconv.Itoa(cfg.port)))
			}
		})
	}, func() {
		setting("network", v.T("settingsPort"), v.T("settingsPortDescription"), func() {
			ui.Show(func() bool { return v.gateway.Get() != strconv.Itoa(v.saved.Get().port) }, func() {
				kit.IconButton("undo-2", v.T("commonReset"), func() { v.gateway.Set(strconv.Itoa(v.saved.Peek().port)) }).Disabled(v.saving)
			})
			ui.TextInput(v.gateway).Password(v.Private).OnSubmit(v.restartGateway).Label(v.T("settingsPort")).Disabled(v.saving).Style(field, s.Width(96), s.Height(34), s.Radius(8), s.Font("monospace"), s.FontSize(13), s.FontWeight(s.Semibold), s.TextAlign(s.Center), s.When(invalid, s.BorderColor(s.Palette.Danger)))
			ui.Dynamic(func() {
				icon, label := "", v.T("settingsPortApply")
				if v.Busy("network.restart") {
					icon, label = "loader-circle", v.T("settingsPortApplying")
				}
				action(icon, label, filled, v.restartGateway).Style(s.Height(34), s.FontSize(13), s.Padding(0, 16), s.Radius(8)).Disabled(v.gatewayBlocked)
			})
		})
		ui.Show(invalid, func() {
			ui.Text(v.T("settingsPortInvalidRange", "min", strconv.Itoa(model.MinGatewayPort), "max", strconv.Itoa(model.MaxTCPPort))).Style(caption, s.TextColor(s.Palette.Danger), s.MarginLeft(30))
		})
	}), "port", 16, true)
}

func (v *screen) restartGateway() {
	port := parsePort(v.gateway.Peek())
	if v.gatewayBlocked() {
		return
	}
	saved := v.saved.Peek()
	before := saved.port
	if before == port {
		before = cmp.Or(saved.configuredPort, before)
	}
	target := model.LoopbackAddress(port)
	if before != port {
		target = model.LoopbackAddress(before) + " → " + target
	}
	target = v.detail(target)
	v.Confirm(v.T("settingsPort"), join(v.T("settingsPortDescription"), target), func() {
		if v.gatewayBlocked() || saved.port != v.saved.Peek().port || saved.configuredPort != v.saved.Peek().configuredPort || port != parsePort(v.gateway.Peek()) {
			return
		}
		svc := v.Svc
		var actual int
		failed := errors.New(v.T("settingsPortRestartFailed", "error", v.T("commonUnknownError")))
		v.Do("network.restart", func() error {
			var err error
			actual, err = svc.RestartProxy(port)
			if err != nil && sensitive.MatchString(err.Error()) {
				return failed
			}
			return err
		}, func() {
			v.gateway.Set(strconv.Itoa(actual))
			v.Toast(v.T("settingsPortUpdated", "port", cmp.Or(v.detail(strconv.Itoa(actual)), "•••")))
			v.reload()
			if actual == v.saved.Peek().port {
				v.probe(resumed)
			}
		})
	})
}
