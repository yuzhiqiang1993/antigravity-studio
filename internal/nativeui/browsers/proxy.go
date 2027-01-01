package browsers

import (
	"cmp"
	"fmt"
	"net/netip"
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (f *profileForm) customProxy() (*model.BrowserCustomProxy, string) {
	host := strings.TrimSpace(f.host.Get())
	port, err := strconv.Atoi(strings.TrimSpace(f.port.Get()))
	if host == "" {
		return nil, f.T("accountsProxyHostRequired")
	}
	if err != nil || !model.ValidTCPPort(port) {
		return nil, f.T("accountsProxyPortInvalid")
	}
	if strings.Contains(host, ":") {
		ip, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
		if err != nil || !ip.Is6() {
			return nil, f.T("accountsProxyHostInvalid")
		}
		host = "[" + ip.String() + "]"
	}
	cp, err := model.NormalizeBrowserCustomProxy(&model.BrowserCustomProxy{Protocol: f.protocol.Get(), Host: host, Port: port})
	if err != nil || strings.ContainsAny(host, "?#") {
		return nil, f.T("accountsProxyHostInvalid")
	}
	return cp, ""
}

// 仅预览快照里的配置与本地候选。候选可达性不参与保存或启动判断。
func (f *profileForm) proxyPreview() browser.EffectiveProxyResolution {
	switch f.mode.Get() {
	case model.BrowserProxyModeAccount:
		return f.e.accounts[f.account.Get()].proxy
	case model.BrowserProxyModeGlobal:
		return f.e.global
	case model.BrowserProxyModeCustom:
		cp, _ := f.customProxy()
		return browser.ResolveEffectiveProxy(model.BrowserEngineChromium, model.BrowserProxyModeCustom, cp, nil, model.OutboundProxyConfig{})
	default:
		return browser.EffectiveProxyResolution{Status: model.BrowserProxyStatusSystem}
	}
}

func (f *profileForm) proxySettings() {
	f.proxyFieldControl()
	f.proxyManualRow()
}

func (f *profileForm) proxyFieldControl() {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(f.T("browserAccountSpecProxy")).Style(caption)
		ui.Show(f.gecko, func() {
			if f.req.profile.ID != "" {
				kit.DialogSelect(f.mode, []string{model.BrowserProxyModeSystem, model.BrowserProxyModeAccount, model.BrowserProxyModeGlobal}, f.proxyMode).Style(fieldStyle, s.Height(36)).Label(f.T("browserAccountSpecProxy"))
			} else {
				kit.Muted(f.T("browserProxyModeSystem"))
			}
			warningRow(f.T("browserProxyGeckoHint"))
		}, f.proxyPickerButton)
	})
}

func (f *profileForm) proxyPickerButton() {
	preview := ui.NewMemo(f.proxyPreview)
	hasWarning := func() bool { return f.proxyWarning(preview.Get().Status) != "" }
	ui.ButtonBase().Label(f.T("browserFormProxySectionModes")).Style(interactive, outlined, fieldStyle, s.Width(s.Fill), s.Height(36), s.PaddingX(12), s.Gap(8),
		s.When(hasWarning, s.BorderColor(statusWarning.Alpha(.5)))).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(func() s.Color {
			if hasWarning() {
				return statusWarning
			}
			if preview.Get().ProxyURL != "" {
				return statusOK
			}
			return s.Palette.TextMuted.Alpha(.5)
		}))
		ui.Text(func() string {
			mode, res := f.mode.Get(), preview.Get()
			name := f.proxyMode(mode)
			if res.ProxyURL != "" {
				h, _ := browser.MatchLocalProxyHint(f.e.LocalProxyHints, res.Host, res.Port)
				endpoint, proto := compactProxyEndpoint(res.ProxyURL)
				display := join(proto, endpoint)
				if mode == model.BrowserProxyModeCustom {
					return f.visible(cmp.Or(h.Label, display), name)
				}
				return join(name, f.visible(display, "•••"))
			}
			if !hasWarning() && mode != model.BrowserProxyModeSystem {
				return join(name, f.T("browserFormProxyNotConfigured"))
			}
			return name
		}).Style(flex, s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
		kit.Icon("chevron-down", 13).Style(s.TextColor(s.Palette.TextMuted))
	}).PopoverMenuButton(func(menu *ui.Menu) { f.proxyMenu(menu, f.manualProxy()) }, kit.MenuOptions(320, 340, false))
}

