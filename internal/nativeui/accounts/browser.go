package accounts

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type browserChoice struct {
	selected *ui.Signal[string]
	options  *ui.Signal[*browserOptions]
}

type browserOptions struct {
	keys    []string
	labels  map[string]string
	targets map[string]model.BrowserLaunchTarget
	bound   bool
}

// 空选择保留后端的账号绑定 → 全局设置回退。显式 system_default 只用于临时覆盖或解除绑定。
func (b *browserChoice) target() *model.BrowserLaunchTarget {
	if options := b.options.Peek(); options != nil {
		if target, ok := options.targets[b.selected.Peek()]; ok {
			return &target
		}
	}
	return nil
}

func (d *sheet) browserPicker(e *entry, key string, locked func() bool, binding bool) *browserChoice {
	b := &browserChoice{selected: ui.NewSignal(""), options: ui.NewSignal[*browserOptions](nil)}
	scope := d.Child()
	var env model.BrowserEnvironmentSnapshot
	scope.Load("browsers", func() (err error) { env, err = scope.BrowserChoices(); return err }, func(err error) {
		if !d.current() {
			return
		}
		if err != nil {
			d.Error(err)
			return
		}
		b.options.Set(d.browserOptions(env, e, binding, d.Private))
	})
	kit.Toolbar(func() {
		ui.Text(d.T(key)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
		kit.DialogSelect(b.selected, func() []string {
			if o := b.options.Get(); o != nil {
				return o.keys
			}
			return nil
		}, func(k string) string {
			if o := b.options.Get(); o != nil {
				return o.labels[k]
			}
			return d.T("commonLoading")
		}).Style(stretch).Label(d.T(key)).Disabled(func() bool { return b.options.Get() == nil || locked() })
		kit.DialogQuietButton(d.T("browserAccountManageAllLink"), "", func() { d.close(); d.Navigate("browsers") }).Style(s.TextColor(kit.TitleColor)).Disabled(locked)
	})
	return b
}

func (d *page) browserOptions(env model.BrowserEnvironmentSnapshot, e *entry, binding, private bool) *browserOptions {
	o := &browserOptions{keys: []string{""}, labels: map[string]string{"": d.T("browserFollowGlobal")}, targets: map[string]model.BrowserLaunchTarget{}}
	var bound model.BrowserLaunchTarget
	if e != nil {
		bound, o.bound = env.AccountBindings[e.ID]
		if o.bound {
			o.labels[""] = d.T("browserQuickLinksFollowAccount", "email", d.Mask(e.Profile.Email))
		}
	}
	add := func(label string, target model.BrowserLaunchTarget) {
		k := strconv.Itoa(len(o.keys))
		o.keys = append(o.keys, k)
		o.labels[k] = label
		o.targets[k] = target
		if o.bound && bound == target && !bound.NeedsConfirmation {
			o.labels[""] = d.T("browserQuickLinksFollowAccount", "email", label)
		}
	}
	if binding {
		if o.bound {
			add(d.T("browserFollowGlobal"), model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault})
		}
	} else {
		add(d.T("browserSystemDefault"), model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault})
	}
	name := func(kind, raw, email string, index int) string {
		if !private {
			return oneLine(raw)
		}
		label := fmt.Sprintf("%s #%d", d.T(kind), index+1)
		if model.IsValidAccountEmail(email) {
			label += " · " + kit.MaskEmail(strings.TrimSpace(email))
		}
		return label
	}
	for i, p := range env.ManagedProfiles {
		if !p.BrowserAvailable || p.NeedsBrowser {
			continue
		}
		add(name("browserTabManaged", p.BrowserName+" · "+p.Name, p.DetectedEmail, i), model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: p.ID})
	}
	for i, p := range env.SystemProfiles {
		add(name("browserTabSystem", p.BrowserName+" · "+p.DisplayName, p.DetectedEmail, i), model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: p.BrowserID, ProfileDirectory: p.ProfileDirectory})
	}
	for i, b := range env.Browsers {
		if !b.Available {
			continue
		}
		mode := model.BrowserTargetSystemProfile
		if b.IsCustom {
			mode = model.BrowserTargetCustomBrowser
		}
		label := b.Name + " · " + d.T("browserTargetDefaultProfileHint")
		add(name("browserDialogTitle", label, "", i), model.BrowserLaunchTarget{Mode: mode, BrowserID: b.ID})
	}
	return o
}

