package settings

import (
	"cmp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (e *editor) auxiliaryOverview() {
	e.sectionHeader(e.T("settingsAuxTitle"), e.T("settingsAuxHint"), nil)
	ui.Column().Style(softCard, s.Overflow(s.Clip)).Children(func() {
		for _, item := range []struct{ id, title, action string }{
			{"title", "settingsAiTitleModel", "settingsAuxOpenTitle"},
			{"optimize", "composerHudOptimizeModelLabel", "settingsAuxOpenOptimize"},
			{"research", "settingsAuxResearch", "settingsAuxOpenResearch"},
			{"guardian", "settingsPolicyGuardianCardTitle", "settingsAuxOpenGuardian"},
		} {
			e.advRow("", e.T(item.title), "", func() {
				ui.Text(func() string { return e.auxiliarySummary(item.id) }).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.MaxWidth(260), s.SingleLine(true)).TooltipTruncated()
				button("arrow-up-right", e.T(item.action), outline, func() { e.openAuxiliary(item.id) }).Style(s.Height(28), s.Padding(0, 10)).Disabled(e.locked)
			})
		}
	})
}

func (e *editor) auxiliaryModel(id string) string {
	if strings.TrimSpace(id) == "" {
		return e.T("settingsAuxDefaultModel")
	}
	if e.Private {
		return e.T("settingsAuxCustomModel")
	}
	return cmp.Or(e.choices().routes.labels[id], id)
}

func (e *editor) auxiliaryPolicy(mode string, id *string) string {
	if mode == model.SubagentModelModeCustom {
		return e.auxiliaryModel(stringValue(id))
	}
	return e.policySummary(mode, id)
}

func (e *editor) auxiliarySummary(purpose string) string {
	cfg := e.preview()
	if cfg == nil {
		return e.T("commonLoading")
	}
	switch purpose {
	case "title":
		return e.auxiliaryModel(cfg.AITitleModel)
	case "optimize":
		return e.auxiliaryModel(cfg.ComposerHUD.OptimizeModel)
	case "research":
		for _, r := range cfg.SubagentModelPolicy.RoleRules {
			if r.Enabled && model.NormalizeSubagentRuleMatch(r.Match) == "role:research" {
				return e.auxiliaryPolicy(r.Mode, r.ModelID)
			}
		}
		return e.T("settingsAuxResearchFallback", "model", e.auxiliaryPolicy(cfg.SubagentModelPolicy.Mode, cfg.SubagentModelPolicy.ModelID))
	default:
		return e.auxiliaryPolicy(cfg.PolicyGuardianModelPolicy.Mode, cfg.PolicyGuardianModelPolicy.ModelID)
	}
}

func (e *editor) openAuxiliary(purpose string) {
	switch purpose {
	case "title", "optimize":
		e.Jump("composer", kit.Destination{ComposerSetting: purpose})
	case "research":
		e.locateTab(routingTab, "subagentRules")
		e.rulesOpen.Set(true)
	case "guardian":
		e.locateTab(routingTab, "guardian")
	}
}
