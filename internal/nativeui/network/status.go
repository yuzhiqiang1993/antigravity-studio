package network

import (
	"cmp"
	"strconv"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func overall(cur *model.CurrentNetworkStatus) (string, s.Color) {
	switch {
	case cur == nil || cur.Status == "":
		return "sidebarNetworkStatusUnknown", s.Palette.TextMuted
	case !cur.GatewayOK:
		return "sidebarNetworkPillGatewayDown", s.Palette.Danger
	case cur.Status == model.CurrentNetworkAvailable:
		return "sidebarNetworkStatusAvailable", s.Palette.Success
	case cur.Status == model.CurrentNetworkRegionMismatch:
		return "sidebarNetworkRegionMismatch", s.Palette.Warning
	case cur.Status == model.CurrentNetworkRestricted:
		return "sidebarNetworkStatusRestricted", s.Palette.Warning
	case cur.Status == model.CurrentNetworkDegraded:
		return "sidebarNetworkStatusDegraded", s.Palette.Warning
	default:
		return "sidebarNetworkStatusUnavailable", s.Palette.Danger
	}
}

func serviceState(status string) (string, s.Color) {
	switch status {
	case model.AntigravityReachable:
		return "sidebarNetworkServiceReachable", s.Palette.Success
	case model.AntigravityRateLimited:
		return "sidebarNetworkServiceRateLimited", s.Palette.Warning
	case model.AntigravityCertificate:
		return "sidebarNetworkServiceCertificate", s.Palette.Danger
	case model.AntigravityBlocked:
		return "sidebarNetworkServiceBlocked", s.Palette.Danger
	default:
		return "sidebarNetworkServiceUnreachable", s.Palette.Danger
	}
}

// 把快速探测与账号出口收在体检卡内，展开后可查看五项路由指标。
func (v *screen) toolbar() {
	open := ui.NewSignal(false)
	ui.Row().Style(tile, s.Align(s.Center), s.Padding(6, 10), s.Gap(6)).Children(func() {
		ui.ButtonBase().Label(v.T("sidebarNetworkPopoverTitle")).Expanded(open).OnClick(func() { open.Set(!open.Peek()) }).Style(s.Grow(1), s.Justify(s.Start), s.MinWidth(0), s.Gap(6), s.Padding(4, 2), s.Radius(6), s.Hover(s.Background(s.Palette.Accent.Alpha(.06))), feedback).Children(func() {
			ui.Dynamic(func() {
				cur := v.current.Get()
				key, color := overall(cur)
				if v.probing.Get() {
					loader(12)
					key, color = "sidebarNetworkChecking", s.Palette.Accent
				} else {
					dot(7, color)
				}
				text := v.T(key)
				if cur != nil && cur.Status == model.CurrentNetworkAvailable && !v.probing.Get() {
					text = join(text, latency(cur.AntigravityLatencyMs))
				}
				ui.Text(text).Style(s.FontWeight(s.Semibold), s.FontSize(11.5), s.TextColor(color), s.SingleLine(true)).Tooltip(text)
			})
			kit.Icon("chevron-down", 12).Style(s.TextColor(s.Palette.TextMuted), s.When(open, s.Rotate(180)), feedback)
		})
		ui.Dynamic(func() {
			label := v.T("accountsCardViewModuleProxy")
			if total := len(v.egress.Get()); total > 0 {
				label += " (" + strconv.Itoa(total) + ")"
			}
			if v.checkingAccounts.Get() {
				loader(14)
				return
			}
			kit.IconButton("users", label, func() {
				v.egressOpen.Set(true)
				if v.egress.Peek() == nil {
					v.loadAccounts()
				}
			}).Style(s.Size(26), s.TextColor(s.Palette.TextMuted))
		})
		ui.Dynamic(func() {
			icon, label := "refresh-cw", v.T("sidebarNetworkRetest")
			if v.probing.Get() {
				icon, label = "loader-circle", v.T("sidebarNetworkRetesting")
			}
			action(icon, label, outline, v.Refresh).Style(s.Height(24), s.FontSize(11), s.Padding(0, 9), s.Radius(12)).Disabled(func() bool { return v.probing.Get() || v.saved.Get() == nil })
		})
		v.AIAssistButton("network").Style(s.Size(26), s.TextColor(s.Palette.TextMuted))
	})
	ui.Show(open, func() { ui.Dynamic(v.metrics) })
}

var regionLabels = map[string]string{
	"CN": "accountsEgressRegionCN", "HK": "accountsEgressRegionHK", "MO": "accountsEgressRegionMO",
	"TW": "accountsEgressRegionTW", "AE": "accountsEgressRegionAE",
}

func (v *Monitor) region(code, country string) string {
	if v.Private || sensitive.MatchString(code) || sensitive.MatchString(country) {
		return "•••"
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if key := regionLabels[code]; key != "" {
		country = v.T(key)
	} else if region, err := language.ParseRegion(code); err == nil && (country == "" || v.Lang != model.LanguageEnglish) {
		if names := display.Regions(language.Make(v.Lang)); names != nil {
			country = cmp.Or(names.Name(region), country)
		}
	}
	if country != "" && code != "" && country != code {
		return country + " (" + code + ")"
	}
	return cmp.Or(country, code, v.T("sidebarNetworkEgressUnknown"))
}

func (v *Monitor) route(endpoint string) string {
	switch endpoint {
	case "direct":
		return v.T("upstreamHealthEndpointDirect")
	case "blocked":
		return v.T("upstreamHealthEndpointBlocked")
	case "":
		return v.T("sidebarNetworkStatusUnknown")
	}
	return cmp.Or(v.detail(endpoint), "•••")
}

func metric(icon, label, value, flag, detail string, color s.Color) {
	ui.Column().Style(s.Padding(8, 12), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			kit.Icon(icon, 12).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxWidth(s.Percent(56)), s.SingleLine(true)).Tooltip(label)
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(5)).Children(func() {
				if icon == "wifi" || icon == "server" {
					dot(6, color)
				}
				ui.Text(value).Style(s.MinWidth(0), s.FontSize(11.5), s.FontWeight(s.Semibold), s.Shrink(1), s.SingleLine(true), s.When(icon == "wifi" || icon == "arrow-right", s.Font("monospace"))).Tooltip(value)
				if flag != "" {
					ui.Text(flag).Style(tone(color), s.FontWeight(s.Semibold), s.Padding(2, 6), s.Radius(12), s.FontSize(10), s.SingleLine(true), s.MaxWidth(s.Percent(68)), s.NoShrink(true)).Tooltip(flag)
				}
			})
		})
		if detail != "" {
			ui.Text(detail).Style(hint, s.FontSize(10.5), s.MaxLines(3), s.LineHeight(1.375)).Tooltip(detail)
		}
	})
}

