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
	case stringValue(base.CustomPricingPath) != stringValue(next.CustomPricingPath):
		if e.Private {
			return e.T("settingsDataPricingTitle")
		}
		return pair(e.T("settingsDataPricingTitle"), stringValue(base.CustomPricingPath), stringValue(next.CustomPricingPath))
	case base.Language != next.Language:
		return pair(e.T("settingsLanguage"), languageLabel(base.Language), languageLabel(next.Language))
	case base.ThemeMode != next.ThemeMode:
		label := func(mode string) string {
			switch model.NormalizeThemeMode(mode) {
			case "system":
				return e.T("settingsThemeSystem")
			case "light":
				return e.T("settingsThemeLight")
			default:
				return e.T("settingsThemeDark")
			}
		}
		return pair(e.T("settingsTheme"), label(base.ThemeMode), label(next.ThemeMode))
	case base.ThemePalette != next.ThemePalette:
		names := map[string]string{"white": e.T("paletteWhite"), "red": e.T("paletteRed"), "green": e.T("paletteGreen"), "blue": e.T("paletteBlue")}
		return pair(e.T("settingsThemePalette"), names[palette(base.ThemePalette)], names[palette(next.ThemePalette)])
	case base.AITitleModel != next.AITitleModel:
		return pair(e.T("settingsAiTitleModel"), base.AITitleModel, next.AITitleModel)
	case base.ActivityRetentionDays != next.ActivityRetentionDays:
		return pair(e.T("settingsActivityRetentionTitle"), strconv.Itoa(base.ActivityRetentionDays), strconv.Itoa(next.ActivityRetentionDays))
	case base.SessionAutoRefreshSeconds != next.SessionAutoRefreshSeconds:
		return pair(e.T("settingsSessionAutoRefreshTitle"), strconv.Itoa(base.SessionAutoRefreshSeconds), strconv.Itoa(next.SessionAutoRefreshSeconds))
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
	for _, rules := range []map[string]model.ModelPricingOverride{base.PricingOverrides, next.PricingOverrides} {
		for key := range rules {
			a, b := base.PricingOverrides[key], next.PricingOverrides[key]
			if !reflect.DeepEqual(a, b) {
				return pair(e.Mask(modelName(key)), e.priceSummary(a), e.priceSummary(b))
			}
		}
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
