package settings

import (
	"reflect"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type settingPreset struct {
	id, nameKey, descKey, diffKey string
}

var presets = []settingPreset{
	{model.SettingsPresetLight, "settingsPresetLightName", "settingsPresetLightDesc", "settingsPresetLightDiff"},
	{model.SettingsPresetSaver, "settingsPresetSaverName", "settingsPresetSaverDesc", "settingsPresetSaverDiff"},
	{model.SettingsPresetDefault, "settingsPresetDefaultName", "settingsPresetDefaultDesc", "settingsPresetDefaultDiff"},
}

func (p settingPreset) active(c *model.AppConfig) bool {
	next := *c
	model.ApplySettingsPreset(&next, p.id)
	return reflect.DeepEqual(c, &next)
}

// 只比较预设会覆盖的字段。省额度预设保留角色规则，低内存预设保留托盘指标。
func (p settingPreset) fields(c *model.AppConfig) model.AppConfig {
	v := model.AppConfig{LightweightMode: c.LightweightMode}
	switch p.id {
	case model.SettingsPresetLight:
		v.TrayConfig.ShowOnlyIcon, v.TrayConfig.Style = c.TrayConfig.ShowOnlyIcon, c.TrayConfig.Style
		v.SessionAutoRefreshSeconds = c.SessionAutoRefreshSeconds
	case model.SettingsPresetSaver:
		v.SubagentModelPolicy.Mode, v.SubagentModelPolicy.ModelID = c.SubagentModelPolicy.Mode, c.SubagentModelPolicy.ModelID
		v.PolicyGuardianModelPolicy = c.PolicyGuardianModelPolicy
	case model.SettingsPresetDefault:
		v.ReduceMotion, v.DesktopNotificationsEnabled = c.ReduceMotion, c.DesktopNotificationsEnabled
		v.SessionAutoRefreshSeconds = c.SessionAutoRefreshSeconds
		v.SubagentModelPolicy, v.PolicyGuardianModelPolicy = c.SubagentModelPolicy, c.PolicyGuardianModelPolicy
		v.ActivityPersistenceEnabled, v.ActivityRetentionDays = c.ActivityPersistenceEnabled, c.ActivityRetentionDays
		v.CollectNonChatLogs = c.CollectNonChatLogs
	}
	return v
}

// 用真实预设生成对照，复用目录的显示名和脱敏值，不把无关配置写入预览。
func (e *editor) presetDiff(p settingPreset, c *model.AppConfig) []profileDelta {
	next := *c
	model.ApplySettingsPreset(&next, p.id)
	values := func(cfg *model.AppConfig) []settingEntry {
		return append(e.workspaceEntries(cfg), e.aiEntries(cfg)...)
	}
	var rows []profileDelta
	add := func(title, from, to string) {
		if from != to {
			rows = append(rows, profileDelta{title, from, to})
		}
	}
	before := make(map[string]string)
	for _, entry := range values(c) {
		before[entry.id] = entry.current
	}
	for _, v := range values(&next) {
		if v.id == "subagentRules" {
			// 还原默认还会移除已停用的规则。
			add(v.title, strconv.Itoa(len(c.SubagentModelPolicy.RoleRules)), strconv.Itoa(len(next.SubagentModelPolicy.RoleRules)))
		} else {
			add(v.title, before[v.id], v.current)
		}
	}
	days := func(n int) string { return e.T("formatCountdownDays", "days", strconv.Itoa(effectiveRetentionDays(n))) }
	add(e.T("settingsActivityPersistenceTitle"), e.toggleLabel(c.ActivityPersistenceEnabled), e.toggleLabel(next.ActivityPersistenceEnabled))
	add(e.T("settingsActivityRetentionTitle"), days(c.ActivityRetentionDays), days(next.ActivityRetentionDays))
	add(e.T("settingsCollectNonChatLogs"), e.toggleLabel(c.CollectNonChatLogs), e.toggleLabel(next.CollectNonChatLogs))
	return rows
}

func (p settingPreset) change(c *model.AppConfig) change {
	before := p.fields(c)
	return change{apply: func(cfg *model.AppConfig, confirmed bool) (bool, error) {
		if p.active(cfg) {
			return false, nil
		}
		if !confirmed && !reflect.DeepEqual(p.fields(cfg), before) {
			return false, service.ErrConfigConflict
		}
		model.ApplySettingsPreset(cfg, p.id)
		return true, nil
	}}
}

func (e *editor) applyPreset(p settingPreset) {
	c := e.preview()
	if c == nil || e.locked() || p.active(c) {
		return
	}
	name := e.T(p.nameKey)
	d := p.change(c)
	d.done = func() {
		e.previewPreset.Set("")
		e.Toast(e.T("settingsPresetApplied", "name", name))
	}
	probe := *c
	model.ApplySettingsPreset(&probe, p.id)
	if !c.LightweightMode && probe.LightweightMode {
		e.Confirm(e.T("settingsLightweightModeConfirmTitle"), e.T("settingsLightweightModeConfirmDesc"), func() { e.submit(d) })
		return
	}
	var warnings []string
	if effectiveRetentionDays(probe.ActivityRetentionDays) < effectiveRetentionDays(c.ActivityRetentionDays) {
		warnings = append(warnings, e.T("activityRetentionDays", "days", strconv.Itoa(probe.ActivityRetentionDays)), e.T("activityRetentionHint"))
	}
	if n := len(c.SubagentModelPolicy.RoleRules); n > len(probe.SubagentModelPolicy.RoleRules) {
		warnings = append(warnings, e.T("settingsSubagentRoleRulesTitle")+" · "+strconv.Itoa(n)+" → 0")
	}
	if len(warnings) > 0 {
		e.ConfirmDanger(e.T("settingsPresetConfirmTitle", "name", name), strings.Join(warnings, "\n"), e.T("settingsPresetApplyBtn"), func() { e.submit(d) })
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
				button("sparkles", e.T("settingsAiBlueprintCopy"), outline, func() { e.copyBlueprint(true) }).Style(s.Height(28), s.Padding(0, 10))
			}
			button("x", e.T("settingsScopeAll"), outline, func() {
				e.query.Set("")
				e.scope.Set(scopeAll)
			}).Style(s.Height(28), s.Padding(0, 10))
		})
	})
}

