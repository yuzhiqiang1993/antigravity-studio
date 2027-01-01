package overview

import (
	"errors"
	"maps"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type launchCheck struct {
	key, action string
	result      model.HostLaunchPreflightResult
}

func (d *dashboard) confirmProcess(k, action string) {
	name := hostName(k)
	run := func() { d.control(k, action, false) }
	if action == "terminate" {
		title := d.T("hostKillConfirmTitle", "hostName", name)
		d.ConfirmDanger(title, d.T("hostKillConfirmMessage", "hostName", name), title, run)
		return
	}
	d.Confirm(d.T("hostRestartConfirmTitle", "hostName", name), d.T("hostRestartConfirmMessage", "hostName", name), run)
}

func (d *dashboard) control(k, action string, direct bool) {
	svc, ctx := d.Svc, d.Ctx
	var check model.HostLaunchPreflightResult
	var result *model.HostControlResult
	d.Do("host", func() error {
		if action != "terminate" && !direct {
			check = svc.PrepareHostLaunch(k)
			if check.Status != model.HostLaunchPreflightSkipped && check.Status != model.HostLaunchPreflightOK {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var err error
		result, err = svc.ControlHostProcess(k, action)
		return safeError(err)
	}, func() {
		d.loadOverview()
		if action != "terminate" {
			d.loadCatalog()
		}
		if check.Status == model.HostLaunchPreflightFailed || check.Status == model.HostLaunchPreflightWarning {
			d.preflight.Set(&launchCheck{k, action, check})
			return
		}
		if result == nil || !result.Success {
			msg := d.T("commonUnknownError")
			if result != nil && result.Message != "" {
				msg = d.display(result.Message)
			}
			d.Error(errors.New(d.T("hostActionFailed", "host", hostName(k), "error", msg)))
			return
		}
		key := "hostLaunchSuccess"
		if action == "terminate" {
			key = "hostStopSuccess"
		} else if action == "restart" {
			key = "hostRestartSuccess"
		}
		d.Toast(d.T(key, "hostName", hostName(k)))
		d.loadCDP()
	})
}

func (d *dashboard) clearKey(k string, resume *launchCheck) {
	name, svc := hostName(k), d.Svc
	d.ConfirmDanger(d.T("hostLocalApiKeyConfirmTitle"), d.T("hostLocalApiKeyConfirmMessage", "hostName", name), d.T("hostLocalApiKeyClearBtn"), func() {
		var hosts []model.HostDetailedStatus
		d.Do("host", func() error {
			if err := svc.ClearHostLocalGeminiApiKey(k); err != nil {
				return safeError(err)
			}
			hosts = svc.RefreshHosts()
			return nil
		}, func() {
			d.setHosts(hosts)
			h, ok := d.hosts.Peek()[k]
			if !ok {
				d.Error(errors.New(d.T("hostLocalApiKeyClearedRefreshFailed", "hostName", name, "error", d.T("commonUnknownError"))))
				return
			}
			if h.LocalGeminiApiKeyActive {
				d.Error(errors.New(d.T("hostLaunchPreflightHeadlineLocalKey")))
				return
			}
			key := "hostLocalApiKeyClearedNotice"
			if h.IsRunning {
				key = "hostLocalApiKeyClearedRestartNotice"
			}
			d.Toast(d.T(key, "hostName", name))
			if resume != nil && d.preflight.Peek() == resume {
				d.preflight.Set(nil)
				d.control(k, resume.action, false)
			}
		})
	})
}

func (d *dashboard) preflightDialog(check *launchCheck, panel ui.Element) {
	r, k := check.result, check.key
	localOnly := r.Status == model.HostLaunchPreflightWarning && r.LocalGeminiApiKeyActive
	title, risk, force := "hostLaunchPreflightTitleNode", "hostLaunchPreflightRiskNoCache", "hostLaunchPreflightForceNoCache"
	if r.HasCachedCatalog {
		risk, force = "hostLaunchPreflightRiskWithCache", "hostLaunchPreflightForceWithCache"
	}
	switch {
	case localOnly:
		title, risk, force = "hostLaunchPreflightTitleLocalKey", "hostLaunchPreflightDescLocalKey", "hostLaunchPreflightForceLocalKey"
	case r.ErrorCategory == "account":
		title, risk = "hostLaunchPreflightTitleAccount", "hostLaunchPreflightRiskAccount"
	case r.ErrorCategory == "catalog" || r.ErrorKind == model.UpstreamHealthCatalogIncomplete:
		title = "hostLaunchPreflightTitleCatalog"
	}
	name := hostName(k)
	headline := d.T(title, "hostName", name)
	closeDialog := func() { d.preflight.Set(nil) }
	kit.DialogScaffold(panel, kit.DialogSpec{
		Title:         headline,
		Icon:          "triangle-alert",
		IconColor:     s.Palette.Warning,
		Width:         580,
		CloseLabel:    d.T("commonClose"),
		OnClose:       closeDialog,
		FooterBetween: true,
	}, func() {
		if !localOnly && r.ErrorCategory != "account" {
			kind := r.ErrorKind
			if r.ErrorCategory == "catalog" {
				kind = model.UpstreamHealthCatalogIncomplete
			}
			ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
				d.healthIssue(kind, r.ObservedModelCount, r.ExpectedModelCount)
			})
		}
		ui.Column().Style(kit.DialogBannerStyle(s.Palette.Warning)).Children(func() {
			ui.Text(d.T(risk, "hostName", name, "count", count(r.ModelCount))).Style(s.FontSize(12.5), s.LineHeight(1.55))
			if r.LocalGeminiApiKeyActive && !localOnly {
				ui.Text(d.T("hostLaunchPreflightDescLocalKey", "hostName", name)).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
			}
		})
		kit.Toolbar(func() {
			if !localOnly {
				key, route := "hostLaunchPreflightGoNetwork", "network"
				if r.ErrorCategory == "account" {
					key, route = "hostLaunchPreflightGoAccounts", "accounts"
				}
				kit.DialogOutlineButton(d.T(key), "arrow-up-right", func() { closeDialog(); d.Navigate(route) })
			}
			if r.LocalGeminiApiKeyActive && k == model.HostTypeApp {
				key := "hostLocalApiKeyClearBtn"
				if localOnly {
					key = "hostLaunchPreflightClearAndLaunch"
				}
				kit.DialogOutlineButton(d.T(key), "eraser", func() {
					if localOnly {
						d.clearKey(k, check)
					} else {
						closeDialog()
						d.clearKey(k, nil)
					}
				}).Disabled(d.checking)
			}
		})
	}, func() {
		kit.DialogOutlineButton(d.T("commonCancel"), "", closeDialog).Focus()
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.End)).Children(func() {
			kit.DialogOutlineButton(d.T(force), "", func() { closeDialog(); d.control(k, check.action, true) }).Disabled(d.checking)
			if !localOnly {
				kit.DialogPrimaryButton(d.T("hostLaunchPreflightRetryAndLaunch"), "refresh-cw", func() { closeDialog(); d.control(k, check.action, false) }).Disabled(d.checking)
			}
		})
	})
}