func (v *Monitor) metrics() {
	cur := v.current.Get()
	known := cur != nil && cur.Status != ""
	if cur == nil {
		cur = &model.CurrentNetworkStatus{}
	}
	ui.Column().Style(tile, s.Gap(0), s.Padding(0)).Children(func() {
		label, color := serviceState(cur.AntigravityStatus)
		service := v.T(label)
		if cur.AntigravityStatus == model.AntigravityReachable || cur.AntigravityStatus == model.AntigravityRateLimited {
			service = join(service, strings.ReplaceAll(latency(cur.AntigravityLatencyMs), " ", ""))
		}
		if !known {
			service, color = v.T("sidebarNetworkStatusUnknown"), s.Palette.TextMuted
		}
		metric("wifi", v.T("sidebarNetworkFieldService"), service, "", v.detail(cur.AntigravityError), color)
		ui.Divider().Style(hairline)
		metric("globe", v.T("sidebarNetworkFieldEgress"), v.region(cur.PublicRegionCode, ""), "", "", s.Palette.Text)
		ui.Divider().Style(hairline)
		terms, detail := v.T("sidebarNetworkEgressUnknown"), ""
		if e := cur.Egress; e != nil && e.Error == "" {
			terms = v.region(e.RegionCode, e.CountryName)
		}
		flag, color := "", s.Palette.TextMuted
		switch cur.RegionStatus {
		case model.RegionStatusListed:
			flag, color = v.T("sidebarNetworkRegionListed"), s.Palette.Success
		case model.RegionStatusUnlisted:
			flag, color = v.T("sidebarNetworkRegionUnlisted"), s.Palette.Warning
		}
		if cur.Status == model.CurrentNetworkRegionMismatch {
			detail = v.T("sidebarNetworkRegionMismatchHint")
		}
		metric("globe", v.T("sidebarNetworkFieldTerms"), terms, flag, detail, color)
		ui.Divider().Style(hairline)
		modes := map[string]string{"direct": "sidebarNetworkModeDirect", "manual": "sidebarNetworkModeManual", "system": "sidebarNetworkModeSystem", "auto": "sidebarNetworkModeAuto"}
		mode := ""
		if key := modes[cur.ProxyMode]; key != "" {
			mode = v.T(key)
		}
		metric("arrow-right", v.T("sidebarNetworkFieldOutbound"), v.route(cur.OutboundEndpoint), mode, "", s.Palette.TextMuted)
		ui.Divider().Style(hairline)
		label, color = "sidebarNetworkGatewayDown", s.Palette.Danger
		if !known {
			label, color = "sidebarNetworkStatusUnknown", s.Palette.TextMuted
		} else if cur.GatewayOK {
			label, color = "sidebarNetworkGatewayHealthy", s.Palette.Success
		}
		metric("server", v.T("sidebarNetworkFieldGateway"), v.T(label), "", v.detail(cur.GatewayDetail), color)
	})
	stamp := v.T("sidebarNetworkNotCheckedYet")
	if cur.CheckedAt > 0 {
		stamp = v.T("sidebarNetworkCheckedAt", "time", clock(cur.CheckedAt))
	}
	ui.Text(stamp).Style(hint, s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.3))
}

