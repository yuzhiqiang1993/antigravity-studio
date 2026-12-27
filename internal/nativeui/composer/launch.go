package composer

import (
	"cmp"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func launchFields(cfg model.AppConfig, host string) (string, string) {
	path, args := cfg.CustomHostPaths[host], cfg.CustomHostLaunchArgs[host]
	if host == model.HostTypeCLI {
		args = ""
	}
	if host == model.HostTypeExtension {
		path = cmp.Or(path, cfg.CustomHostPaths[model.HostTypeVSCode])
		args = cmp.Or(args, cfg.CustomHostLaunchArgs[model.HostTypeVSCode])
	}
	return path, args
}

func (c *controller) pathSummary(i int, prefs *preferences) (string, string) {
	if c.Private {
		return c.T("privacyModeOn"), c.T("privacyModeOn")
	}
	var parts []string
	if prefs.paths[i] != "" {
		parts = append(parts, prefs.paths[i])
	}
	if prefs.args[i] != "" {
		parts = append(parts, c.T("settingsHostLaunchArgsTooltipPrefix")+": "+prefs.args[i])
	}
	if len(parts) == 0 {
		parts = append(parts, c.T("settingsHostPathPlaceholder"))
	}
	return parts[0], strings.Join(parts, " · ")
}

func (c *controller) pathButton(i int, prefs *preferences) {
	mode := c.T("settingsHostPathStatusAuto")
	if prefs.custom[i] {
		mode = c.T("settingsHostPathStatusCustom")
	}
	_, tip := c.pathSummary(i, prefs)
	label := c.T("composerHudClientPathBtn") + " · " + mode
	btn := ui.ButtonBase().Label(label).Style(outlined, s.MaxWidth(s.Fill), s.NoShrink(false), s.FontWeight(s.Medium), s.Background(low), s.TextColor(secondary)).
		Disabled(func() bool { return c.saving() || c.hostBusy() || c.Private }).OnClick(func() { c.dialog.Set(clients[i]) })
	tooltip(btn, func() string { return tip })
	if prefs.custom[i] {
		btn.Style(s.Dynamic(activeStyle))
	}
	btn.Children(func() {
		kit.Icon("folder-cog", 12).Style(s.Opacity(.8))
		ui.Text(label).Style(s.SingleLine(true))
		kit.Icon("chevron-right", 11).Style(s.Opacity(.6))
	})
}

type launchForm struct {
	path, args, detected string
}

func (c *controller) hostDialog(panel ui.Element, host string) {
	name := model.HostDisplayName(host)
	title, subtitle := "settingsHostLaunchDialogTitle", "settingsHostLaunchDialogSubtitle"
	if host == model.HostTypeCLI {
		title, subtitle = "settingsHostPathDialogTitle", "settingsHostPathDialogSubtitle"
		panel.Style(s.MaxHeight(430))
	}
	c.dialogTitle(panel, c.T(title, "host", name), c.T(subtitle, "host", name))
	if c.Private {
		kit.Muted(c.T("privacyModeOn"))
		ui.Button(c.T("commonClose")).OnClick(c.dismiss)
		return
	}
	svc := c.Svc
	loaded := ui.NewSignal[*launchForm](nil)
	var form launchForm
	c.Load("composer.launch", func() error {
		form.path, form.args = launchFields(svc.GetConfig(), host)
		for _, h := range svc.GetHosts() {
			if model.NormalizeCoreHostType(h.Type) == host {
				form.detected = h.InstallPath
				break
			}
		}
		return nil
	}, func(err error) {
		if err != nil {
			c.Error(safeError(err))
			return
		}
		if c.dialog.Peek() != host {
			return
		}
		if sensitive.MatchString(form.path) || sensitive.MatchString(form.detected) {
			c.dismiss()
			c.Toast(c.T("commonHideSecret"))
			return
		}
		loaded.Set(&form)
	})
	ui.Dynamic(func() {
		data := loaded.Get()
		if data == nil {
			kit.Muted(c.T("commonLoading"))
			ui.Button(c.T("commonClose")).OnClick(c.dismiss)
			return
		}
		c.launchEditor(host, *data)
	})
}

func (c *controller) launchEditor(host string, form launchForm) {
	path := ui.NewSignal(form.path)
	initialArgs := form.args
	keepArgs := ui.NewSignal(sensitive.MatchString(initialArgs))
	if keepArgs.Peek() {
		initialArgs = ""
	}
	args := ui.NewSignal(initialArgs)
	dirty := func() bool {
		return strings.TrimSpace(path.Get()) != form.path || !keepArgs.Get() && strings.TrimSpace(args.Get()) != form.args
	}
	resetTitle := c.T("settingsHostLaunchReset")
	if host == model.HostTypeCLI {
		resetTitle = c.T("settingsHostPathClear")
	}
	reset := func() { path.Set(""); args.Set(""); keepArgs.Set(false) }
	valid := ui.NewSignal(false)
	checking := ui.NewSignal(false)
	c.validatePath(path, valid, checking)
	disabled := func() bool {
		if checking.Get() || !valid.Get() || sensitive.MatchString(path.Get()) || c.argsError(args.Get()) != "" || c.Busy("composer.verify") {
			return true
		}
		return !dirty()
	}
	save := func() {
		if c.saving() || disabled() {
			return
		}
		nextPath, nextArgs := strings.TrimSpace(path.Peek()), strings.TrimSpace(args.Peek())
		if keepArgs.Peek() {
			nextArgs = form.args
		}
		svc, stale := c.Svc, c.T("accountsRelayConfigStale")
		c.Confirm(c.T("commonSave"), model.HostDisplayName(host)+" · "+c.T("settingsHostLaunchCheckHostPath"), func() {
			c.Do(saveKey, func() error {
				cfg := svc.GetConfig()
				currentPath, currentArgs := launchFields(cfg, host)
				if currentPath != form.path || currentArgs != form.args {
					return errors.New(stale)
				}
				setLaunchFields(&cfg, host, nextPath, nextArgs)
				if err := svc.SaveConfig(cfg); err != nil {
					return safeError(err)
				}
				svc.RefreshHosts()
				return nil
			}, func() {
				c.dismiss()
				c.loadConfig()
				c.probe()
				c.Toast(c.T("overviewHostPathUpdated"))
			})
		})
	}
	scroll(func() {
		c.pathEditor(path, valid, checking, form.detected, save)
		if host == model.HostTypeCLI {
			return
		}
		rule()
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(c.T("settingsHostLaunchArgsLabel")).Style(labelStyle, s.FontSize(12))
			ui.Show(keepArgs.Get, func() { kit.Muted(c.T("commonHideSecret")) })
			ui.TextInput(args).OnSubmit(save).Placeholder(c.T("settingsHostLaunchArgsPlaceholder")).Label(c.T("settingsHostLaunchArgsLabel")).Style(launchField).Disabled(c.saving).OnChange(func() { keepArgs.Set(false) })
			ui.DynamicOn(func() string { return c.argsError(args.Get()) }, func(msg string) {
				if msg != "" {
					warningLine(msg)
				}
			})
			ui.Text(c.T("settingsHostLaunchArgsHelperDesc", "host", model.HostDisplayName(host))).Style(launchHint)
		})
		ui.Column().Style(outline, s.Padding(12), s.Gap(10), s.Radius(12), s.Background(low), s.BorderColor(s.Palette.Border.Alpha(.60))).Children(func() { c.launchPreview(host, dirty) })
	})
	c.editorActions(resetTitle, reset, disabled, func() string { return c.T("commonSave") }, save)
}