func (v *page) binding(e *entry) {
	locked := func() bool { return v.Busy("binding") || v.Busy("browser-open") }
	var choice *browserChoice
	v.openDialog(sheetOptions{
		title:         v.T("browserDialogTitle"),
		subtitle:      v.Mask(e.Profile.Email),
		icon:          "globe",
		width:         520,
		footerBetween: true,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("browserActionOpen"), "external-link", func() {
				if choice != nil {
					d.openURL("", e.ID, choice.target())
				}
			}).Disabled(func() bool {
				return locked() || choice == nil || choice.options.Get() == nil || choice.options.Get().targets[choice.selected.Get()].Mode == model.BrowserTargetSystemDefault
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
				kit.DialogPrimaryButton(v.T("browserAccountActionSaveBind"), "check", func() {
					if choice == nil {
						return
					}
					target := choice.target()
					if target == nil {
						return
					}
					svc, id := v.Svc, e.ID
					save := func() {
						d.Do("binding", func() error { return svc.BindAccountBrowserProfile(id, *target) }, func() { d.saved(d.T("browserToastBound")) })
					}
					if choice.options.Peek().bound {
						v.Confirm(v.T("browserAccountActionSaveBind"), v.Mask(e.Profile.Email)+"\n"+choice.options.Peek().labels[choice.selected.Peek()], save)
					} else {
						save()
					}
				}).Disabled(func() bool { return locked() || choice == nil || choice.selected.Get() == "" })
			})
		},
	}, func(d *sheet) {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			choice = d.browserPicker(e, "browserQuickLinksEnvLabel", locked, true)
		})
		ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Start)).Children(func() {
			kit.Icon("info", 14).Style(s.TextColor(s.Palette.TextMuted), s.MarginTop(2))
			ui.Text(v.T("browserLoginWarningUnknown")).Style(stretch, s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (v *page) openURL(url, id string, target *model.BrowserLaunchTarget) {
	v.openThen(url, id, target, nil)
}

func (v *page) openThen(url, id string, target *model.BrowserLaunchTarget, opened func()) {
	svc := v.Svc
	failure := errors.New(v.T("browserToastActionFailed", "error", v.T("commonUnknownError")))
	var fallback bool
	v.Do("browser-open", func() error {
		var result model.ExternalURLOpenResult
		var err error
		if url == "" {
			result, err = svc.LaunchBrowserProfileSession(id, target, "")
		} else {
			result, err = svc.OpenExternalURLForAccount(url, id, target)
		}
		if err != nil || !result.Opened {
			return failure
		}
		fallback = result.UsedFallback
		return nil
	}, func() {
		v.loadBrowsers()
		if fallback {
			v.Toast(v.T("browserToastFallback", "reason", v.T("commonUnknown")))
		}
		if opened != nil {
			opened()
		}
	})
}

var shortcuts = []struct{ key, url string }{
	{"accountsQuickLinkProBenefits", "https://me.developers.google.com/benefits"},
	{"accountsQuickLinkCountryTerms", "https://policies.google.com/terms"},
	{"accountsQuickLinkCountryAssociation", "https://policies.google.com/country-association-form"},
	{"accountsQuickLinkLanguage", "https://myaccount.google.com/language"},
	{"accountsQuickLinkAgeVerification", "https://myaccount.google.com/age-verification"},
	{"accountsQuickLinkBirthday", "https://myaccount.google.com/birthday"},
	{"accountsQuickLinkGoogleOne", "https://one.google.com/settings"},
	{"accountsQuickLinkAllSubscriptions", "https://myaccount.google.com/subscriptions"},
	{"accountsQuickLinkPlaySubscriptions", "https://play.google.com/store/account/subscriptions"},
	{"accountsQuickLinkPaymentMethods", "https://payments.google.com/gp/w/home/paymentmethods"},
	{"accountsQuickLinkPaymentProfile", "https://payments.google.com/gp/w/home/settings"},
	{"accountsQuickLinkFamilyGroup", "https://myaccount.google.com/family"},
	{"accountsQuickLinkThirdPartyAccess", "https://myaccount.google.com/connections"},
	{"accountsQuickLinkTwoStepVerification", "https://myaccount.google.com/two-step-verification/authenticator"},
	{"accountsQuickLinkRecoveryEmail", "https://myaccount.google.com/recovery/email"},
	{"accountsQuickLinkDeviceActivity", "https://myaccount.google.com/device-activity"},
	{"accountsQuickLinkSecurityOverview", "https://myaccount.google.com/security"},
	{"accountsQuickLinkDeleteServices", "https://myaccount.google.com/deleteservices"},
}

func (v *page) links(e *entry) {
	id, sub := "", ""
	if e != nil {
		id, sub = e.ID, v.Mask(e.Profile.Email)
	}
	v.openDialog(sheetOptions{
		title:    v.T("accountsQuickLinksTitle"),
		subtitle: sub,
		icon:     "link-2",
		width:    620,
		footer:   func(d *sheet) { kit.DialogOutlineButton(v.T("commonClose"), "", d.close) },
	}, func(d *sheet) {
		busy := func() bool { return d.Busy("browser-open") }
		choice := d.browserPicker(e, "browserQuickLinksEnvLabel", busy, false)
		query := ui.NewSignal("")
		ui.SearchField(query).Placeholder(d.T("accountsQuickLinksSearchPlaceholder")).Style(s.Height(36), s.Radius(9), s.FontSize(13))
		ui.ScrollView().ScrollbarStyle(kit.DialogScrollbar).KeepScrollbars(true).Style(s.Height(320), s.PaddingRight(10), s.MinHeight(100)).Children(func() {
			ui.Dynamic(func() {
				matches := 0
				for _, link := range shortcuts {
					label, desc := d.T(link.key), d.T(link.key+"Desc")
					if !strings.Contains(norm(label+desc+link.url), norm(query.Get())) {
						continue
					}
					matches++
					ui.Row().Style(s.Width(s.Fill), s.MinHeight(64), s.Padding(10, 2), s.Align(s.Center), s.Gap(8),
						s.When(matches > 1, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45)))).Children(func() {
						ui.Column().Style(stretch, s.Gap(2)).Tooltip(link.url).Children(func() {
							ui.Text(label).Style(short, s.FontSize(14), s.FontWeight(s.Semibold)).TooltipTruncated()
							ui.Text(desc).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).TooltipTruncated()
						})
						kit.DialogQuietButton(d.T("commonCopy"), "copy", func() { d.copy(link.url, d.T("accountsQuickLinksCopied", "label", label)) })
						kit.DialogQuietButton(d.T("browserActionOpen"), "external-link", func() { d.openURL(link.url, id, choice.target()) }).Style(s.TextColor(kit.TitleColor), s.Background(s.Palette.Accent.Alpha(.08))).Disabled(busy)
					})
				}
				if matches == 0 {
					kit.Muted(d.T("accountsQuickLinksEmpty"))
				}
			})
		})
	})
}