func (v *screen) readHealth() {
	svc := v.Svc
	var next model.UpstreamHealthStatus
	v.Load("network.health", func() error {
		next = svc.GetUpstreamHealth()
		return nil
	}, func(err error) {
		if err == nil {
			v.health.Set(next)
		}
	})
}

func (v *screen) healthWarning() {
	h := v.health.Get()
	if h.Status != model.UpstreamStatusUnhealthy && h.Status != model.UpstreamStatusDegraded {
		return
	}
	title, desc := "upstreamHealthTitleUnreachable", "upstreamHealthDescUnreachable"
	switch h.Kind {
	case model.UpstreamHealthLocationUnsupported:
		title, desc = "upstreamHealthTitleLocation", "upstreamHealthDescLocation"
	case model.UpstreamHealthProxyIntercepted:
		title, desc = "upstreamHealthTitleIntercepted", "upstreamHealthDescIntercepted"
	case model.UpstreamHealthCatalogIncomplete:
		title, desc = "upstreamHealthTitleIncomplete", "upstreamHealthDescIncomplete"
		if h.ExpectedModelCount > 0 {
			desc = "upstreamHealthDescIncompleteCount"
		}
	}
	ui.Column().Style(tile, tone(s.Palette.Warning)).Children(func() {
		kit.Toolbar(func() {
			emphasis(v.T(title), s.Palette.Warning)
			kit.Spacer()
			ui.Button(v.T("navModels")).OnClick(func() { v.Navigate("models") })
			ui.Button(func() string {
				if v.Busy("network.sync") {
					return v.T("upstreamHealthRetrying")
				}
				return v.T("upstreamHealthRetrySync")
			}).Disabled(func() bool { return v.Busy("network.sync") }).OnClick(v.retrySync)
		})
		kit.Muted(v.T(desc, "observed", strconv.Itoa(h.ObservedModelCount), "expected", strconv.Itoa(h.ExpectedModelCount)))
		cache := "upstreamHealthCatalogCached"
		switch {
		case h.CachedModelCount == 0:
			cache = "upstreamHealthCatalogEmpty"
		case h.FromDiskCache:
			cache = "upstreamHealthCatalogDiskCache"
		case h.Kind == model.UpstreamHealthCatalogIncomplete:
			cache = "upstreamHealthCatalogShielded"
		}
		kit.Muted(join(v.T(cache, "count", strconv.Itoa(h.CachedModelCount)), v.route(h.OutboundEndpoint), v.Mask(h.CatalogAccountEmail)))
	})
}