func setLaunchFields(cfg *model.AppConfig, host, path, args string) {
	if path == "" {
		delete(cfg.CustomHostPaths, host)
	} else {
		if cfg.CustomHostPaths == nil {
			cfg.CustomHostPaths = make(map[string]string)
		}
		cfg.CustomHostPaths[host] = path
	}
	if host == model.HostTypeCLI {
		return
	}
	if host == model.HostTypeExtension {
		delete(cfg.CustomHostPaths, model.HostTypeVSCode)
		delete(cfg.CustomHostLaunchArgs, model.HostTypeVSCode)
	}
	if args == "" {
		delete(cfg.CustomHostLaunchArgs, host)
		return
	}
	if cfg.CustomHostLaunchArgs == nil {
		cfg.CustomHostLaunchArgs = make(map[string]string)
	}
	cfg.CustomHostLaunchArgs[host] = args
}

func (c *controller) argsError(args string) string {
	if sensitive.MatchString(args) {
		return c.T("commonHideSecret")
	}
	if _, err := model.ParseHostLaunchArgs(args); err != nil {
		switch {
		case strings.ContainsAny(args, "\x00\r\n"):
			return c.T("settingsHostLaunchArgsNewlineError")
		case strings.Contains(err.Error(), "unterminated"):
			return c.T("settingsHostLaunchArgsUnclosedQuote")
		default:
			return err.Error()
		}
	}
	return ""
}