func (e *editor) filteredRow(item settingEntry) {
	e.advRow("", item.title, item.desc, func() {
		if item.modified && item.defaultText != "" {
			ui.Text(item.defaultText).Style(caption, s.Opacity(.75))
			ui.Text("→").Style(caption)
		}
		ui.Text(item.current).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.MaxWidth(240), s.SingleLine(true)).Tooltip(item.current)
		if item.modified && item.reset != nil && !(e.Private && item.id == "pricingPath") {
			button("rotate-ccw", e.T("settingsRestoreDefaultBtn"), outline, func() { e.resetEntry(item) }).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10))
		}
		button("", e.T("settingsLocateBtn"), outline, func() { e.locateItem(item) }).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10))
	})
}

func (e *editor) resetEntry(item settingEntry) {
	detail := item.title + "\n" + item.current + " → " + item.defaultText
	switch item.id {
	case "logs":
		if effectiveRetentionDays(e.preview().ActivityRetentionDays) <= 7 {
			item.reset()
			return
		}
		detail += "\n" + e.T("activityRetentionHint")
	case "outbound":
		detail += "\n" + e.T("settingsProfileNetwork")
	case "subagentRules":
		detail = item.title + " · " + strconv.Itoa(len(e.preview().SubagentModelPolicy.RoleRules)) + " → 0"
	default:
		item.reset()
		return
	}
	e.ConfirmDanger(e.T("settingsHostLaunchReset"), detail, e.T("settingsRestoreDefaultBtn"), item.reset)
}