func (v *screen) retrySync() {
	svc := v.Svc
	var next model.UpstreamHealthStatus
	v.Do("network.sync", func() error {
		next = svc.RetryUpstreamSync()
		return nil
	}, func() {
		v.readHealth()
		if next.Status == model.UpstreamStatusHealthy {
			v.Toast(v.T("upstreamHealthRecoveredNotice"))
		} else {
			v.Toast(v.T("upstreamHealthStillIssueNotice"))
		}
		v.probe(followUp)
	})
}

// 专属代理的地区探测仅由用户重测或打开详情触发。传入本次账号配置供服务核对和去重。
type accountRegion struct{ id, email, code, country string }

func (v *Monitor) loadAccounts() {
	if v.checkingAccounts.Peek() {
		return
	}
	v.checkingAccounts.Set(true)
	svc, revision := v.Svc, v.accountRevision
	var rows []accountRegion
	v.Load("network.egress", func() error {
		accounts := svc.GetAccounts()
		expected := make(map[string]model.AccountProxyConfig)
		for _, a := range accounts {
			if proxy := a.ProxyConfig; proxy != nil && proxy.Enabled && model.ValidTCPPort(proxy.Port) && strings.TrimSpace(proxy.Host) != "" && !strings.Contains(proxy.Host, "/") {
				expected[a.ID] = *proxy
			}
		}
		results, err := svc.DetectAccountProxyEgressRegions(expected)
		if err != nil {
			return err
		}
		rows = make([]accountRegion, 0, len(expected))
		for _, a := range accounts {
			if _, ok := expected[a.ID]; !ok {
				continue
			}
			e := results[a.ID]
			if e.Error != "" {
				e = model.EgressRegionResult{}
			}
			rows = append(rows, accountRegion{a.ID, a.Profile.Email, e.RegionCode, e.CountryName})
		}
		return nil
	}, func(err error) {
		v.checkingAccounts.Set(false)
		if revision != v.accountRevision {
			return
		}
		v.egress.Set(rows)
		if err != nil {
			v.Toast(v.T("commonFetchFailed"))
		}
	})
}

func (v *screen) egressDialog() {
	ui.Dialog(v.egressOpen, func(panel ui.Element) {
		title := v.T("accountsCardViewModuleProxy")
		kit.StyleDialogPanel(panel, title, 600, .88).Style(kit.DialogInset, s.Height(440))
		dialogHeader("users", title, join(v.T("accountsProxyConfigTitle"), v.T("sidebarNetworkFieldTerms")), v.egressOpen, v.T("commonClose"))
		ui.Dynamic(func() {
			rows := v.egress.Get()
			switch {
			case v.checkingAccounts.Get():
				ui.ProgressBar(-1.0).Label(v.T("accountsProxyTesting"))
				kit.Spacer()
			case rows == nil:
				kit.Empty(v.T("accountsProxyConfigTitle"), v.T("commonReload"))
				kit.Spacer()
			case len(rows) == 0:
				kit.Empty(v.T("accountsProxyInheritGlobal"), v.T("accountsProxyInheritGlobalDesc"))
				kit.Spacer()
			default:
				ui.List(rows, func(a accountRegion) string { return a.id }, func(a accountRegion, _ ui.ListRow) {
					ui.Row().Style(s.Padding(8), s.Gap(12)).Children(func() {
						ui.Text(v.Mask(a.email)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
						kit.Muted(v.region(a.code, a.country))
					})
				}).RowLabel(func(a accountRegion) string { return v.Mask(a.email) + " · " + v.region(a.code, a.country) }).Label(title).Style(s.Grow(1), s.MinHeight(0)).Scrollbars(false)
			}
		})
		ui.Row().Style(kit.DialogActions).Children(func() {
			action("refresh-cw", v.T("commonRefresh"), kit.DialogOutlineStyle, v.loadAccounts).Disabled(v.checkingAccounts)
			action("users", v.T("navAccounts"), plain, func() { v.egressOpen.Set(false); v.Navigate("accounts") }).Disabled(v.Navigate == nil)
			kit.Spacer()
			action("", v.T("commonClose"), kit.DialogOutlineStyle, func() { v.egressOpen.Set(false) })
		})
	})
}
