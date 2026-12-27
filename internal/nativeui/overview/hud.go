package overview

import (
	"cmp"
	"errors"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (d *dashboard) loadCDP() {
	svc := d.Svc
	var hosts []model.HostCDPStatus
	d.Load("cdp", func() error {
		var err error
		hosts, err = svc.GetHostCDPStatus()
		return err
	}, func(err error) {
		d.cdpFailed.Set(err != nil)
		if err == nil {
			d.cdp.Set(hosts)
		}
	})
}

func (d *dashboard) hudLabel() string {
	return d.T("composerHudHeaderLabel") + "  ·  " + d.hudStatus()
}

func (d *dashboard) hudStatus() string {
	if d.Busy("cdpAction") {
		return d.T("composerHudHeaderBusy")
	}
	if d.cdpFailed.Get() {
		return d.T("commonRetry")
	}
	if d.cdp.Get() == nil {
		return d.T("composerHudHeaderLoading")
	}
	injected, ready, need := 0, 0, false
	for _, h := range d.cdp.Get() {
		switch h.State {
		case model.HostCDPStateInjected:
			injected++
		case model.HostCDPStateReady:
			ready++
		case model.HostCDPStateDebugDisabled:
			need = true
		}
	}
	switch {
	case injected > 0:
		return d.T("composerHudHeaderActive", "count", count(injected))
	case ready > 0:
		return d.T("composerHudHeaderReady", "count", count(ready))
	case need:
		return d.T("composerHudHeaderAttention")
	default:
		return d.T("composerHudHeaderIdle")
	}
}

type preferences struct {
	cfg     model.ComposerHUDConfig
	options []model.TitleModelOption
	pet     model.HostComposerPetPreview
}

func (d *dashboard) hudDialog(panel ui.Element) {
	title := d.T("composerHudDialogTitle")
	closeDialog := func() { d.showHUD.Set(false) }
	kit.StyleDialogPanel(panel, title, 716, .88)
	kit.DialogHeader(kit.DialogSpec{
		Title:      title,
		Icon:       "monitor",
		CloseLabel: d.T("commonClose"),
		OnClose:    closeDialog,
		HeaderExtra: func() {
			kit.DialogOutlineButton(d.T("composerHudRefreshStatus"), "refresh-cw", d.loadCDP).Style(s.Height(28), s.Padding(0, 10), s.FontSize(11.5))
		},
	})
	section := ui.NewSignal(0)
	value := ui.NewSignal[*preferences](nil)
	failed := ui.NewSignal(false)
	load := func() {
		svc := d.Svc
		var pref preferences
		d.Load("hudConfig", func() error {
			cfg, err := svc.GetComposerConfig()
			if err != nil {
				return err
			}
			pref = preferences{cfg, svc.GetPromptOptimizeModelOptions(), svc.GetActiveComposerPet()}
			return nil
		}, func(err error) {
			failed.Set(err != nil)
			if err == nil {
				value.Set(&pref)
			} else {
				d.Error(safeError(err))
			}
		})
	}
	load()
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(12), s.Padding(0, 24, 22, 24)).Children(func() {
		kit.Segmented(section, d.T("composerHudDialogHostsSection"), d.T("composerHudDialogPrefsSection"), d.T("composerHudOptimizeSettingsBtn"), d.T("composerHudPetTuneTitle")).FillEqually().Label(title)
		motion := kit.TabMotion(section.Get)
		ui.Show(func() bool { return section.Get() == 0 }, func() {
			ui.ScrollView().Scrollbars(false).Style(motion, s.MaxHeight(410), s.Gap(12)).Children(d.hostEnhancements)
		})
		ui.Show(failed, func() { d.failure(load) })
		ui.DynamicOn(value.Get, func(pref *preferences) {
			if pref == nil {
				kit.Muted(d.T("composerHudConfigNotReady"))
				kit.DialogOutlineButton(d.T("commonClose"), "", closeDialog).Style(s.AlignSelf(s.End))
				return
			}
			d.preferencePages(pref, section)
		})
	})
}

