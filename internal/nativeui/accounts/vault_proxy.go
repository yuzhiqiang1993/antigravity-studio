package accounts

import (
	"cmp"
	"fmt"
	"net"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func boundProfile(cfg *model.ExternalBrowserConfig, e service.PasswordEntry) *model.ManagedBrowserProfile {
	if cfg == nil {
		return nil
	}
	target := e.Profile
	if target.Mode == "" {
		target = cfg.AccountBindings[e.AccountID]
	}
	if target.Mode != model.BrowserTargetManagedProfile || target.ProfileID == "" || target.NeedsConfirmation {
		return nil
	}
	for id, t := range cfg.AccountBindings {
		if t.Mode == target.Mode && t.ProfileID == target.ProfileID && (id != e.AccountID || t.NeedsConfirmation) {
			return nil
		}
	}
	for i := range cfg.ManagedProfiles {
		if cfg.ManagedProfiles[i].ID == target.ProfileID {
			return &cfg.ManagedProfiles[i]
		}
	}
	return nil
}

func (b *vaultView) proxyModeLabel(mode string) string {
	switch mode {
	case model.BrowserProxyModeGlobal:
		return b.T("browserProxyModeGlobal")
	case model.BrowserProxyModeCustom:
		return b.T("browserProxyModeCustom")
	case model.BrowserProxyModeSystem:
		return b.T("browserProxyModeSystem")
	default:
		return b.T("browserProxyModeAccount")
	}
}

func (b *vaultView) loadProxyLabels(cfg, _ *model.ExternalBrowserConfig) {
	b.proxyLabels.Set(nil)
	if cfg == nil || len(cfg.ManagedProfiles) == 0 {
		return
	}
	var labels map[string]service.PasswordProxyLabel
	b.Load("vault-proxy-labels", func() error {
		labels = service.DesktopPasswordProxyLabels(b.Svc)
		return nil
	}, func(err error) {
		if err == nil && b.browserConfig.Peek() == cfg && !b.mask.Peek() {
			b.proxyLabels.Set(labels)
		}
	})
}

func (b *vaultView) proxyButton(e service.PasswordEntry) {
	b.renderProxyButton(e, false)
}

func (b *vaultView) proxyButtonCompact(e service.PasswordEntry) {
	b.renderProxyButton(e, true)
}

func (b *vaultView) renderProxyButton(e service.PasswordEntry, compact bool) {
	ui.Dynamic(func() {
		p := boundProfile(b.browserConfig.Get(), e)
		if p == nil {
			ui.ButtonBase().Group().Style(
				line, s.Justify(s.Start), s.MaxWidth(s.Fill), s.Gap(6), s.Height(22), s.Padding(0, 6), s.MarginLeft(-6), s.Radius(6),
				s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted), s.Opacity(.88),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Accent), s.Opacity(1)), feedback,
			).Label(b.actionLabel("vaultProfile", e.Email)).Disabled(b.busy).OnClick(func() { b.edit(e) }).Children(func() {
				kit.Icon("globe", 12)
				ui.Text(b.T("vaultProfile")).Style(s.FontSize(11.5), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
			})
			return
		}
		mode := b.proxyModeLabel(p.ProxyMode)
		label, address, tip := mode, "", mode
		activeProxy := p.ProxyMode != model.BrowserProxyModeSystem
		if !b.mask.Get() {
			if proxy := b.proxyLabels.Get()[p.ID]; proxy.Name != "" {
				label, address = proxy.Name, proxy.Address
				tip = label + "\n" + mode + " · " + address
				activeProxy = true
			} else if p.ProxyMode == model.BrowserProxyModeCustom && p.CustomProxy != nil {
				label = net.JoinHostPort(p.CustomProxy.Host, strconv.Itoa(p.CustomProxy.Port))
				tip = label
				activeProxy = true
			}
		}
		dotColor := s.Palette.TextMuted.Alpha(.55)
		if activeProxy {
			dotColor = good
		}
		if compact {
			inline := label
			if address != "" {
				inline += " · " + address
			}
			ui.ButtonBase().Group().Label(b.actionLabel("vaultBrowserProxy", e.Email)).Tooltip(tip).Disabled(b.busy).OnClick(func() { b.proxyDialog(e, *p) }).
				Style(line, s.Justify(s.Start), s.Height(20), s.Padding(0, 5), s.MarginLeft(-5), s.Radius(6), s.Gap(5), s.Cursor(s.CursorPointer),
					s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), feedback).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Background(dotColor))
				ui.Text(inline).Style(s.SingleLine(true), s.FontSize(11), s.Font("monospace"), stretch)
			})
			return
		}
		ui.ButtonBase().Group().Label(b.actionLabel("vaultBrowserProxy", e.Email)).Tooltip(tip).Disabled(b.busy).OnClick(func() { b.proxyDialog(e, *p) }).
			Style(line, s.Padding(4, 7), s.MarginLeft(-7), s.Radius(8), s.Gap(7), s.Cursor(s.CursorPointer),
				s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Pressed(s.Background(s.Palette.SurfacePressed)), feedback).Children(func() {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(dotColor))
			ui.Column().Style(stretch, s.Gap(1)).Children(func() {
				ui.Text(label).Style(s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Width(s.Fill))
				if address != "" {
					ui.Text(address).Style(s.SingleLine(true), s.FontSize(10.5), s.Font("monospace"), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
				}
			})
			kit.Icon("chevron-down", 11).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(0), s.GroupHover(s.Opacity(.85)), feedback)
		})
	})
}