type pathSettings struct{ key, path, args, detected string }

func (d *dashboard) configure(h model.HostDetailedStatus) {
	svc := d.Svc
	state := &pathSettings{key: h.Type, detected: h.InstallPath}
	d.Load("configPath", func() error {
		cfg := svc.GetConfig()
		state.path = hostSetting(cfg.CustomHostPaths, h.Type)
		state.args = hostSetting(cfg.CustomHostLaunchArgs, h.Type)
		return nil
	}, func(err error) {
		if err != nil {
			d.Error(safeError(err))
			return
		}
		d.editPath.Set(state)
	})
}

func (d *dashboard) pathDialog(state *pathSettings, panel ui.Element) {
	k := state.key
	cli := k == model.HostTypeCLI
	titleKey := "settingsHostLaunchDialogTitle"
	if cli {
		titleKey = "settingsHostPathDialogTitle"
	}
	title := d.T(titleKey, "host", hostName(k))
	path, args := ui.NewSignal(state.path), ui.NewSignal(state.args)
	busy := func() bool { return d.Busy("host") }
	check := ui.NewSignal("")
	validate := func() {
		value, svc := strings.TrimSpace(path.Peek()), d.Svc
		check.Set("")
		if value == "" {
			return
		}
		var ok bool
		d.Load("pathExists", func() error { ok = svc.HostPathExists(value); return nil }, func(err error) {
			if d.editPath.Peek() != state || strings.TrimSpace(path.Peek()) != value {
				return
			}
			key := "settingsHostPathInvalid"
			if err == nil && ok {
				key = "settingsHostPathValid"
			}
			check.Set(key)
		})
	}
	save := func() { d.savePath(state, strings.TrimSpace(path.Peek()), strings.TrimSpace(args.Peek())) }
	closeDialog := func() { d.editPath.Set(nil) }
	kit.DialogScaffold(panel, kit.DialogSpec{
		Title:         title,
		Icon:          "terminal",
		Width:         600,
		CloseLabel:    d.T("commonClose"),
		OnClose:       closeDialog,
		FooterBetween: true,
	}, func() {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.Text(d.T("settingsHostPathFieldLabel")).Style(strong)
			ui.TextInput(path).Password(func() bool { return d.Private || isSensitive(path.Get()) }).Placeholder(d.T("settingsHostPathStatusAuto")).OnSubmit(save).OnChange(validate).Label(d.T("settingsHostPathFieldLabel")).Disabled(busy)
			if state.detected != "" && !d.Private {
				kit.Toolbar(func() {
					ui.Text(d.display(state.detected)).Style(muted, s.Grow(1)).Tooltip(d.display(state.detected))
					kit.DialogOutlineButton(d.T("settingsHostPathFillBtn"), "", func() { path.Set(state.detected); validate() }).Style(s.Height(28), s.Padding(0, 10), s.FontSize(11.5)).Disabled(busy)
				})
			} else if state.detected == "" {
				kit.Muted(d.T("settingsHostPathNotDetected"))
			}
			ui.Dynamic(func() {
				if key := check.Get(); key != "" {
					kit.Muted(d.T(key))
				}
			})
		})
		if !cli {
			ui.Column().Style(kit.DialogCardStyle).Children(func() {
				ui.Text(d.T("settingsHostLaunchArgsLabel")).Style(strong)
				ui.TextInput(args).Password(func() bool { return d.Private || isSensitive(args.Get()) }).Placeholder(d.T("settingsHostLaunchArgsPlaceholder")).OnSubmit(save).Label(d.T("settingsHostLaunchArgsLabel")).Disabled(busy)
				kit.Muted(d.T("settingsHostLaunchArgsHelperDesc", "host", hostName(k)))
				d.launchPreview(state, path, args)
			})
		}
	}, func() {
		kit.DialogQuietButton(d.T("settingsHostLaunchReset"), "rotate-ccw", func() { path.Set(""); args.Set(""); check.Set("") }).Disabled(busy)
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.End)).Children(func() {
			kit.DialogOutlineButton(d.T("commonCancel"), "", closeDialog)
			kit.DialogPrimaryButton(d.T("commonSave"), "save", save).Disabled(busy)
		})
	})
}

