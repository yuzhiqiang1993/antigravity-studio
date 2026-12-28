package network

import (
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

var modes = []string{model.OutboundProxyModeAuto, model.OutboundProxyModeDirect, model.OutboundProxyModeSystem, model.OutboundProxyModeManual}
var protocols = []string{model.OutboundProxyProtocolHTTP, model.OutboundProxyProtocolSOCKS5}

const saveKey = "network.settings"

type proxyForm struct {
	mode, protocol                 *ui.Signal[int]
	host, port, username, password *ui.Signal[string]
	fallback, forward              *ui.Signal[bool]
	testing, verifying             *ui.Signal[bool]
	test                           *ui.Signal[*model.OutboundProxyTestResult]
	verification                   *ui.Signal[*model.HostLaunchVerificationResult]
	testID, verifyID               int
}

func newProxyForm() *proxyForm {
	return &proxyForm{
		mode: ui.NewSignal(0), protocol: ui.NewSignal(0), host: ui.NewSignal(""), port: ui.NewSignal(""),
		username: ui.NewSignal(""), password: ui.NewSignal(""), fallback: ui.NewSignal(false), forward: ui.NewSignal(false),
		testing: ui.NewSignal(false), verifying: ui.NewSignal(false), test: ui.NewSignal[*model.OutboundProxyTestResult](nil),
		verification: ui.NewSignal[*model.HostLaunchVerificationResult](nil),
	}
}

func (f *proxyForm) reset(cfg model.OutboundProxyConfig) {
	f.mode.Set(max(0, slices.Index(modes, cfg.Mode)))
	f.protocol.Set(max(0, slices.Index(protocols, cfg.Protocol)))
	f.host.Set(cfg.Host)
	f.port.Set("")
	if cfg.Port != 0 {
		f.port.Set(strconv.Itoa(cfg.Port))
	}
	f.fallback.Set(cfg.FallbackToDirect)
	f.username.Set("")
	f.password.Set("")
	if cfg.Auth != nil {
		f.username.Set(cfg.Auth.Username)
		f.password.Set(cfg.Auth.Password)
	}
	f.clearTest()
}

func (f *proxyForm) draft() model.OutboundProxyConfig {
	cfg := model.OutboundProxyConfig{Mode: modes[f.mode.Get()], Protocol: protocols[f.protocol.Get()],
		Host: strings.TrimSpace(f.host.Get()), Port: parsePort(f.port.Get()), FallbackToDirect: f.fallback.Get()}
	if name := strings.TrimSpace(f.username.Get()); name != "" {
		cfg.Auth = &model.ProxyAuth{Username: name, Password: f.password.Get()}
	}
	return cfg
}

func parsePort(text string) int {
	n, err := strconv.ParseUint(strings.TrimSpace(text), 10, 16)
	if err != nil {
		return 0
	}
	return int(n)
}

func invalidProxy(cfg model.OutboundProxyConfig, gateway int) string {
	if cfg.Mode != model.OutboundProxyModeManual {
		return ""
	}
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return "accountsProxyHostRequired"
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if strings.ContainsAny(host, "@/?#\\ \t\n\r") || (ip == nil && strings.ContainsAny(host, ":[]")) {
		return "accountsProxyHostInvalid"
	}
	if !model.ValidTCPPort(cfg.Port) {
		return "accountsProxyPortInvalid"
	}
	if cfg.Port == gateway && (ip.IsLoopback() || ip.IsUnspecified() || strings.EqualFold(strings.TrimSuffix(host, "."), "localhost")) {
		return "nodeCheckErrorPorts"
	}
	return ""
}

func (v *screen) proxyError() string {
	cfg := v.proxy.draft()
	if cfg.Mode == model.OutboundProxyModeManual && cfg.Auth == nil && v.proxy.password.Get() != "" {
		return "settingsOutboundAuthUsername"
	}
	return invalidProxy(cfg, v.saved.Get().port)
}

func (v *screen) saving() bool { return v.Busy(saveKey) || v.Busy("network.restart") }

func (v *screen) proxyCard() {
	f := v.proxy
	v.BindSpotlight(panel("globe", v.T("settingsOutboundCardTitle"), 15, nil, func() {
		bar := kit.Segmented(f.mode, join(v.T("settingsOutboundAuto"), v.T("settingsOutboundRecommended")),
			v.T("settingsOutboundDirect"), v.T("settingsOutboundSystem"), v.T("settingsOutboundManual"))
		bar.Label(v.T("settingsOutboundCardTitle")).Disabled(v.saving).OnChange(v.selectMode).Style(s.AlignSelf(s.Start), s.Wrap(true), s.MaxWidth(s.Fill))
		ui.Show(func() bool {
			mode := modes[f.mode.Get()]
			return mode == model.OutboundProxyModeManual || mode == model.OutboundProxyModeSystem
		}, func() {
			ui.Column().Style(cardEnter, s.Gap(6), s.PaddingY(2)).Children(func() {
				ui.Divider().Style(hairline)
				kit.CheckTile(f.fallback, "", v.T("settingsOutboundFallback"), v.T("settingsOutboundFallbackDescription")).Disabled(v.saving).OnChange(func() {
					f.clearTest()
					if v.proxyError() == "" {
						v.saveProxy()
					}
				})
			})
		})
		ui.Show(func() bool { return modes[f.mode.Get()] == model.OutboundProxyModeManual }, func() {
			ui.Column().Style(cardEnter, s.PaddingY(4), s.Gap(8)).Children(v.manualProxy)
		})
		ui.Show(func() bool {
			return modes[f.mode.Get()] == model.OutboundProxyModeSystem && len(v.saved.Get().inspection.SystemProxies) == 0 && !f.fallback.Get()
		}, func() {
			ui.Text(v.T("settingsOutboundSystemUnavailable")).Style(caption, s.TextColor(s.Palette.Danger))
		})
		v.testBar()
		ui.Divider().Style(hairline, s.MarginY(4))
		v.hostSettings()
	}), "outbound", 16, true)
}

func setting(icon, label, help string, controls func()) ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(16), s.GapY(10), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Basis(200), s.Grow(1), s.Align(s.Center), s.Gap(12)).Children(func() {
			if icon != "" {
				kit.Icon(icon, 16).Style(s.TextColor(kit.TitleColor))
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.375))
				ui.Text(help).Style(caption, s.LineHeight(1.375), s.When(icon == "", s.FontSize(11)))
			})
		})
		ui.Row().Style(s.MarginLeft(s.AutoMargin), s.MaxWidth(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(controls)
	})
}