type proxyAddress struct{ protocol, host, port string }

type proxyDraft struct {
	protocol, host, port, user, password *ui.Signal[string]
	authFor                              proxyAddress
}

func newProxyDraft(cfg model.AccountProxyConfig) *proxyDraft {
	port := ""
	if cfg.Port > 0 {
		port = strconv.Itoa(cfg.Port)
	}
	f := &proxyDraft{
		protocol: ui.NewSignal(cfg.Protocol), host: ui.NewSignal(cfg.Host), port: ui.NewSignal(port),
		user: ui.NewSignal(value(cfg.Username)), password: ui.NewSignal(value(cfg.Password)),
	}
	f.authFor = f.address()
	return f
}

func (f *proxyDraft) address() proxyAddress {
	return proxyAddress{f.protocol.Peek(), strings.TrimSpace(f.host.Peek()), strings.TrimSpace(f.port.Peek())}
}

// 认证只属于录入时的地址。无论协议、主机还是端口变化，都不能沿用另一端点的口令。
func (f *proxyDraft) addressChanged() {
	if current := f.address(); current != f.authFor {
		f.authFor = current
		f.user.Set("")
		f.password.Set("")
	}
}

func (f *proxyDraft) config() (*model.AccountProxyConfig, string) {
	// 程序写入和用户编辑触发不同的事件，测试连接和保存都重新检查一次。
	f.addressChanged()
	addr := f.authFor
	if addr.host == "" {
		return nil, "accountsProxyHostRequired"
	}
	if strings.ContainsAny(addr.host, "/@?#\\ \t\n\r") || strings.ContainsAny(addr.host, ":[]") && net.ParseIP(strings.Trim(addr.host, "[]")) == nil {
		return nil, "accountsProxyHostInvalid"
	}
	port, err := strconv.ParseUint(addr.port, 10, 16)
	if err != nil || !model.ValidTCPPort(int(port)) {
		return nil, "accountsProxyPortInvalid"
	}
	next := &model.AccountProxyConfig{Enabled: true, Protocol: addr.protocol, Host: addr.host, Port: int(port)}
	u, p := strings.TrimSpace(f.user.Peek()), f.password.Peek()
	if u != "" {
		next.Username, next.Password = &u, &p
	} else if p != "" {
		return nil, "settingsOutboundAuthUsername"
	}
	return next, ""
}

