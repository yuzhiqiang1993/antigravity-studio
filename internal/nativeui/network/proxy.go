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
	testing, verifying, stale      *ui.Signal[bool]
	test                           *ui.Signal[*model.OutboundProxyTestResult]
	verification                   *ui.Signal[*model.HostLaunchVerificationResult]
	testID, verifyID               int
}

func newProxyForm() *proxyForm {
	return &proxyForm{
		mode: ui.NewSignal(0), protocol: ui.NewSignal(0), host: ui.NewSignal(""), port: ui.NewSignal(""),
		username: ui.NewSignal(""), password: ui.NewSignal(""), fallback: ui.NewSignal(false), forward: ui.NewSignal(false),
		stale: ui.NewSignal(false), testing: ui.NewSignal(false), verifying: ui.NewSignal(false), test: ui.NewSignal[*model.OutboundProxyTestResult](nil),
		verification: ui.NewSignal[*model.HostLaunchVerificationResult](nil),
	}
}

func (f *proxyForm) reset(cfg model.OutboundProxyConfig) {
	f.stale.Set(false)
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

func (f *proxyForm) changed(saved model.OutboundProxyConfig) bool {
	cfg := f.draft()
	return !cfg.Equal(saved) || cfg.Auth == nil && f.password.Get() != ""
}

func (v *screen) proxyError() string {
	if v.proxy.stale.Get() {
		return "accountsRelayConfigStale"
	}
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
		selected := ui.NewSignal(f.mode.Peek())
		ui.Watch(f.mode.Get, func(mode, _ int) { selected.Set(mode) })
		bar := kit.Segmented(selected, join(v.T("settingsOutboundAuto"), v.T("settingsOutboundRecommended")),
			v.T("settingsOutboundDirect"), v.T("settingsOutboundSystem"), v.T("settingsOutboundManual"))
		bar.Label(v.T("settingsOutboundCardTitle")).Disabled(func() bool { return v.saving() || f.stale.Get() }).OnChange(func() {
			mode := selected.Peek()
			selected.Set(f.mode.Peek())
			v.selectMode(mode)
		}).Style(s.AlignSelf(s.Start), s.Wrap(true), s.MaxWidth(s.Fill))
		ui.Show(func() bool {
			mode := modes[f.mode.Get()]
			return mode == model.OutboundProxyModeManual || mode == model.OutboundProxyModeSystem
		}, func() {
			ui.Column().Style(cardEnter, s.Gap(6), s.PaddingY(2)).Children(func() {
				ui.Divider().Style(hairline)
				kit.CheckTile(f.fallback, "", v.T("settingsOutboundFallback"), v.T("settingsOutboundFallbackDescription")).Disabled(v.saving).OnChange(func() {
					f.clearTest()
					if modes[f.mode.Peek()] == model.OutboundProxyModeSystem {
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

func (v *screen) selectMode(mode int) {
	f, saved := v.proxy, v.saved.Peek()
	f.clearTest()
	if modes[mode] != model.OutboundProxyModeManual {
		// 确认之前保留原模式和草稿，不把手动地址和认证转发给系统代理。
		cfg := saved.proxy
		cfg.Mode = modes[mode]
		discard := modes[f.mode.Peek()] == model.OutboundProxyModeManual && f.changed(saved.proxy)
		if cfg.Mode != saved.proxy.Mode && cfg.Mode != model.OutboundProxyModeDirect {
			cfg.Auth = nil
		}
		v.commitProxy(cfg, discard)
		return
	}
	f.mode.Set(mode)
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
		if auth := v.saved.Peek().proxy.Auth; auth != nil && f.username.Peek() == auth.Username {
			f.username.Set("")
		}
		f.password.Set("")
		f.clearTest()
	}
	ui.Column().Style(tile, s.Gap(10), s.Padding(12), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) })).Children(func() {
		ui.Row().Style(kit.ToolbarStyle).Children(func() {
			bar := kit.Segmented(f.protocol, "HTTP", "SOCKS5")
			bar.Style(s.Padding(2), s.Radius(8), s.FontSize(11))
			for i := range protocols {
				bar.Choice(i).Style(s.Padding(2, 9), s.MinHeight(24), s.Radius(6))
			}
			bar.Label(v.T("settingsOutboundManual")).Disabled(v.saving).OnChange(addressChanged)
			ui.Row().Style(s.Basis(238), s.Grow(1), s.MaxWidth(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(f.host).Password(func() bool { return v.Private || sensitive.MatchString(f.host.Get()) }).
					OnPaste(func(value string) bool {
						if !sensitive.MatchString(value) {
							return false
						}
						v.Toast(v.T("accountsProxyHostInvalid"))
						return true
					}).Placeholder(v.T("settingsOutboundHost")).OnSubmit(v.saveProxy).OnChange(addressChanged).
					Label(v.T("settingsOutboundHost")).Disabled(v.saving).Style(field, s.Basis(0), s.Grow(1), s.When(func() bool {
					key := invalidProxy(f.draft(), v.saved.Get().port)
					return key == "accountsProxyHostRequired" || key == "accountsProxyHostInvalid"
				}, s.BorderColor(s.Palette.Danger)))
				ui.Text(":").Style(caption, s.NoShrink(true))
				ui.TextInput(f.port).Password(v.Private).Placeholder(v.T("settingsOutboundPort")).OnSubmit(v.saveProxy).OnChange(addressChanged).
					Label(v.T("settingsOutboundPort")).Disabled(v.saving).Style(field, s.Width(78), s.NoShrink(true), s.Font("monospace"), s.TextAlign(s.Center), s.When(func() bool {
					return !model.ValidTCPPort(parsePort(f.port.Get())) || v.proxyError() == "nodeCheckErrorPorts"
				}, s.BorderColor(s.Palette.Danger)))
			})
		})
		ui.Row().Style(kit.ToolbarStyle).Children(func() {
			ui.Text(v.T("settingsOutboundAuthTitle")).Style(caption, s.FontWeight(s.Medium))
			ui.Row().Style(s.Basis(238), s.Grow(1), s.MaxWidth(s.Fill), s.Gap(8)).Children(func() {
				for _, fval := range []struct {
					key   string
					value *ui.Signal[string]
				}{
					{"settingsOutboundAuthUsername", f.username}, {"settingsOutboundAuthPassword", f.password},
				} {
					ui.TextInput(fval.value).Password(true).Placeholder(v.T(fval.key)).OnSubmit(v.saveProxy).OnChange(func() {
						if fval.value == f.username {
							f.password.Set("")
						}
						f.clearTest()
					}).
						Label(v.T(fval.key)).Disabled(v.saving).Style(field, s.Grow(1), s.Basis(0), s.When(func() bool { return fval.value == f.username && v.proxyError() == fval.key }, s.BorderColor(s.Palette.Danger)))
				}
			})
		})
		ui.Row().Style(kit.ToolbarStyle, s.Justify(s.End)).Children(v.proxyActions)
	})
}

func (v *screen) proxyActions() {
	f := v.proxy
	dirty := func() bool { return f.changed(v.saved.Get().proxy) || f.stale.Get() }
	ui.Show(dirty, func() {
		ui.Text(v.T("themeWorkbenchUnsaved")).Style(hint, s.Grow(1), s.MinWidth(0), s.TextColor(kit.TitleColor))
	})
	reset := func() { f.reset(v.saved.Peek().proxy) }
	ui.Show(f.stale, func() {
		action("refresh-cw", v.T("commonReload"), outline, func() { v.ConfirmDiscard(v.T("accountsRelayConfigRefreshDraft"), reset) }).Disabled(v.saving)
	}, func() {
		action("rotate-ccw", v.T("commonReset"), plain, reset).Disabled(func() bool { return v.saving() || !dirty() })
	})
	ui.Dynamic(func() {
		label, icon := v.T("commonSave"), "check"
		if v.Busy(saveKey) {
			label, icon = v.T("commonSaving"), "loader-circle"
		}
		action(icon, label, filled, v.saveProxy).Style(s.Height(30)).Disabled(func() bool { return v.saving() || !dirty() || v.proxyError() != "" })
	})
}

func (v *screen) saveProxy() {
	if v.saving() || v.proxyError() != "" {
		return
	}
	cfg := v.proxy.draft()
	if cfg.Mode != model.OutboundProxyModeManual {
		v.proxy.reset(v.saved.Peek().proxy)
	}
	v.commitProxy(cfg, false)
}

func (v *screen) commitProxy(cfg model.OutboundProxyConfig, discard bool) {
	saved := v.saved.Peek()
	commit := func() {
		if !v.saved.Peek().proxy.Equal(saved.proxy) {
			v.Toast(v.T("accountsRelayConfigStale"))
			return
		}
		if v.saving() || invalidProxy(cfg, v.saved.Peek().port) != "" {
			return
		}
		if saved.proxy.Equal(cfg) {
			v.proxy.reset(saved.proxy)
			return
		}
		svc := v.Svc
		conflict := errors.New(v.T("accountsRelayConfigStale"))
		failed := errors.New(v.T("settingsOutboundProxySaveFailed", "error", v.T("commonUnknownError")))
		v.Do(saveKey, func() error {
			latest := svc.GetConfig()
			if !latest.OutboundProxy.Equal(saved.proxy) {
				v.Post(v.reload)
				return conflict
			}
			latest.OutboundProxy = cfg
			if err := svc.SaveConfig(latest); err != nil {
				if errors.Is(err, service.ErrConfigConflict) {
					v.Post(v.reload)
					return conflict
				}
				return failed
			}
			return nil
		}, func() {
			if discard {
				v.proxy.reset(cfg)
			}
			v.Toast(v.T("settingsOutboundProxySaved"))
			v.reload()
		})
	}
	message := v.routeDescription(cfg, saved.inspection)
	// 探测结果对应旧模式。切换前只能确定目标模式，尚不知道实际出口。
	if cfg.Mode != saved.proxy.Mode {
		switch cfg.Mode {
		case model.OutboundProxyModeSystem:
			message = v.T("settingsOutboundSystem")
		case model.OutboundProxyModeAuto:
			message = v.T("settingsOutboundAuto")
		}
	}
	if saved.proxy.Auth != nil && cfg.Auth == nil {
		if discard {
			message = v.T("providerDiscardConfirmTitle") + "\n" + message
		}
		v.ConfirmDanger(join(v.T("commonClear"), v.T("settingsOutboundAuthTitle")), message, v.T("commonClear"), commit)
	} else if discard {
		v.ConfirmDiscard(message, commit)
	} else if !saved.proxy.Equal(cfg) {
		commit()
	}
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