func (v *screen) selectMode() {
	f, saved := v.proxy, v.saved.Peek()
	f.clearTest()
	if modes[f.mode.Peek()] != model.OutboundProxyModeManual {
		// 切回自动、直连或系统时不把未提交的手动地址和认证写入配置。
		mode := f.mode.Peek()
		f.reset(saved.proxy)
		f.mode.Set(mode)
		// 服务会把 Auth 用于命中的系统或环境代理，禁止跨地址转发旧认证。
		if modes[mode] != saved.proxy.Mode && modes[mode] != model.OutboundProxyModeDirect {
			f.username.Set("")
			f.password.Set("")
		}
		v.saveProxy()
		return
	}
	if f.host.Peek() != "" || f.port.Peek() != "" || saved.proxy.Auth != nil {
		return
	}
	detected := saved.inspection.EnvironmentProxy
	if len(saved.inspection.SystemProxies) > 0 {
		detected = &saved.inspection.SystemProxies[0]
	}
	if detected == nil {
		return
	}
	f.protocol.Set(max(0, slices.Index(protocols, detected.Protocol)))
	f.host.Set(detected.Host)
	f.port.Set(strconv.Itoa(detected.Port))
}

func (v *screen) manualProxy() {
	f := v.proxy
	addressChanged := func() {
		// 不把保存过的认证静默带到另一个代理服务器。
		if auth := v.saved.Peek().proxy.Auth; auth != nil && f.username.Peek() == auth.Username && f.password.Peek() == auth.Password {
			f.username.Set("")
			f.password.Set("")
		}
		f.clearTest()
	}
	row := s.Of(tile, s.Wrap(true), s.Align(s.Center), s.Padding(8, 16), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) }))
	ui.Row().Style(row).Children(func() {
		bar := kit.Segmented(f.protocol, "HTTP", "SOCKS5")
		bar.Style(s.Padding(2), s.Radius(8), s.FontSize(11))
		for i := range protocols {
			bar.Choice(i).Style(s.Padding(2, 9), s.MinHeight(24), s.Radius(6))
		}
		bar.Label(v.T("settingsOutboundManual")).Disabled(v.saving).OnChange(func() {
			addressChanged()
			if v.saved.Peek().proxy.Mode == model.OutboundProxyModeManual && v.proxyError() == "" {
				v.saveProxy()
			}
		})
		ui.TextInput(f.host).Password(func() bool { return v.Private || sensitive.MatchString(f.host.Get()) }).
			OnPaste(func(value string) bool {
				if !sensitive.MatchString(value) {
					return false
				}
				v.Toast(v.T("accountsProxyHostInvalid"))
				return true
			}).Placeholder(v.T("settingsOutboundHost")).OnSubmit(v.saveProxy).OnChange(addressChanged).
			Label(v.T("settingsOutboundHost")).Disabled(v.saving).Style(field, s.Grow(1), s.Basis(120), s.MinWidth(120), s.When(func() bool {
			return invalidProxy(f.draft(), v.saved.Get().port) == "accountsProxyHostInvalid" || f.host.Get() == ""
		}, s.BorderColor(s.Palette.Danger)))
		ui.Text(":")
		ui.TextInput(f.port).Password(v.Private).Placeholder(v.T("settingsOutboundPort")).OnSubmit(v.saveProxy).OnChange(addressChanged).
			Label(v.T("settingsOutboundPort")).Disabled(v.saving).Style(field, s.Width(76), s.Font("monospace"), s.TextAlign(s.Center), s.When(func() bool { return !model.ValidTCPPort(parsePort(f.port.Get())) }, s.BorderColor(s.Palette.Danger)))
		unchanged := func() bool { return f.draft().Equal(v.saved.Get().proxy) }
		ui.Show(func() bool { return !unchanged() }, func() {
			action("rotate-ccw", v.T("commonReset"), outline, func() { f.reset(v.saved.Peek().proxy) }).Disabled(v.saving)
		})
		ui.Dynamic(func() {
			label, icon := v.T("commonSave"), ""
			if v.saving() {
				label, icon = v.T("commonSaving"), "loader-circle"
			}
			action(icon, label, filled, v.saveProxy).Style(s.Height(30), s.FontSize(11), s.Radius(6)).Disabled(func() bool { return v.saving() || unchanged() || v.proxyError() != "" })
		})
	})
	ui.Row().Style(row).Children(func() {
		ui.Text(v.T("settingsOutboundAuthTitle")).Style(hint, s.FontWeight(s.Semibold))
		for _, fval := range []struct {
			key   string
			value *ui.Signal[string]
		}{
			{"settingsOutboundAuthUsername", f.username}, {"settingsOutboundAuthPassword", f.password},
		} {
			ui.TextInput(fval.value).Password(true).Placeholder(v.T(fval.key)).OnSubmit(v.saveProxy).OnChange(f.clearTest).
				Label(v.T(fval.key)).Disabled(v.saving).Style(field, s.Grow(1), s.Basis(110))
		}
	})
}

