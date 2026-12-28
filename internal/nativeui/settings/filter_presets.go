package settings

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type settingPreset struct {
	id, nameKey, descKey, diffKey string
	active                        func(*model.AppConfig) bool
	apply                         func(*model.AppConfig)
}

func (e *editor) presets() []settingPreset {
	return []settingPreset{
		{
			id: "light", nameKey: "settingsPresetLightName", descKey: "settingsPresetLightDesc", diffKey: "settingsPresetLightDiff",
			active: func(c *model.AppConfig) bool {
				return c.LightweightMode && !c.TrayConfig.ShowOnlyIcon &&
					c.TrayConfig.Style != model.TrayTitleStyleLabeled && c.SessionAutoRefreshSeconds == 60
			},
			apply: func(c *model.AppConfig) {
				c.LightweightMode = true
				c.TrayConfig.ShowOnlyIcon = false
				c.TrayConfig.Style = model.TrayTitleStyleCompact
				c.SessionAutoRefreshSeconds = 60
			},
		},
		{
			id: "saver", nameKey: "settingsPresetSaverName", descKey: "settingsPresetSaverDesc", diffKey: "settingsPresetSaverDiff",
			active: func(c *model.AppConfig) bool {
				return c.LightweightMode &&
					c.SubagentModelPolicy.Mode == model.SubagentModelModeInherit &&
					c.PolicyGuardianModelPolicy.Mode == model.SubagentModelModeInherit
			},
			apply: func(c *model.AppConfig) {
				c.LightweightMode = true
				c.SubagentModelPolicy.Mode = model.SubagentModelModeInherit
				c.SubagentModelPolicy.ModelID = nil
				c.PolicyGuardianModelPolicy.Mode = model.SubagentModelModeInherit
				c.PolicyGuardianModelPolicy.ModelID = nil
			},
		},
		{
			id: "default", nameKey: "settingsPresetDefaultName", descKey: "settingsPresetDefaultDesc", diffKey: "settingsPresetDefaultDiff",
			active: func(c *model.AppConfig) bool {
				return !c.LightweightMode && !c.ReduceMotion &&
					c.SubagentModelPolicy.Mode == model.SubagentModelModeOfficialDefault &&
					len(activeRoleRules(c.SubagentModelPolicy.RoleRules)) == 0 &&
					c.PolicyGuardianModelPolicy.Mode == model.SubagentModelModeOfficialDefault &&
					c.ActivityPersistenceEnabled && effectiveRetentionDays(c.ActivityRetentionDays) == 7 && !c.CollectNonChatLogs
			},
			apply: func(c *model.AppConfig) {
				c.LightweightMode = false
				c.ReduceMotion = false
				c.SessionAutoRefreshSeconds = 60
				c.DesktopNotificationsEnabled = true
				c.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeOfficialDefault}
				c.PolicyGuardianModelPolicy = model.PolicyGuardianModelPolicy{Mode: model.SubagentModelModeOfficialDefault}
				c.ActivityPersistenceEnabled = true
				c.ActivityRetentionDays = 7
				c.CollectNonChatLogs = false
			},
		},
	}
}

func (e *editor) applyPreset(p settingPreset) {
	c := e.preview()
	if c == nil || e.locked() {
		return
	}
	name := e.T(p.nameKey)
	d := change{
		apply: func(cfg *model.AppConfig, _ bool) (bool, error) {
			p.apply(cfg)
			return true, nil
		},
		done: func() {
			e.previewPreset.Set("")
			e.Toast(e.T("settingsPresetApplied", "name", name))
		},
	}
	probe := *c
	p.apply(&probe)
	if !c.LightweightMode && probe.LightweightMode {
		e.Confirm(e.T("settingsLightweightModeConfirmTitle"), e.T("settingsLightweightModeConfirmDesc"), func() { e.submit(d) })
		return
	}
	e.submit(d)
}

func (e *editor) filteredView() {
	ui.Dynamic(func() {
		q := strings.ToLower(strings.TrimSpace(e.query.Get()))
		onlyMod := e.scope.Get() == scopeModified
		var matched []settingEntry
		for _, item := range e.entries() {
			if onlyMod && !item.modified {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(item.title+" "+item.desc+" "+item.current+" "+item.key), q) {
				continue
			}
			matched = append(matched, item)
		}
		total := len(matched)
		e.filterBanner(q, onlyMod, total)
		if total == 0 {
			if onlyMod && q == "" {
				kit.Empty(e.T("settingsModifiedEmpty"), e.T("settingsModifiedEmptyDesc"))
			} else {
				kit.Empty(e.T("settingsSearchEmpty"), e.T("settingsSearchEmptyDesc"))
			}
			return
		}
		ui.Column().Style(softCard, s.Overflow(s.Clip)).Children(func() {
			for _, item := range matched {
				e.filteredRow(item)
			}
		})
	})
}

func (e *editor) filterBanner(q string, onlyMod bool, total int) {
	summary := e.T("settingsModifiedSummary", "count", strconv.Itoa(total))
	if q != "" {
		summary = e.T("settingsSearchSummary", "query", strings.TrimSpace(e.query.Get()), "count", strconv.Itoa(total))
	}
	ui.Row().Style(softCard, s.Padding(10, 16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(10)).Children(func() {
		ui.Text(summary).Style(s.FontSize(13), s.FontWeight(s.Medium))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			if onlyMod && total > 0 {
				button("sparkles", e.T("settingsAiBlueprintCopy"), outline, e.copyBlueprintSummary).Style(s.Height(28), s.Padding(0, 10))
			}
			button("x", e.T("settingsScopeAll"), outline, func() {
				e.query.Set("")
				e.scope.Set(scopeAll)
			}).Style(s.Height(28), s.Padding(0, 10))
		})
	})
}

func (e *editor) filteredRow(item settingEntry) {
	mod := item.modified
	e.advRow(func() bool { return mod }, "", item.title, item.desc, func() {
		if item.modified && item.defaultText != "" {
			ui.Text(item.defaultText).Style(caption, s.Opacity(.75))
			ui.Text("→").Style(caption)
		}
		ui.Text(item.current).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.MaxWidth(240), s.SingleLine(true)).Tooltip(item.current)
		if item.modified && item.reset != nil {
			button("rotate-ccw", e.T("settingsRestoreDefaultBtn"), outline, item.reset).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10))
		}
		open := item.openAction
		if open == nil {
			tab := item.tab
			open = func() { e.selectTab(tab) }
		}
		button("", e.T("settingsLocateBtn"), outline, open).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10))
	})
}
