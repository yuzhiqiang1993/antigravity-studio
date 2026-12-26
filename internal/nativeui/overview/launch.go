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
	title, body := "hostRestartConfirmTitle", "hostRestartConfirmMessage"
	if action == "terminate" {
		title, body = "hostKillConfirmTitle", "hostKillConfirmMessage"
	}
	name := hostName(k)
	d.Confirm(d.T(title, "hostName", name), d.T(body, "hostName", name), func() { d.control(k, action, false) })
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
	d.Confirm(d.T("hostLocalApiKeyConfirmTitle"), d.T("hostLocalApiKeyConfirmMessage", "hostName", name), func() {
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
	panel.Label(headline).Style(s.Width(580), s.Gap(12))
	kit.Heading(headline)
	if !localOnly && r.ErrorCategory != "account" {
		kind := r.ErrorKind
		if r.ErrorCategory == "catalog" {
			kind = model.UpstreamHealthCatalogIncomplete
		}
		d.healthIssue(kind, r.ObservedModelCount, r.ExpectedModelCount)
	}
	ui.Text(d.T(risk, "hostName", name, "count", count(r.ModelCount)))
	if r.LocalGeminiApiKeyActive && !localOnly {
		ui.Text(d.T("hostLaunchPreflightDescLocalKey", "hostName", name)).Style(s.TextColor(s.Palette.Warning))
	}
	closeDialog := func() { d.preflight.Set(nil) }
	kit.Toolbar(func() {
		if !localOnly {
			key, route := "hostLaunchPreflightGoNetwork", "network"
			if r.ErrorCategory == "account" {
				key, route = "hostLaunchPreflightGoAccounts", "accounts"
			}
			ui.Button(d.T(key)).OnClick(func() { closeDialog(); d.Navigate(route) })
		}
		if r.LocalGeminiApiKeyActive && k == model.HostTypeApp {
			key := "hostLocalApiKeyClearBtn"
			if localOnly {
				key = "hostLaunchPreflightClearAndLaunch"
			}
			ui.Button(d.T(key)).Disabled(d.checking).OnClick(func() {
				if localOnly {
					d.clearKey(k, check)
				} else {
					closeDialog()
					d.clearKey(k, nil)
				}
			})
		}
	})
	ui.Divider()
	kit.Toolbar(func() {
		ui.Button(d.T("commonCancel")).OnClick(closeDialog).Focus()
		kit.Spacer()
		ui.Button(d.T(force)).Disabled(d.checking).OnClick(func() { closeDialog(); d.control(k, check.action, true) })
		if !localOnly {
			ui.PrimaryButton(d.T("hostLaunchPreflightRetryAndLaunch")).Disabled(d.checking).OnClick(func() { closeDialog(); d.control(k, check.action, false) })
		}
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
	panel.Label(title).Style(s.Width(600), s.Gap(12))
	kit.Heading(title)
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
	ui.Text(d.T("settingsHostPathFieldLabel")).Style(strong)
	ui.TextInput(path).Password(func() bool { return d.Private || sensitive.MatchString(path.Get()) }).Placeholder(d.T("settingsHostPathStatusAuto")).OnSubmit(save).OnChange(validate).Label(d.T("settingsHostPathFieldLabel")).Disabled(busy)
	if state.detected != "" && !d.Private {
		kit.Toolbar(func() {
			ui.Text(d.display(state.detected)).Style(muted, s.Grow(1)).Tooltip(d.display(state.detected))
			ui.Button(d.T("settingsHostPathFillBtn")).Disabled(busy).OnClick(func() { path.Set(state.detected); validate() })
		})
	} else if state.detected == "" {
		kit.Muted(d.T("settingsHostPathNotDetected"))
	}
	ui.Dynamic(func() {
		if key := check.Get(); key != "" {
			kit.Muted(d.T(key))
		}
	})
	if !cli {
		ui.Text(d.T("settingsHostLaunchArgsLabel")).Style(strong)
		ui.TextInput(args).Password(func() bool { return d.Private || sensitive.MatchString(args.Get()) }).Placeholder(d.T("settingsHostLaunchArgsPlaceholder")).OnSubmit(save).Label(d.T("settingsHostLaunchArgsLabel")).Disabled(busy)
		kit.Muted(d.T("settingsHostLaunchArgsHelperDesc", "host", hostName(k)))
		d.launchPreview(state, path, args)
	}
	kit.Toolbar(func() {
		ui.Button(d.T("settingsHostLaunchReset")).Disabled(busy).OnClick(func() { path.Set(""); args.Set(""); check.Set("") })
		kit.Spacer()
		ui.Button(d.T("commonCancel")).OnClick(func() { d.editPath.Set(nil) })
		ui.PrimaryButton(d.T("commonSave")).Disabled(busy).OnClick(save)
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