func (v *page) proxy(e *entry) {
	cfg := model.AccountProxyConfig{Protocol: model.OutboundProxyProtocolHTTP}
	if e.ProxyConfig != nil {
		cfg = *e.ProxyConfig
	}
	enabled := ui.NewSignal(cfg.Enabled)
	f := newProxyDraft(cfg)
	apply := func(d *sheet, test bool) {
		var next *model.AccountProxyConfig
		if enabled.Peek() {
			var reason string
			next, reason = f.config()
			if reason != "" {
				d.Toast(d.T(reason))
				return
			}
		}
		if test {
			if next != nil {
				d.testProxy(e.ID, *next)
			}
			return
		}
		svc, id := v.Svc, e.ID
		save := func() {
			failure := errors.New(d.T("settingsConfigSaveFailed", "error", d.T("commonUnknownError")))
			d.Do("proxy", func() error {
				if svc.UpdateAccountProxyConfig(id, next) != nil {
					return failure
				}
				return nil
			}, func() { d.saved(d.T("settingsConfigSaved")) })
		}
		if cfg.Enabled && next == nil {
			d.Confirm(d.T("accountsProxyInheritGlobal"), d.Mask(e.Profile.Email), save)
		} else {
			save()
		}
	}
	v.openDialog(sheetOptions{
		title:         v.T("accountsProxyConfigTitle"),
		subtitle:      v.Mask(e.Profile.Email),
		icon:          "network",
		width:         540,
		footerBetween: true,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(d.T("accountsProxyTestBtn"), "activity", func() { apply(d, true) }).Disabled(func() bool { return !enabled.Get() || d.Busy("proxy") })
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.DialogOutlineButton(d.T("commonCancel"), "", d.close)
				kit.DialogPrimaryButton(d.T("commonSave"), "save", func() { apply(d, false) }).Disabled(func() bool { return d.Busy("proxy") })
			})
		},
	}, func(d *sheet) {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			kit.Checkbox(enabled, d.T("accountsProxyCustomDedicated"))
			ui.Show(enabled, func() {
				ui.Row().Style(line).Children(func() {
					kit.DialogSelect(f.protocol, []string{model.OutboundProxyProtocolHTTP, model.OutboundProxyProtocolSOCKS5}, strings.ToUpper).Label(d.T("accountsProxyConfigTitle")).OnChange(f.addressChanged)
					ui.TextInput(f.host).Password(func() bool { return d.Private || strings.Contains(f.host.Get(), "@") }).OnChange(f.addressChanged).Placeholder(d.T("accountsProxyHost")).Label(d.T("accountsProxyHost")).Style(stretch)
					ui.TextInput(f.port).Password(d.Private).OnChange(f.addressChanged).Placeholder(d.T("accountsProxyPort")).Label(d.T("accountsProxyPort")).Style(s.Width(100))
				})
				ui.Row().Style(line).Children(func() {
					ui.TextInput(f.user).Password(true).Label(d.T("accountsProxyUsername")).Placeholder(d.T("accountsProxyUsername")).Style(stretch)
					ui.TextInput(f.password).Password(true).Label(d.T("accountsProxyPassword")).Placeholder(d.T("accountsProxyPassword")).Style(stretch)
				})
			}, func() { kit.Muted(d.T("accountsProxyInheritGlobalDesc")) })
		})
	})
}

func (d *sheet) testProxy(id string, cfg model.AccountProxyConfig) {
	svc, failed := d.Svc, errors.New(d.T("accountsProxyTestFailed", "reason", d.T("commonUnknownError")))
	var latency int64
	d.Do("proxy", func() error {
		res, err := svc.TestAccountProxy(id, cfg)
		if err != nil || res == nil || !res.Success || res.FellBackToDirect || res.Direct {
			return failed
		}
		latency = res.LatencyMs
		return nil
	}, func() { d.Toast(fmt.Sprintf("%s · %d ms", d.T("accountsProxyTestSuccess"), latency)) })
}
