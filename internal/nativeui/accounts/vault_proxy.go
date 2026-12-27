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
		if err == nil && b.browserConfig.Peek() == cfg && !b.mask.Peek() && b.window.WindowActive().Peek() {
			b.proxyLabels.Set(labels)
		}
	})
}

func (b *vaultView) proxyButton(e service.PasswordEntry) {
	ui.Dynamic(func() {
		p := boundProfile(b.browserConfig.Get(), e)
		if p == nil {
			ui.ButtonBase().Style(s.MaxWidth(s.Fill), s.Gap(4), s.Height(24), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Accent))).Label(b.actionLabel("vaultProfile", e.Email)).Disabled(b.busy).OnClick(func() { b.edit(e) }).Children(func() {
				kit.Icon("globe", 12)
				ui.Text(b.T("vaultProfile")).Style(s.FontSize(11), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
			})
			return
		}
		mode := b.proxyModeLabel(p.ProxyMode)
		label, address, tip := mode, "", mode
		if !b.mask.Get() && b.window.WindowActive().Get() {
			if proxy := b.proxyLabels.Get()[p.ID]; proxy.Name != "" {
				label, address = proxy.Name, proxy.Address
				tip = label + "\n" + mode + " · " + address
			} else if p.ProxyMode == model.BrowserProxyModeCustom && p.CustomProxy != nil {
				label = net.JoinHostPort(p.CustomProxy.Host, strconv.Itoa(p.CustomProxy.Port))
				tip = label
			}
		}
		ui.ButtonBase().Label(b.actionLabel("vaultBrowserProxy", e.Email)).Tooltip(tip).Disabled(b.busy).OnClick(func() { b.proxyDialog(e, *p) }).
			Style(line, s.Height(25), s.When(address != "", s.Height(42)), s.Radius(7), s.Gap(5), s.Padding(0, 7), s.Cursor(s.CursorPointer),
				kit.StatusTone(good), s.Hover(s.Background(good.Alpha(.16))), feedback).Children(func() {
			kit.Icon("network", 12)
			ui.Column().Style(stretch, s.Gap(2)).Children(func() {
				ui.Text(label).Style(s.SingleLine(true), s.FontSize(11), s.FontWeight(s.Semibold), s.Width(s.Fill))
				if address != "" {
					ui.Text(address).Style(s.SingleLine(true), s.FontSize(10), s.Font("monospace"), s.Opacity(.82), s.Width(s.Fill))
				}
			})
			kit.Icon("chevron-down", 11)
		})
	})
}

func (b *vaultView) proxyDialog(e service.PasswordEntry, p model.ManagedBrowserProfile) {
	b.touch()
	b.openDialog(sheetOptions{title: b.T("vaultBrowserProxy"), subtitle: b.email(e.Email), icon: "network", width: 480}, func(d *sheet) {
		ui.Text(b.T("vaultProxyHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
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
		ui.SelectNamed(mode, opts, b.proxyModeLabel).Label(b.T("browserFormProxySectionModes")).Disabled(b.busy).OnChange(b.touch).Style(s.Width(s.Fill))
		b.proxyCandidates(e.ID, mode, host, num, proto, selectHint)
		b.proxyHints(selectHint)
		ui.Show(func() bool { return mode.Get() == model.BrowserProxyModeCustom }, func() {
			b.proxyFields(host, num, proto)
			kit.Muted(b.T("browserProxyCustomHint"))
		})
		save := func() {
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
		b.trackingFooter(d, save, false, nil)
	})
}

func (b *vaultView) proxyFields(host, port, protocol *ui.Signal[string]) {
	ui.Dynamic(func() {
		private := b.mask.Get() || !b.window.WindowActive().Get()
		ui.Row().Style(line).Children(func() {
			ui.SelectNamed(protocol, []string{model.OutboundProxyProtocolHTTP, model.OutboundProxyProtocolSOCKS5}, strings.ToUpper).Disabled(b.busy)
			ui.TextInput(host).Password(private).Label(b.T("browserProxyCustomHost")).Placeholder(b.T("browserProxyCustomHost")).OnChange(b.touch).Style(stretch).Disabled(b.busy)
			ui.TextInput(port).Password(private).Label(b.T("browserProxyCustomPort")).Placeholder(b.T("browserProxyCustomPort")).OnChange(b.touch).Style(s.Width(86)).Disabled(b.busy)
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
			if b.mask.Get() || !b.window.WindowActive().Get() {
				name = fmt.Sprintf("%s #%d", strings.ToUpper(h.Protocol), i+1)
			}
			labels[k] = name
		}
		selected := ui.NewSignal("")
		ui.SelectNamed(selected, keys, func(k string) string { return labels[k] }).Label(labels[""]).Style(s.Width(s.Fill)).Disabled(b.busy).OnChange(func() {
			if i, err := strconv.Atoi(selected.Peek()); err == nil {
				choose(list[i])
				selected.Set("")
			}
		})
	})
}