func (d *dashboard) hostEnhancements() {
	ui.Show(d.cdpFailed, func() { d.failure(d.loadCDP) })
	ui.Dynamic(func() {
		rows := d.cdp.Get()
		if len(rows) == 0 {
			kit.Muted(d.T("composerHudNoReadyHostsHint"))
			return
		}
		canStart, canStop := false, false
		for _, item := range rows {
			k, ok := model.NormalizeCDPHostType(item.HostType)
			if !ok {
				continue
			}
			canStart = canStart || item.State == model.HostCDPStateReady
			canStop = canStop || item.IsInjected || item.State == model.HostCDPStateInjected
			d.enhancementRow(k, item)
		}
		ui.Divider()
		kit.Toolbar(func() {
			ui.Button(d.T("composerHudInjectAllBtn")).Disabled(func() bool { return !canStart || d.Busy("cdpAction") }).OnClick(func() { d.cdpAction("all", "inject") })
			ui.Button(d.T("composerHudStopAllBtn")).Disabled(func() bool { return !canStop || d.Busy("cdpAction") }).OnClick(func() {
				d.Confirm(d.T("composerHudStopAllBtn"), d.T("composerHudManualStopHint"), func() { d.cdpAction("all", "stop") })
			})
		})
	})
}

func (d *dashboard) enhancementRow(k string, h model.HostCDPStatus) {
	state := map[string]string{
		model.HostCDPStateNotInstalled: "composerHudStateNotInstalled", model.HostCDPStateNotRunning: "composerHudStateNotRunning",
		model.HostCDPStateDebugDisabled: "composerHudStateDebugDisabled", model.HostCDPStateReady: "composerHudStateReady", model.HostCDPStateInjected: "composerHudStateInjected",
	}
	busy := func() bool { return d.Busy("cdpAction") }
	kit.Toolbar(func() {
		hostIcon(k, 18)
		ui.Text(hostName(k)).Style(strong, s.Grow(1))
		ui.Badge(d.T(cmp.Or(state[h.State], "commonUnknown")))
		switch {
		case h.IsInjected || h.State == model.HostCDPStateInjected:
			ui.Button(d.T("composerHudStopHostBtn")).Disabled(busy).OnClick(func() { d.cdpAction(k, "stop") })
		case h.State == model.HostCDPStateReady:
			ui.Button(d.T("composerHudInjectHostBtn")).Disabled(busy).OnClick(func() { d.cdpAction(k, "inject") })
		case k != model.HostTypeApp && h.IsInstalled && !h.DebugEnabled && !h.ArgvConfigured:
			ui.Button(d.T("composerHudEnableDebugBtn")).Disabled(busy).OnClick(func() {
				d.Confirm(d.T("composerHudEnableDebugBtn")+" · "+hostName(k), d.T("composerHudEnableDebugTooltip"), func() { d.cdpAction(k, "debug") })
			})
		}
		if h.NeedsRestart && h.IsRunning {
			ui.Button(d.T("hostRestartToApplyBtn")).Disabled(d.checking).OnClick(func() { d.showHUD.Set(false); d.confirmProcess(k, "restart") })
		}
		ui.Button(d.T("composerHudClientPathBtn")).OnClick(func() {
			d.showHUD.Set(false)
			d.configure(model.HostDetailedStatus{Type: k, InstallPath: d.hosts.Peek()[k].InstallPath})
		})
	})
	if h.NeedsRestart {
		kit.Muted(d.T("composerHudRestartRequiredHint"))
	} else if k == model.HostTypeApp && h.State == model.HostCDPStateDebugDisabled {
		kit.Muted(d.T("composerHudAppDebugHint"))
	}
	if h.LastError != "" {
		if d.Private {
			kit.Muted(d.T("commonError"))
		} else {
			kit.Muted(d.display(h.LastError))
		}
	}
}