func (f *profileForm) manualProxy() *ui.Signal[bool] {
	if f.manualFlag == nil {
		f.manualFlag = ui.NewSignal(false)
	}
	return f.manualFlag
}

// 只根据保存的设置和本机候选展示状态，不发起网络探测。
func (f *profileForm) proxyManualRow() {
	manual := f.manualProxy()
	preview := ui.NewMemo(f.proxyPreview)
	showManual := func() bool {
		if f.gecko() || f.mode.Get() != model.BrowserProxyModeCustom {
			return false
		}
		res := preview.Get()
		_, matched := browser.MatchLocalProxyHint(f.e.LocalProxyHints, res.Host, res.Port)
		return manual.Get() || !matched
	}
	ui.Show(showManual, func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Padding(8, 10), s.Radius(10), s.Align(s.Center),
			s.Background(tableSurface(.32)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.42))).Children(func() {
			protocols := []string{model.OutboundProxyProtocolHTTP, model.OutboundProxyProtocolSOCKS5}
			selected := ui.NewSignal(max(0, slices.Index(protocols, f.protocol.Peek())))
			labels := []string{"HTTP", "SOCKS5"}
			seg := kit.Segmented(selected, labels...)
			compactSegments(seg, labels, 32)
			seg.Label(f.T("browserProxyModeCustom")).OnChange(func() { f.protocol.Set(protocols[selected.Peek()]) })
			f.input(f.host, "browserProxyCustomHost", "browserProxyCustomHost").Style(flex, s.MinWidth(140), s.Height(32), s.Font("monospace"))
			f.input(f.port, "browserProxyCustomPort", "browserProxyCustomPort").Style(s.Width(82), s.Height(32), s.Font("monospace"))
		})
	})
	ui.Dynamic(func() {
		if !f.gecko() {
			if msg := f.proxyWarning(preview.Get().Status); msg != "" {
				warningRow(msg)
			}
		}
	})
}

func (f *profileForm) proxyMenu(menu *ui.Menu, manual *ui.Signal[bool]) {
	kit.StyleMenu(menu)
	menu.Item(f.T("browserFormProxySectionModes")).Disabled(true)
	for _, mode := range []string{model.BrowserProxyModeSystem, model.BrowserProxyModeAccount, model.BrowserProxyModeGlobal} {
		item := menuAction(menu, f.proxyMode(mode), func() {
			if mode == model.BrowserProxyModeSystem {
				kit.Icon("globe", 14)
			} else {
				kit.Icon("network", 14)
			}
		}).Checked(f.mode.Peek() == mode).OnClick(func() { manual.Set(false); f.mode.Set(mode) })
		if mode != model.BrowserProxyModeSystem {
			res := f.e.global
			if mode == model.BrowserProxyModeAccount {
				res = f.e.accounts[f.account.Peek()].proxy
			}
			endpoint := f.T("browserFormProxyNotConfigured")
			if res.Host != "" {
				endpoint = fmt.Sprintf("%s:%d", res.Host, res.Port)
			}
			item.Trailing(f.visible(endpoint, "•••"))
		}
	}
	if len(f.e.LocalProxyHints) > 0 {
		menu.Separator()
		menu.Item(f.T("browserFormProxySectionLocal")).Disabled(true)
	}
	matched := false
	for i, h := range f.e.LocalProxyHints {
		proto := model.OutboundProxyProtocolHTTP
		if h.Protocol == model.OutboundProxyProtocolSOCKS5 {
			proto = model.OutboundProxyProtocolSOCKS5
		}
		port := strconv.Itoa(h.Port)
		address := fmt.Sprintf("%s://%s:%d", proto, h.Host, h.Port)
		name := f.visible(cmp.Or(h.Label, address), fmt.Sprintf("%s #%d", strings.ToUpper(proto), i+1))
		checked := f.mode.Peek() == model.BrowserProxyModeCustom && f.host.Peek() == h.Host && f.port.Peek() == port && f.protocol.Peek() == proto
		matched = matched || checked
		menuAction(menu, name, func() {
			ui.Box().Style(s.Size(8), s.Radius(4), s.Background(s.Palette.TextMuted.Alpha(.5)), s.When(h.Reachable, s.Background(statusOK)))
		}).Tooltip(f.visible(join(address, h.Region, h.Timezone), name)).Trailing(f.visible(cmp.Or(h.Region, h.Timezone, port), "")).Checked(checked && !manual.Peek()).OnClick(func() {
			manual.Set(false)
			f.mode.Set(model.BrowserProxyModeCustom)
			f.protocol.Set(proto)
			f.host.Set(h.Host)
			f.port.Set(port)
		})
	}
	menu.Separator()
	menu.Item(f.T("browserProxyModeCustom")).Content(func(ui.MenuItemContent) {
		ui.Row().Style(s.Gap(8)).Children(func() {
			kit.Icon("pencil", 13)
			ui.Text(f.T("browserFormProxyPickerManual")).Style(s.FontSize(12), s.SingleLine(true))
		})
	}).Checked(f.mode.Peek() == model.BrowserProxyModeCustom && (manual.Peek() || !matched)).OnClick(func() {
		manual.Set(true)
		f.mode.Set(model.BrowserProxyModeCustom)
	})
}