func (b *vaultView) proxyDialog(e service.PasswordEntry, p model.ManagedBrowserProfile) {
	b.touch()
	var save func()
	b.openDialog(sheetOptions{
		title: b.T("vaultBrowserProxy"), subtitle: b.email(e.Email), icon: "network", width: 490, footerBetween: true,
		footer: func(d *sheet) { b.trackingFooter(d, func() { save() }, false, nil) },
	}, func(d *sheet) {
		ui.Text(b.T("vaultProxyHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.45))
		mode := ui.NewSignal(model.NormalizeBrowserProxyMode(p.ProxyMode))
		opts := []string{model.BrowserProxyModeSystem, model.BrowserProxyModeGlobal, model.BrowserProxyModeAccount, model.BrowserProxyModeCustom}
		cp := model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocolHTTP}
		if p.CustomProxy != nil {
			cp = *p.CustomProxy
		}
		port := ""
		if cp.Port != 0 {
			port = strconv.Itoa(cp.Port)
		}
		host, num, proto := ui.NewSignal(cp.Host), ui.NewSignal(port), ui.NewSignal(cp.Protocol)
		selectHint := func(h model.LocalProxyHint) {
			mode.Set(model.BrowserProxyModeCustom)
			host.Set(h.Host)
			num.Set(strconv.Itoa(h.Port))
			proto.Set(h.Protocol)
			b.touch()
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				ui.Text(b.T("browserFormProxySectionModes")).Style(s.FontWeight(s.Medium), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				kit.DialogSelect(mode, opts, b.proxyModeLabel).Label(b.T("browserFormProxySectionModes")).Disabled(b.busy).OnChange(b.touch).Style(s.Width(s.Fill))
			})
			ui.Show(func() bool { return mode.Get() == model.BrowserProxyModeCustom }, func() {
				b.proxyFields(host, num, proto)
				ui.Text(b.T("browserProxyCustomHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(11),
			s.Background(vaultSurface(.36)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.42))).Children(func() {
			b.proxyCandidates(e.ID, mode, host, num, proto, selectHint)
			b.proxyHints(selectHint)
		})
		ui.Show(func() bool { return b.issue.Get() != "" }, b.issueBanner)
		save = func() {
			var custom *model.BrowserCustomProxy
			selection := mode.Peek()
			if selection == model.BrowserProxyModeCustom {
				n, err := strconv.Atoi(strings.TrimSpace(num.Peek()))
				if err != nil || !model.ValidTCPPort(n) {
					b.issue.Set(b.T("accountsProxyPortInvalid"))
					return
				}
				custom, err = model.NormalizeBrowserCustomProxy(&model.BrowserCustomProxy{Protocol: proto.Peek(), Host: host.Peek(), Port: n})
				if err != nil {
					b.issue.Set(b.T("accountsProxyHostInvalid"))
					return
				}
			}
			b.run(func() error {
				if err := service.DesktopSetPasswordProxy(b.Svc, b.Ctx, e, p, selection, custom); err != nil {
					return service.ErrBookProfile
				}
				return nil
			}, func() { d.close(); b.refreshAccounts(); b.Toast(b.T("vaultProxySaved")) })
		}
	})
}

func (b *vaultView) proxyFields(host, port, protocol *ui.Signal[string]) {
	ui.Dynamic(func() {
		private := b.mask.Get()
		ui.Row().Style(line, s.Gap(6)).Children(func() {
			kit.DialogSelect(protocol, []string{model.OutboundProxyProtocolHTTP, model.OutboundProxyProtocolSOCKS5}, strings.ToUpper).Style(s.Width(96)).Disabled(b.busy)
			ui.TextInput(host).Password(private).Label(b.T("browserProxyCustomHost")).Placeholder(b.T("browserProxyCustomHost")).OnChange(b.touch).Style(stretch, s.Height(34), s.Radius(9), s.Font("monospace"), s.FontSize(12)).Disabled(b.busy)
			ui.TextInput(port).Password(private).Label(b.T("browserProxyCustomPort")).Placeholder(b.T("browserProxyCustomPort")).OnChange(b.touch).Style(s.Width(82), s.Height(34), s.Radius(9), s.Font("monospace"), s.FontSize(12)).Disabled(b.busy)
		})
	})
}

func (b *vaultView) proxyHints(choose func(model.LocalProxyHint)) {
	scope := b.Child()
	hints := ui.NewSignalFunc([]model.LocalProxyHint(nil), nil)
	var found []model.LocalProxyHint
	scope.Load("vault-proxies", func() error {
		found = service.DesktopPasswordProxyHints(b.Svc)
		return nil
	}, func(err error) {
		if err == nil {
			hints.Set(found)
		}
	})
	ui.Dynamic(func() {
		list := hints.Get()
		if len(list) == 0 {
			return
		}
		keys := []string{""}
		labels := map[string]string{"": b.T("browserFormProxySectionLocal")}
		for i, h := range list {
			k := strconv.Itoa(i)
			keys = append(keys, k)
			addr := net.JoinHostPort(h.Host, strconv.Itoa(h.Port))
			name := cmp.Or(h.Label, addr)
			if !strings.Contains(name, strconv.Itoa(h.Port)) {
				name += " · " + addr
			}
			if b.mask.Get() {
				name = fmt.Sprintf("%s #%d", strings.ToUpper(h.Protocol), i+1)
			}
			labels[k] = name
		}
		selected := ui.NewSignal("")
		kit.DialogSelect(selected, keys, func(k string) string { return labels[k] }).Label(labels[""]).Style(s.Width(s.Fill)).Disabled(b.busy).OnChange(func() {
			if i, err := strconv.Atoi(selected.Peek()); err == nil {
				choose(list[i])
				selected.Set("")
			}
		})
	})
}
