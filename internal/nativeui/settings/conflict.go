package settings

import (
	"cmp"
	"reflect"
	"strconv"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只描述将被覆盖的字段，不能把配置快照或日志原文放进确认框。
func (e *editor) conflictDetail(base, next *model.AppConfig) string {
	pair := func(label, from, to string) string {
		return label + "\n" + cmp.Or(e.Mask(from), e.T("commonNotSet")) + " → " + cmp.Or(e.Mask(to), e.T("commonNotSet"))
	}
	switch {
	// 恢复默认预设会同时修改多项设置，优先让用户看到影响历史日志的保留期。
	case base.ActivityRetentionDays != next.ActivityRetentionDays:
		return pair(e.T("settingsActivityRetentionTitle"), strconv.Itoa(base.ActivityRetentionDays), strconv.Itoa(next.ActivityRetentionDays))
	case base.LightweightMode != next.LightweightMode:
		return pair(e.T("settingsLightweightModeTitle"), strconv.FormatBool(base.LightweightMode), strconv.FormatBool(next.LightweightMode))
	case base.EffectiveGraphicsRenderMode() != next.EffectiveGraphicsRenderMode():
		return pair(e.T("settingsGraphicsRenderTitle"), e.graphicsRenderLabel(base.EffectiveGraphicsRenderMode()), e.graphicsRenderLabel(next.EffectiveGraphicsRenderMode()))
	case base.DeveloperMode != next.DeveloperMode:
		return pair(e.T("settingsDeveloperBadge"), strconv.FormatBool(base.DeveloperMode), strconv.FormatBool(next.DeveloperMode))
	case stringValue(base.CustomPricingPath) != stringValue(next.CustomPricingPath):
		if e.Private {
			return e.T("settingsDataPricingTitle")
		}
		return pair(e.T("settingsDataPricingTitle"), stringValue(base.CustomPricingPath), stringValue(next.CustomPricingPath))
	case base.Language != next.Language:
		return pair(e.T("settingsLanguage"), languageLabel(base.Language), languageLabel(next.Language))
	case base.SessionAutoRefreshSeconds != next.SessionAutoRefreshSeconds:
		return pair(e.T("settingsSessionAutoRefreshTitle"), strconv.Itoa(base.SessionAutoRefreshSeconds), strconv.Itoa(next.SessionAutoRefreshSeconds))
	case base.GlobalShowWindowShortcut != next.GlobalShowWindowShortcut:
		return pair(e.T("settingsGlobalShortcutWindowTitle"), formatShortcutText(base.GlobalShowWindowShortcut), formatShortcutText(next.GlobalShowWindowShortcut))
	case base.GlobalToggleTrayShortcut != next.GlobalToggleTrayShortcut:
		return pair(e.T("settingsGlobalShortcutTrayTitle"), formatShortcutText(base.GlobalToggleTrayShortcut), formatShortcutText(next.GlobalToggleTrayShortcut))
	}
	for _, guardian := range []bool{false, true} {
		a, b := policyRead(base, guardian), policyRead(next, guardian)
		if !reflect.DeepEqual(a, b) {
			label := e.T("settingsSubagentModeTitle")
			if guardian {
				label = e.T("settingsPolicyGuardianModeTitle")
			}
			return pair(label, e.policyLabel(a.Mode, a.ModelID), e.policyLabel(b.Mode, b.ModelID))
		}
	}
	before, after := base.SubagentModelPolicy.RoleRules, next.SubagentModelPolicy.RoleRules
	if !reflect.DeepEqual(before, after) {
		return e.ruleDiff(before, after, pair)
	}
	return e.T("themeWorkbenchUnsaved")
}

func (e *editor) ruleDiff(before, after []model.SubagentRoleRule, pair func(string, string, string) string) string {
	for _, list := range [][]model.SubagentRoleRule{before, after} {
		for _, item := range list {
			match := model.NormalizeSubagentRuleMatch(item.Match)
			a, b := findRule(before, match), findRule(after, match)
			if !reflect.DeepEqual(a, b) {
				return pair(e.Mask(match), e.ruleLabel(a), e.ruleLabel(b))
			}
		}
	}
	return e.T("settingsSubagentRoleRulesTitle")
}

func (e *editor) ruleLabel(rule *model.SubagentRoleRule) string {
	if rule == nil {
		return e.T("commonNotSet")
	}
	if !rule.Enabled {
		return e.T("settingsSubagentRuleStrategyFallback")
	}
	return e.policyLabel(rule.Mode, rule.ModelID)
}

func (e *editor) policyLabel(mode string, id *string) string {
	switch mode {
	case model.SubagentModelModeCustom:
		return stringValue(id)
	case model.SubagentModelModeInherit:
		return e.T("settingsSubagentModeInherit")
	default:
		return e.T("settingsSubagentModeOfficialDefault")
	}
}