func (f *screen) timezoneName(mode string) string {
	switch mode {
	case model.BrowserTimezoneModeSystem:
		return f.T("browserTimezoneModeSystem")
	case model.BrowserTimezoneModeCustom:
		return f.T("browserTimezoneModeCustom")
	default:
		return f.T("browserTimezoneModeAuto")
	}
}

func (f *profileForm) regionSettings() {
	modes := []string{model.BrowserTimezoneModeAuto, model.BrowserTimezoneModeSystem, model.BrowserTimezoneModeCustom}
	selected := ui.NewSignal(max(0, slices.Index(modes, f.tzMode.Peek())))
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(f.T("browserRegionQuickLabel")).Style(caption)
		ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
			for code := range strings.SplitSeq(model.SupportedBrowserRegionCodes(), ",") {
				p, err := model.ResolveBrowserRegionPreset(code)
				if err != nil {
					continue
				}
				active := func() bool {
					return f.tzMode.Get() == model.BrowserTimezoneModeCustom && f.timezone.Get() == p.Timezone && f.language.Get() == p.Language
				}
				ui.ButtonBase().Label(p.Code).Checked(active).Tooltip(join(p.Code, p.Timezone, p.Language)).Style(chipStyle, s.When(active, chipActive)).OnClick(func() {
					selected.Set(2)
					f.tzMode.Set(model.BrowserTimezoneModeCustom)
					f.timezone.Set(p.Timezone)
					f.language.Set(p.Language)
				}).Children(func() { ui.Text(p.Code).Style(s.Font("monospace"), s.SingleLine(true)) })
			}
		})
	})
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(f.T("browserFieldTimezoneMode")).Style(caption)
		labels := []string{f.timezoneName(modes[0]), f.timezoneName(modes[1]), f.timezoneName(modes[2])}
		seg := kit.Segmented(selected, labels...).FillEqually()
		compactSegments(seg, labels, 28)
		seg.Label(f.T("browserFieldTimezoneMode")).OnChange(func() { f.tzMode.Set(modes[selected.Peek()]) })
		ui.Show(func() bool { return f.tzMode.Get() == model.BrowserTimezoneModeCustom }, func() {
			f.input(f.timezone, "browserFieldTimezoneMode", "browserFieldTimezonePlaceholder").Style(s.Width(s.Fill))
		})
		if runtime.GOOS == "windows" {
			ui.Show(func() bool { return !f.isolated.Get() && f.tzMode.Get() != model.BrowserTimezoneModeSystem }, func() {
				warningRow(f.T("browserNativeTimezoneHint"))
			})
		}
	})
}

func (f *profileForm) localeSummary() string {
	if f.Private {
		return ""
	}
	res := f.proxyPreview()
	h, _ := browser.MatchLocalProxyHint(f.e.LocalProxyHints, res.Host, res.Port)
	mode := browser.EffectiveTimezoneMode(f.tzMode.Get(), f.isolated.Get())
	tz := browser.ResolveEffectiveTimezone(mode, f.timezone.Get(), h.Timezone, h.Region)
	return f.visible(join(cmp.Or(tz, f.timezoneName(mode)), f.language.Get()), "")
}