func (v *screen) saveProxy() {
	saved, cfg := v.saved.Peek(), v.proxy.draft()
	if v.saving() || saved.proxy.Equal(cfg) || v.proxyError() != "" {
		return
	}
	if cfg.Mode != model.OutboundProxyModeManual {
		// 自动应用的切换先展示已生效配置，取消确认或写入失败时无需回滚。
		v.proxy.reset(saved.proxy)
	}
	commit := func() {
		svc := v.Svc
		conflict := errors.New(v.T("accountsRelayConfigStale"))
		failed := errors.New(v.T("settingsOutboundProxySaveFailed", "error", v.T("commonUnknownError")))
		v.Do(saveKey, func() error {
			latest := svc.GetConfig()
			if !latest.OutboundProxy.Equal(saved.proxy) {
				return conflict
			}
			latest.OutboundProxy = cfg
			if err := svc.SaveConfig(latest); err != nil {
				if errors.Is(err, service.ErrConfigConflict) {
					return conflict
				}
				return failed
			}
			return nil
		}, func() {
			v.Toast(v.T("settingsOutboundProxySaved"))
			v.reload()
		})
	}
	if saved.proxy.Auth != nil && cfg.Auth == nil {
		v.Confirm(join(v.T("commonClear"), v.T("settingsOutboundAuthTitle")), v.routeDescription(cfg, saved.inspection), commit)
		return
	}
	commit()
}

func (v *screen) endpoint(protocol, host string, port int) string {
	if v.Private || sensitive.MatchString(host) {
		return strings.ToUpper(protocol) + " •••"
	}
	return strings.ToUpper(protocol) + " " + net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

func (v *screen) routeDescription(cfg model.OutboundProxyConfig, info model.OutboundProxyInspection) string {
	suffix := v.T("settingsOutboundStrictSuffix")
	if cfg.FallbackToDirect {
		suffix = v.T("settingsOutboundFallbackEnabledSuffix")
	}
	switch cfg.Mode {
	case model.OutboundProxyModeDirect:
		return v.T("settingsOutboundDirectActiveDesc")
	case model.OutboundProxyModeSystem:
		if len(info.SystemProxies) == 0 {
			if cfg.FallbackToDirect {
				return v.T("settingsOutboundSystemMissingPrefix") + v.T("settingsOutboundSystemMissingFallbackSuffix")
			}
			return v.T("settingsOutboundSystemMissingPrefix") + v.T("settingsOutboundSystemMissingBlockedSuffix")
		}
		e := info.SystemProxies[0]
		return v.T("settingsOutboundSystemActivePrefix") + " " + v.endpoint(e.Protocol, e.Host, e.Port) + suffix
	case model.OutboundProxyModeManual:
		return v.T("settingsOutboundManualActivePrefix") + v.endpoint(cfg.Protocol, cfg.Host, cfg.Port) + suffix
	default:
		if len(info.EffectiveProxies) == 0 {
			return v.T("settingsOutboundAutoActiveNoProxyDesc")
		}
		e := info.EffectiveProxies[0]
		return v.T("settingsOutboundAutoActiveWithProxyDesc", "proxy", v.endpoint(e.Protocol, e.Host, e.Port))
	}
}
