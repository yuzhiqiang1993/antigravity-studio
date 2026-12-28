package network

import (
	"cmp"
	"runtime"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只翻译服务给出的结论，不在 UI 重做诊断规则。
type diagnosisCopy struct {
	title, evidence, advice string
	suggestNodes            bool
}

var issues = map[string]diagnosisCopy{
	"system_dns_intercepted": {"settingsNetworkDiagIssueSystemDNSInterceptedTitle", "settingsNetworkDiagIssueSystemDNSInterceptedEvidence", "settingsNetworkDiagIssueSystemDNSInterceptedAdvice", false},
	"dns_misconfigured":      {"settingsNetworkDiagIssueDNSMisconfiguredTitle", "settingsNetworkDiagIssueDNSMisconfiguredEvidence", "settingsNetworkDiagIssueDNSMisconfiguredAdvice", false},
	"proxy_ready":            {"settingsNetworkDiagIssueProxyReadyTitle", "settingsNetworkDiagIssueProxyReadyEvidence", "settingsNetworkDiagIssueProxyReadyAdvice", false},
	"proxy_rate_limited":     {"settingsNetworkDiagIssueProxyRateLimitedTitle", "settingsNetworkDiagIssueProxyRateLimitedEvidence", "settingsNetworkDiagIssueProxyRateLimitedAdvice", true},
	"proxy_unreachable":      {"settingsNetworkDiagIssueProxyUnreachableTitle", "settingsNetworkDiagIssueProxyUnreachableEvidence", "settingsNetworkDiagIssueProxyUnreachableAdvice", true},
	"needs_proxy":            {"settingsNetworkDiagIssueNeedsProxyTitle", "settingsNetworkDiagIssueNeedsProxyEvidence", "settingsNetworkDiagIssueNeedsProxyAdvice", true},
	"no_outbound":            {"settingsNetworkDiagIssueNoOutboundTitle", "settingsNetworkDiagIssueNoOutboundEvidence", "settingsNetworkDiagIssueNoOutboundAdvice", true},
	"gateway_down":           {"settingsNetworkDiagIssueGatewayDownTitle", "settingsNetworkDiagIssueGatewayDownEvidence", "settingsNetworkDiagIssueGatewayDownAdvice", false},
}

var checkLabels = map[string]string{
	"system_dns": "settingsNetworkDiagCheckSystemDNS", "direct_dns": "settingsNetworkDiagCheckDirectDNS",
	"direct_tls": "settingsNetworkDiagCheckDirectTLS", "proxy_outbound": "settingsNetworkDiagCheckProxyOutbound",
	"gateway": "settingsNetworkDiagCheckGateway", "host_path": "settingsHostLaunchCheckHostPath",
	"loopback_bypass": "settingsHostLaunchCheckLoopback", "proxy_tunnel": "settingsHostLaunchCheckProxyTunnel",
	"oauth_reachability": "settingsHostLaunchCheckOAuth",
}

func checkStatus(status string) (string, s.Color) {
	switch status {
	case model.NetworkCheckOK:
		return "settingsNetworkDiagStatusOK", s.Palette.Success
	case model.NetworkCheckWarn:
		return "settingsNetworkDiagStatusWarn", s.Palette.Warning
	case model.NetworkCheckSkip, "skipped":
		return "settingsNetworkDiagStatusSkip", s.Palette.TextMuted
	case "bypassed":
		return "settingsNetworkDiagStatusBypassedByProxy", s.Palette.Accent
	default:
		return "settingsNetworkDiagStatusFail", s.Palette.Danger
	}
}

func (v *Monitor) clearDiagnosis() {
	v.diagID++
	v.diagnosing.Set(false)
	v.diag.Set(nil)
	v.advice.Set("")
}

func (v *Monitor) diagnose(silent bool) {
	if v.diagnosing.Peek() {
		return
	}
	v.clearDiagnosis()
	v.diagnosing.Set(true)
	if !silent {
		v.probe(followUp)
	}
	id, svc := v.diagID, v.Svc
	var result model.NetworkDiagnosis
	v.Load("network.diagnose", func() error {
		result = svc.DiagnoseNetwork()
		return nil
	}, func(err error) {
		if v.diagID != id {
			return
		}
		v.diagnosing.Set(false)
		if silent && reachable(v.current.Peek()) && result.Status != model.NetworkCheckOK {
			return
		}
		if err != nil || result.Status == "" {
			v.diag.Set(&model.NetworkDiagnosis{Status: model.NetworkCheckFail})
			return
		}
		v.diag.Set(&result)
		if result.Status == model.NetworkCheckOK {
			return
		}
		if result.AIAdvice != "" {
			v.advice.Set(v.detail(result.AIAdvice))
			return
		}
		if v.Private || ui.Current().WindowHidden().Peek() {
			return
		}
		// 原始证据留在本地，建议只使用规则、检查状态和耗时。
		brief := result
		brief.Checks = slices.Clone(result.Checks)
		for i := range brief.Checks {
			brief.Checks[i].Detail = ""
		}
		var text string
		v.Load("network.advice", func() error {
			text = svc.ExplainNetworkDiagnosis(brief)
			return nil
		}, func(err error) {
			if err == nil && id == v.diagID {
				v.advice.Set(v.detail(text))
			}
		})
	})
}

func (v *screen) diagnosisCard() {
	v.BindSpotlight(panel("activity", v.T("settingsNetworkDiagTitle"), 18, func() {
		ui.Dynamic(func() {
			icon, key := "activity", "settingsNetworkDiagRun"
			if v.diagnosing.Get() {
				icon, key = "loader-circle", "settingsNetworkDiagRunning"
			} else if v.diag.Get() != nil {
				key = "settingsNetworkDiagRerun"
			}
			action(icon, v.T(key), filled, func() { v.diagnose(false) }).Disabled(func() bool { return v.diagnosing.Get() || v.saved.Get() == nil })
		})
	}, func() {
		ui.Text(v.T("settingsNetworkDiagSubtitle")).Style(caption)
		v.toolbar()
		ui.Dynamic(func() {
			if v.diagnosing.Get() {
				note("loader-circle", v.T("sidebarNetworkDiagRunning"), s.Palette.Accent)
			}
			if d := v.diag.Get(); d != nil {
				v.conclusion(d)
			}
		})
	}), "networkDiag", 16, true)
}

func checkIcon(status string) string {
	switch status {
	case model.NetworkCheckOK:
		return "circle-check"
	case model.NetworkCheckWarn:
		return "triangle-alert"
	case model.NetworkCheckSkip, "skipped":
		return "circle-minus"
	case "bypassed":
		return "info"
	default:
		return "circle-x"
	}
}

func conclusionCopy(d *model.NetworkDiagnosis) diagnosisCopy {
	issue, known := issues[d.Issue]
	if !known {
		issue.title = "settingsNetworkDiagFailed"
		if d.Status == model.NetworkCheckOK {
			issue.title, issue.advice = "settingsNetworkDiagOkTitle", "settingsNetworkDiagOkAdvice"
		}
	}
	return issue
}

func (v *screen) conclusion(d *model.NetworkDiagnosis) {
	issue := conclusionCopy(d)
	key, color := checkStatus(d.Status)
	ui.Row().Style(tile, tone(color), s.Padding(12, 14), s.Align(s.Start), s.Gap(10)).Children(func() {
		kit.Icon(checkIcon(d.Status), 16).Style(s.AlignSelf(s.Start), s.MarginTop(2), s.TextColor(color))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5), s.FontSize(11.5), s.LineHeight(1.5)).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(v.T(issue.title)).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Text(join(v.T(key), clock(d.CheckedAt))).Style(s.MarginLeft(s.AutoMargin), s.Font("monospace"), s.FontSize(10.5))
			})
			if issue.evidence != "" {
				ui.Text(v.T(issue.evidence)).Style(s.TextColor(variantText))
			}
			if issue.advice != "" {
				ui.Text(v.T(issue.advice)).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			}
			ui.Dynamic(func() {
				if text := v.advice.Get(); text != "" {
					ui.Divider().Style(hairline, s.MarginY(3))
					ui.Row().Style(s.Align(s.Start), s.Gap(6)).Children(func() {
						kit.Icon("sparkles", 12).Style(s.MarginTop(2))
						ui.Text(text).Style(s.Grow(1), s.TextColor(variantText))
					})
				}
			})
			if command := diagnosisCommand(d); command != "" {
				v.commandRow(command, color)
			}
			if issue.suggestNodes {
				action("scan-line", v.T("settingsNetworkDiagOpenNodeCheck"), outline, v.nodes.openDefault).Style(s.AlignSelf(s.Start), s.TextColor(color), s.BorderColor(color.Alpha(.45)), s.Hover(s.BorderColor(color), s.TextColor(color), s.Background(color.Alpha(.08))), s.MarginTop(4))
			}
		})
	})
	if len(d.Checks) == 0 {
		return
	}
	proxyOK := slices.ContainsFunc(d.Checks, func(c model.NetworkCheck) bool { return c.ID == "proxy_outbound" && c.Status == model.NetworkCheckOK })
	grid(368, 8, func() {
		for _, c := range d.Checks {
			if c.ID == "direct_tls" && c.Status == model.NetworkCheckFail && proxyOK {
				c.Status = "bypassed"
			}
			v.checkRow(c.ID, c.Status, c.LatencyMs, c.Detail, false)
		}
	})
}