func updateSetting(src map[string]string, k, value string) map[string]string {
	next := maps.Clone(src)
	if next == nil {
		next = make(map[string]string)
	}
	if k == model.HostTypeExtension {
		delete(next, model.HostTypeVSCode)
	}
	if value == "" {
		delete(next, k)
	} else {
		next[k] = value
	}
	return next
}

func (d *dashboard) savePath(state *pathSettings, path, args string) {
	svc, k := d.Svc, state.key
	if k != model.HostTypeCLI {
		if _, err := model.ParseHostLaunchArgs(args); err != nil {
			if strings.Contains(err.Error(), "quote") {
				err = errors.New(d.T("settingsHostLaunchArgsUnclosedQuote"))
			}
			d.Error(safeError(err))
			return
		}
	}
	invalid := errors.New(d.T("settingsHostPathInvalid"))
	d.Do("host", func() error {
		if path != "" && !svc.HostPathExists(path) {
			return invalid
		}
		cfg := svc.GetConfig()
		if hostSetting(cfg.CustomHostPaths, k) != state.path || hostSetting(cfg.CustomHostLaunchArgs, k) != state.args {
			return service.ErrConfigConflict
		}
		cfg.CustomHostPaths = updateSetting(cfg.CustomHostPaths, k, path)
		if k != model.HostTypeCLI {
			cfg.CustomHostLaunchArgs = updateSetting(cfg.CustomHostLaunchArgs, k, args)
		}
		if err := svc.SaveConfig(cfg); err != nil {
			return safeError(err)
		}
		svc.RefreshHosts()
		return nil
	}, func() {
		if d.editPath.Peek() == state {
			d.editPath.Set(nil)
		}
		d.Toast(d.T("overviewHostPathUpdated"))
		d.loadOverview()
	})
}