func (d *dashboard) cdpAction(k, action string) {
	svc := d.Svc
	work, key := svc.InjectHostComposer, "composerHudInjectPending"
	switch action {
	case "stop":
		work, key = svc.StopHostComposer, "composerHudStopSuccess"
	case "debug":
		work, key = svc.EnableHostCDPDebug, "composerHudEnableDebugSuccess"
	}
	d.Do("cdpAction", func() error { return safeError(work(k)) }, func() { d.Toast(d.T(key, "name", hostName(k))); d.loadCDP() })
}

func (d *dashboard) preferencePages(pref *preferences, section *ui.Signal[int]) {
	// 各页签共用一份草稿，切换页签或收到 CDP 状态广播都不覆盖编辑内容。
	draft := pref.cfg
	sidebar := draft.EffectivePoolSidebar()
	draft.PoolSidebar = &sidebar
	motion := kit.TabMotion(section.Get)
	ui.Show(func() bool { return section.Get() != 0 }, func() {
		ui.ScrollView().Scrollbars(false).Style(motion, s.Gap(12), s.MaxHeight(432)).Children(func() {
			ui.DynamicOn(section.Get, func(tab int) {
				switch tab {
				case 1:
					d.generalPreferences(&draft)
				case 2:
					d.promptPreferences(&draft, pref.options)
				case 3:
					d.petPreferences(&draft, pref.pet)
				}
			})
		})
	})
	kit.Toolbar(func() {
		ui.Button(d.T("commonCancel")).OnClick(func() { d.showHUD.Set(false) })
		kit.Spacer()
		ui.PrimaryButton(d.T("composerHudOptimizeSaveBtn")).Disabled(func() bool { return d.Busy("hudSave") }).OnClick(func() {
			if len([]rune(draft.OptimizeCustomPrompt)) > model.PromptOptimizeCustomPromptMaxRunes {
				d.Error(errors.New(d.T("composerHudOptimizeCustomPromptLabel") + " ≤ " + count(model.PromptOptimizeCustomPromptMaxRunes)))
				return
			}
			if len(draft.PetStageThresholds) == 2 && draft.PetStageThresholds[0] >= draft.PetStageThresholds[1] {
				d.Error(errors.New(d.T("composerHudPetStage2Label") + " < " + d.T("composerHudPetStage3Label")))
				return
			}
			cfg := model.NormalizeComposerHUDConfig(draft)
			if sidebar.Enabled && !sidebar.ShowPoolQuota && !sidebar.ShowHostAccount && !sidebar.ShowAccountQuota {
				cfg.PoolSidebar.Enabled = false
				cfg.HidePoolQuota = true
			}
			if pref.cfg.PoolSidebar == nil && *cfg.PoolSidebar == model.DefaultComposerHUDSidebarConfig() {
				cfg.PoolSidebar = nil
			}
			svc, original := d.Svc, pref.cfg
			d.Do("hudSave", func() error {
				current, err := svc.GetComposerConfig()
				if err != nil {
					return safeError(err)
				}
				if !reflect.DeepEqual(original, current) {
					return service.ErrConfigConflict
				}
				return safeError(svc.SaveComposerConfig(cfg))
			}, func() { d.showHUD.Set(false); d.Toast(d.T("composerHudConfigSaved")); d.loadCDP() })
		})
	})
}

func (d *dashboard) togglePref(label string, flag *bool, inverse bool) *ui.Signal[bool] {
	enabled := ui.NewSignal(*flag != inverse)
	ui.Switch(enabled, d.T(label)).OnChange(func() { *flag = enabled.Peek() != inverse })
	return enabled
}