func (c *controller) validatePath(path *ui.Signal[string], valid, checking *ui.Signal[bool]) {
	svc := c.Svc
	ui.Watch(path.Get, func(value, _ string) {
		name := strings.TrimSpace(value)
		guarded := sensitive.MatchString(name)
		checking.Set(name != "" && !guarded)
		valid.Set(name == "")
		if name == "" || guarded {
			return
		}
		ui.OnCleanup(ui.Current().After(240*time.Millisecond, func() {
			var ok bool
			c.Load("composer.exists", func() error { ok = svc.HostPathExists(name); return nil }, func(err error) {
				if path.Peek() != value {
					return
				}
				checking.Set(false)
				valid.Set(err == nil && ok)
			})
		}))
	})
}

var (
	launchField = s.Of(outline, s.Width(s.Fill), s.Height(36), s.Font("monospace"), s.FontSize(12), s.Padding(0, 10), s.Background(surface), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
	launchHint  = s.Of(hintStyle, s.FontSize(11), s.LineHeight(1.4))
)

func warningLine(msg string) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.TextColor(s.Palette.Danger), s.FontSize(11)).Children(func() {
		kit.Icon("triangle-alert", 12)
		ui.Text(msg).Style(s.MinWidth(0))
	})
}

func (c *controller) pathEditor(path *ui.Signal[string], valid, checking *ui.Signal[bool], detected string, save func()) {
	placeholder := c.T("settingsHostPathPlaceholder")
	if detected == "" {
		ui.Row().Style(outline, s.Radius(12), s.Align(s.Center), s.Gap(6), s.Padding(8), s.Background(low), s.TextColor(secondary)).Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.TextMuted))
			ui.Text(c.T("settingsHostPathNotDetected")).Style(s.FontSize(11))
		})
	} else {
		name := c.safeText(detected)
		placeholder = c.T("settingsHostPathDetectedPlaceholder", "path", name)
		ui.Row().Style(outline, s.Radius(12), s.Align(s.Center), s.Gap(12), s.Padding(10), s.Background(success.Alpha(.08)), s.BorderColor(success.Alpha(.27))).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4), s.FontSize(11)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(success)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(success))
					ui.Text(c.T("settingsHostPathDetectedLabel")).Style(s.FontWeight(s.Semibold))
				})
				ui.Text(name).Style(s.Font("monospace"), s.SingleLine(true)).Tooltip(name).Selectable()
			})
			ui.Show(func() bool { return strings.TrimSpace(path.Get()) != detected }, func() {
				ui.Button(c.T("settingsHostPathFillBtn")).Style(outlined, s.TextColor(success), s.BorderColor(success.Alpha(.3)), s.Background(surface)).Tooltip(c.T("settingsHostPathFillTooltip")).Disabled(c.saving).OnClick(func() { path.Set(detected) })
			})
		})
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(c.T("settingsHostPathFieldLabel")).Style(labelStyle, s.FontSize(12))
		ui.TextInput(path).OnSubmit(save).Placeholder(placeholder).Label(c.T("settingsHostPathFieldLabel")).Style(launchField, s.When(func() bool { return !valid.Get() && !checking.Get() }, s.BorderColor(s.Palette.Danger))).Disabled(c.saving)
		ui.Dynamic(func() {
			switch {
			case strings.TrimSpace(path.Get()) == "":
				if detected != "" {
					ui.Text(c.T("settingsHostPathUsingDetected")).Style(launchHint, s.TextColor(success))
				}
			case sensitive.MatchString(path.Get()):
				kit.Muted(c.T("commonHideSecret"))
			case checking.Get():
				kit.Muted(c.T("composerHudHeaderLoading"))
			case valid.Get():
				ui.Text(c.T("settingsHostPathValid")).Style(launchHint, s.TextColor(success))
			default:
				warningLine(c.T("settingsHostPathInvalid"))
			}
		})
		ui.Text(c.T("settingsHostPathHelperDesc")).Style(launchHint)
	})
}