func (v *screen) checkRow(id, status string, ms int64, detail string, host bool) {
	key, color := checkStatus(status)
	label := v.T(cmp.Or(checkLabels[id], "commonUnknown"))
	text := v.detail(detail)
	bypass := status == "bypassed" || status == model.NetworkCheckSkip || status == "skipped"
	value := v.T(key)
	if ms > 0 && !bypass {
		value = latency(ms)
	}
	problem := !bypass && status != model.NetworkCheckOK
	ui.Column().Style(tile, s.Padding(8, 10), s.Gap(3), s.When(problem, s.BorderColor(color.Alpha(.32)))).Tooltip(text).Children(func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			kit.Icon(checkIcon(status), 13).Style(s.TextColor(color))
			ui.Text(label).Style(s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text)).Tooltip(join(label, text))
			ui.Text(value).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(11), s.Font("monospace"), s.SingleLine(true), s.When(problem, s.TextColor(color)))
		})
		if text != "" && (problem || host) {
			ui.Text(text).Style(hint, s.MarginLeft(18), s.FontSize(10.5), s.SingleLine(true)).Tooltip(text)
		}
	})
}

func diagnosisCommand(d *model.NetworkDiagnosis) string {
	if d.Issue == "system_dns_intercepted" && runtime.GOOS == "darwin" {
		return "sudo killall -HUP mDNSResponder"
	}
	return ""
}

func (v *Monitor) commandRow(command string, color s.Color) {
	kit.Toolbar(func() {
		ui.Text(command).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Font("monospace"), s.Background(color.Alpha(.08)), s.Padding(4, 8), s.FontSize(11), s.Radius(6)).Tooltip(command)
		action("copy", v.T("settingsNetworkDiagCopyCommand"), outline, func() { copyText(v.Page, command, "settingsNetworkDiagCopied") }).Style(s.FontSize(11), s.Padding(0, 7))
	})
}