func (d *dashboard) generalPreferences(cfg *model.ComposerHUDConfig) {
	auto := d.togglePref("composerHudAutoInjectLabel", &cfg.AutoInject, false)
	ui.Text(func() string {
		if auto.Get() {
			return d.T("composerHudAutoInjectHint")
		}
		return d.T("composerHudAutoInjectOffHint")
	}).Style(s.TextColor(s.Palette.TextMuted))
	d.togglePref("composerHudFileActionsLabel", &cfg.HideFileActions, true)
	kit.Muted(d.T("composerHudFileActionsDesc"))
	ui.Divider()
	bar := cfg.PoolSidebar
	on := d.togglePref("composerHudPoolTitle", &cfg.HidePoolQuota, true)
	ui.Show(on, func() {
		d.togglePref("composerHudPoolSidebarShort", &bar.Enabled, false)
		kit.Toolbar(func() {
			kit.Muted(d.T("composerHudPoolDefaultStateLabel"))
			d.togglePref("composerHudPoolCardExpand", &bar.Expanded, false)
		})
		pool := d.togglePref("composerHudPoolItemPoolQuota", &bar.ShowPoolQuota, false)
		kit.Toolbar(func() {
			kit.Muted(d.T("composerHudPoolFamily"))
			family := ui.NewSignal(bar.PoolFamily)
			ui.SelectNamed(family, []string{"", "both", "gemini", "claude"}, func(k string) string {
				return map[string]string{"": d.T("composerHudPoolFollow"), "both": d.T("composerHudPoolBothFamilies"), "gemini": "Gemini", "claude": "Claude"}[k]
			}).Label(d.T("composerHudPoolFamily")).OnChange(func() { bar.PoolFamily = family.Peek() })
			kit.Muted(d.T("composerHudPoolWindow"))
			window := ui.NewSignal(bar.PoolWindow)
			ui.SelectNamed(window, []string{"", model.QuotaWindowFiveHour, model.QuotaWindowWeekly}, func(k string) string {
				return map[string]string{"": d.T("composerHudPoolBoth"), model.QuotaWindowFiveHour: d.T("accountsPoolQuotaFiveHourLabel"), model.QuotaWindowWeekly: d.T("composerHudPoolWeek")}[k]
			}).Label(d.T("composerHudPoolWindow")).OnChange(func() { bar.PoolWindow = window.Peek() })
		})
		d.togglePref("composerHudPoolMembers", &bar.ShowPoolMembers, false)
		host := d.togglePref("composerHudPoolItemHostAccount", &bar.ShowHostAccount, false)
		account := d.togglePref("composerHudPoolItemAccountQuota", &bar.ShowAccountQuota, false)
		ui.Show(func() bool { return !pool.Get() && !host.Get() && !account.Get() }, func() { kit.Muted(d.T("composerHudPoolEmptySaveHint")) })
		kit.Muted(d.T("composerHudPoolSidebarDesc"))
	})
}

func (d *dashboard) modelChoice(key string, value *string, options []model.TitleModelOption) {
	selected := ui.NewSignal(*value)
	ids := []string{""}
	labels := map[string]string{"": d.T("composerHudOptimizeModelChoose")}
	for _, opt := range options {
		name := strings.TrimSpace(opt.DisplayName + " " + opt.VariantLabel)
		if opt.ID == "" {
			continue
		}
		labels[opt.ID] = d.display(cmp.Or(name, opt.ID))
		ids = append(ids, opt.ID)
		if opt.IsDefault {
			labels[""] = d.T("composerHudOptimizeModelDefault", "model", labels[opt.ID])
		}
	}
	if key == "composerHudPredictionModelLabel" {
		labels[""] = d.T("composerHudPredictionFollowOptimize")
	}
	if !slices.Contains(ids, *value) {
		labels[*value] = d.display(*value)
		kit.Muted(d.T("composerHudOptimizeModelUnavailable", "model", labels[*value]))
	}
	ui.Row().Style(s.Gap(12)).Children(func() {
		ui.Text(d.T(key)).Style(line, s.Width(168))
		ui.SelectNamed(selected, ids, func(id string) string { return labels[id] }).Label(d.T(key)).OnChange(func() { *value = selected.Peek() }).Style(s.Grow(1))
	})
}
